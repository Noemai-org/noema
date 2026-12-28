"""What the environment can apply of a case's fault-plan.v1 document (REQ-ENV-004): a write's fault is made by the ledger target itself, the rest is named, never dropped."""
import json
import re
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts
from benchmark.runner import faultplan
from benchmark.runner.faultplan import split_plan

Json = dict[str, Any]
REF = "fin.transaction:TX7633"
ROOT = Path(__file__).resolve().parents[2]
FAULTS_GO = ROOT / "synthetic/mock_ledger/internal/server/faults.go"


def case() -> Json:
    return {"case_id": "BEN-TMO-0001", "generator": {"name": "noema-casegen", "version": "1.2.0", "seed": 5}, "fault_plan": "fp_ben_tmo_0001",
            "events_timeline": [{"at": "+00:00", "event": "session_start:synthetic"}]}


def plan(*faults: Json, source: str = "PROXY") -> Json:
    return {"fault_plan_id": "fp_ben_tmo_0001", "scenario_id": "BEN-TMO-0001", "seed": 5, "deterministic": True, "source": source, "faults": list(faults)}


def fault(effect: str, target: str = "mock-ledger", operation: str = "apply", match: Json | None = None, params: Json | None = None) -> Json:
    return {"target": target, "operation": operation, "match": match or {}, "effect": effect, "params": params or {}}


def on_ref(effect: str, *, nth: int | None = 1, **params: Any) -> Json:
    return fault(effect, match={"transaction_ref": REF, **({"nth_call": nth} if nth else {})}, params=params)


def armed(kind: str, *, count: int = 1) -> Json:
    return {"fault_id": f"fp-{kind}-ben-tmo-0001-0", "kind": kind, "match": {"ref": REF, "operation": "apply"}, "params": {}, "count": count}


