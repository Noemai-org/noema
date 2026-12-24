"""A922 (and A909; INV-14, AGENT-04, AGENT-15): pack.v2 reads its capabilities at capability-descriptor.v3 (so a governed-write descriptor is a valid pack capability), and gains two
optional members: `candidate_features[]` (the attribute table of the model-side candidate client, N17) and `locale_formats` (the date, time and number formats of each locale,
for the explanation text, EXP-07). Additive and optional: a pack without them stays valid and pack.v1 refuses them. SYNTHETIC fixtures only (AGENT-25).

Codex's P2 on noema#1174: A922 names the two members but rules no entry shape for them. `candidate_features[]` is exactly the attribute row of the table A922 adopts for noema#1215 (`key`, `value_type`,
`filter`, `values`, 1 to 16 rows, the cross-rules of that table). `locale_formats` keeps the four members the ruling names and enforces nothing else that is unruled: no format length, no format pattern, no
list bound; a string is non-empty and has no line break (the repo's hygiene for text in a pack)."""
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
WINDOWED = {"key": "occurred_at", "value_type": "STRING", "filter": "WINDOW"}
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

    def test_an_attribute_a_windowed_attribute_and_an_enumerated_attribute_are_valid(self):
        self.assertEqual(errs("pack.v2", with_member("candidate_features", [ATTRIBUTE, WINDOWED, ENUMERATED])), [])

    def test_a_row_without_a_value_type_is_refused_it_is_the_adopted_attribute_row(self):  # A922, #1215: `value_type` is required in the table; a bare feature id has no member here
        self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [{"key": "name_match"}])), [])
        self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [{"key": "amount_minor", "filter": "RANGE"}])), [])

    def test_an_entry_is_key_value_type_filter_and_values_and_nothing_else(self):
        item = SCHEMAS["pack.v2.json"]["properties"]["candidate_features"]["items"]
        self.assertEqual(sorted(item["properties"]), ["filter", "key", "value_type", "values"])
        self.assertEqual(item["required"], ["key", "value_type"])
        self.assertIs(item["additionalProperties"], False)
        self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [dict(ATTRIBUTE, label="x")])), [])

    def test_the_bounds_are_those_of_the_candidate_contracts(self):  # AttributeKey of candidates-request.v2 and Key of candidates-response.v3: a lower-case key
        for bad in ("Amount", "1a", "a-b", "", "a" * 65, 7, None):
            self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [dict(ATTRIBUTE, key=bad)])), [], repr(bad))
        for bad in ("FLOAT", "string", "", 3):
            self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [dict(ATTRIBUTE, value_type=bad)])), [], repr(bad))
        for bad in ("RANGES", "range", 1):
            self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [dict(ATTRIBUTE, filter=bad)])), [], repr(bad))
        for kind in ("RANGE", "WINDOW"):
            self.assertEqual(errs("pack.v2", with_member("candidate_features", [dict(ATTRIBUTE, filter=kind)])), [], kind)
        self.assertEqual(errs("pack.v2", with_member("candidate_features", [{"key": "memo", "value_type": "STRING", "filter": "TEXT"}])), [])

    def test_the_cross_rules_of_the_adopted_table_hold(self):  # attributes.py of noema#1215, _spec(): a filter needs its value type; EQUALS needs a value set and only EQUALS has one
        for bad in (
            {"key": "k", "value_type": "STRING", "filter": "RANGE"},
            {"key": "k", "value_type": "INTEGER", "filter": "TEXT"},
            {"key": "k", "value_type": "INTEGER", "filter": "EQUALS", "values": ["A"]},
            {"key": "k", "value_type": "STRING", "filter": "EQUALS"},
            {"key": "k", "value_type": "STRING", "filter": "TEXT", "values": ["A"]},
            {"key": "k", "value_type": "STRING", "values": ["A"]},
        ):
            self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [bad])), [], repr(bad))
        self.assertEqual(errs("pack.v2", with_member("candidate_features", [{"key": "k", "value_type": "BOOLEAN"}])), [])

    def test_a_value_set_is_a_list_of_upper_case_tokens(self):
        for bad in ([], ["in"], ["A B"], ["A", "A"], "A", [1]):
            self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [dict(ENUMERATED, values=bad)])), [], repr(bad))

    def test_a_value_set_has_no_upper_bound_the_adopted_table_names_none(self):  # attributes.py reads only 'non-empty, unique tokens'
        many = [f"V{i}" for i in range(65)]
        self.assertEqual(errs("pack.v2", with_member("candidate_features", [dict(ENUMERATED, values=many)])), [])
        values = SCHEMAS["pack.v2.json"]["properties"]["candidate_features"]["items"]["properties"]["values"]
        self.assertNotIn("maxItems", values)

    def test_the_list_is_one_to_sixteen_rows_as_the_adopted_table(self):  # MAX_ATTRIBUTES = 16, the maxItems of Candidate.attributes
        self.assertNotEqual(errs("pack.v2", with_member("candidate_features", [])), [])
        many = [dict(ATTRIBUTE, key=f"f{i}") for i in range(17)]
        self.assertNotEqual(errs("pack.v2", with_member("candidate_features", many)), [])
        self.assertEqual(errs("pack.v2", with_member("candidate_features", many[:16])), [])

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

    def test_the_locale_and_each_format_are_a_non_empty_single_line_and_nothing_more(self):  # A922 rules no locale form and no format syntax: EXP-07 reads the pattern, the contract does not
        for name in ("locale", "date", "time", "number"):
            for bad in ("", "a\nb", "a\rb", "a\n", 5, None):
                self.assertNotEqual(errs("pack.v2", with_member("locale_formats", [dict(LOCALE, **{name: bad})])), [], f"{name} {bad!r}")
        for ok in ("en", "en-NG", "EN_ng", "x" * 41, "dd/MM/yyyy HH:mm", "#,##0.00", "x" * 400):
            for name in ("date", "time", "number"):
                self.assertEqual(errs("pack.v2", with_member("locale_formats", [dict(LOCALE, **{name: ok})])), [], f"{name} {ok!r}")
        for ok in ("en", "yo", "pcm", "en-NG", "fr-CI", "EN_ng"):
            self.assertEqual(errs("pack.v2", with_member("locale_formats", [dict(LOCALE, locale=ok)])), [], ok)

    def test_the_list_has_no_bound_the_ruling_names_none(self):
        member = SCHEMAS["pack.v2.json"]["properties"]["locale_formats"]
        self.assertNotIn("minItems", member)
        self.assertNotIn("maxItems", member)
        many = [dict(LOCALE, locale=f"a{c}") for c in "bcdefghijklmnopqr"]
        self.assertEqual(len(many), 17)
        self.assertEqual(errs("pack.v2", with_member("locale_formats", many)), [])

    def test_the_description_says_which_shapes_are_not_ruled(self):  # AGENT-02
        text = SCHEMAS["pack.v2.json"]["properties"]["locale_formats"]["description"]
        self.assertIn("not ruled", text)
        self.assertIn("A922", text)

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
