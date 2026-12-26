"""Noema has no case concept of its own (A2307, A2308; UI-08).

The unit is the ACTION: one agent request, its decision, its writes and its proven outcome. The word `case`
appears only where it means the enterprise's own case system (the pack's case capabilities, its connector, the
synthetic target) or in an everyday phrase. This test scans the console contract schemas, every console fixture
(file names and content) and the console metrics catalogue for the word as Noema's own unit.
All values are SYNTHETIC.
"""
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CASE = re.compile(r"(?<![A-Za-z])cases?(?![A-Za-z])", re.IGNORECASE)
# Words and phrases that are not Noema's own unit. Removed before the scan.
ALLOWED = re.compile(
    r"lower[_ -]?case|upper[_ -]?case|test cases?|case-insensitive|in case|"
    r"(?:enterprise'?s?|enterprise's own|a|the|an) case[- ]system|case[- ]system",
    re.IGNORECASE,
)


def targets():
    out = sorted((ROOT / "contracts/schemas").glob("console-*.json"))
    for kind in ("valid", "invalid"):
        out += sorted(p for p in (ROOT / "contracts/fixtures" / kind).glob("console-*/*") if p.is_file())
    out.append(ROOT / "docs/design/console-metrics.v1.json")
    return out


class NoCaseWordTests(unittest.TestCase):
    def test_a2307_the_console_contracts_and_catalogue_never_name_a_case_as_the_unit(self):
        found = []
        for path in targets():
            rel = path.relative_to(ROOT).as_posix()
            if CASE.search(ALLOWED.sub("", rel)):
                found.append(f"{rel}: the file name")
            for n, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
                if CASE.search(ALLOWED.sub("", line)):
                    found.append(f"{rel}:{n}: {line.strip()[:100]}")
        self.assertEqual(found, [], "Noema's own unit is the action (A2307); first findings:\n" + "\n".join(found[:15]))

    def test_the_scan_sees_the_console_files(self):
        names = {p.name for p in targets()}
        self.assertIn("console-common.v1.json", names)
        self.assertIn("console-metrics.v1.json", names)
        self.assertGreater(len(names), 100)

    def test_the_allow_list_admits_only_the_named_phrases(self):
        for ok in ("lowercase", "upper_case", "a test case", "case-insensitive", "just in case", "the enterprise's case system"):
            self.assertIsNone(CASE.search(ALLOWED.sub("", ok)), ok)
        for bad in ("case_ref", "open_cases", "console-case", "the case timeline", "Cases"):
            self.assertIsNotNone(CASE.search(ALLOWED.sub("", bad)), bad)


if __name__ == "__main__":
    unittest.main()
