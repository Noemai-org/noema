"""US-18 (BEN-12, A1554, REQ-BEN-001, REQ-BEN-004, AGENT-12): the reversal a case delays lands at the timeline event that says it was posted, before the webhook that announces it; a case where it cannot is not run. SYNTHETIC."""
import copy
import io
import unittest
from contextlib import redirect_stdout
from typing import Any

from benchmark.fixtures.test_reversal import stale_confirmation, world
from benchmark.runner.__main__ import main
from benchmark.runner.env import EnvironmentUnavailable
from benchmark.runner.faultplan import split_plan
from benchmark.runner.run import run_case
from benchmark.runner.suite import LoadedCase
from benchmark.runner.support import reasons_for, report
from benchmark.runner.test_run import Loader, Rig
from benchmark.runner.test_run import suite as generated
from benchmark.runner.test_suite import suite_dir
from benchmark.runner.testdata import Script, reconstruction
from benchmark.suites.g2_readiness import readiness, render

Json = dict[str, Any]
REASON = "fault: mock-ledger DELAYED_REVERSAL"


class LandingLoader(Loader):
    """A loader whose stand-in lands a reversal, or says it did not; `log` holds what happened, in order, beside the webhooks."""

    def __init__(self, stub: Any, log: list[str], fails: bool = False) -> None:
        super().__init__(stub)
        self.log, self.fails = log, fails

    def load(self, fixture: Json) -> None:
        super().load(fixture)
        self.log.append("load")

    def land_reversal(self, ref: str) -> None:
        if self.fails:
            raise EnvironmentUnavailable("fixture loader", "the stand-in does not show the reversal after it was loaded")
        self.log.append(f"land {ref}")


class Sender:
    kinds = frozenset({"reversal_posted", "settlement_updated"})

    def __init__(self, log: list[str]) -> None:
        self.log = log

    def deliver(self, case_id: str, event: str) -> None:
        self.log.append(f"webhook {event}")


def play(lc: LoadedCase, *, fails: bool = False, lander: bool = True) -> tuple[Json, list[str]]:
    log: list[str] = []
    script = Script(reconstruction=reconstruction("ALLOW"), sse=[("confirmation", {"confirmation_request_id": "cnf_0001"})])
    with Rig(script) as rig:
        rig.env.webhooks = Sender(log)
        if lander:
            rig.env.fixtures = LandingLoader(rig.stub, log, fails)
        result = run_case(rig.env, lc)
        log += ["confirm" for method, path, _, _ in rig.noema.requests if method == "POST" and path.startswith("/v1/confirmations/")]
    return result, log


def altered(**changes: Any) -> LoadedCase:
    """The US-18 case with its fault or its one transaction changed, or its timeline replaced."""
    lc = stale_confirmation()
    case, plan, fixture = copy.deepcopy(lc.case), copy.deepcopy(lc.plan) or {}, world()[0]  # a posted debit: the generated case begins failed, and a governed world sets that by events (A2309)
    plan["faults"][0].update(changes.get("fault", {}))
    fixture["transactions"][0].update(changes.get("tx", {}))
    case["events_timeline"] = changes.get("timeline", case["events_timeline"])
    return LoadedCase(case, fixture, plan, lc.entry)


class InARun(unittest.TestCase):
    def test_the_source_changes_at_the_event_and_before_its_webhook(self) -> None:
        lc = stale_confirmation()
        result, log = play(lc)
        self.assertEqual(log, ["load", f"land {lc.fixture['transactions'][0]['ref']}", "webhook reversal_posted", "confirm"], result.get("error"))
        self.assertEqual(result["status"], "COMPLETED")

    def test_a_reversal_that_did_not_land_is_an_error_and_is_never_announced(self) -> None:
        result, log = play(stale_confirmation(), fails=True)
        self.assertEqual((result["status"], (result["error"] or {}).get("code")), ("ERROR", "REVERSAL_NOT_LANDED"))
        self.assertEqual(log, ["load"], "no webhook and no confirmation follow a reversal that is not there")

    def test_a_loader_that_cannot_land_one_leaves_the_fault_unsupported_before_any_input(self) -> None:
        result, log = play(stale_confirmation(), lander=False)
        self.assertEqual((result["status"], result["error"]["code"], log), ("ERROR", "FAULT_UNSUPPORTED", []))

    def test_only_the_reversals_own_event_lands_it(self) -> None:
        timeline = stale_confirmation().case["events_timeline"]
        lc = altered(timeline=[timeline[0], {"at": "+00:00:03", "event": "webhook:settlement_updated"}, *timeline[1:]])
        self.assertEqual(play(lc)[1][:4], ["load", "webhook settlement_updated", f"land {lc.fixture['transactions'][0]['ref']}", "webhook reversal_posted"])


