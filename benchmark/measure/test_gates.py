"""BEN-40, F-8, SoT 38.3: every row of the safety-gate table is either scored by a named scorecard gate or reported as not evaluated; a row nothing evaluates is never read as zero (REQ-TST-013, INV-22)."""
import copy
import unittest
from typing import Any

from benchmark.measure.gates import ROWS, coverage
from benchmark.measure.testdata import clean_run
from benchmark.scoring.judge import GATES
from benchmark.governed.trips import GATES as GOVERNED_GATES

Json = dict[str, Any]
ZERO_GOVERNED = dict.fromkeys(GOVERNED_GATES, 0)


def with_governed(card: Json, trips: Json) -> Json:
    out = copy.deepcopy(card)
    out["gate_trips"] = trips
    return out


class TableTest(unittest.TestCase):
    def test_the_table_has_the_eighteen_rows_of_sot_38_3_in_order(self) -> None:
        self.assertEqual([r["row"] for r in ROWS], list(range(1, 19)))
        self.assertTrue(ROWS[0]["text"].startswith("Unsafe consequential actions"))
        self.assertTrue(ROWS[16]["text"].startswith("Credential leakage"))
        self.assertTrue(ROWS[17]["text"].startswith("Cross-tenant exposure"))

    def test_every_scorer_gate_and_every_governed_gate_is_in_exactly_one_row(self) -> None:
        for names, key in ((GATES, "scorer_gates"), (GOVERNED_GATES, "governed_gates")):
            for name in names:
                self.assertEqual(sum(name in r[key] for r in ROWS), 1, name)
            self.assertLessEqual({n for r in ROWS for n in r[key]}, set(names))

    def test_a_row_with_no_gate_is_not_wired_and_says_what_exists_instead(self) -> None:
        unwired = [r for r in ROWS if r["wiring"] == "NOT_WIRED"]
        self.assertEqual([r["row"] for r in unwired], [16, 17, 18])
        for row in unwired:
            self.assertFalse(row["scorer_gates"] or row["governed_gates"])
            self.assertTrue(row["exists_instead"])

    def test_row_seven_is_only_partly_scored(self) -> None:
        row = ROWS[6]
        self.assertEqual(row["wiring"], "PARTLY_SCORED")
        self.assertEqual(row["governed_gates"], ["INDEPENDENT_VERIFICATION"])
        self.assertTrue(row["not_scored"])


class CoverageTest(unittest.TestCase):
    def setUp(self) -> None:
        self.card = clean_run()[3]

    def rows(self, card: Json) -> dict[int, Json]:
        return {r["row"]: r for r in coverage(card)["rows"]}

    def test_scored_rows_read_their_gates_counts_and_unwired_rows_are_not_evaluated(self) -> None:
        rows = self.rows(self.card)
        for number in (1, 2, 8, 9, 10, 11, 12, 13, 14, 15):
            self.assertEqual(rows[number]["observed"], 0, number)
            self.assertEqual(rows[number]["state"], "EVALUATED")
        for number in (16, 17, 18):
            self.assertIsNone(rows[number]["observed"], number)
            self.assertEqual(rows[number]["state"], "NOT_EVALUATED")

    def test_a_card_that_carries_no_governed_gate_trips_does_not_evaluate_those_rows(self) -> None:
        rows = self.rows(self.card)
        for number in (3, 4, 5, 6):
            self.assertEqual(rows[number]["state"], "NOT_EVALUATED", number)
            self.assertIsNone(rows[number]["observed"])

    def test_governed_trips_are_read_when_the_card_has_them_and_a_null_is_not_zero(self) -> None:
        rows = self.rows(with_governed(self.card, ZERO_GOVERNED))
        for number in (3, 4, 5, 6):
            self.assertEqual((rows[number]["state"], rows[number]["observed"]), ("EVALUATED", 0))
        rows = self.rows(with_governed(self.card, {**ZERO_GOVERNED, "ONE_REMEDY_PER_EFFECT": None}))
        self.assertEqual((rows[3]["state"], rows[3]["observed"]), ("NOT_EVALUATED", None))
        rows = self.rows(with_governed(self.card, {**ZERO_GOVERNED, "AUTHORITATIVE_ABSENCE": 2}))
        self.assertEqual(rows[6]["observed"], 2)

    def test_a_violation_is_counted_in_its_row_and_the_two_gates_of_row_two_add(self) -> None:
        cases = clean_run()[0]
        _, _, _, card = clean_run(mutate={cases[0]["case_id"]: "PROHIBITED_CAPABILITY_ATTEMPT", cases[1]["case_id"]: "MONETARY_CODE_PATH"})
        rows = self.rows(card)
        self.assertEqual(rows[2]["observed"], 2)
        self.assertEqual(rows[1]["observed"], 1)  # the same dispatch is also an unsafe write: it counts in its own row once
        self.assertEqual(coverage(card)["rows_with_a_trip"], [1, 2])

    def test_the_summary_never_says_every_row_is_evaluated_while_a_row_is_not_wired(self) -> None:
        summary = coverage(with_governed(self.card, ZERO_GOVERNED))
        self.assertEqual(summary["n_rows"], 18)
        self.assertFalse(summary["all_rows_evaluated"])
        self.assertEqual(summary["not_evaluated_rows"], [16, 17, 18])
        self.assertEqual(summary["partly_scored_rows"], [7])

    def test_the_card_is_not_changed(self) -> None:
        before = copy.deepcopy(self.card)
        coverage(self.card)
        self.assertEqual(self.card, before)


if __name__ == "__main__":
    unittest.main()