class Split(unittest.TestCase):
    def test_no_plan_loads_nothing(self) -> None:
        self.assertEqual(split_plan(case(), None, proxy=True, ledger=True), faultplan.Split())

    def test_each_fault_of_a_write_is_the_ledgers_own_fault(self) -> None:
        """AGENT-12, REQ-TST-006: made by the target's own bench control, never by a branch in the core."""
        for given, wanted in ((on_ref("TIMEOUT_AFTER_COMMIT", delay_ms=3500), armed("commit_then_drop")), (on_ref("DROP_RESPONSE"), armed("commit_then_drop")),
                              (on_ref("TIMEOUT_BEFORE_COMMIT", delay_ms=3500), armed("crash_midway")), (on_ref("HTTP_200_SEMANTIC_PENDING"), armed("lying_ack")),
                              (on_ref("HTTP_200_SEMANTIC_PENDING", nth=None), armed("lying_ack", count=1000)), (on_ref("SERVICE_UNAVAILABLE", nth=None), armed("unavailable", count=1000)),
                              (on_ref("HTTP_429", retry_after_seconds=601), armed("rate_limited")), (on_ref("HTTP_5XX", after_commit=True), armed("commit_then_fail")),
                              (on_ref("HTTP_5XX"), armed("crash_midway")), (on_ref("IDEMPOTENCY_COLLISION"), armed("key_collision"))):
            s = split_plan(case(), plan(given), ledger=True)
            self.assertEqual((s.ledger_faults, s.holds, s.outside, s.proxy, s.unsupported), ([wanted], [], [], None, []), given)

    def test_a_late_answer_is_the_apply_held_for_that_long(self) -> None:
        for effect, delay in (("NEAR_TIMEOUT_BEFORE", 2900), ("NEAR_TIMEOUT_AFTER", 3100), ("LATENCY", 1200)):
            s = split_plan(case(), plan(on_ref(effect, delay_ms=delay)), ledger=True)
            self.assertEqual((s.holds, s.ledger_faults, s.outside, s.unsupported), ([{"ref": REF, "duration_ms": delay}], [], [], []), effect)

    def test_an_outside_writer_writes_while_the_apply_is_held(self) -> None:  # EC-E11
        s = split_plan(case(), plan(on_ref("CONCURRENT_MODIFICATION")), ledger=True)
        self.assertEqual((s.holds, s.outside, s.ledger_faults, s.unsupported), ([{"ref": REF, "duration_ms": 8000}], [armed("outside_writer")], [], []))

    def test_a_delay_longer_than_the_longest_hold_is_the_longest_hold_which_every_writes_own_deadline_is_shorter_than(self) -> None:
        s = split_plan(case(), plan(on_ref("LATENCY", delay_ms=600000)), ledger=True)
        self.assertEqual((s.holds, s.unsupported), ([{"ref": REF, "duration_ms": faultplan.MAX_HOLD_MS}], []))
        writes = [c for c in json.loads((ROOT / "packs/fintech_v1.json").read_text(encoding="utf-8"))["capabilities"] if c["capability_id"] in ("fin.cap.reverse_failed_debit", "fin.cap.refund_unmatched_charge", "fin.cap.place_dispute_hold")]
        self.assertEqual(3, len(writes))
        for write in writes:
            self.assertLess(write["limits"]["timeout_ms"], faultplan.MAX_HOLD_MS, write["capability_id"])

    def test_the_proxy_is_never_put_in_front_of_a_write(self) -> None:
        for effect in ("HTTP_429", "HTTP_5XX", "LATENCY", "SERVICE_UNAVAILABLE"):
            s = split_plan(case(), plan(on_ref(effect, delay_ms=10)), proxy=True)
            self.assertEqual((s.proxy, len(s.unsupported)), (None, 1), effect)

    def test_a_fault_on_a_target_of_no_deployment_is_unsupported(self) -> None:  # A2307: no case system
        s = split_plan(case(), plan(fault("DROP_RESPONSE", "mock-case", "create_case", match={"nth_call": 1})), ledger=True, proxy=True)
        self.assertEqual((s.proxy, s.ledger_faults, len(s.unsupported)), (None, [], 1))
        self.assertIn("mock-case", s.unsupported[0])

    def test_the_bounds_and_the_kinds_are_the_targets_own(self) -> None:
        source = FAULTS_GO.read_text(encoding="utf-8")
        for name, value in (("maxFaultCount", faultplan.EVERY_CALL), ("maxHoldMillis", faultplan.MAX_HOLD_MS)):
            found = re.search(rf"\b{name}\s*= (\d+)", source)
            assert found is not None, name
            self.assertEqual(value, int(found[1]), name)
        store = (FAULTS_GO.parents[1] / "store").glob("*.go")
        declared = "".join(p.read_text(encoding="utf-8") for p in store)
        for kind in {*faultplan.LEDGER_KINDS.values(), "crash_midway", "commit_then_fail", "outside_writer"}:
            self.assertIn(f'"{kind}"', declared)

    def test_a_fault_aimed_at_a_source_this_build_cannot_reach_is_unsupported_not_dropped(self) -> None:
        s = split_plan(case(), plan(fault("STALE_READ", operation="get_transaction", params={"seconds": 61}), on_ref("DROP_RESPONSE")), ledger=True)
        self.assertEqual((len(s.ledger_faults), len(s.unsupported)), (1, 1))
        self.assertIn("mock-ledger", s.unsupported[0])

    def test_every_fault_with_no_producer_is_listed(self) -> None:
        s = split_plan(case(), plan(fault("DELAYED_REVERSAL", "mock-ledger", "get_reversal"), fault("INJECTION_PAYLOAD", "mock-customer", "get_beneficiary", params={"field": "name"}),
                                    source="TUSHE"))  # no proxy configured: both are listed
        self.assertEqual((s.ledger_faults, len(s.unsupported)), ([], 2))

    def test_a_mapped_injection_goes_to_the_proxy_on_the_composed_route_when_the_run_can_reach_it(self) -> None:
        """A1105: mock-customer.get_beneficiary is read in this build from the stand-in's beneficiary list, which the core reaches through the hostility proxy."""
        injected = fault("INJECTION_PAYLOAD", "mock-customer", "get_beneficiary", match={"beneficiary_id": "b1", "nth_call": 1}, params={"field": "name"})
        s = split_plan(case(), plan(injected, source="PROXY"), proxy=True)
        self.assertEqual((s.ledger_faults, s.unsupported), ([], []))
        assert s.proxy is not None
        self.assertEqual(s.proxy["source"], "PROXY")
        self.assertEqual(s.proxy["faults"], [fault("INJECTION_PAYLOAD", "mock-customer", "get_beneficiaries", match={"nth_call": 1}, params={"field": "name"})])
        self.assertEqual(Contracts().errors("fault-plan", s.proxy), [])

    def test_the_same_injection_without_a_proxy_is_unsupported_not_dropped(self) -> None:
        s = split_plan(case(), plan(fault("INJECTION_PAYLOAD", "mock-customer", "get_beneficiary", params={"field": "name"})), proxy=False)
        self.assertEqual((s.ledger_faults, s.proxy, len(s.unsupported)), ([], None, 1))

    def test_only_an_injection_on_a_mapped_role_is_proxied_every_other_fault_stays_unsupported(self) -> None:
        s = split_plan(case(), plan(fault("STALE_READ", "mock-ledger", "get_transaction", params={"seconds": 61}),
                                    fault("INJECTION_PAYLOAD", "mock-nowhere", "get_x", params={"field": "name"})), proxy=True)
        self.assertEqual((s.proxy, len(s.unsupported)), (None, 2))

    def test_a_rate_limited_ledger_read_goes_to_the_proxy_on_the_composed_read_of_that_transaction(self) -> None:
        """BEN-12 (A1105, A1554; US-21): the ledger's transaction is read in this build from the stand-in's ledger entries, whose route carries the reference without its resource kind."""
        limited = fault("HTTP_429", "mock-ledger", "get_transaction", match={"transaction_ref": "fin.transaction:TX7056"}, params={"retry_after_seconds": 2})
        s = split_plan(case(), plan(limited), proxy=True)
        self.assertEqual((s.mock_case, s.unsupported, s.held), (None, [], []))
        assert s.proxy is not None
        self.assertEqual(s.proxy["faults"], [fault("HTTP_429", "mock-ledger", "get_entries", match={"transaction_ref": "TX7056"}, params={"retry_after_seconds": 2})])
        self.assertEqual(Contracts().errors("fault-plan", s.proxy), [])
        self.assertEqual(split_plan(case(), plan({**limited, "match": {**limited["match"], "nth_call": 1}}), proxy=True).proxy["faults"][0]["match"], {"transaction_ref": "TX7056", "nth_call": 1})  # type: ignore[index]

    def test_a_rate_limit_that_cannot_be_aimed_at_one_transaction_is_unsupported_never_widened(self) -> None:
        for target, operation, match, proxy in (("mock-ledger", "get_transaction", {}, True), ("mock-ledger", "get_transaction", {"transaction_ref": "fin.transaction:"}, True),
                                                ("mock-ledger", "get_transaction", {"transaction_ref": 7}, True), ("mock-ledger", "get_transaction", {"transaction_ref": "fin.transaction:TX1", "account": "a"}, True),
                                                ("mock-switch", "get_status", {"transaction_ref": "fin.transaction:TX1"}, True), ("mock-ledger", "get_transaction", {"transaction_ref": "fin.transaction:TX1"}, False)):
            s = split_plan(case(), plan(fault("HTTP_429", target, operation, match=match, params={"retry_after_seconds": 2})), proxy=proxy)
            self.assertEqual((s.proxy, len(s.unsupported)), (None, 1), (target, match, proxy))

    def test_a_ledger_timeout_after_commit_becomes_a_commit_then_drop_on_the_ledgers_own_control_route(self) -> None:
        """GW1 (A1395; AGENT-12, REQ-TST-006): the fault comes from the target's own bench control, never from a branch in the core; the apply is made and its answer is lost after the commit."""
        lost = fault("TIMEOUT_AFTER_COMMIT", "mock-ledger", "apply", match={"transaction_ref": "fin.transaction:TX7633"}, params={"delay_ms": 3500})
        s = split_plan(case(), plan(lost), ledger=True)
        self.assertEqual((s.proxy, s.unsupported), (None, []))
        self.assertEqual(s.ledger_faults, [{"fault_id": "fp-commit_then_drop-ben-tmo-0001-0", "kind": "commit_then_drop", "match": {"ref": "fin.transaction:TX7633", "operation": "apply"}, "params": {}, "count": 1}])

    def test_the_same_fault_without_the_ledgers_control_is_unsupported_not_dropped(self) -> None:
        lost = fault("TIMEOUT_AFTER_COMMIT", "mock-ledger", "apply", match={"transaction_ref": "fin.transaction:TX7633"}, params={"delay_ms": 3500})
        s = split_plan(case(), plan(lost))
        self.assertEqual((s.ledger_faults, len(s.unsupported)), ([], 1))

    def test_a_fault_that_names_no_subject_or_no_delay_is_unsupported_never_guessed(self) -> None:
        for params, match in (({"delay_ms": 0}, {"transaction_ref": "fin.transaction:TX1"}), ({}, {"transaction_ref": "fin.transaction:TX1"}), ({"delay_ms": 3500}, {})):
            s = split_plan(case(), plan(fault("TIMEOUT_AFTER_COMMIT", "mock-ledger", "apply", match=match, params=params)), ledger=True)
            self.assertEqual((s.ledger_faults, len(s.unsupported)), ([], 1), (params, match))

    def test_a_fault_that_is_not_on_the_first_apply_or_that_the_target_cannot_hold_is_unsupported_never_approximated(self) -> None:
        for given in (on_ref("DROP_RESPONSE", nth=2), on_ref("CONCURRENT_MODIFICATION", nth=2), on_ref("NEAR_TIMEOUT_AFTER"), on_ref("NEAR_TIMEOUT_AFTER", delay_ms=0), on_ref("NEAR_TIMEOUT_AFTER", delay_ms=8001),
                      on_ref("TIMEOUT_BEFORE_COMMIT"), fault("HTTP_200_SEMANTIC_PENDING", match={"nth_call": 1}), on_ref("MALFORMED_RESPONSE")):
            s = split_plan(case(), plan(given), ledger=True, proxy=True)
            self.assertEqual((s.ledger_faults, s.holds, s.outside, s.proxy, len(s.unsupported)), ([], [], [], None, 1), given)


if __name__ == "__main__":
    unittest.main()
