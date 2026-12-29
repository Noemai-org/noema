"""Checks for the one definitions file of the operator console's metrics (UI-08 phase 1; REQ-UI-003; A1901, A1903, A1904).

docs/design/console-metrics.v1.json holds every dashboard, analytics and health metric: its formula with numerator and denominator, its sources (a table or Record event that exists today, with a file and line), its
exclusions, and whether it can be computed at all. The rules these tests hold: the ids are unique; a metric that cannot be computed today says which fact is missing and shows `No source`, never zero; a metric that can
be computed shows `No data` when its source is empty; every table or event a source names has an evidence path that exists in this tree; the two rates the Architect wrote formulas for are written verbatim; money
is never summed across currencies; and the companion note lists every id. All values are SYNTHETIC; nothing here reads a database.
"""
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import load_strict  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent.parent
FILE = ROOT / "docs" / "design" / "console-metrics.v1.json"
NOTE = ROOT / "docs" / "design" / "console-metrics.md"
KEYS = {"id", "name", "group", "screens", "definition", "plain", "formula", "sources", "computability", "missing_fact", "exclusions", "group_by", "separation", "open_actions", "display_today", "wave", "notes"}
COMPUTABILITY = {"COMPUTABLE", "COMPUTABLE_WITH_CAVEAT", "NOT_COMPUTABLE"}
ID = re.compile(r"^(dash|ana|safety|health|shell)\.[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$")


def metrics():
    return load_strict(FILE)["metrics"]


def by_id():
    return {m["id"]: m for m in metrics()}


class TheFile(unittest.TestCase):
    def test_every_metric_has_exactly_the_keys_and_a_well_formed_unique_id(self):
        seen = set()
        for m in metrics():
            with self.subTest(m.get("id")):
                self.assertEqual(set(m), KEYS)
                self.assertRegex(m["id"], ID)
                self.assertNotIn(m["id"], seen)
                seen.add(m["id"])
                self.assertIn(m["computability"], COMPUTABILITY)
                self.assertEqual(set(m["formula"]) & {"numerator", "denominator"}, {"numerator", "denominator"})

    def test_a_metric_that_cannot_be_computed_names_its_missing_fact_and_shows_no_source_never_zero(self):
        for m in metrics():
            if m["computability"] == "NOT_COMPUTABLE":
                with self.subTest(m["id"]):
                    self.assertTrue(m["missing_fact"])
                    self.assertTrue(m["display_today"].startswith("No "), m["display_today"])
                    self.assertTrue(any(s["kind"] in ("none", "other", "table") for s in m["sources"]))
                    self.assertNotIn("0", m["display_today"])

    def test_a_metric_that_can_be_computed_shows_no_data_when_its_source_is_empty(self):
        for m in metrics():
            if m["computability"] != "NOT_COMPUTABLE":
                with self.subTest(m["id"]):
                    self.assertIn("No data", m["display_today"])
                    self.assertTrue([s for s in m["sources"] if s["kind"] in ("table", "record_event", "other")])

    def test_every_evidence_path_exists_in_this_tree(self):
        for m in metrics():
            for s in m["sources"]:
                for ev in str(s.get("evidence", "")).split(";"):
                    ev = ev.strip()
                    if not ev:
                        continue
                    path = ev.split(":")[0].strip()
                    if path.startswith(("services/", "contracts/", "docs/", "tools/")) and "/" in path:
                        with self.subTest(f"{m['id']} {path}"):
                            self.assertTrue((ROOT / path).exists(), path)

    def test_a_table_source_names_columns_and_a_migration(self):
        for m in metrics():
            for s in m["sources"]:
                if s["kind"] == "table":
                    with self.subTest(f"{m['id']} {s['name']}"):
                        self.assertTrue(s["columns"])
                        self.assertTrue(s["evidence"])

    def test_no_source_is_a_log(self):
        for m in metrics():
            for s in m["sources"]:
                with self.subTest(m["id"]):
                    text = json.dumps(s).lower()
                    self.assertNotRegex(text, r"\bfrom (the )?logs?\b")
                    self.assertNotIn("log line", text)


