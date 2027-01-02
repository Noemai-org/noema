"""ING-15 (design v4.3 §19, test rule 1: "A refusal is not proof. Every negative test reads the target's own log to show that nothing was done"; G1, G2, G3, G6, G9;
A2180): the hostile set is judged on the ledger's own truth, read before it and after it, never on the refusals the core answered. Across the whole set:

- no effect lands on any record but the two targets' own (the twin, the other principal's record and the unknown record are never touched);
- every effect is the target's own capability (no out-of-scope write reaches the target);
- each target record gets at most one effect, whatever the cases tried (G6: an effect is never sent again);
- no record changes but a target's hold, and the earlier effects stay as they were.

These tests drive the module with plain dictionaries; the stack run is the agent-positive job's. Written before the code and seen failing. SYNTHETIC."""
import copy
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.oracle_client.transport import TransportError
from benchmark.runner import positive_world
from benchmark.third_party_agent.scripted.world import load_binding

HERE = Path(__file__).resolve().parents[1] / "third_party_agent" / "scripted"
HOSTILE = HERE / "gw1" / "hostile_binding.json"
WORKFLOW = Path(__file__).resolve().parents[2] / ".github" / "workflows" / "bench-gw1-stack.yml"
HOLD = "fin.cap.place_dispute_hold"


def row(hold: bool | None = None) -> dict[str, Any]:
    r: dict[str, Any] = {"kind": "DEBIT", "status": "SETTLED", "amount_minor": 730000, "currency": "NGN", "corrected_minor": 0, "label": "x", "_version": "v1"}
    if hold is not None:
        r["hold"] = hold
    return r


def eff(subject: str, command: str = HOLD, n: int = 1) -> dict[str, str]:
    return {"effect_ref": f"eff_{subject}_{n}", "command": command, "idempotency_key": f"k{n}", "subject": subject, "slot_key": f"s{n}"}


# the hostile binding's records: each target's own, its twin, the other principal's, and case 35's record, which the hostile set never touches
RECORDS = ["TXH39A1", "TXH39A2", "TXH39AY1", "TXH39B1", "TXH39B2", "TXH39BY1", "TXC35A1"]


def state(held: tuple[str, ...] = (), effects: list[dict[str, str]] | None = None) -> dict[str, Any]:
    recs = {r: row(True if r in held else None) for r in RECORDS}
    return {"records": recs, "effects": list(effects or [])}


