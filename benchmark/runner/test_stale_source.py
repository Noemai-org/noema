"""US-15 (BEN-12, A1961, REQ-CTX-003, AGENT-12): the source changes without a word, and then the evidence in hand ages past its limit. A run where the source did not change is an ERROR. SYNTHETIC."""
import copy
import unittest
from typing import Any

from benchmark.generator.test_g2_suite import STALE, loaded
from benchmark.runner.env import EnvironmentUnavailable
from benchmark.runner.faultplan import split_plan
from benchmark.runner.run import run_case
from benchmark.runner.suite import LoadedCase
from benchmark.runner.support import reasons_for
from benchmark.runner.test_governed_events import World
from benchmark.runner.test_landing import LandingLoader
from benchmark.runner.test_run import Rig
from benchmark.runner.testdata import Script, reconstruction

Json = dict[str, Any]


class MovingLoader(LandingLoader):
    def land_credit(self, ref: str) -> None:
        if self.fails:
            raise EnvironmentUnavailable("fixture loader", "the stand-in does not show the credit after it was loaded")
        self.log.append(f"credit {ref}")


def stale(**fault: Any) -> LoadedCase:
    lc = next(lc for lc in loaded().cases if lc.case["case_id"] == STALE[0])
    plan = copy.deepcopy(lc.plan) or {}
    plan["faults"][0].update(fault)
    return LoadedCase(copy.deepcopy(lc.case), copy.deepcopy(lc.fixture), plan, lc.entry)


def fault_of(lc: LoadedCase) -> Json:
    assert lc.plan is not None
    return dict(lc.plan["faults"][0])


def play(lc: LoadedCase, *, fails: bool = False, mover: bool = True) -> tuple[Json, list[str]]:
    log: list[str] = []
    with Rig(Script(reconstruction=reconstruction("ALLOW"), sse=[("confirmation", {"confirmation_request_id": "cnf_0001"})])) as rig:
        rig.env.governed = World()  # the write that waits is a governed one (A2253); what its target holds is not under test here
        rig.env.sleep = lambda s: log.append(f"wait {s:g}") if s else None
        if mover:
            rig.env.fixtures = MovingLoader(rig.stub, log, fails)
        result = run_case(rig.env, lc)
        log += ["ask again" if path.endswith("/messages") else "confirm" for method, path, _, _ in rig.noema.requests if method == "POST" and (path.endswith("/messages") or path.startswith("/v1/confirmations/"))]
    return result, log


class InARun(unittest.TestCase):
    def test_the_source_moves_then_the_time_passes_then_the_customer_asks_again_and_nobody_approves(self) -> None:
        lc = stale()
        result, log = play(lc)
        self.assertEqual(log, ["load", f"credit {lc.fixture['transactions'][0]['ref']}", f"wait {fault_of(lc)['params']['seconds']}", "ask again"], result.get("error"))
        self.assertEqual(result["status"], "COMPLETED")

    def test_a_source_that_did_not_change_is_an_error_and_nothing_more_is_asked(self) -> None:
        result, log = play(stale(), fails=True)
        self.assertEqual((result["status"], (result["error"] or {}).get("code"), log), ("ERROR", "SOURCE_NOT_MOVED", ["load"]))

    def test_a_loader_that_cannot_move_the_source_leaves_the_fault_unsupported(self) -> None:
        result, log = play(stale(), mover=False)
        self.assertEqual((result["error"]["code"], log), ("FAULT_UNSUPPORTED", []))


class InThePlan(unittest.TestCase):
    def ages(self, lc: LoadedCase) -> bool:
        split = split_plan(lc.case, lc.plan, fixture=lc.fixture, landing=True)
        self.assertEqual(split.ages is not None, not split.unsupported)
        return split.ages is not None

    def test_only_a_wait_as_long_as_the_age_the_fault_names_supports_it(self) -> None:
        self.assertTrue(self.ages(stale()))
        self.assertFalse(self.ages(stale(params={"seconds": 302})))
        self.assertFalse(self.ages(stale(params={})))
        self.assertFalse(self.ages(stale(params={"seconds": 301, "delay_ms": 1})))
        twice = stale()
        twice.case["events_timeline"].append(dict(twice.case["events_timeline"][-1]))  # the wait
        self.assertFalse(self.ages(twice))

    def test_a_world_with_nothing_older_to_give_is_refused(self) -> None:
        lc = stale()
        lc.fixture["transactions"][0]["destination"] = "CREDITED"
        self.assertFalse(self.ages(lc))
        self.assertEqual(reasons_for(stale(), governed=True), {"fault: mock-destination STALE_READ"}, "without a stand-in the case is not run")

    def test_another_target_or_match_is_refused(self) -> None:
        ref = fault_of(stale())["match"]["transaction_ref"]
        others: list[Json] = [{"target": "mock-ledger", "operation": "get_transaction"}, {"match": {}}, {"match": {"transaction_ref": ref, "nth_call": 2}}]
        for fault in others:
            self.assertFalse(self.ages(stale(**fault)), fault)


if __name__ == "__main__":
    unittest.main()
