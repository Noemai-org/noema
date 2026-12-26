"""Semantic checks of the console-analytics and console-dashboard fixtures that JSON Schema cannot say (Codex on noema#1907; REQ-UI-003, AGENT-21).

SYNTHETIC fixtures only. Two rules:
  1. a body's period may run to the end of the day, but its figures stop at as_of: observed_to is never later than as_of or than to, and never earlier than from;
  2. a filter a body echoes is one of the options the same body offers (a person can reproduce and clear it).
"""
import glob
import json
import os
import unittest

ROOT = os.path.join(os.path.dirname(__file__), "..", "..")


def valid(kind):
    for path in sorted(glob.glob(os.path.join(ROOT, "contracts", "fixtures", "valid", kind, "*.json"))):
        with open(path, encoding="utf-8") as fh:
            yield os.path.basename(path), json.load(fh)


class TheFiguresStopAtAsOf(unittest.TestCase):
    def test_observed_to_is_never_after_as_of_or_to_and_never_before_from(self):
        for kind in ("console-analytics", "console-dashboard"):
            for name, body in valid(kind):
                per = body["period"]
                self.assertLessEqual(per["observed_to"], body["as_of"], f"{kind}/{name}: observed_to is after as_of")
                self.assertLessEqual(per["observed_to"], per["to"], f"{kind}/{name}: observed_to is after to")
                self.assertGreaterEqual(per["observed_to"], per["from"], f"{kind}/{name}: observed_to is before from")


class AnEchoedFilterIsOneOfTheOffers(unittest.TestCase):
    OFFERS = {"period": ("periods", "value"), "capability": ("capabilities", "capability_id"), "channel": ("channels", "value"), "reason": ("reasons", "key")}

    def test_every_selected_filter_is_in_the_options_of_the_same_body(self):
        for name, body in valid("console-analytics"):
            for member, (offers, key) in self.OFFERS.items():
                chosen = body["filters"][member]
                if chosen is not None:
                    self.assertIn(chosen, [o[key] for o in body["available"][offers]], f"{name}: filters.{member}={chosen!r} is not offered")
            chosen = body["filters"]["pack_version"]
            if chosen is not None:
                self.assertIn(chosen, body["available"]["pack_versions"], f"{name}: filters.pack_version={chosen!r} is not offered")


if __name__ == "__main__":
    unittest.main()