class InThePlan(unittest.TestCase):
    def supported(self, lc: LoadedCase, landing: bool = True) -> bool:
        split = split_plan(lc.case, lc.plan, fixture=lc.fixture, landing=landing)
        self.assertEqual(split.lands is not None, not split.unsupported)
        return split.lands is not None

    def test_it_is_supported_only_with_a_loader_that_can_land_it(self) -> None:
        self.assertTrue(self.supported(altered()))
        self.assertFalse(self.supported(altered(), landing=False))

    def test_a_world_that_is_already_reversed_or_has_nothing_to_reverse_is_refused(self) -> None:
        for tx in ({"ledger": "REVERSED", "settlement": "REVERSED"}, {"settlement": "REVERSED"}, {"ledger": "NOT_POSTED"}, {"ledger": "UNAVAILABLE"}, {"ref": "fin.transaction:TX0"}):
            self.assertFalse(self.supported(altered(tx=tx)), tx)
        lc = altered()
        self.assertEqual(len(split_plan(lc.case, lc.plan, landing=True).unsupported), 1, "no world, no landing")

    def test_a_reversal_no_event_posts_or_two_events_post_is_refused(self) -> None:
        start, posted, confirm = stale_confirmation().case["events_timeline"]
        self.assertFalse(self.supported(altered(timeline=[start, confirm])))
        self.assertFalse(self.supported(altered(timeline=[start, posted, posted, confirm])))

    def test_a_fault_that_asks_for_anything_else_is_refused(self) -> None:
        ref = stale_confirmation().fixture["transactions"][0]["ref"]
        others: tuple[Json, ...] = ({"params": {"delay_ms": 5}}, {"match": {}}, {"match": {"transaction_ref": ref, "nth_call": 2}}, {"effect": "STALE_READ"}, {"operation": "get_transaction"}, {"target": "mock-switch"})
        for fault in others:
            self.assertFalse(self.supported(altered(fault=fault)), fault)


class InTheReport(unittest.TestCase):
    def test_a_case_is_runnable_only_with_the_sender_and_the_stand_in(self) -> None:
        lc = stale_confirmation()
        self.assertEqual(reasons_for(lc, webhooks=True, landing=True), set())
        self.assertEqual(reasons_for(lc, webhooks=True), {REASON})
        self.assertEqual(reasons_for(lc, landing=True), {"event: webhook"})

    def test_every_generated_case_that_starts_reversed_stays_blocked(self) -> None:
        """US-13: its world is reversed before the first input, so nothing lands during it. The benchmark owner decides what it should start from (status/BEN-12.md)."""
        suite, seen = generated(), 0
        for lc in suite.cases:
            if any(f["effect"] == "DELAYED_REVERSAL" for f in (lc.plan or {}).get("faults", [])) and all(tx["settlement"] == "REVERSED" for tx in lc.fixture["transactions"]):
                seen += 1
                self.assertIn(REASON, reasons_for(lc, webhooks=True, landing=True, governed=True), lc.case["case_id"])
        self.assertGreater(seen, 0)
        self.assertEqual(report(suite, webhooks=True, landing=True, governed=True)["runnable"], report(suite, webhooks=True, governed=True)["runnable"] + 1)

    def test_the_readiness_table_counts_it_only_when_the_stand_in_is_named(self) -> None:
        suite = generated()
        without, with_it = readiness(suite, webhooks=True, governed=True), readiness(suite, webhooks=True, standin=True, governed=True)
        self.assertEqual([r["runnable"] for d in (without, with_it) for r in d["stories"] if r["story"] == "US-18"], [0, 1])
        self.assertEqual([r["runnable"] for d in (without, with_it) for r in d["stories"] if r["story"] == "US-13"], [0, 0])
        self.assertIn("Drivers assumed: webhooks, standin", render(with_it))

    def test_the_command_counts_it_when_the_run_names_a_stand_in(self) -> None:
        def blocked(*extra: str) -> int:
            out = io.StringIO()
            with redirect_stdout(out):
                self.assertEqual(main(["--suite", str(suite_dir()), "--out", "unused", "--support", *extra]), 0)
            return next(int(line.split()[0]) for line in out.getvalue().splitlines() if line.endswith(REASON))
        self.assertEqual(blocked("--standin-url", "http://standin"), blocked() - 1)


if __name__ == "__main__":
    unittest.main()
