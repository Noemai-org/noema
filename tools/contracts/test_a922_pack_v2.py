"""A922 (and A909; INV-14, AGENT-04, AGENT-15): pack.v2 reads its capabilities at capability-descriptor.v3 (so a governed-write descriptor is a valid pack capability), and gains two
optional members: `candidate_features[]` (the attribute table of the model-side candidate client, N17) and `locale_formats` (the date, time and number formats of each locale,
for the explanation text, EXP-07). Additive and optional: a pack without them stays valid and pack.v1 refuses them. SYNTHETIC fixtures only (AGENT-25)."""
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


def with_member(name, value):
    doc = base()
    doc[name] = value
    return doc


ATTRIBUTE = {"key": "amount_minor", "value_type": "INTEGER", "filter": "RANGE"}
FEATURE_ONLY = {"key": "name_match"}
ENUMERATED = {"key": "direction", "value_type": "STRING", "filter": "EQUALS", "values": ["INBOUND", "OUTBOUND"]}
LOCALE = {"locale": "en-NG", "date": "dd/MM/yyyy", "time": "HH:mm", "number": "#,##0.00"}


class CapabilitiesAtV3(unittest.TestCase):
    def test_the_pack_reads_its_capabilities_at_capability_descriptor_v3(self):
        items = SCHEMAS["pack.v2.json"]["properties"]["capabilities"]["items"]
        self.assertEqual(items, {"$ref": "https://contracts.noema.invalid/capability-descriptor.v3.json"})

    def test_a_governed_write_descriptor_is_a_valid_pack_capability(self):
        doc = base()
        doc["capabilities"].append(json.loads((FIXTURES / "valid" / "capability-descriptor.v3" / "governed_guarded_update.json").read_text(encoding="utf-8")))
        self.assertEqual(errs("pack.v2", doc), [])

    def test_a_v3_only_descriptor_is_refused_by_pack_v1(self):
        doc = base()
        doc["schema_version"] = "1.0"
        doc["capabilities"].append(json.loads((FIXTURES / "valid" / "capability-descriptor.v3" / "governed_guarded_update.json").read_text(encoding="utf-8")))
        self.assertNotEqual(errs("pack.v1", doc), [])


class CandidateFeatures(unittest.TestCase):
    def test_it_is_optional_and_a_pack_without_it_stays_valid(self):
        self.assertIn("candidate_features", SCHEMAS["pack.v2.json"]["properties"])
        self.assertNotIn("candidate_features", SCHEMAS["pack.v2.json"]["required"])
        self.assertEqual(errs("pack.v2", base()), [])

    def test_an_attribute_a_score_only_feature_and_an_enumerated_attribute_are_valid(self):
        self.assertEqual(errs("pack.v2", with_member("candidate_features", [ATTRIBUTE, FEATURE_ONLY, ENUMERATED])), [])

    def test_an_entry_is_key_value_type_filter_and_values_and_nothing_else(self):
        item = SCHEMAS["pack.v2.json"]["properties"]["candidate_features"]["items"]
        self.assertEqual(sorted(item["properties"]), ["filter", "key", "value_type", "values"])
        self.assertEqual(item["required"], ["key"])
        self.assertIs(item["additionalProperties"], False)
        self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [dict(ATTRIBUTE, label="x")])), [])

    def test_the_bounds_are_those_of_the_candidate_contracts(self):  # AttributeKey of candidates-request.v2 and Key of candidates-response.v3: a lower-case key
        for bad in ("Amount", "1a", "a-b", "", "a" * 65, 7, None):
            self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [dict(ATTRIBUTE, key=bad)])), [], repr(bad))
        for bad in ("FLOAT", "string", "", 3):
            self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [dict(ATTRIBUTE, value_type=bad)])), [], repr(bad))
        for bad in ("RANGES", "range", 1):
            self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [dict(ATTRIBUTE, filter=bad)])), [], repr(bad))
        for kind in ("RANGE", "WINDOW", "TEXT", "EQUALS"):
            self.assertEqual(errs("pack.v2", with_member("candidate_features", [dict(ATTRIBUTE, filter=kind)])), [], kind)

    def test_a_value_set_is_a_list_of_upper_case_tokens(self):
        for bad in ([], ["in"], ["A B"], ["A", "A"], "A", [1]):
            self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [dict(ENUMERATED, values=bad)])), [], repr(bad))

    def test_the_list_is_one_to_thirty_two_entries(self):
        self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [])), [])
        many = [dict(FEATURE_ONLY, key=f"f{i}") for i in range(33)]
        self.assertNotEqual(errs("pack.v2", with_member("candidate_features", many)), [])
        self.assertEqual(errs("pack.v2", with_member("candidate_features", many[:32])), [])

    def test_pack_v1_refuses_it(self):
        doc = with_member("candidate_features", [ATTRIBUTE])
        doc["schema_version"] = "1.0"
        self.assertNotEqual(errs("pack.v1", doc), [])

    def test_no_industry_term_is_in_the_member(self):
        text = json.dumps(SCHEMAS["pack.v2.json"]["properties"]["candidate_features"]).lower()
        for term in ("payment", "account", "bank", "naira", "customer"):
            self.assertNotIn(term, text)


