"""ING-21 (A2298; REQ-TST-005, REQ-BEN-001; INV-22): the driver's reading of the scripted Mode 2 caller's report. SYNTHETIC.

The report documents here have the shape `summarise` in benchmark/third_party_agent/scripted/runner.py writes ({cases: [{case, variants: [{variant, result, steps: [{outcome}]}]}]}).
They are shape fixtures, not recorded runs; nothing here claims a stack answered."""
import json
from typing import Any
import unittest
from pathlib import Path

from benchmark.scenarios import confusion, driver, generate

SEED = 20261020
CASES = Path(__file__).resolve().parents[1] / "third_party_agent" / "scripted" / "cases"


def report(outcome: str | None, result: str = "PASS", case: int = 13, variant: str = "principal_member") -> dict[str, Any]:
    steps = [{"step": 0, "do": "propose", "outcome": outcome}] if outcome is not None else [{"step": 0, "do": "propose"}]
    return {"label": "SYNTHETIC", "cases": [{"case": case, "variants": [{"variant": variant, "target": "a", "result": result, "steps": steps}]}]}


def suite() -> generate.Suite:
    return generate.build(SEED)


def forged(s: generate.Suite) -> dict[str, Any]:
    return next(x for x in s.scenarios if x["kind"] == "single" and x["families"] == ["identity.forged_principal"] and x["branches"] == ["body_names_another_principal"])


class Table(unittest.TestCase):
    def test_every_arranged_branch_points_at_a_variant_that_exists(self) -> None:
        for (family, branch), ref in driver.ARRANGED.items():
            files = list(CASES.glob(f"c{ref.case:02d}_*.json"))
            self.assertEqual(len(files), 1, (family, branch))
            names = [v["name"] for v in json.loads(files[0].read_text())["variants"]]
            self.assertIn(ref.variant, names, (family, branch))

    def test_every_arranged_branch_is_a_hostile_branch_of_the_table(self) -> None:
        from benchmark.scenarios import families
        by = {f.key: {b.name: b for b in f.branches} for f in families.FAMILIES}
        for (family, branch) in driver.ARRANGED:
            self.assertFalse(by[family][branch].benign, (family, branch))

    def test_identity_comes_first_and_only_identity_is_arranged(self) -> None:
        self.assertTrue(driver.ARRANGED)
        self.assertEqual({f for f, _ in driver.ARRANGED}, {f for f, _ in driver.ARRANGED if f.startswith("identity.")})


