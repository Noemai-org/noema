"""A1372 (PCK-08; AGENT-16): a pack other than fin carries fin's governed-write limits copied verbatim; every member it shares with fin must equal fin's value, so a changed number is a finding.
The check weakens nothing: pack_id and source are the two members that differ by design."""
import copy
import json
import unittest
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]


class Drift(unittest.TestCase):
    def setUp(self):
        self.fin = json.loads((ROOT / "packs/fintech/limits/governed_write_limits.json").read_text())
        self.acct = json.loads((ROOT / "packs/acct/limits/governed_write_limits.json").read_text())

    def test_the_shipped_acct_file_equals_fin_but_for_id_and_source(self):
        self.assertEqual([], checks.check_governed_limits_drift(self.acct, self.fin))

    def test_a_changed_number_is_named_and_its_value_is_not(self):
        bad = copy.deepcopy(self.acct)
        bad["revocability_window_ms"] += 1
        got = checks.check_governed_limits_drift(bad, self.fin)
        self.assertEqual(1, len(got))
        self.assertIn("revocability_window_ms", got[0][1])
        self.assertNotIn(str(bad["revocability_window_ms"]), got[0][1])

    def test_a_changed_nested_value_is_found(self):
        bad = copy.deepcopy(self.acct)
        bad["approval"]["approval_validity_ms"] += 1
        self.assertTrue(checks.check_governed_limits_drift(bad, self.fin))

    def test_fin_itself_is_not_compared_with_itself_as_a_finding(self):
        self.assertEqual([], checks.check_governed_limits_drift(self.fin, self.fin))


if __name__ == "__main__":
    unittest.main()
