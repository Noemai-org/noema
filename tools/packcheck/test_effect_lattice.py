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


if __name__ == "__main__":
    unittest.main()
