"""UND-19 (N12 to N14; REQ-UND-001, REQ-UND-002; INV-14, INV-21): the Python comparators against the shared comparator vectors, the same file the Go suite
(services/core/platform/candidaterank) runs. A comparator knows a kind of value, never a vertical's field. Exact rational arithmetic, never a float; the expected value in basis points is the floor of the exact one.
All data is SYNTHETIC."""

import json
import math
import unittest
from datetime import datetime
from fractions import Fraction
from pathlib import Path
from typing import Any

from noema_model.understanding.resolution import comparators
from noema_model.understanding.resolution.config import RankingConfig
from noema_model.understanding.resolution.ranking import amount_feature, temporal_feature
from noema_model.understanding.resolution.types import Candidate, Target

FIXTURES = Path(__file__).resolve().parents[3] / "contracts" / "fixtures"
UNIT = 10_000


def _bp(value: Fraction) -> int:
    return math.floor(value * UNIT)


def _when(text: str) -> datetime:
    return datetime.fromisoformat(text.replace("Z", "+00:00"))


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
            wanted = None if w is None else (w["minor"], w["currency"])
            got = comparators.quantity_tolerance(wanted, (c["candidate"]["minor"], c["candidate"]["currency"]), Fraction(c["tolerance_bp"], UNIT))
            with self.subTest(c["name"]):
                self.assertEqual(_bp(got), c["want_bp"])

    def test_time_window(self) -> None:
        for c in self.v["time_window"]:
            w = c["window"]
            window = None if w is None else (_when(w["from"]), _when(w["to"]))
            with self.subTest(c["name"]):
                self.assertEqual(_bp(comparators.time_window(window, _when(c["at"]), c["tolerance_seconds"])), c["want_bp"])

    def test_boolean(self) -> None:
        for c in self.v["boolean"]:
            with self.subTest(c["name"]):
                self.assertEqual(_bp(comparators.boolean_match(c["wanted"], c["candidate"])), c["want_bp"])

    def test_enum_equality(self) -> None:
        for c in self.v["enum_equality"]:
            with self.subTest(c["name"]):
                self.assertEqual(_bp(comparators.enum_equality(c["wanted"], c["candidate"])), c["want_bp"])

    def test_the_rankers_amount_and_temporal_features_are_these_comparators(self) -> None:
        """Existing ranking results are unchanged: the feature a ranker computed is the comparator with the pack's tolerance, on every earlier vector."""
        old = json.loads((FIXTURES / "candidate_ranking_vectors.json").read_text(encoding="utf-8"))
        cfg = old["config"]
        config = RankingConfig.from_mapping({
            "weights": {k: f"{bp}/{UNIT}" for k, bp in cfg["weights_bp"].items()}, "auto_resolve_margin": f"{cfg['margin_bp']}/{UNIT}", "absolute_floor": f"{cfg['floor_bp']}/{UNIT}",
            "max_candidates_before_escalate": cfg["max_above_floor"], "max_raw_candidates": 20, "amount_tolerance_ratio": f"{cfg['amount_tolerance_bp']}/{UNIT}",
            "time_tolerance_seconds": cfg["time_tolerance_seconds"]})
        window = (_when("2026-11-20T09:00:00Z"), _when("2026-11-20T10:00:00Z"))
        for c in old["amount_ramps"]:
            wanted = c["wanted_minor"]
            target = Target(amount_minor=wanted, currency="NGN" if wanted is not None else None, window=None, counterparty_surface=None, expected_direction=None)
            cand = Candidate(candidate_id="cand_x", resource_ref="res_x", amount_minor=c["candidate_minor"], currency=c.get("candidate_currency", "NGN"),
                             occurred_at=_when("2026-11-20T09:30:00Z"), counterparty_display="x", account_last4="1234", direction="IN", beneficiary_alias_match=None)
            got = comparators.quantity_tolerance(None if wanted is None else (wanted, "NGN"), (cand.amount_minor, cand.currency), config.amount_tolerance_ratio)
            with self.subTest("amount " + c["name"]):
                self.assertEqual(got, amount_feature(target, cand, config))
        for c in old["temporal_ramps"]:
            target = Target(amount_minor=None, currency=None, window=None if c.get("no_window") else window, counterparty_surface=None, expected_direction=None)
            cand = Candidate(candidate_id="cand_x", resource_ref="res_x", amount_minor=0, currency="NGN", occurred_at=_when(c["occurred_at"]), counterparty_display="x",
                             account_last4="1234", direction="IN", beneficiary_alias_match=None)
            got = comparators.time_window(None if c.get("no_window") else window, cand.occurred_at, config.time_tolerance_seconds)
            with self.subTest("temporal " + c["name"]):
                self.assertEqual(got, temporal_feature(target, cand, config))

    def test_the_comparators_name_no_vertical_term(self) -> None:
        source = Path(comparators.__file__).read_text(encoding="utf-8").lower()
        for banned in ("beneficiary", "payee", "recipient", "account", "transfer", "payment", "alias"):
            self.assertNotIn(banned, source, f"comparators.py names {banned!r}: a comparator is generic (INV-14)")


if __name__ == "__main__":
    unittest.main()
