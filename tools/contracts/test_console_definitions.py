"""The console's embedded extract of the one definitions file (UI-08 CONSOLE-5; REQ-UI-003; A1903): it is exactly what the file gives, it names every metric once, it holds no internal name, and the served
response made from it (id, name, section, definition, computability) is console-definitions.v1. All values are SYNTHETIC."""
import json
import subprocess
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import console_definitions  # noqa: E402
from validate import load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)


class TheExtractIsTheFile(unittest.TestCase):
    def test_the_committed_extract_is_exactly_what_the_definitions_file_gives(self):
        self.assertTrue(console_definitions.TARGET.exists(), "run tools/contracts/console_definitions.py --write")
        self.assertEqual(console_definitions.TARGET.read_text(encoding="utf-8"), console_definitions.build())

    def test_the_check_command_agrees(self):
        r = subprocess.run([sys.executable, str(console_definitions.ROOT / "tools" / "contracts" / "console_definitions.py"), "--check"], capture_output=True, text=True)
        self.assertEqual(r.returncode, 0, r.stderr)

    def test_every_metric_of_the_file_is_in_the_extract_once(self):
        ids = [m["id"] for m in json.loads(console_definitions.SOURCE.read_text(encoding="utf-8"))["metrics"]]
        got = [i["metric_id"] for i in json.loads(console_definitions.TARGET.read_text(encoding="utf-8"))["items"]]
        self.assertEqual(sorted(got), sorted(ids))
        self.assertEqual(len(got), len(set(got)))

    def test_the_extract_holds_no_source_no_evidence_and_no_file_reference(self):
        text = console_definitions.TARGET.read_text(encoding="utf-8")
        for word in ('"sources"', '"evidence"', '"columns"', '"missing_fact"', "services/core", ".go:", ".sql"):
            self.assertNotIn(word, text)

    def test_the_response_made_from_it_is_the_contract(self):
        items = json.loads(console_definitions.TARGET.read_text(encoding="utf-8"))["items"]
        served = {"schema_version": "1.0", "items": [{k: i[k] for k in ("metric_id", "name", "section", "definition", "computability")} for i in items]}
        self.assertEqual(list(validator_for("console-definitions", SCHEMAS, REGISTRY).iter_errors(served)), [])


if __name__ == "__main__":
    unittest.main()
