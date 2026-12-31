"""Semantic checks of the console-analytics and console-dashboard fixtures that JSON Schema cannot say (Codex on noema#1907; REQ-UI-003, AGENT-21).

SYNTHETIC fixtures only. Two rules:
  1. a body's period may run to the end of the day, but its figures stop at as_of: observed_to is never later than as_of or than to, and never earlier than from;
  2. a filter a body echoes is one of the options the same body offers (a person can reproduce and clear it).
"""
import datetime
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


class TheComparisonIsLikeWithLike(unittest.TestCase):
    """A2306: the comparison covers the same elapsed part of the previous period, never the whole of it."""

    @staticmethod
    def when(text):
        return datetime.datetime.fromisoformat(text.replace("Z", "+00:00"))

    def test_the_previous_window_is_as_long_as_the_window_the_figures_cover(self):
        for kind in ("console-analytics", "console-dashboard"):
            for name, body in valid(kind):
                per = body["period"]
                current = self.when(per["observed_to"]) - self.when(per["from"])
                previous = self.when(per["previous_to"]) - self.when(per["previous_from"])
                self.assertEqual(previous, current, f"{kind}/{name}: the comparison window is not the same length as the figures' window")

    def test_the_previous_window_ends_at_the_same_point_of_the_previous_period(self):
        for kind in ("console-analytics", "console-dashboard"):
            for name, body in valid(kind):
                per = body["period"]
                shift = self.when(per["from"]) - self.when(per["previous_from"])
                self.assertEqual(self.when(per["previous_to"]), self.when(per["observed_to"]) - shift, f"{kind}/{name}: the comparison does not end at the same elapsed point")

    def test_the_analytics_comparison_block_names_the_same_window_in_words_of_like_with_like(self):
        for name, body in valid("console-analytics"):
            cmp = body["comparison"]
            self.assertEqual((cmp["from"], cmp["to"]), (body["period"]["previous_from"], body["period"]["previous_to"]), f"{name}: comparison and period disagree")
            self.assertEqual(cmp["basis"], "Compared with the same part of the previous period", f"{name}: the basis")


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