class TheArchitectsFormulas(unittest.TestCase):
    """A1903: the two rates, verbatim."""

    def test_verified_resolution_rate(self):
        f = by_id()["ana.verified_resolution_rate"]["formula"]
        self.assertEqual(f["numerator"], "actions with a required action that ended ACHIEVED")
        self.assertEqual(f["denominator"], "all ended actions with a required action")

    def test_autonomy_rate(self):
        f = by_id()["ana.autonomy_rate"]["formula"]
        self.assertEqual(f["numerator"], "actions ended ACHIEVED in GOVERNED with no approval and no handoff")
        self.assertEqual(f["denominator"], "all ended GOVERNED actions with a required action")

    def test_the_four_rates_are_computable_with_a_caveat_from_the_stored_write_needed_and_name_it(self):
        """TRU-RELEASE-2b stores `write_needed` and `mode` in DECISION_MADE (record-event.v4 minor 4.16): the rates count from it."""
        for i in ("ana.verified_resolution_rate", "ana.refusal_rate", "ana.unknown_rate", "ana.autonomy_rate"):
            with self.subTest(i):
                m = by_id()[i]
                self.assertEqual(m["computability"], "COMPUTABLE_WITH_CAVEAT")
                self.assertIn("No data", m["display_today"])
                sources = [s for s in m["sources"] if s["kind"] == "record_event"]
                self.assertTrue(sources, "a record_event source names DECISION_MADE")
                self.assertIn("write_needed", json.dumps(sources))
                self.assertIn("never counted as a write", m["notes"] or "")

    def test_the_handoff_rate_stays_not_computable_because_no_verified_delivery_is_stored(self):
        m = by_id()["ana.handoff_rate"]
        self.assertEqual(m["computability"], "NOT_COMPUTABLE")
        self.assertIn("delivery", m["missing_fact"])
        self.assertNotIn("not merged", m["missing_fact"])


class MoneyAndSeparation(unittest.TestCase):
    def test_money_metrics_say_per_currency_and_never_summed(self):
        for i in ("ana.value.verified_corrected_amount", "ana.value.current_exposure"):
            with self.subTest(i):
                self.assertIn("never added across currencies", by_id()[i]["separation"])
                self.assertIn("per currency", by_id()[i]["formula"]["numerator"])

    def test_every_metric_says_how_shadow_synthetic_and_real_are_kept_apart_and_how_open_actions_are_treated(self):
        for m in metrics():
            with self.subTest(m["id"]):
                self.assertTrue(m["separation"])
                self.assertTrue(m["open_actions"])

    def test_the_shadow_metrics_never_mix_with_real_results(self):
        self.assertIn("never added to a real count", by_id()["ana.shadow.would_have"]["separation"])
        self.assertEqual(by_id()["ana.shadow.agreement_with_staff"]["display_today"], "No comparison source")


class ThePlainWords(unittest.TestCase):
    """PERD §40.1 (UI-08 CONSOLE-5): every metric has a `plain` sentence the console serves; it holds no code, table, column, file or event name."""

    def test_every_metric_has_a_plain_sentence_with_no_internal_name(self):
        for m in metrics():
            with self.subTest(m["id"]):
                self.assertTrue(m["plain"].strip())
                self.assertLessEqual(len(m["plain"]), 200)
                self.assertNotRegex(m["plain"], r"[a-z]+_[a-z]+|\.go|\.sql|\b[A-Z]{2,}(_[A-Z]+)+\b")


class TheNoteAndTheFileAgree(unittest.TestCase):
    def test_the_note_exists_and_names_every_metric_id(self):
        text = NOTE.read_text(encoding="utf-8")
        for m in metrics():
            with self.subTest(m["id"]):
                self.assertIn(f"`{m['id']}`", text)

    def test_the_note_counts_match_the_file(self):
        text = NOTE.read_text(encoding="utf-8")
        ms = metrics()
        for label, key in (("computable", "COMPUTABLE"), ("with a caveat", "COMPUTABLE_WITH_CAVEAT"), ("not computable", "NOT_COMPUTABLE")):
            n = sum(m["computability"] == key for m in ms)
            with self.subTest(label):
                self.assertIn(f"{n} {label}", text)


if __name__ == "__main__":
    unittest.main()
