"""GW1 (A1320; REQ-TRU-013, REQ-TRU-014; INV-14, INV-32): the effect-lattice table's `reasons` and `original` members are exactly what trust/lattice.Load reads. SYNTHETIC data."""
import copy
import json
import unittest
from pathlib import Path

from tools.packcheck import checks

ROOT = Path(__file__).resolve().parents[2]
LATTICE = json.loads((ROOT / "packs/fintech/limits/effect_lattice.json").read_text())
PACK = json.loads((ROOT / "packs/fintech_v1.json").read_text())
CLASSES = sorted(json.loads((ROOT / "packs/fintech/recon_rules/rules.v1.json").read_text())["certainty"])
CODES = {r["code"] for r in PACK["reason_catalogue"]}


def problems(edit) -> list:
    doc = copy.deepcopy(LATTICE)
    edit(doc)
    return checks.check_effect_lattice(doc, CLASSES, CODES)


class EffectLatticeMembers(unittest.TestCase):
    def test_the_shipped_table_passes(self) -> None:
        self.assertEqual(problems(lambda d: None), [])

    def test_a_reason_the_catalogue_lacks_is_refused(self) -> None:
        self.assertTrue(problems(lambda d: d["reasons"].update(reject="fin.reason.no_such_reason")))

    def test_a_reason_that_is_not_a_code_is_refused(self) -> None:
        self.assertTrue(problems(lambda d: d["reasons"].update(reject="Already corrected")))

    def test_a_missing_or_extra_reason_member_is_refused(self) -> None:
        self.assertTrue(problems(lambda d: d["reasons"].pop("envelope_full")))
        self.assertTrue(problems(lambda d: d["reasons"].update(extra="fin.reason.permitted")))

    def test_a_misspelt_row_name_is_refused(self) -> None:
        """A2125, A2209: the core never finds a row whose name it does not know, so the pack does not pass with one."""
        for name in ("REVERSED_CONFIRMD", "CompensationConfirmed", "reversed_confirmed", ""):
            self.assertTrue(problems(lambda d, name=name: next(r for r in d["classifications"] if r["classification"] == "REVERSED_CONFIRMED").update(classification=name)), name)

    def test_an_unknown_top_level_member_is_refused(self) -> None:
        self.assertTrue(problems(lambda d: d.update(window=1)))

    def test_the_original_is_closed(self) -> None:
        self.assertTrue(problems(lambda d: d["original"].pop("field")))
        self.assertTrue(problems(lambda d: d["original"].update(where=[])))
        self.assertTrue(problems(lambda d: d["original"].update(where=[{"field": "x", "equals": ""}])))
        self.assertTrue(problems(lambda d: d["original"].update(extra="x")))

    def test_the_watch_names_the_original_write_whole_or_not_at_all(self) -> None:
        """A1338: `original.watch` gives the key, correlation, capability and target fields together, or is absent."""
        whole = {"key": "idempotency_key", "correlation": "correlation_id", "capability": "capability_id", "target": "target_ref"}
        self.assertEqual(problems(lambda d: d["original"].update(watch=dict(whole))), [])
        self.assertTrue(problems(lambda d: d["original"].update(watch={k: v for k, v in whole.items() if k != "key"})))
        self.assertTrue(problems(lambda d: d["original"].update(watch={**whole, "extra": "x"})))
        self.assertTrue(problems(lambda d: d["original"].update(watch={**whole, "key": ""})))


GOVERNED = json.loads((ROOT / "packs/fintech/limits/governed_write_limits.json").read_text())


def row(doc: dict) -> dict:
    return next(r for r in doc["classifications"] if r["classification"] == "REJECTED_CONFIRMED")


class FinalityVariants(unittest.TestCase):
    """A1353 (INV-32): the finality a confirmed absence has depends on what the sealed original states; unset or unknown is UNDECLARED, and the window is the Founder's value."""

    def test_the_shipped_variants_and_window_agree_with_the_founders_value(self) -> None:
        self.assertEqual(checks.check_revocable_window(LATTICE, GOVERNED), [])
        self.assertEqual(GOVERNED["revocability_window_ms"] // 1000, row(LATTICE)["variants"]["revocable"]["window_seconds"])

    def test_a_window_that_differs_from_the_founders_value_is_refused(self) -> None:
        doc = copy.deepcopy(LATTICE)
        row(doc)["variants"]["revocable"]["window_seconds"] += 1
        self.assertTrue(checks.check_revocable_window(doc, GOVERNED))
        self.assertTrue(checks.check_revocable_window(LATTICE, {**GOVERNED, "revocability_window_ms": GOVERNED["revocability_window_ms"] + 1000}))

    def test_a_row_with_variants_must_default_to_undeclared(self) -> None:
        self.assertTrue(problems(lambda d: row(d).update(finality={"kind": "IRREVOCABLE"})))

    def test_the_three_variants_are_exactly_the_three_kinds(self) -> None:
        self.assertTrue(problems(lambda d: row(d)["variants"].pop("undeclared")))
        self.assertTrue(problems(lambda d: row(d)["variants"].update(irrevocable={"kind": "UNDECLARED"})))
        self.assertTrue(problems(lambda d: row(d)["variants"].update(revocable={"kind": "REVOCABLE_WITHIN"})))
        self.assertTrue(problems(lambda d: row(d)["variants"].update(undeclared={"kind": "UNDECLARED", "window_seconds": 5})))

    def test_only_a_confirmed_absence_has_variants(self) -> None:
        def edit(d: dict) -> None:
            r = next(x for x in d["classifications"] if x["classification"] == "SUCCESS_CONFIRMED")
            r["variants"] = copy.deepcopy(row(d)["variants"])
        self.assertTrue(problems(edit))


if __name__ == "__main__":
    unittest.main()
