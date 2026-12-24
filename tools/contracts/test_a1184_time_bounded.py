"""A1184, A1187(3): pack.v3 may say that a resource kind is not time-bounded, and candidates-request.v3 is the search that has no window (REQ-AMB-002, AGENT-15)."""
import json
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parents[2] / "contracts" / "schemas"


def load(name: str) -> dict:
    return json.loads((HERE / f"{name}.json").read_text(encoding="utf-8"))


class TimeBounded(unittest.TestCase):
    def test_the_pack_declares_it_per_resource_kind_and_nothing_else(self) -> None:
        kinds = load("pack.v3")["properties"]["resource_kinds"]
        entry = kinds["additionalProperties"]
        self.assertEqual(entry["properties"]["time_bounded"], {**entry["properties"]["time_bounded"], "type": "boolean"})
        self.assertFalse(entry["additionalProperties"])
        self.assertNotIn("default", entry["properties"]["time_bounded"])
        self.assertNotIn("resource_kinds", load("pack.v3")["required"])

    def test_the_windowless_request_may_have_no_filter_and_the_old_one_still_needs_one(self) -> None:
        self.assertEqual(load("candidates-request.v3")["properties"]["filters"].get("minProperties", 0), 0)
        self.assertEqual(load("candidates-request.v2")["properties"]["filters"]["minProperties"], 1)

    def test_a_kind_says_how_its_reference_is_written_as_parts_and_never_as_a_pattern(self) -> None:
        """AMB-01 (US-07, INV-14): the core matches the parts, so a pack cannot bring an expression that is slow or matches everything."""
        entry = load("pack.v3")["properties"]["resource_kinds"]["additionalProperties"]
        self.assertIn("reference_format", entry["properties"])
        fmt = entry["properties"]["reference_format"]
        self.assertEqual(sorted(fmt["properties"]), ["max_digits", "min_digits", "prefix"])
        self.assertEqual(sorted(fmt["required"]), ["max_digits", "min_digits", "prefix"])
        self.assertFalse(fmt["additionalProperties"])


if __name__ == "__main__":
    unittest.main()
