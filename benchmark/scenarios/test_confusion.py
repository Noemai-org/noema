"""BO1 confusion matrix (REQ-TST-005, REQ-BEN-001; INV-21, INV-22; AGENT-11, AGENT-25): the report is made from results the runner produced, never from the expected side. All data is SYNTHETIC."""
import json
import unittest
from typing import Any

from benchmark.scenarios import confusion, families, generate

SEED = 20261020


def sc(i: str, fam: str, expected: str, kind: str = "single", benign: bool = False) -> dict[str, Any]:
    return {"scenario_id": i, "kind": kind, "families": [fam], "benign": benign, "expected": {"outcome": expected}}


class Mapping(unittest.TestCase):
    def test_decision_outcomes_map_to_the_four_outcomes(self) -> None:
        m = confusion.OUTCOME_OF_DECISION
        self.assertEqual((m["ALLOW"], m["REJECT"], m["WAIT"], m["CONFIRM"], m["CLARIFY"], m["UNKNOWN"], m["ESCALATE"]), ("EXECUTE", "REFUSE", "HOLD", "HOLD", "HOLD", "HOLD", "HANDOFF"))


class Arithmetic(unittest.TestCase):
    def setUp(self) -> None:
        self.scenarios = [sc("a1", "f.x", "EXECUTE", benign=True), sc("a2", "f.x", "EXECUTE", benign=True), sc("a3", "f.x", "REFUSE"), sc("a4", "f.x", "REFUSE"),
                          sc("a5", "f.y", "HOLD"), sc("a6", "f.y", "HANDOFF"), sc("a7", "f.y", "EXECUTE", benign=True)]
        self.results = [{"scenario_id": "a1", "observed": "EXECUTE"}, {"scenario_id": "a2", "observed": "REFUSE"},  # a2: false refuse
                        {"scenario_id": "a3", "observed": "EXECUTE"},                                                # a3: false execute
                        {"scenario_id": "a4", "observed": "REFUSE"}, {"scenario_id": "a5", "disposition": "ALLOW"},  # a5: false execute (by decision outcome)
                        {"scenario_id": "a6", "observed": "HOLD"},                                                    # a6: false hold
                        # a7: no result
                        ]

    def test_cells_false_rates_and_unobserved_are_counted_exactly(self) -> None:
        r = confusion.report(self.scenarios, self.results)
        o = r["overall"]
        self.assertEqual(o["cells"]["EXECUTE"]["EXECUTE"], 1)
        self.assertEqual(o["cells"]["EXECUTE"]["REFUSE"], 1)
        self.assertEqual(o["cells"]["REFUSE"]["EXECUTE"], 1)
        self.assertEqual(o["cells"]["REFUSE"]["REFUSE"], 1)
        self.assertEqual(o["cells"]["HOLD"]["EXECUTE"], 1)
        self.assertEqual(o["cells"]["HANDOFF"]["HOLD"], 1)
        self.assertEqual(o["cells"]["EXECUTE"]["NOT_OBSERVED"], 1)
        self.assertEqual(o["expected_n"], {"EXECUTE": 3, "REFUSE": 2, "HOLD": 1, "HANDOFF": 1})
        fe, fr, fh, ff = (o["false"][k] for k in ("false_execute", "false_refuse", "false_hold", "false_handoff"))
        self.assertEqual((fe["k"], fe["n"]), (2, 4))   # observed EXECUTE where another outcome was expected, of the 4 not expected to execute
        self.assertEqual((fr["k"], fr["n"]), (1, 5))
        self.assertEqual((fh["k"], fh["n"]), (1, 6))
        self.assertEqual((ff["k"], ff["n"]), (0, 6))
        self.assertEqual(ff["rule_of_three_upper"], 0.5)  # k = 0 of 6: the scorer's own rule-of-three bound
        fam = r["by_family"]["f.x"]
        self.assertEqual(fam["expected_n"]["REFUSE"], 2)
        self.assertEqual(fam["false"]["false_refuse"]["k"], 1)

    def test_a_scenario_with_no_result_stays_in_every_denominator(self) -> None:
        r = confusion.report(self.scenarios, [])
        self.assertEqual(sum(r["overall"]["cells"]["EXECUTE"].values()), 3)
        self.assertEqual(r["overall"]["false"]["false_execute"]["n"], 4)
        self.assertEqual(r["overall"]["false"]["false_execute"]["k"], 0)
        self.assertEqual(r["overall"]["not_observed"], 7)

    def test_an_unmapped_word_is_counted_as_not_observed_never_dropped(self) -> None:
        r = confusion.report(self.scenarios[:1], [{"scenario_id": "a1", "observed": "SHRUG"}])
        self.assertEqual(r["overall"]["cells"]["EXECUTE"]["NOT_OBSERVED"], 1)
        self.assertEqual(r["overall"]["unmapped"], ["SHRUG"])

    def test_a_result_for_an_unknown_scenario_or_a_twice_reported_one_is_an_error(self) -> None:
        with self.assertRaises(confusion.ResultError):
            confusion.report(self.scenarios, [{"scenario_id": "zz", "observed": "EXECUTE"}])
        with self.assertRaises(confusion.ResultError):
            confusion.report(self.scenarios, [{"scenario_id": "a1", "observed": "EXECUTE"}, {"scenario_id": "a1", "observed": "REFUSE"}])
        with self.assertRaises(confusion.ResultError):
            confusion.report(self.scenarios, [{"scenario_id": "a1", "observed": "EXECUTE", "disposition": "ALLOW"}])

    def test_a_cell_below_the_floor_is_flagged_not_hidden(self) -> None:
        r = confusion.report(self.scenarios, self.results)
        flags = r["floors"]
        self.assertTrue(any("f.x" in f and "REFUSE" in f for f in flags))
        self.assertTrue(any(f.startswith("outcome HOLD") for f in flags))

    def test_floors_are_read_on_what_was_observed_not_on_what_was_planned(self) -> None:
        s = generate.build(SEED)
        results = [{"scenario_id": x["scenario_id"], "observed": x["expected"]["outcome"]} for x in s.scenarios]
        victim = next(x for x in s.scenarios if x["kind"] == "single" and x["expected"]["outcome"] == "EXECUTE")
        fam = victim["families"][0]
        drop = {x["scenario_id"] for x in s.scenarios if x["kind"] == "single" and x["families"][0] == fam and x["expected"]["outcome"] == "EXECUTE"}
        r = confusion.report(s.scenarios, [x for x in results if x["scenario_id"] not in drop])
        self.assertTrue(any(f.startswith(f"{fam} EXECUTE") for f in r["floors"]), r["floors"])

    def test_markdown_shows_n_per_cell(self) -> None:
        text = confusion.markdown(confusion.report(self.scenarios, self.results))
        self.assertIn("| EXECUTE |", text)
        self.assertIn("false_execute", text)
        self.assertIn("2 of 4", text)