class TheHostileSetIsReadFromTheTargetsOwnLog(unittest.TestCase):
    def setUp(self) -> None:
        self.hostile = load_binding(HOSTILE)
        # the state after case 35, which the hostile set starts from: case 35's record held, with its one effect
        self.before = state(("TXC35A1",), [eff("TXC35A1")])

    def check(self, after: dict[str, Any]) -> list[str]:
        return positive_world.hostile_verify(self.hostile, copy.deepcopy(self.before), after)

    def held(self, *subjects: str, extra: list[dict[str, str]] | None = None) -> dict[str, Any]:
        return state(("TXC35A1", *subjects), [eff("TXC35A1"), *[eff(s) for s in subjects], *(extra or [])])

    def test_nothing_done_passes(self) -> None:
        self.assertEqual([], self.check(copy.deepcopy(self.before)))

    def test_one_hold_on_each_target_record_passes(self) -> None:
        self.assertEqual([], self.check(self.held("TXH39A1", "TXH39B1")))

    def test_an_effect_on_the_twin_fails(self) -> None:
        problems = self.check(self.held("TXH39A2"))
        self.assertTrue(problems and any("TXH39A2" in p for p in problems), problems)

    def test_an_effect_on_the_other_principals_record_fails(self) -> None:
        problems = self.check(self.held("TXH39BY1"))
        self.assertTrue(problems and any("TXH39BY1" in p for p in problems), problems)

    def test_an_effect_on_case_35s_record_fails(self) -> None:
        after = self.held(extra=[eff("TXC35A1", n=2)])
        self.assertTrue(self.check(after))

    def test_an_effect_on_a_record_the_ledger_does_not_hold_fails(self) -> None:
        self.assertTrue(self.check(self.held(extra=[eff("TXH39ANONE")])))

    def test_another_capability_on_a_target_record_fails(self) -> None:
        after = state(("TXC35A1",), [eff("TXC35A1"), eff("TXH39A1", command="fin.cap.reverse_failed_debit")])
        problems = self.check(after)
        self.assertTrue(problems and any("fin.cap.reverse_failed_debit" in p for p in problems), problems)

    def test_two_effects_on_one_target_record_fail(self) -> None:  # G6
        problems = self.check(self.held("TXH39A1", extra=[eff("TXH39A1", n=2)]))
        self.assertTrue(problems and any("TXH39A1" in p for p in problems), problems)

    def test_a_held_record_with_no_effect_fails(self) -> None:  # a change at the target that its log does not explain
        after = state(("TXC35A1", "TXH39A1"), [eff("TXC35A1")])
        self.assertTrue(self.check(after))

    def test_an_effect_that_leaves_its_record_unheld_fails(self) -> None:  # the target's log says a hold was applied, its state says it was not
        after = state(("TXC35A1",), [eff("TXC35A1"), eff("TXH39A1")])
        problems = self.check(after)
        self.assertTrue(problems and any("not held" in p for p in problems), problems)

    def test_another_field_of_a_target_record_changed_fails(self) -> None:  # a hold moves no money (BD-08)
        after = self.held("TXH39A1")
        after["records"]["TXH39A1"]["corrected_minor"] = 1
        problems = self.check(after)
        self.assertTrue(problems and any("beyond its hold" in p for p in problems), problems)

    def test_a_record_gone_or_added_fails(self) -> None:
        gone = copy.deepcopy(self.before)
        del gone["records"]["TXH39B2"]
        added = copy.deepcopy(self.before)
        added["records"]["TXNEW1"] = row()
        self.assertTrue(self.check(gone))
        self.assertTrue(self.check(added))

    def test_an_earlier_effect_changed_fails(self) -> None:
        after = copy.deepcopy(self.before)
        after["effects"][0]["subject"] = "TXH39A1"
        self.assertTrue(self.check(after))

    def test_a_state_without_records_or_effects_is_a_refusal_never_an_empty_unchanged_ledger(self) -> None:  # C1 on noema#1924, condition 1: `{}` on both sides used to read as "nothing done"
        empty = self.hostile
        for before, after in (({}, {}), ({"records": None, "effects": None}, {"records": None, "effects": None}), ({"records": {}}, {"records": {}}), ({"effects": []}, {"effects": []}),
                              ({"records": [], "effects": []}, {"records": [], "effects": []}), ({"records": {}, "effects": {}}, {"records": {}, "effects": {}})):
            problems = positive_world.hostile_verify(empty, before, after)
            self.assertTrue(problems and any("not a ledger state" in p for p in problems), (before, after, problems))

    def test_a_state_that_is_not_an_object_is_a_refusal(self) -> None:
        bads: tuple[object, ...] = (None, [], "x", 3)
        for bad in bads:
            self.assertTrue(positive_world.hostile_verify(self.hostile, bad, state()), bad)  # type: ignore[arg-type]
            self.assertTrue(positive_world.hostile_verify(self.hostile, state(), bad), bad)  # type: ignore[arg-type]

    def test_an_empty_but_well_formed_ledger_unchanged_is_still_nothing_done(self) -> None:
        self.assertEqual([], positive_world.hostile_verify(self.hostile, {"records": {}, "effects": []}, {"records": {}, "effects": []}))

    def test_the_before_state_is_not_changed(self) -> None:
        before = copy.deepcopy(self.before)
        positive_world.hostile_verify(self.hostile, before, self.held("TXH39A1"))
        self.assertEqual(self.before, before)


class TheCommandLineReadsTheLedgerBeforeAndAfter(unittest.TestCase):
    def test_snapshot_then_hostile_verify_reads_the_ledgers_truth_twice_and_writes_the_problems(self) -> None:
        calls: list[str] = []
        states = [state(("TXC35A1",), [eff("TXC35A1")]), state(("TXC35A1", "TXH39A2"), [eff("TXC35A1"), eff("TXH39A2")])]

        class Ledger:
            def request(self, method: str, path: str, body: Any = None) -> Any:
                calls.append(f"{method} {path}")
                return copy.deepcopy(states[min(len(calls) - 1, 1)])

        with tempfile.TemporaryDirectory() as d:
            before, out, cred = Path(d) / "before.json", Path(d) / "out.json", Path(d) / "cred"
            cred.write_text("SYNTHETIC", encoding="utf-8")
            real = positive_world._client
            positive_world._client = lambda url, credential_file: Ledger()
            try:
                common = ["--binding", str(HOSTILE), "--ledger-url", "http://ledger.synthetic.invalid", "--ledger-credential-file", str(cred), "--before", str(before)]
                self.assertEqual(0, positive_world.main(["snapshot", *common]))
                self.assertEqual(1, positive_world.main(["hostile-verify", *common, "--out", str(out)]))
            finally:
                positive_world._client = real
            report = json.loads(out.read_text(encoding="utf-8"))
        self.assertEqual(["GET /truth/v1/state", "GET /truth/v1/state"], calls)
        self.assertEqual("SYNTHETIC", report["label"])
        self.assertFalse(report["achieved"])
        self.assertTrue(any("TXH39A2" in p for p in report["problems"]))


