"""A1447 (AGENT-15; REQ-BEN-002, REQ-TST-012): the audit events of a case result name the event types the Record really holds.

BEN-DUP-0951 and BEN-TMO-0951 reached ALLOW and ACHIEVED on the real stack and were then refused as RESULT_INVALID: `observed.audit_events` of benchmark-case-result.v3 and v4
points at record-event.v1's RecordEventType, which does not hold EXPOSURE_RESERVED, POST_REMEDY_WATCH_OPENED or EFFECT_SLOT_APPLIED. The runner's result was right; the contract was stale.
benchmark-case-result.v5 points at the latest record-event version. Earlier versions are not edited. SYNTHETIC. Seen failing first: no version 5 existed."""
import json
import re
import unittest
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
SCHEMAS = ROOT / "contracts" / "schemas"
FIX = ROOT / "contracts" / "fixtures"
NEW_EVENTS = ("EXPOSURE_RESERVED", "POST_REMEDY_WATCH_OPENED", "EFFECT_SLOT_APPLIED")
LEGACY_TARGETS = re.compile(r"contracts\.noema\.invalid/(common\.v1|enums\.v1|enums\.v2|money\.v1|record-event\.v[1-4])\.json")


def errors(name: str, doc: object) -> list[str]:
    from benchmark.contracts import Contracts
    return Contracts().errors(name, doc)


def valid_result() -> Any:
    return json.loads(sorted((FIX / "valid" / "benchmark-case-result.v4").glob("tagged.json"))[0].read_bytes())


class CaseResultEvents(unittest.TestCase):
    def test_a_result_with_the_governed_events_is_valid_in_version_5(self) -> None:
        doc = valid_result()
        doc["observed"]["audit_events"] = sorted(set(doc["observed"]["audit_events"]) | set(NEW_EVENTS))
        self.assertEqual([], errors("benchmark-case-result.v5", doc))

    def test_version_4_still_refuses_them_and_is_not_edited(self) -> None:
        doc = valid_result()
        doc["observed"]["audit_events"] = sorted(set(doc["observed"]["audit_events"]) | set(NEW_EVENTS))
        self.assertTrue(errors("benchmark-case-result.v4", doc))

    def test_an_unknown_event_is_still_refused_in_version_5(self) -> None:
        doc = valid_result()
        doc["observed"]["audit_events"] = ["NOT_AN_EVENT"]
        self.assertTrue(errors("benchmark-case-result.v5", doc))

    def test_version_5_depends_on_no_legacy_version(self) -> None:
        text = (SCHEMAS / "benchmark-case-result.v5.json").read_text(encoding="utf-8")
        self.assertEqual([], LEGACY_TARGETS.findall(text))

    def test_every_valid_version_4_result_is_valid_in_version_5(self) -> None:
        for path in sorted((FIX / "valid" / "benchmark-case-result.v4").glob("*.json")):
            if path.name != "expectations.json":
                self.assertEqual([], errors("benchmark-case-result.v5", json.loads(path.read_bytes())), path.name)

    def test_the_governed_runner_and_scorer_use_version_5(self) -> None:
        self.assertIn('"benchmark-case-result.v5" if env.governed_writes', (ROOT / "benchmark" / "runner" / "run.py").read_text(encoding="utf-8"))
        self.assertIn('"benchmark-case-result.v5" if args.governed_writes', (ROOT / "benchmark" / "scoring" / "__main__.py").read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
