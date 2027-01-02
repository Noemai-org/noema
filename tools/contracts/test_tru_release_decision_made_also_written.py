"""TRU-RELEASE-2b (SR's note on the Release bundle, REQ-AUD-001, REQ-TRU-001; SoT §39, §43.6; AGENT-15): a DECISION_MADE stored before minor 4.16 was written as 3.0 and stays valid,
so contracts/record-event-versions.json lists "3.0" in also_written_as for the type, as it does for every type whose earlier form is still stored. SYNTHETIC data only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import drift  # noqa: E402
from validate import load_schemas  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
TABLE = json.loads((ROOT / "contracts" / "record-event-versions.json").read_text(encoding="utf-8"))["versions"]


class DecisionMadeEarlierForm(unittest.TestCase):
    def test_decision_made_lists_its_stored_3_0_form(self):
        entry = TABLE["DECISION_MADE"]
        self.assertEqual(entry["schema_version"], "4.16")
        self.assertEqual(entry.get("also_written_as"), ["3.0"], "a DECISION_MADE stored as 3.0 before 4.16 is still valid and must be listed")

    def test_the_drift_check_accepts_the_table(self):
        self.assertEqual(drift.check_record_event_versions(load_schemas()), [])


if __name__ == "__main__":
    unittest.main()
