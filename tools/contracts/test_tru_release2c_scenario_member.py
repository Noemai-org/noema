"""TRU-RELEASE-2c (the Architect's ruling of 28 Dec 2026, Interim; A2134, A2307 to A2309; AGENT-15; REQ-TRU-017): capability-evidence-record.v2 names its count `independent_scenario_count`.

Version 2 is not merged, so it is the version that can carry the neutral name; version 1 is published and stays byte for byte as it is, with `independent_case_count`. The word 'case' appears nowhere in
version 2 (names and descriptions alike). SYNTHETIC data only. Usage: python3 -m unittest tools.contracts.test_tru_release2c_scenario_member"""
import json
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
V1 = ROOT / "contracts" / "schemas" / "capability-evidence-record.v1.json"
V2 = ROOT / "contracts" / "schemas" / "capability-evidence-record.v2.json"
BLOCKS = ("evidence_to_enter_governed", "evidence_to_raise_autonomy_or_exposure")
NEW, OLD = "independent_scenario_count", "independent_case_count"


def load(path):
    return json.loads(path.read_text(encoding="utf-8"))


class ScenarioMember(unittest.TestCase):
    def test_both_blocks_of_version_two_name_the_scenario_count(self):
        d = load(V2)
        for b in BLOCKS:
            with self.subTest(b):
                block = d["properties"][b]
                self.assertIn(NEW, block["properties"])
                self.assertNotIn(OLD, block["properties"])
                self.assertIn(NEW, block["required"])
                self.assertNotIn(OLD, block["required"])

    def test_the_word_case_appears_nowhere_in_version_two(self):
        text = V2.read_text(encoding="utf-8").lower()
        self.assertNotIn("case", text, "version 2 must not use the word case, in a name or in a description")

    def test_version_one_is_published_and_unchanged(self):
        d = load(V1)
        for b in BLOCKS:
            self.assertIn(OLD, d["properties"][b]["properties"])
            self.assertNotIn(NEW, d["properties"][b]["properties"])
        base = subprocess.run(["git", "show", "origin/main:contracts/schemas/capability-evidence-record.v1.json"], cwd=ROOT, capture_output=True)
        if base.returncode == 0:
            self.assertEqual(V1.read_bytes(), base.stdout, "a published contract is never edited (AGENT-15)")

    def test_the_version_two_fixtures_use_the_new_name_and_version_one_fixtures_keep_the_old(self):
        for kind in ("valid", "invalid"):
            for f in (ROOT / "contracts" / "fixtures" / kind / "capability-evidence-record.v2").glob("*.json"):
                with self.subTest(str(f)):
                    self.assertNotIn(OLD, f.read_text(encoding="utf-8"))
            for f in (ROOT / "contracts" / "fixtures" / kind / "capability-evidence-record").glob("*.json"):
                with self.subTest(str(f)):
                    self.assertNotIn(NEW, f.read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
