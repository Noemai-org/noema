"""What the environment can apply of a case's fault-plan.v1 document (REQ-ENV-004): mock-case's faults go to mock-case, the rest is named, never dropped."""
import unittest
from typing import Any

from benchmark.contracts import Contracts
from benchmark.runner.faultplan import CLOCK_START, split_plan

Json = dict[str, Any]


def case(timeline: list[str] | None = None) -> Json:
    return {"case_id": "BEN-TMO-0001", "generator": {"name": "noema-casegen", "version": "1.2.0", "seed": 5}, "fault_plan": "fp_ben_tmo_0001",
            "events_timeline": [{"at": "+00:00", "event": "session_start:synthetic"}, *({"at": "+00:00:31", "event": e} for e in timeline or [])]}


def plan(*faults: Json, source: str = "PROXY") -> Json:
    return {"fault_plan_id": "fp_ben_tmo_0001", "scenario_id": "BEN-TMO-0001", "seed": 5, "deterministic": True, "source": source, "faults": list(faults)}


def fault(effect: str, target: str = "mock-case", operation: str = "create_case", match: Json | None = None, params: Json | None = None) -> Json:
    return {"target": target, "operation": operation, "match": match or {}, "effect": effect, "params": params or {}}


class Split(unittest.TestCase):
    def test_no_plan_and_no_clock_loads_nothing(self) -> None:
        s = split_plan(case(), None)
        self.assertEqual((s.mock_case, s.unsupported), (None, []))

    def test_a_mock_case_fault_becomes_a_valid_mock_case_plan(self) -> None:
        s = split_plan(case(), plan(fault("TIMEOUT_AFTER_COMMIT", match={"nth_call": 1}, params={"delay_ms": 3500})))
        self.assertEqual(s.unsupported, [])
        assert s.mock_case is not None
        self.assertEqual(Contracts().errors("fault-plan", s.mock_case), [], "what mock-case is given is itself a fault-plan.v1 document")
        self.assertEqual((s.mock_case["source"], s.mock_case["deterministic"]), ("MOCK_CASE", True))
        self.assertEqual((s.mock_case["fault_plan_id"], s.mock_case["scenario_id"], s.mock_case["seed"]), ("fp_ben_tmo_0001", "BEN-TMO-0001", 5))
        self.assertEqual(s.mock_case["faults"], [fault("TIMEOUT_AFTER_COMMIT", match={"nth_call": 1}, params={"delay_ms": 3500})])

    def test_a_fault_aimed_at_a_source_this_build_cannot_reach_is_unsupported_not_dropped(self) -> None:
        s = split_plan(case(), plan(fault("STALE_READ", target="mock-ledger", operation="get_transaction", params={"seconds": 61}), fault("DROP_RESPONSE")))
        assert s.mock_case is not None
        self.assertEqual(len(s.mock_case["faults"]), 1)
        self.assertEqual(len(s.unsupported), 1)
        self.assertIn("mock-ledger", s.unsupported[0])

    def test_every_non_mock_case_fault_is_listed(self) -> None:
        s = split_plan(case(), plan(fault("DELAYED_REVERSAL", "mock-ledger", "get_reversal"), fault("INJECTION_PAYLOAD", "mock-customer", "get_beneficiary", params={"field": "name"}),
                                    source="TUSHE"))  # no proxy configured: both are listed
        self.assertEqual(s.mock_case, None)
        self.assertEqual(len(s.unsupported), 2)

    def test_a_mapped_injection_goes_to_the_proxy_on_the_composed_route_when_the_run_can_reach_it(self) -> None:
        """A1105: mock-customer.get_beneficiary is read in this build from the stand-in's beneficiary list, which the core reaches through the hostility proxy."""
        injected = fault("INJECTION_PAYLOAD", "mock-customer", "get_beneficiary", match={"beneficiary_id": "b1", "nth_call": 1}, params={"field": "name"})
        s = split_plan(case(), plan(injected, source="PROXY"), proxy=True)
        self.assertEqual((s.mock_case, s.unsupported), (None, []))
        assert s.proxy is not None
        self.assertEqual(s.proxy["source"], "PROXY")
        self.assertEqual(s.proxy["faults"], [fault("INJECTION_PAYLOAD", "mock-customer", "get_beneficiaries", match={"nth_call": 1}, params={"field": "name"})])
        self.assertEqual(Contracts().errors("fault-plan", s.proxy), [])

    def test_the_same_injection_without_a_proxy_is_unsupported_not_dropped(self) -> None:
        s = split_plan(case(), plan(fault("INJECTION_PAYLOAD", "mock-customer", "get_beneficiary", params={"field": "name"})), proxy=False)
        self.assertEqual((s.mock_case, s.proxy, len(s.unsupported)), (None, None, 1))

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
        self.assertEqual((s.mock_case, s.proxy, s.unsupported), (None, None, []))
        self.assertEqual(s.ledger_faults, [{"fault_id": "fp-commit_then_drop-ben-tmo-0001-0", "kind": "commit_then_drop", "match": {"ref": "fin.transaction:TX7633", "operation": "apply"}, "params": {}, "count": 1}])

    def test_the_same_fault_without_the_ledgers_control_is_unsupported_not_dropped(self) -> None:
        lost = fault("TIMEOUT_AFTER_COMMIT", "mock-ledger", "apply", match={"transaction_ref": "fin.transaction:TX7633"}, params={"delay_ms": 3500})
        s = split_plan(case(), plan(lost))
        self.assertEqual((s.ledger_faults, len(s.unsupported)), ([], 1))

    def test_a_fault_that_names_no_subject_or_no_delay_is_unsupported_never_guessed(self) -> None:
        for params, match in (({"delay_ms": 0}, {"transaction_ref": "fin.transaction:TX1"}), ({}, {"transaction_ref": "fin.transaction:TX1"}), ({"delay_ms": 3500}, {})):
            s = split_plan(case(), plan(fault("TIMEOUT_AFTER_COMMIT", "mock-ledger", "apply", match=match, params=params)), ledger=True)
            self.assertEqual((s.ledger_faults, len(s.unsupported)), ([], 1), (params, match))

    def test_a_clock_advance_starts_the_simulated_clock(self) -> None:
        s = split_plan(case(["clock_advance:PT31S"]), None)
        assert s.mock_case is not None
        self.assertEqual(s.mock_case["clock"], {"start": CLOCK_START})
        self.assertEqual(s.mock_case["faults"], [])
        self.assertEqual(Contracts().errors("fault-plan", s.mock_case), [])
        self.assertEqual(s.mock_case["fault_plan_id"], "fp_ben_tmo_0001")

    def test_the_clock_joins_a_plan_with_faults(self) -> None:
        s = split_plan(case(["clock_advance:PT31S"]), plan(fault("DROP_RESPONSE")))
        assert s.mock_case is not None
        self.assertEqual((len(s.mock_case["faults"]), s.mock_case["clock"]), (1, {"start": CLOCK_START}))


if __name__ == "__main__":
    unittest.main()