class LocaleFormats(unittest.TestCase):
    def test_it_is_optional_and_a_pack_without_it_stays_valid(self):
        self.assertIn("locale_formats", SCHEMAS["pack.v2.json"]["properties"])
        self.assertNotIn("locale_formats", SCHEMAS["pack.v2.json"]["required"])

    def test_a_locale_with_a_date_a_time_and_a_number_format_is_valid(self):
        self.assertEqual(errs("pack.v2", with_member("locale_formats", [LOCALE, dict(LOCALE, locale="en")])), [])

    def test_an_entry_is_locale_date_time_number_and_nothing_else_all_required(self):
        item = SCHEMAS["pack.v2.json"]["properties"]["locale_formats"]["items"]
        self.assertEqual(sorted(item["properties"]), ["date", "locale", "number", "time"])
        self.assertEqual(sorted(item["required"]), ["date", "locale", "number", "time"])
        self.assertIs(item["additionalProperties"], False)
        for missing in ("locale", "date", "time", "number"):
            entry = copy.deepcopy(LOCALE)
            del entry[missing]
            self.assertNotEqual(errs("pack.v2", with_member("locale_formats", [entry])), [], missing)

    def test_the_locale_is_a_language_with_an_optional_region(self):
        for ok in ("en", "yo", "pcm", "en-NG", "fr-CI"):
            self.assertEqual(errs("pack.v2", with_member("locale_formats", [dict(LOCALE, locale=ok)])), [], ok)
        for bad in ("EN", "e", "english", "en_NG", "en-ng", "en-NGA", "", 7, None):
            self.assertNotEqual(errs("pack.v2", with_member("locale_formats", [dict(LOCALE, locale=bad)])), [], repr(bad))

    def test_each_format_is_a_single_line_of_one_to_forty_characters(self):
        for name in ("date", "time", "number"):
            for bad in ("", "x" * 41, "a\nb", "a\rb", 5, None):
                self.assertNotEqual(errs("pack.v2", with_member("locale_formats", [dict(LOCALE, **{name: bad})])), [], f"{name} {bad!r}")
            self.assertEqual(errs("pack.v2", with_member("locale_formats", [dict(LOCALE, **{name: "x" * 40})])), [])

    def test_the_list_is_one_to_sixteen_entries(self):
        self.assertNotEqual(errs("pack.v2", with_member("locale_formats", [])), [])
        many = [dict(LOCALE, locale=f"a{c}") for c in "bcdefghijklmnopqr"]
        self.assertEqual(len(many), 17)
        self.assertNotEqual(errs("pack.v2", with_member("locale_formats", many)), [])
        self.assertEqual(errs("pack.v2", with_member("locale_formats", many[:16])), [])

    def test_pack_v1_refuses_it(self):
        doc = with_member("locale_formats", [LOCALE])
        doc["schema_version"] = "1.0"
        self.assertNotEqual(errs("pack.v1", doc), [])

    def test_the_fixtures_are_valid_and_the_invalid_ones_fail_for_the_named_keyword(self):
        for name in ("with_candidate_features.json", "with_locale_formats.json", "with_governed_write_capability.json"):
            self.assertEqual(errs("pack.v2", json.loads((FIXTURES / "valid" / "pack.v2" / name).read_text(encoding="utf-8"))), [], name)
        folder = FIXTURES / "invalid" / "pack.v2"
        expectations = json.loads((folder / "expectations.json").read_text(encoding="utf-8"))
        for name in ("candidate_feature_key_upper_case.json", "candidate_feature_unknown_member.json", "locale_format_bad_locale.json", "locale_format_without_number.json"):
            self.assertIn(name, expectations)
            self.assertTrue(errs("pack.v2", json.loads((folder / name).read_text(encoding="utf-8"))), name)


if __name__ == "__main__":
    unittest.main()
