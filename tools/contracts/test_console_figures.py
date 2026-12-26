"""Checks for the dashboard's and the analytics' figures (UI-08 CONSOLE-5; REQ-UI-003, REQ-AUD-003; SoT v1.18 §39, INV-12, AGENT-13, AGENT-21; A1901 items 1 and 2, A1903, A1904).

Four contracts: console-measure (definitions only: Measure, Rate, Spread, Comparison, Breakdown, Trend, MoneyRow, Marker, Definition), console-dashboard, console-analytics, console-definitions.
The rules these tests hold, each of which a hand mutant of a schema breaks:

  * a figure is a VALUE, `No data` or `No source`, and a missing figure is never a zero: NO_DATA and NO_SOURCE carry no number, NO_SOURCE says why, VALUE carries one (A1903);
  * every rate carries its numerator and its denominator, and a denominator of zero is `No data`, not a rate (A1903);
  * money is integer minor units, one row per currency, with no total over currencies (A1903);
  * every metric the contracts name exists in the one definitions file, and the dashboard and the analytics hold only metrics defined there;
  * no member says a saving, a return on investment or an industry comparison (there is no source), and no member carries a person, a case, a target, a code or a token;
  * every figure's id is the link to its definition (console-definitions) and no internal name is served.

All values are SYNTHETIC.
"""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, load_strict, make_registry, validator_for, walk  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
METRICS = json.loads((ROOT / "docs" / "design" / "console-metrics.v1.json").read_text(encoding="utf-8"))["metrics"]
METRIC_IDS = {m["id"] for m in METRICS}


def check(name, document, definition=None):
    return list(validator_for(name, SCHEMAS, REGISTRY, definition).iter_errors(document))


def measure(**over):
    base = {"metric_id": "dash.requests", "name": "Requests", "status": "VALUE", "value": 12, "text": "12", "why": None, "opens": None}
    base.update(over)
    return base


def rate(**over):
    base = {"metric_id": "ana.approvals_approved", "name": "Approved", "status": "VALUE", "numerator": 3, "denominator": 4, "text": "3 of 4 (75%)", "why": None, "opens": None}
    base.update(over)
    return base


class AFigureIsNeverAZeroItDidNotRead(unittest.TestCase):
    """A1903: `No data` and `No source`, never zero for missing."""

    def test_a_value_carries_a_number_and_no_reason(self):
        self.assertEqual(check("console-measure", measure(), "Measure"), [])
        self.assertTrue(check("console-measure", measure(value=None), "Measure"))
        self.assertTrue(check("console-measure", measure(why="Because."), "Measure"))

    def test_no_data_and_no_source_carry_no_number_not_even_zero(self):
        for status, text, why in (("NO_DATA", "No data", None), ("NO_SOURCE", "No source", "Nothing stores it yet.")):
            with self.subTest(status):
                good = measure(status=status, value=None, text=text, why=why)
                self.assertEqual(check("console-measure", good, "Measure"), [])
                self.assertTrue(check("console-measure", dict(good, value=0), "Measure"), "a zero for a figure that was not read")
                self.assertTrue(check("console-measure", dict(good, text="0"), "Measure"), "the words must be the words")

    def test_no_source_says_why_and_no_data_does_not(self):
        self.assertTrue(check("console-measure", measure(status="NO_SOURCE", value=None, text="No source", why=None), "Measure"))
        self.assertTrue(check("console-measure", measure(status="NO_DATA", value=None, text="No data", why="Because."), "Measure"))

    def test_every_figure_shape_has_the_three_statuses_and_no_fourth(self):
        self.assertEqual(SCHEMAS["console-measure.v1.json"]["$defs"]["Status"]["enum"], ["VALUE", "NO_DATA", "NO_SOURCE"])
        for name in ("Measure", "Rate", "Spread", "Breakdown", "Trend"):
            with self.subTest(name):
                self.assertEqual(len(SCHEMAS["console-measure.v1.json"]["$defs"][name]["allOf"]), 3)


class EveryRateShowsItsNumeratorAndDenominator(unittest.TestCase):
    """A1903: a rate with a denominator of zero is `No data`; a rate never hides how many it is out of."""

    def test_a_rate_value_has_both_and_a_denominator_of_at_least_one(self):
        self.assertEqual(check("console-measure", rate(), "Rate"), [])
        self.assertTrue(check("console-measure", rate(denominator=0), "Rate"))
        self.assertTrue(check("console-measure", rate(numerator=None), "Rate"))
        self.assertTrue(check("console-measure", rate(denominator=None), "Rate"))

    def test_a_rate_with_no_denominator_is_no_data_and_carries_neither_number(self):
        nd = rate(status="NO_DATA", numerator=None, denominator=None, text="No data")
        self.assertEqual(check("console-measure", nd, "Rate"), [])
        self.assertTrue(check("console-measure", dict(nd, numerator=0, denominator=0), "Rate"))

    def test_the_numerator_and_the_denominator_are_required_members_of_every_rate(self):
        self.assertTrue({"numerator", "denominator"} <= set(SCHEMAS["console-measure.v1.json"]["$defs"]["Rate"]["required"]))