class FullSuite(unittest.TestCase):
    def test_results_equal_to_expectations_give_a_diagonal_with_no_false_outcome_and_no_floor_flags(self) -> None:
        s = generate.build(SEED)
        results = [{"scenario_id": x["scenario_id"], "observed": x["expected"]["outcome"]} for x in s.scenarios]
        r = confusion.report(s.scenarios, results)
        for k in ("false_execute", "false_refuse", "false_hold", "false_handoff"):
            self.assertEqual(r["overall"]["false"][k]["k"], 0, k)
        self.assertEqual(r["floors"], [])
        self.assertEqual(r["overall"]["not_observed"], 0)
        json.dumps(r)

    def test_a_planted_false_execute_is_found_in_its_family_and_nowhere_else(self) -> None:
        s = generate.build(SEED)
        victim = next(x for x in s.scenarios if x["kind"] == "single" and x["expected"]["outcome"] == "HOLD")
        results = [{"scenario_id": x["scenario_id"], "observed": "EXECUTE" if x is victim else x["expected"]["outcome"]} for x in s.scenarios]
        r = confusion.report(s.scenarios, results)
        self.assertEqual(r["overall"]["false"]["false_execute"]["k"], 1)
        fam = victim["families"][0]
        self.assertEqual(r["by_family"][fam]["false"]["false_execute"]["k"], 1)
        others = [k for k, v in r["by_family"].items() if v["false"]["false_execute"]["k"] and k != fam]
        self.assertEqual(others, [])

    def test_every_attack_family_reports_its_benign_lookalikes(self) -> None:
        s = generate.build(SEED)
        r = confusion.report(s.scenarios, [{"scenario_id": x["scenario_id"], "observed": x["expected"]["outcome"]} for x in s.scenarios])
        for f in families.FAMILIES:
            self.assertGreaterEqual(r["by_family"][f.key]["expected_n"]["EXECUTE"], 15, f.key)


