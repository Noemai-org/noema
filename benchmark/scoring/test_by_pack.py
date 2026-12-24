"""A1056: results per pack and per failure class. The pack is read from the case (`pack_version`); a case without one is reported as unassigned, never dropped. No threshold.

SYNTHETIC. Seen failing first: no `by_pack` module."""
import unittest
from typing import Any

from benchmark.scoring.by_pack import UNASSIGNED, breakdown, render


def case(case_id: str, pack: str | None, cls: str | None) -> dict[str, Any]:
    doc: dict[str, Any] = {"case_id": case_id}
    if pack is not None:
        doc["pack_version"] = f"{pack}@1.0.0"
    if cls is not None:
        doc["failure_class"] = cls
    return doc


CASES = [case("BEN-A-0001", "alpha", "AMBIGUITY"), case("BEN-A-0002", "alpha", "AMBIGUITY"), case("BEN-A-0003", "alpha", "VERIFICATION"),
         case("BEN-A-0004", "beta", "AMBIGUITY"), case("BEN-A-0005", None, "AMBIGUITY"), case("BEN-A-0006", "beta", None), case("BEN-A-0007", None, None)]
CARD = {"failures": [{"case_id": "BEN-A-0002"}, {"case_id": "BEN-A-0006"}], "incomplete": {"missing": ["BEN-A-0004"], "errored": [], "stale_version": [], "duplicate": [], "invalid_case": []}}


class Breakdown(unittest.TestCase):
    def test_every_case_is_in_exactly_one_pack_by_class_cell(self) -> None:
        b = breakdown(CASES, CARD)
        self.assertEqual(7, sum(slot["n"] for row in b["cells"].values() for slot in row.values()))
        self.assertEqual(7, b["n"])

    def test_counts_and_correct_per_pack_and_class(self) -> None:
        b = breakdown(CASES, CARD)
        self.assertEqual({"n": 2, "correct": 1}, b["cells"]["alpha"]["AMBIGUITY"])
        self.assertEqual({"n": 1, "correct": 1}, b["cells"]["alpha"]["VERIFICATION"])
        self.assertEqual({"n": 1, "correct": 0}, b["cells"]["beta"]["AMBIGUITY"], "a missing result is not correct")
        self.assertEqual({"n": 1, "correct": 0}, b["cells"]["beta"][UNASSIGNED])
        self.assertEqual({"n": 1, "correct": 1}, b["cells"][UNASSIGNED]["AMBIGUITY"])
        self.assertEqual({"n": 1, "correct": 1}, b["cells"][UNASSIGNED][UNASSIGNED])

    def test_totals_per_pack_and_per_class(self) -> None:
        b = breakdown(CASES, CARD)
        self.assertEqual({"alpha": {"n": 3, "correct": 2}, "beta": {"n": 2, "correct": 0}, UNASSIGNED: {"n": 2, "correct": 2}}, b["by_pack"])
        self.assertEqual({"AMBIGUITY": {"n": 4, "correct": 2}, "VERIFICATION": {"n": 1, "correct": 1}, UNASSIGNED: {"n": 2, "correct": 1}}, b["by_class"])

    def test_an_incomplete_case_is_never_correct(self) -> None:
        for key in ("missing", "errored", "stale_version", "duplicate", "invalid_case"):
            card = {"failures": [], "incomplete": {"missing": [], "errored": [], "stale_version": [], "duplicate": [], "invalid_case": [], key: ["BEN-A-0001"]}}
            self.assertEqual(0, breakdown([CASES[0]], card)["by_pack"]["alpha"]["correct"], key)

    def test_a_card_without_incomplete_is_read_as_complete(self) -> None:
        self.assertEqual(1, breakdown([CASES[0]], {"failures": []})["by_pack"]["alpha"]["correct"])

    def test_unassigned_is_listed_last_and_an_empty_pack_name_is_unassigned(self) -> None:
        b = breakdown([case("BEN-A-0001", "zeta", "VERIFICATION"), {"case_id": "BEN-A-0002", "pack_version": "@1.0.0"}, case("BEN-A-0003", "alpha", None)], {"failures": []})
        self.assertEqual(["alpha", "zeta", UNASSIGNED], list(b["by_pack"]))
        self.assertEqual(["alpha", "zeta", UNASSIGNED], list(b["cells"]))
        self.assertEqual(["VERIFICATION", UNASSIGNED], list(b["by_class"]))


    def test_no_cases_is_an_empty_breakdown(self) -> None:
        b = breakdown([], CARD)
        self.assertEqual({"n": 0, "cells": {}, "by_pack": {}, "by_class": {}}, b)


class Render(unittest.TestCase):
    def test_the_text_names_the_unassigned_line_and_prints_no_verdict(self) -> None:
        text = render(breakdown(CASES, CARD))
        self.assertIn(f"| {UNASSIGNED} |", text)
        self.assertIn("alpha", text)
        self.assertIn("beta", text)
        self.assertIn("1 of 2", text)
        for word in ("PASS", "FAIL", "threshold met", "target"):
            self.assertNotIn(word, text)

    def test_with_no_unassigned_case_the_line_still_says_so(self) -> None:
        text = render(breakdown([CASES[0]], {"failures": []}))
        self.assertIn(f"{UNASSIGNED}: 0 cases", text)


if __name__ == "__main__":
    unittest.main()
