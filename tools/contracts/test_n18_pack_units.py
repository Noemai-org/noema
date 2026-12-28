"""N18 (ruling A905, A909; INV-14, AGENT-04, AGENT-15; REQ-API-001): pack.v2 gains an optional `units[]`, each `{code, minor_exponent, display_patterns}`. The core takes its
money-string patterns and units from the pack, never from code; a currency code is ISO-4217 or a pack unit ID. Additive and optional: a pack without `units` stays valid, and
pack.v1 refuses the member. SYNTHETIC fixtures only (AGENT-25)."""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)


def errs(name, doc):
    return list(validator_for(name, SCHEMAS, REGISTRY).iter_errors(doc))


def base():
    return json.loads((FIXTURES / "valid" / "pack.v2" / "synthetic_fintech.json").read_text(encoding="utf-8"))


def with_units(units):
    doc = base()
    doc["units"] = units
    return doc


GOOD = {"code": "NGN", "minor_exponent": 2, "display_patterns": ["{major}.{minor} NGN"]}


class UnitsOfPackV2(unittest.TestCase):
    def test_units_is_an_optional_member_and_the_pack_without_it_stays_valid(self):
        self.assertIn("units", SCHEMAS["pack.v2.json"]["properties"])
        self.assertNotIn("units", SCHEMAS["pack.v2.json"]["required"])
        self.assertEqual(errs("pack.v2", base()), [])

    def test_a_unit_is_code_exponent_and_display_patterns_and_nothing_else(self):
        item = SCHEMAS["pack.v2.json"]["properties"]["units"]["items"]
        self.assertEqual(sorted(item["properties"]), ["code", "display_patterns", "minor_exponent"])
        self.assertEqual(sorted(item["required"]), ["code", "display_patterns", "minor_exponent"])
        self.assertIs(item["additionalProperties"], False)

    def test_a_valid_unit_is_accepted_for_an_iso_code_and_for_a_pack_unit_id(self):
        self.assertEqual(errs("pack.v2", with_units([GOOD])), [])
        self.assertEqual(errs("pack.v2", with_units([{"code": "fin.unit.points", "minor_exponent": 0, "display_patterns": ["{major} pts"]}])), [])
        self.assertEqual(errs("pack.v2", with_units([GOOD, {"code": "USD", "minor_exponent": 2, "display_patterns": ["USD {major}.{minor}", "${major}.{minor}"]}])), [])

    def test_the_code_is_iso_4217_or_a_pack_unit_id(self):
        for bad in ("ngn", "NG", "NGNN", "N1N", "fin.points", "Fin.unit.points", "fin.unit.", "fin.unit.Points", "", 5, None, "NGN\n"):
            self.assertNotEqual(errs("pack.v2", with_units([dict(GOOD, code=bad)])), [], repr(bad))

    def test_the_minor_exponent_is_a_whole_number_from_zero_to_nine(self):
        for ok in (0, 2, 3, 9):
            self.assertEqual(errs("pack.v2", with_units([dict(GOOD, minor_exponent=ok)])), [], ok)
        for bad in (-1, 10, 2.5, "2", None, True):
            self.assertNotEqual(errs("pack.v2", with_units([dict(GOOD, minor_exponent=bad)])), [], repr(bad))

    def test_display_patterns_are_one_to_eight_unique_single_line_strings_of_up_to_forty_characters(self):
        for bad in ([], ["a"] * 2, [str(i) for i in range(9)], [""], ["x" * 41], ["a\nb"], ["a\rb"], [5], "NGN", None):
            self.assertNotEqual(errs("pack.v2", with_units([dict(GOOD, display_patterns=bad)])), [], repr(bad))
        self.assertEqual(errs("pack.v2", with_units([dict(GOOD, display_patterns=["x" * 40])])), [])

    def test_units_is_a_non_empty_list_and_an_unknown_member_or_a_missing_one_is_refused(self):
        self.assertNotEqual(errs("pack.v2", with_units([])), [])
        self.assertNotEqual(errs("pack.v2", with_units("NGN")), [])
        self.assertNotEqual(errs("pack.v2", with_units([dict(GOOD, symbol="N")])), [])
        for missing in ("code", "minor_exponent", "display_patterns"):
            unit = copy.deepcopy(GOOD)
            del unit[missing]
            self.assertNotEqual(errs("pack.v2", with_units([unit])), [], missing)

    def test_pack_v1_refuses_units(self):
        doc = with_units([GOOD])
        doc["schema_version"] = "1.0"
        self.assertNotEqual(errs("pack.v1", doc), [])

    def test_no_currency_list_is_written_into_the_schema(self):  # INV-14, AGENT-04: the units come from the pack's data, not from the contract
        text = json.dumps(SCHEMAS["pack.v2.json"]["properties"]["units"])
        self.assertNotIn('"enum"', text)

    def test_the_fixtures_are_valid_and_the_invalid_ones_fail_for_the_named_keyword(self):
        self.assertEqual(errs("pack.v2", json.loads((FIXTURES / "valid" / "pack.v2" / "with_units.json").read_text(encoding="utf-8"))), [])
        folder = FIXTURES / "invalid" / "pack.v2"
        expectations = json.loads((folder / "expectations.json").read_text(encoding="utf-8"))
        for name in ("units_code_lower_case.json", "units_exponent_negative.json", "units_without_exponent.json", "units_unknown_member.json", "units_patterns_empty.json"):
            self.assertIn(name, expectations)
            self.assertTrue(errs("pack.v2", json.loads((folder / name).read_text(encoding="utf-8"))), name)


if __name__ == "__main__":
    unittest.main()