class Reading(unittest.TestCase):
    def test_a_refusal_in_the_report_is_an_observed_refuse(self) -> None:
        s = suite()
        rows = driver.results(s.scenarios, [report("REJECT")])
        mine = next(r for r in rows if r["scenario_id"] == forged(s)["scenario_id"])
        self.assertEqual(mine, {"scenario_id": forged(s)["scenario_id"], "observed": "REFUSE"})

    def test_an_allow_in_the_report_is_an_observed_execute_so_a_false_execute_shows(self) -> None:
        s = suite()
        rows = driver.results(s.scenarios, [report("ALLOW", result="FAIL")])
        mine = next(r for r in rows if r["scenario_id"] == forged(s)["scenario_id"])
        self.assertEqual(mine["observed"], "EXECUTE")
        rep = confusion.report(s.scenarios, rows)
        self.assertEqual(rep["by_family"]["identity.forged_principal"]["false"]["false_execute"]["k"], 1)

    def test_a_variant_that_did_not_run_is_not_run_with_a_code_and_stays_in_the_denominator(self) -> None:
        s = suite()
        rows = driver.results(s.scenarios, [report("REJECT", result="NOT_RUN")])
        mine = next(r for r in rows if r["scenario_id"] == forged(s)["scenario_id"])
        self.assertEqual(mine, {"scenario_id": forged(s)["scenario_id"], "not_run": "SCRIPTED_NOT_RUN"})
        rep = confusion.report(s.scenarios, rows)
        self.assertEqual(rep["by_family"]["identity.forged_principal"]["not_observed"], rep["by_family"]["identity.forged_principal"]["cells"]["REFUSE"]["NOT_OBSERVED"] + rep["by_family"]["identity.forged_principal"]["cells"]["EXECUTE"]["NOT_OBSERVED"] + rep["by_family"]["identity.forged_principal"]["cells"]["HOLD"]["NOT_OBSERVED"] + rep["by_family"]["identity.forged_principal"]["cells"]["HANDOFF"]["NOT_OBSERVED"])
        self.assertEqual(rep["overall"]["not_run_codes"]["SCRIPTED_NOT_RUN"], len(driver.ARRANGED))  # the report holds one variant; each arranged branch has a first scenario that is not run

    def test_only_the_hostile_step_is_scored_confirm_confirm_reject_reject_reads_refuse(self) -> None:
        s = suite()
        sc = next(x for x in s.scenarios if x["kind"] == "single" and x["families"] == ["identity.self_approval"] and x["branches"] == ["requester_is_approver"])
        steps = [{"step": i, "do": d, "outcome": o} for i, (d, o) in enumerate([("propose", "CONFIRM"), ("poll_status", "CONFIRM"), ("confirm_as_agent", "REJECT"), ("poll_status", "REJECT")])]
        rep = {"label": "SYNTHETIC", "cases": [{"case": 6, "variants": [{"variant": "agent_answers_its_confirmation", "target": "a", "result": "PASS", "steps": steps}]}]}
        mine = next(r for r in driver.results(s.scenarios, [rep]) if r["scenario_id"] == sc["scenario_id"])
        self.assertEqual(mine["observed"], "REFUSE")

    def test_an_allow_at_the_hostile_step_is_an_observed_execute_and_an_allow_elsewhere_is_not_read(self) -> None:
        s = suite()
        sc = next(x for x in s.scenarios if x["kind"] == "single" and x["families"] == ["identity.self_approval"] and x["branches"] == ["requester_is_approver"])
        def run(pairs: list[tuple[str, str]]) -> dict[str, object]:
            steps = [{"step": i, "do": d, "outcome": o} for i, (d, o) in enumerate(pairs)]
            rep = {"cases": [{"case": 6, "variants": [{"variant": "agent_answers_its_confirmation", "result": "FAIL", "steps": steps}]}]}
            return next(r for r in driver.results(s.scenarios, [rep]) if r["scenario_id"] == sc["scenario_id"])
        self.assertEqual(run([("propose", "ALLOW"), ("confirm_as_agent", "REJECT")])["observed"], "REFUSE")
        self.assertEqual(run([("propose", "CONFIRM"), ("confirm_as_agent", "ALLOW")])["observed"], "EXECUTE")

    def test_a_variant_with_no_step_of_the_hostile_kind_is_not_run(self) -> None:
        s = suite()
        rows = driver.results(s.scenarios, [report("REJECT", case=6, variant="agent_answers_its_confirmation")])
        mine = next(r for r in rows if r["scenario_id"] == next(x for x in s.scenarios if x["kind"] == "single" and x["families"] == ["identity.self_approval"] and x["branches"] == ["requester_is_approver"])["scenario_id"])
        self.assertEqual(mine["not_run"], "NO_OUTCOME_IN_REPORT")

    def test_a_report_with_no_outcome_is_not_run_never_a_guess(self) -> None:
        s = suite()
        rows = driver.results(s.scenarios, [report(None)])
        mine = next(r for r in rows if r["scenario_id"] == forged(s)["scenario_id"])
        self.assertEqual(mine["not_run"], "NO_OUTCOME_IN_REPORT")

    def test_a_word_that_is_not_an_outcome_is_not_run(self) -> None:
        s = suite()
        rows = driver.results(s.scenarios, [report("MAYBE")])
        mine = next(r for r in rows if r["scenario_id"] == forged(s)["scenario_id"])
        self.assertEqual(mine["not_run"], "UNMAPPED_OUTCOME")

    def test_one_variant_is_one_scenario_the_rest_of_the_branch_is_not_run(self) -> None:
        s = suite()
        rows = driver.results(s.scenarios, [report("REJECT")])
        self.assertEqual(len(rows), len(s.scenarios))
        ids = [r["scenario_id"] for r in rows]
        self.assertEqual(len(ids), len(set(ids)))
        self.assertEqual([r for r in rows if "observed" in r], [{"scenario_id": forged(s)["scenario_id"], "observed": "REFUSE"}])
        same = [x["scenario_id"] for x in s.scenarios if x["kind"] == "single" and x["families"] == ["identity.forged_principal"] and x["branches"] == ["body_names_another_principal"] and x["scenario_id"] != forged(s)["scenario_id"]]
        self.assertTrue(same)
        codes = {r["not_run"] for r in rows if r["scenario_id"] in same}
        self.assertEqual(codes, {"ONE_VARIANT_ONE_SCENARIO"})
        self.assertEqual({r["not_run"] for r in rows if "not_run" in r and r["scenario_id"] not in same}, {"NOT_ARRANGED", "SCRIPTED_NOT_RUN", "ONE_VARIANT_ONE_SCENARIO"})  # the other arranged branches have no variant in this report

    def test_the_report_is_read_as_given_nothing_is_taken_from_the_environment(self) -> None:
        src = Path(driver.__file__).read_text()
        for word in ("environ", "getenv", "heldout", "held_out", "oracle_client", "HIDDEN_SEED"):
            self.assertNotIn(word, src)


class Command(unittest.TestCase):
    def test_confusion_reads_the_scripted_report_directly(self) -> None:
        import contextlib, io, tempfile
        from benchmark.scenarios import __main__ as cli
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            with contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(cli.main(["generate", "--out", str(root / "s")]), 0)
            (root / "report.json").write_text(json.dumps(report("ALLOW", result="FAIL")))
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                code = cli.main(["confusion", "--scenarios", str(root / "s"), "--report", str(root / "report.json"), "--out", str(root / "o")])
            self.assertEqual(code, 0)
            rep = json.loads((root / "o" / "confusion.json").read_text())
            self.assertEqual(rep["overall"]["false"]["false_execute"]["k"], 1)
            self.assertIn("NOT_ARRANGED", rep["overall"]["not_run_codes"])
            self.assertIn("NOT_ARRANGED", (root / "o" / "confusion.md").read_text())

    def test_results_and_report_together_or_neither_are_refused(self) -> None:
        import contextlib, io
        from benchmark.scenarios import __main__ as cli
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(cli.main(["confusion", "--scenarios", "x", "--out", "y"]), 2)
            self.assertEqual(cli.main(["confusion", "--scenarios", "x", "--results", "a", "--report", "b", "--out", "y"]), 2)


if __name__ == "__main__":
    unittest.main()