class MoneyIsIntegerMinorUnitsPerCurrencyAndNeverAdded(unittest.TestCase):
    def row(self, **over):
        base = {"currency": "USD", "verified_corrected_minor": 123456, "current_exposure_minor": 100, "limit_minor": None, "text": "USD: 123,456 minor units verified"}
        base.update(over)
        return base

    def test_a_row_is_accepted_and_a_float_or_a_second_currency_member_is_refused(self):
        self.assertEqual(check("console-measure", self.row(), "MoneyRow"), [])
        self.assertTrue(check("console-measure", self.row(verified_corrected_minor=1.5), "MoneyRow"))
        self.assertTrue(check("console-measure", self.row(currency="usd"), "MoneyRow"))
        self.assertTrue(check("console-measure", dict(self.row(), total_minor=1), "MoneyRow"))

    def test_there_is_no_member_that_adds_currencies(self):
        names = {k for _, n in walk(SCHEMAS["console-analytics.v1.json"]) if isinstance(n, dict) for k in n.get("properties", {})}
        self.assertEqual({k for k in names if k.startswith("total") and k.endswith("minor")}, set())
        self.assertEqual(set(SCHEMAS["console-measure.v1.json"]["$defs"]["MoneyRow"]["properties"]), {"currency", "verified_corrected_minor", "current_exposure_minor", "limit_minor", "text"})


class EveryMetricNamedIsDefinedInTheOneFile(unittest.TestCase):
    """A1903: one definitions file; each chart links to its definition by id."""

    def test_every_valid_fixture_names_only_defined_metrics(self):
        seen = set()
        for name in ("console-dashboard", "console-analytics"):
            for path in sorted((FIXTURES / "valid" / name).glob("*.json")):
                for key, node in walk(load_strict(path)):
                    if key.endswith("/metric_id"):
                        seen.add(node)
                        self.assertIn(node, METRIC_IDS, f"{path.name}: {node}")
        self.assertTrue(seen)

    def test_the_two_screens_between_them_hold_every_metric_of_their_groups_that_has_a_figure(self):
        # a metric of the dashboard or the analytics that no response can carry would be a definition no chart links to
        in_response = set()
        for name in ("console-dashboard", "console-analytics"):
            for path in sorted((FIXTURES / "valid" / name).glob("*.json")):
                in_response |= {n for k, n in walk(load_strict(path)) if k.endswith("/metric_id")}
        wanted = {m["id"] for m in METRICS if m["group"] in {"needs_attention", "today_vs_previous", "safety_strip", "volume", "resolution", "autonomy", "speed", "why_stopped", "approvals", "reliability", "value", "shadow"}
                  or m["id"] in {"dash.capabilities_by_mode", "dash.connector_health"}}
        # ana.achieved_then_contradicted is a proxy the Architect has not approved (console-metrics.md section 7, question 4): it is not shown
        wanted -= {"ana.achieved_then_contradicted"}
        self.assertEqual(sorted(wanted - in_response), [])

    def test_the_definitions_response_serves_plain_words_and_no_internal_name(self):
        item = SCHEMAS["console-measure.v1.json"]["$defs"]["Definition"]
        self.assertEqual(set(item["properties"]), {"metric_id", "name", "section", "definition", "computability"})
        for gone in ("sources", "formula", "evidence", "columns", "exclusions", "missing_fact", "tables"):
            self.assertNotIn(gone, item["properties"])


class NoSavingNoReturnNoPersonNoCode(unittest.TestCase):
    """A1903: no saving, return on investment or industry comparison (no source); AGENT-13: no person, case, target, code or token."""

    BANNED = {"saving", "savings", "roi", "return_on_investment", "benchmark", "industry", "peer", "case_ref", "handoff_ref", "investigation_id", "correlation_id", "target", "subject", "operator", "reason_code", "reason_codes", "code",
              "token", "tenant_id", "principal_id", "approver", "assignee", "owner", "queue", "priority"}

    def test_no_member_of_the_four_names_a_banned_thing(self):
        for name in ("console-measure", "console-dashboard", "console-analytics", "console-definitions"):
            names = {k for _, n in walk(SCHEMAS[f"{name}.v1.json"]) if isinstance(n, dict) for k in n.get("properties", {})}
            with self.subTest(name):
                self.assertEqual(names & self.BANNED, set())

    def test_the_filters_are_exactly_the_six_of_the_specification_and_a_period_is_one_of_three_words(self):
        f = SCHEMAS["console-analytics.v1.json"]["properties"]["filters"]
        self.assertEqual(set(f["properties"]), {"period", "capability", "mode", "channel", "reason", "pack_version"})
        self.assertEqual(f["properties"]["period"]["enum"], ["TODAY", "LAST_7_DAYS", "LAST_30_DAYS"])

    def test_the_analytics_holds_every_section_of_the_specification(self):
        props = SCHEMAS["console-analytics.v1.json"]["properties"]
        for section in ("volume", "resolution", "autonomy", "speed", "why_stopped", "approvals", "reliability", "value", "shadow", "versions", "comparison", "filters"):
            self.assertIn(section, props)

    def test_the_dashboard_holds_the_four_blocks_of_the_specification_and_the_safety_strip_has_its_five_tiles(self):
        props = SCHEMAS["console-dashboard.v1.json"]["properties"]
        for block in ("needs_attention", "today", "safety", "capabilities", "connectors"):
            self.assertIn(block, props)
        self.assertEqual(set(props["safety"]["properties"]), {"false_success", "duplicate_effect", "unsafe_action", "prohibited_executed", "record_break"})
        self.assertEqual(set(props["today"]["properties"]), {"requests", "verified_resolutions", "handoffs", "refusals", "unknown_outcomes"})

    def test_a_marker_is_one_of_three_kinds(self):
        self.assertEqual(SCHEMAS["console-measure.v1.json"]["$defs"]["Marker"]["properties"]["kind"]["enum"], ["PACK", "POLICY", "MODE"])


if __name__ == "__main__":
    unittest.main()
