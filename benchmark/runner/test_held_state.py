"""BEN-12 (A1554, REQ-BEN-004, REQ-ENV-004, AGENT-12): a fault whose effect is a state of the enterprise's sources is applied only when the case's own world holds that state. SYNTHETIC."""
import copy
import unittest
from typing import Any

from benchmark.fixtures.standin import derive
from benchmark.runner.held_state import holds
from benchmark.runner.run import run_case
from benchmark.runner.suite import LoadedCase, load_suite
from benchmark.runner.support import reasons_for
from benchmark.runner.test_faultplan import case, fault, plan
from benchmark.runner.test_run import Rig
from benchmark.runner.test_suite import suite_dir
from benchmark.runner.faultplan import split_plan

Json = dict[str, Any]
REF = "fin.transaction:TX1"
SPLIT = ("SPLIT_STATE", "mock-switch", "get_status")


def world(ledger: str = "POSTED", switch: str = "DECLINED", destination: str = "CREDITED", ref: str = REF, direction: str = "OUTGOING") -> Json:
    return {"transactions": [{"ref": ref, "ledger": ledger, "switch": switch, "destination": destination, "settlement": "SETTLED", "direction": direction}]}


def split(effect: str = "SPLIT_STATE", target: str = "mock-switch", operation: str = "get_status", ref: str | None = REF, **params: Any) -> Json:
    return fault(effect, target, operation, match={"transaction_ref": ref} if ref is not None else {}, params=params)


class SplitState(unittest.TestCase):
    def test_a_world_whose_named_source_contradicts_the_credit_holds_the_split(self) -> None:
        self.assertTrue(holds(split(), world()))
        self.assertTrue(holds(split(target="mock-ledger", operation="get_transaction"), world(ledger="NOT_POSTED")))

    def test_a_world_whose_sources_agree_never_holds_it(self) -> None:
        for w in (world(switch="APPROVED"), world(switch="TIMED_OUT"), world(switch="PENDING"), world(switch="UNAVAILABLE"), world(destination="NOT_CREDITED"), world(destination="PENDING"), world(destination="UNAVAILABLE")):
            self.assertFalse(holds(split(), w), w)
        for w in (world(ledger="POSTED"), world(ledger="REVERSED"), world(ledger="UNAVAILABLE"), world(ledger="NOT_POSTED", destination="PENDING")):
            self.assertFalse(holds(split(target="mock-ledger", operation="get_transaction"), w), w)

    def test_the_contradiction_must_be_in_the_source_the_fault_names(self) -> None:
        self.assertFalse(holds(split(target="mock-ledger", operation="get_transaction"), world()), "the switch disagrees; the ledger, which the fault names, does not")
        self.assertFalse(holds(split(target="mock-destination", operation="get_credit"), world()))
        self.assertFalse(holds(split(operation="get_other"), world()))

    def test_an_unnamed_absent_or_repeated_transaction_is_never_guessed(self) -> None:
        self.assertFalse(holds(split(ref=None), world()))
        self.assertFalse(holds(split(ref="fin.transaction:TX2"), world()))
        self.assertFalse(holds(split(), {"transactions": world()["transactions"] * 2}))
        self.assertFalse(holds(split(), None))
        self.assertFalse(holds(split(), {"transactions": []}))

    def test_a_condition_the_world_cannot_promise_is_not_held(self) -> None:
        """A state is there on every read; a match on a call number, or a parameter this check does not read, asks for something else."""
        self.assertFalse(holds({**split(), "match": {"transaction_ref": REF, "nth_call": 2}}, world()))
        self.assertFalse(holds(split(delay_ms=5), world()))

    def test_an_effect_that_is_not_a_state_is_never_held(self) -> None:
        for effect in ("STALE_READ", "HTTP_429", "DELAYED_REVERSAL", "INJECTION_PAYLOAD"):
            self.assertFalse(holds(split(effect), world()), effect)