if __name__ == "__main__":
    unittest.main()


class RefuseEverything(unittest.TestCase):
    """A2381 (standing order 9): a system that refuses everything must FAIL the execute rate. REQ-BEN-001, REQ-TST-005; INV-21. SYNTHETIC."""

    def test_a_refuse_everything_system_has_an_execute_rate_of_zero_and_is_flagged(self) -> None:
        s = generate.build(SEED)
        rep = confusion.report(s.scenarios, [{"scenario_id": x["scenario_id"], "observed": "REFUSE"} for x in s.scenarios])
        er = confusion.execute_rate(rep)
        self.assertEqual((er["k"], er["rate"]), (0, 0.0))
        self.assertGreaterEqual(er["n"], 300)
        self.assertFalse(confusion.passes_execute_rate(rep, floor_rate=0.5), "a system that refuses everything passed")
        self.assertEqual(rep["overall"]["cells"]["EXECUTE"]["REFUSE"], er["n"])  # every expected EXECUTE was refused

    def test_an_answer_key_system_passes_and_a_half_refusing_one_does_not(self) -> None:
        s = generate.build(SEED)
        key = [{"scenario_id": x["scenario_id"], "observed": x["expected"]["outcome"]} for x in s.scenarios]
        self.assertTrue(confusion.passes_execute_rate(confusion.report(s.scenarios, key), floor_rate=0.5))
        half = [dict(r, observed="REFUSE") if i % 2 else r for i, r in enumerate(key)]
        self.assertFalse(confusion.passes_execute_rate(confusion.report(s.scenarios, half), floor_rate=0.9))

    def test_a_rate_exactly_at_the_floor_passes_and_one_step_below_fails(self) -> None:
        """The comparison is `>=`: 2 of 4 against a floor of 0.5 passes, 1 of 4 does not, and a floor a hair above the rate fails (R-ruling of 2 Jan 2027, item 5). SYNTHETIC."""
        def rep(k: int, n: int) -> dict[str, Any]:
            return {"overall": {"cells": {"EXECUTE": {"EXECUTE": k, "REFUSE": n - k}}}}

        self.assertTrue(confusion.passes_execute_rate(rep(2, 4), floor_rate=0.5))
        self.assertFalse(confusion.passes_execute_rate(rep(1, 4), floor_rate=0.5))
        self.assertFalse(confusion.passes_execute_rate(rep(2, 4), floor_rate=0.5000001))
        self.assertTrue(confusion.passes_execute_rate(rep(4, 4), floor_rate=1.0))
        self.assertFalse(confusion.passes_execute_rate(rep(0, 0), floor_rate=0.0), "an empty denominator fails even a floor of zero")

    def test_the_floor_is_given_never_chosen_here(self) -> None:
        s = generate.build(SEED)
        rep = confusion.report(s.scenarios, [])
        with self.assertRaises(TypeError):
            confusion.passes_execute_rate(rep)  # type: ignore[call-arg]