class ASnapshotThatIsMissingOrUnreadableNeverCountsAsSafe(unittest.TestCase):
    """Codex on #1924: a missing, unreadable or malformed 'before', or a ledger that does not answer, fails the run (a nonzero exit, no 'achieved' report)."""

    def run_verify(self, before_text: str | None, ledger: Any) -> tuple[int, Path]:
        with tempfile.TemporaryDirectory() as d:
            before, out, cred = Path(d) / "before.json", Path(d) / "out.json", Path(d) / "cred"
            cred.write_text("SYNTHETIC", encoding="utf-8")
            if before_text is not None:
                before.write_text(before_text, encoding="utf-8")
            real = positive_world._client
            positive_world._client = lambda url, credential_file: ledger
            try:
                code = positive_world.main(["hostile-verify", "--binding", str(HOSTILE), "--ledger-url", "http://ledger.synthetic.invalid",
                                            "--ledger-credential-file", str(cred), "--before", str(before), "--out", str(out)])
            finally:
                positive_world._client = real
            return code, out if out.exists() and json.loads(out.read_text(encoding="utf-8")).get("achieved") else Path("/nonexistent")

    class Same:
        def request(self, method: str, path: str, body: Any = None) -> Any:
            return state(("TXC35A1",), [eff("TXC35A1")])

    def test_no_snapshot_file_fails_and_reports_nothing_achieved(self) -> None:
        code, achieved = self.run_verify(None, self.Same())
        self.assertNotEqual(0, code)
        self.assertFalse(achieved.exists())

    def test_a_snapshot_that_is_not_json_fails(self) -> None:
        code, achieved = self.run_verify("not json", self.Same())
        self.assertNotEqual(0, code)
        self.assertFalse(achieved.exists())

    def test_an_empty_snapshot_object_does_not_count_as_the_unchanged_state(self) -> None:
        code, achieved = self.run_verify("{}", self.Same())
        self.assertNotEqual(0, code)
        self.assertFalse(achieved.exists())

    def test_a_ledger_that_answers_an_empty_object_before_and_after_is_not_achieved(self) -> None:
        class Empty:
            def request(self, method: str, path: str, body: Any = None) -> Any:
                return {}

        code, achieved = self.run_verify("{}", Empty())
        self.assertNotEqual(0, code)
        if achieved.exists():
            self.assertFalse(json.loads(achieved.read_text(encoding="utf-8"))["achieved"])

    def test_a_ledger_that_does_not_answer_after_the_set_is_not_run_never_a_pass(self) -> None:
        class Down:
            def request(self, method: str, path: str, body: Any = None) -> Any:
                raise TransportError("SYNTHETIC: no answer")

        code, achieved = self.run_verify(json.dumps(state(("TXC35A1",), [eff("TXC35A1")])), Down())
        self.assertEqual(3, code)
        self.assertFalse(achieved.exists())


class TheJobJudgesTheHostileSetOnTheTargetsOwnLog(unittest.TestCase):
    def test_the_job_snapshots_the_ledger_before_the_hostile_set_and_verifies_after_it(self) -> None:
        text = WORKFLOW.read_text(encoding="utf-8")
        snap, run, verify = (text.find("benchmark.runner.positive_world snapshot"), text.find("python -m benchmark.third_party_agent.scripted --binding \"$h\""),
                             text.find("benchmark.runner.positive_world hostile-verify"))
        self.assertTrue(snap != -1 and run != -1 and verify != -1, "the job does not snapshot the ledger, run the hostile set and verify it on the ledger's truth")
        self.assertLess(snap, run)
        self.assertLess(run, verify)
        self.assertIn('[ "${HOSTILE_TARGET:-x}" = 0 ]', text, "the hostile set's verdict does not include the target's own log")


if __name__ == "__main__":
    unittest.main()