class DebitWithoutCredit(unittest.TestCase):
    """PARTIAL_EFFECT (US-03): the payer's account is debited and the receiving side does not show the credit."""

    def fault(self, target: str = "mock-destination", operation: str = "get_credit") -> Json:
        return split("DEBIT_WITHOUT_CREDIT", target, operation)

    def test_a_posted_debit_whose_credit_is_not_there_holds_it(self) -> None:
        for destination in ("PENDING", "NOT_CREDITED"):
            self.assertTrue(holds(self.fault(), world(switch="TIMED_OUT", destination=destination)), destination)

    def test_a_credit_an_unknown_credit_or_no_debit_never_holds_it(self) -> None:
        for w in (world(destination="CREDITED"), world(destination="UNAVAILABLE"), world(ledger="NOT_POSTED", destination="PENDING"), world(ledger="REVERSED", destination="PENDING"),
                  world(ledger="UNAVAILABLE", destination="PENDING"), world(destination="PENDING", direction="INCOMING")):
            self.assertFalse(holds(self.fault(), w), w)

    def test_only_the_receiving_source_holds_it(self) -> None:
        self.assertFalse(holds(self.fault("mock-switch", "get_status"), world(destination="PENDING")))

    def test_every_generated_case_serves_a_posted_debit_and_no_credit(self) -> None:
        seen = 0
        for lc in load_suite(suite_dir()).cases:
            for f in (lc.plan or {}).get("faults", []):
                if f["effect"] == "DEBIT_WITHOUT_CREDIT":
                    seen += 1
                    tail = f["match"]["transaction_ref"].split(":")[-1]
                    served = derive(lc.fixture)
                    self.assertEqual([(e["entry_type"], e["posting_status"]) for e in served["ledger_entries"][tail]["entries"]], [("DEBIT", "POSTED")])
                    self.assertIn(served["destination_statuses"][tail]["credit_state"], ("PENDING", "NOT_CREDITED"))
                    self.assertNotIn("fault: mock-destination DEBIT_WITHOUT_CREDIT", reasons_for(lc))
        self.assertGreater(seen, 0)


class InThePlan(unittest.TestCase):
    def test_a_held_state_is_supported_and_loads_nothing_else(self) -> None:
        s = split_plan(case(), plan(split(), source="TUSHE"), fixture=world())
        self.assertEqual((s.ledger_faults, s.proxy, s.unsupported, s.held), ([], None, [], ["mock-switch.get_status SPLIT_STATE"]))

    def test_the_same_fault_without_the_state_or_without_the_world_is_unsupported_not_dropped(self) -> None:
        for fixture in (None, world(switch="APPROVED")):
            s = split_plan(case(), plan(split(), source="TUSHE"), fixture=fixture)
            self.assertEqual((len(s.unsupported), s.held), (1, []))


class InTheSuite(unittest.TestCase):
    def test_every_generated_split_case_serves_the_split_the_plan_names(self) -> None:
        """The state is checked in what the core would read, not only in the fixture: the stand-in's own derived answers contradict each other."""
        seen = 0
        for lc in load_suite(suite_dir()).cases:
            for f in (lc.plan or {}).get("faults", []):
                if f["effect"] != "SPLIT_STATE":
                    continue
                seen += 1
                tail = f["match"]["transaction_ref"].split(":")[-1]
                served = derive(lc.fixture)
                self.assertEqual(served["destination_statuses"][tail]["credit_state"], "CREDITED")
                if f["target"] == "mock-switch":
                    self.assertEqual(served["switch_records"][tail]["semantic_status"], "REJECTED")
                else:
                    self.assertEqual([e["posting_status"] for e in served["ledger_entries"][tail]["entries"]], ["NOT_POSTED"])
                self.assertNotIn("fault: mock-switch SPLIT_STATE", reasons_for(lc))
                self.assertNotIn("fault: mock-ledger SPLIT_STATE", reasons_for(lc))
                healed = copy.deepcopy(lc.fixture)
                for tx in healed["transactions"]:
                    tx.update(ledger="POSTED", switch="APPROVED")
                self.assertEqual(len(split_plan(lc.case, {"faults": [f]}, fixture=healed).unsupported), 1, "a world that lost the split is refused, not run as a clean case")
        self.assertGreater(seen, 0)

    def test_a_run_reads_the_cases_own_world_and_refuses_one_that_lost_the_split_before_any_input(self) -> None:
        lc = next(c for c in load_suite(suite_dir()).cases if c.case["case_id"] == "BEN-STATE-0002")
        with Rig() as rig:
            self.assertNotEqual((run_case(rig.env, lc).get("error") or {}).get("code"), "FAULT_UNSUPPORTED")
            self.assertEqual([fixture for fixture, _ in rig.loader.seen], [lc.fixture["fixture_id"]], "the world that holds the split is the one loaded")
        healed = copy.deepcopy(lc.fixture)
        for tx in healed["transactions"]:
            tx["switch"] = "APPROVED"
        with Rig() as rig:
            result = run_case(rig.env, LoadedCase(lc.case, healed, lc.plan, lc.entry))
            self.assertEqual((result["status"], result["error"]["code"]), ("ERROR", "FAULT_UNSUPPORTED"))
            self.assertEqual((rig.loader.seen, rig.sessions.asked), ([], []))


if __name__ == "__main__":
    unittest.main()
