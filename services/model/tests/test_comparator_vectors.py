"""UND-19 (N12 to N14; REQ-UND-001, REQ-UND-002; INV-14, INV-21): the Python ranking features against the shared comparator vectors, the same file the Go suite
(platform/candidaterank) runs (contracts/fixtures/comparator_vectors.json). A feature knows a kind of value, never a vertical's field. Exact rational arithmetic, never a float; the expected value
is in basis points, rounded down. All data is SYNTHETIC.

The vectors name four comparators. Three map onto a ranking feature kind of this package: quantity_tolerance (tolerance), time_window (temporal), enum_equality (categorical). boolean maps onto
the exact kind only where nothing is wanted; a vector that wants a boolean value has no counterpart in this package (the exact kind reads no wanted value), and that is recorded as a skip with
its reason, not hidden (see test_the_boolean_vectors_that_want_a_value_are_not_expressible)."""

import json
import math
import unittest
from datetime import datetime
from fractions import Fraction
from pathlib import Path
from typing import Any

from noema_model.understanding.resolution.config import Feature
from noema_model.understanding.resolution.ranking import categorical_feature, exact_feature, temporal_feature, tolerance_feature
from noema_model.understanding.resolution.types import Candidate, Target

FIXTURES = Path(__file__).resolve().parents[3] / "contracts" / "fixtures"
UNIT = 10_000
AT = datetime.fromisoformat("2026-11-20T09:30:00+00:00")


def _bp(value: Fraction) -> int:
    return math.floor(value * UNIT)


def _when(text: str) -> datetime:
    return datetime.fromisoformat(text.replace("Z", "+00:00"))


def _candidate(fields: dict[str, Any], at: datetime = AT) -> Candidate:
    return Candidate(candidate_id="cand_x", resource_ref="res_x", occurred_at=at, fields=fields)


def _target(**kwargs: Any) -> Target:
    base: dict[str, Any] = {"magnitude": None, "unit": None, "window": None, "party": None}
    base.update(kwargs)
    return Target(**base)


class ComparatorVectors(unittest.TestCase):
    v: dict[str, Any]

    @classmethod
    def setUpClass(cls) -> None:
        cls.v = json.loads((FIXTURES / "comparator_vectors.json").read_text(encoding="utf-8"))

    def test_the_vectors_are_synthetic_and_cover_every_comparator(self) -> None:
        self.assertEqual(self.v["label"], "SYNTHETIC")
        for kind in ("quantity_tolerance", "time_window", "boolean", "enum_equality"):
            self.assertTrue(self.v[kind], kind)

    def test_quantity_tolerance(self) -> None:
        for c in self.v["quantity_tolerance"]:
            w = c["wanted"]
            feature = Feature("f", "tolerance", "size", Fraction(1), tolerance_ratio=Fraction(c["tolerance_bp"], UNIT), unit_field="kind")
            target = _target() if w is None else _target(magnitude=w["minor"], unit=w["currency"])
            candidate = _candidate({"size": c["candidate"]["minor"], "kind": c["candidate"]["currency"]})
            with self.subTest(c["name"]):
                self.assertEqual(_bp(tolerance_feature(feature, target, candidate)), c["want_bp"])

    def test_time_window(self) -> None:
        for c in self.v["time_window"]:
            w = c["window"]
            feature = Feature("f", "temporal", "when", Fraction(1), tolerance_seconds=c["tolerance_seconds"])
            target = _target() if w is None else _target(window=(_when(w["from"]), _when(w["to"])))
            with self.subTest(c["name"]):
                self.assertEqual(_bp(temporal_feature(feature, target, _candidate({}, _when(c["at"])))), c["want_bp"])

    def test_boolean_where_nothing_is_wanted(self) -> None:
        feature = Feature("f", "exact", "flag", Fraction(1))
        for c in self.v["boolean"]:
            if c["wanted"] is not None:
                continue
            fields = {} if c["candidate"] is None else {"flag": c["candidate"]}
            with self.subTest(c["name"]):
                self.assertEqual(_bp(exact_feature(feature, _candidate(fields))), c["want_bp"])

    def test_the_boolean_vectors_that_want_a_value_are_not_expressible(self) -> None:
        wanting = [c["name"] for c in self.v["boolean"] if c["wanted"] is not None]
        self.assertTrue(wanting)  # kept visible: the Go comparator takes a wanted boolean, the exact kind here does not (reported, not changed in this PR)

    def test_enum_equality(self) -> None:
        feature = Feature("f", "categorical", "kind", Fraction(1))
        for c in self.v["enum_equality"]:
            target = _target() if c["wanted"] is None else _target(expected={"kind": c["wanted"]})
            fields = {} if c["candidate"] is None else {"kind": c["candidate"]}
            with self.subTest(c["name"]):
                self.assertEqual(_bp(categorical_feature(feature, target, _candidate(fields))), c["want_bp"])


if __name__ == "__main__":
    unittest.main()
