"""CON-10 / UND-19, ruling A905 (N17 and N18; AGENT-15, INV-14, AGENT-04): five new contract versions beside the old ones, which stay as they are (their bytes are pinned):
money.v2 (the ISO 4217 pattern, no currency enum), intent-slot.v3 (a Quantity is a value plus a unit read from money.v2), candidates-request.v2 (`filters` keyed by pack attribute),
candidates-response.v3 (`attributes[]` with a pack key and a typed masked value, plus `feature_scores`) and intent-node.v2 (`party_matcher` replaces the recipient matcher and the expected direction).
No schema here names an industry attribute, a currency or a direction. SYNTHETIC fixtures only (AGENT-25)."""
import hashlib
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"
INVENTORY = (ROOT / "contracts" / "INVENTORY.md").read_text(encoding="utf-8")
PINNED = {
    "money.v1.json": "b85f1af015011939201e5e43ec5b10eafb00d08e416383fa909945579a071381",
    "intent-slot.v2.json": "3f3b9bd65fa960a2379dacb0700a14fd679c2a70e07841b722310900581500f7",
    "intent-node.v1.json": "d1f40c92aa81aa6bcbf5471868d8b25bbe4dcdd6576d5b5868cb61df1d4fbaf6",
    "candidates-request.v1.json": "4bc37d448ec550660613b42ca5c2fc7a349ea1bea4fae1dabd0f3333e8982433",
    "candidates-response.v2.json": "ff938fad6ff0a328fcd15f261d5756aaf45ab4e16f72b85986be29822486086d",
}
NEW = ["money.v2", "intent-slot.v3", "candidates-request.v2", "candidates-response.v3", "intent-node.v2"]
INDUSTRY_WORDS = ("amount", "counterparty", "direction", "account", "beneficiary", "recipient", "last4", "currency_code", "naira", "NGN", "fin.")


def errs(name, doc, definition=None):
    return list(validator_for(name, SCHEMAS, REGISTRY, definition).iter_errors(doc))


def keys_of(node):
    """Every property name and definition name in a schema."""
    found = set()
    if isinstance(node, dict):
        for k in ("properties", "$defs"):
            if isinstance(node.get(k), dict):
                found |= set(node[k])
        for v in node.values():
            found |= keys_of(v)
    elif isinstance(node, list):
        for v in node:
            found |= keys_of(v)
    return found


class OldVersionsAreUntouched(unittest.TestCase):
    def test_bytes(self):
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256((SCHEMA_DIR / name).read_bytes()).hexdigest(), digest)


class EveryNewVersionIsRegistered(unittest.TestCase):
    def test_an_inventory_row_and_a_migration_note_name_each_one(self):
        for name in NEW:
            with self.subTest(name):
                self.assertIn(f"`{name}.json`", INVENTORY)
        self.assertRegex(INVENTORY, r"Migration note \(AGENT-15\)[^\n]*A905")

    def test_no_new_schema_names_an_industry_attribute_a_currency_or_a_direction(self):
        subjects = {name: SCHEMAS[f"{name}.json"] for name in NEW if name != "intent-node.v2"}
        subjects["intent-node.v2"] = SCHEMAS["intent-node.v2.json"]["properties"]["disambiguation"]["properties"]["party_matcher"]
        for name, schema in subjects.items():
            text = json.dumps({k: v for k, v in schema.items() if k != "description"})
            for word in ("NGN", "naira", "OUTGOING", "INCOMING", "counterparty", "beneficiary", "account_last4", "recipient_match", "fin."):
                with self.subTest(name=name, word=word):
                    self.assertNotIn(word, text)


class MoneyV2(unittest.TestCase):
    def test_the_currency_is_the_iso_pattern_and_the_schema_holds_no_list(self):
        c = SCHEMAS["money.v2.json"]["$defs"]["CurrencyCode"]
        self.assertEqual(c["type"], "string")
        self.assertEqual(c["pattern"], "^[A-Z]{3}$")
        self.assertNotIn("enum", c)
        self.assertNotIn("const", c)

    def test_every_other_definition_is_money_v1_with_its_refs_moved(self):
        v1, v2 = SCHEMAS["money.v1.json"]["$defs"], SCHEMAS["money.v2.json"]["$defs"]
        self.assertEqual(set(v1), set(v2))
        for name in v1:
            if name != "CurrencyCode":
                with self.subTest(name):
                    self.assertEqual(json.loads(json.dumps(v1[name])), json.loads(json.dumps(v2[name])))

    def test_the_description_says_where_currencies_come_from(self):
        d = SCHEMAS["money.v2.json"]["description"]
        self.assertIn("pack", d)
        self.assertIn("units[]", d)
        self.assertIn("currencies.json is not used", d)

    def test_a_currency_that_v1_refused_is_valid_and_a_malformed_one_is_not(self):
        self.assertTrue(errs("money.v1", "KES", "CurrencyCode"))
        self.assertEqual(errs("money.v2", "KES", "CurrencyCode"), [])
        for bad in ("kes", "KE", "KESS", "K1S", "KES\n", "", None, 5):
            self.assertTrue(errs("money.v2", bad, "CurrencyCode"), repr(bad))


class IntentSlotV3(unittest.TestCase):
    def test_it_is_v2_with_every_money_reference_moved_to_money_v2(self):
        text = json.dumps(SCHEMAS["intent-slot.v3.json"])
        self.assertNotIn("money.v1.json", text)
        self.assertIn("money.v2.json", text)
        v2, v3 = SCHEMAS["intent-slot.v2.json"]["$defs"], SCHEMAS["intent-slot.v3.json"]["$defs"]
        self.assertEqual(set(v2), set(v3))
        for name in v2:
            if name != "QuantitySlot":
                with self.subTest(name):
                    self.assertEqual(json.dumps(v2[name]).replace("money.v1.json", "money.v2.json").replace("intent-slot.v2", "intent-slot.v3"), json.dumps(v3[name]))

    def test_a_quantity_is_a_value_plus_a_unit_and_both_are_required(self):
        q = SCHEMAS["intent-slot.v3.json"]["$defs"]["QuantitySlot"]
        self.assertEqual(q["required"], ["type", "value", "unit"])
        self.assertIs(q["additionalProperties"], False)
        for bad in ({"type": "Quantity", "value": 1}, {"type": "Quantity", "unit": "NGN"}, {"type": "Quantity", "value": 1, "unit": "ngn"},
                    {"type": "Quantity", "value": 1.5, "unit": "NGN"}, {"type": "Quantity", "value": -1, "unit": "NGN"}, {"type": "Quantity", "value": 1, "unit": "NGN", "currency": "NGN"}):
            self.assertTrue(errs("intent-slot.v3", bad, "QuantitySlot"), bad)
        for ok in ({"type": "Quantity", "value": 1, "unit": "KES"}, {"type": "Quantity", "value": 3, "unit": "tel.unit.data_mb"}):
            self.assertEqual(errs("intent-slot.v3", ok, "QuantitySlot"), [], ok)


class CandidatesRequestV2(unittest.TestCase):
    def test_filters_is_a_map_keyed_by_pack_attribute_and_names_no_attribute(self):
        s = SCHEMAS["candidates-request.v2.json"]
        f = s["properties"]["filters"]
        self.assertEqual(f["type"], "object")
        self.assertGreaterEqual(f["minProperties"], 1)
        self.assertIn("propertyNames", f)
        self.assertEqual(set(s["required"]), {"schema_version", "tenant_id", "correlation_id", "principal_ref", "resource_kind", "filters"})
        self.assertNotIn("properties", f, "the filters map names no attribute")
        self.assertEqual(set(s["$defs"]) - {"AttributeKey", "Filter"}, {"RangeFilter", "WindowFilter", "TextFilter", "EqualsFilter"})
        self.assertEqual(s["$defs"]["TextFilter"]["properties"]["text"]["maxLength"], 64)

    def test_the_v1_shape_is_not_a_v2_request(self):
        v1 = json.loads((FIXTURES / "valid" / "candidates-request" / "amount_and_counterparty.json").read_text())
        self.assertTrue(errs("candidates-request.v2", v1))


class CandidatesResponseV3(unittest.TestCase):
    def test_a_candidate_has_the_spine_attributes_and_feature_scores_and_no_other_member(self):
        c = SCHEMAS["candidates-response.v3.json"]["$defs"]["Candidate"]
        self.assertEqual(set(c["properties"]), {"candidate_id", "resource_ref", "occurred_at", "attributes", "feature_scores"})
        self.assertEqual(set(c["required"]), {"candidate_id", "resource_ref", "occurred_at", "attributes"})
        self.assertIs(c["additionalProperties"], False)
        self.assertEqual(SCHEMAS["candidates-response.v3.json"]["properties"]["candidates"]["maxItems"], 20)

    def test_an_attribute_is_a_pack_key_a_value_type_and_a_masked_value(self):
        a = SCHEMAS["candidates-response.v3.json"]["$defs"]["Attribute"]
        self.assertEqual(set(a["properties"]), {"key", "value_type", "value", "unit"})
        self.assertEqual(a["required"], ["key", "value_type", "value"])
        self.assertEqual(a["properties"]["value_type"]["enum"], ["STRING", "INTEGER", "BOOLEAN"])
        masked = SCHEMAS["candidates-response.v3.json"]["$defs"]["MaskedString"]
        self.assertEqual((masked["minLength"], masked["maxLength"]), (1, 64))

    def test_the_masking_rule_of_the_v1_client_holds(self):
        def attr(value):
            return {"key": "x", "value_type": "STRING", "value": value}
        for ok in ("cp_1", "4821", "a" * 64, "Ada O"):
            self.assertEqual(errs("candidates-response.v3", attr(ok), "Attribute"), [], ok)
        for bad in ("", "a" * 65, "12345", "ref 123456", "a\nb"):
            self.assertTrue(errs("candidates-response.v3", attr(bad), "Attribute"), repr(bad))

    def test_a_feature_score_is_an_exact_share_never_a_fraction(self):
        for ok in ({"numerator": 0, "denominator": 1}, {"numerator": 3, "denominator": 4}):
            self.assertEqual(errs("candidates-response.v3", ok, "Share"), [])
        for bad in ({"numerator": 0.5, "denominator": 1}, {"numerator": 1, "denominator": 0}, {"numerator": -1, "denominator": 1}, 0.5):
            self.assertTrue(errs("candidates-response.v3", bad, "Share"), bad)

    def test_the_v2_members_are_not_v3_members(self):
        props = SCHEMAS["candidates-response.v3.json"]["$defs"]["Candidate"]["properties"]
        for gone in ("amount_minor", "currency", "counterparty_ref", "recipient_match", "account_last4", "direction", "beneficiary_alias_match"):
            self.assertNotIn(gone, props)


class IntentNodeV2(unittest.TestCase):
    def test_it_is_v1_except_for_the_disambiguation_matcher_members(self):
        v1, v2 = SCHEMAS["intent-node.v1.json"], SCHEMAS["intent-node.v2.json"]
        self.assertEqual(set(v1["properties"]), set(v2["properties"]))
        for name in v1["properties"]:
            if name not in ("disambiguation", "slots"):
                with self.subTest(name):
                    self.assertEqual(v1["properties"][name], v2["properties"][name])
        # A1396 (GW1): `slots` differs from v1 by the one additional `resolution` value `principal_held`, and by nothing else.
        v2_slots = json.loads(json.dumps(v2["properties"]["slots"]))
        resolution = v2_slots["items"]["properties"]["resolution"]["enum"]
        self.assertEqual(resolution, v1["properties"]["slots"]["items"]["properties"]["resolution"]["enum"] + ["principal_held"])
        resolution.remove("principal_held")
        self.assertEqual(v1["properties"]["slots"], v2_slots)
        self.assertEqual(v1["required"], v2["required"])
        d1, d2 = v1["properties"]["disambiguation"]["properties"], v2["properties"]["disambiguation"]["properties"]
        self.assertEqual(set(d1) - set(d2), {"matcher_ref", "expected_direction"})
        self.assertEqual(set(d2) - set(d1), {"party_matcher", "answer_words", "display_template_fallback"})  # AMB-03: the two optional additions since
        self.assertEqual(v1["properties"]["disambiguation"]["required"], v2["properties"]["disambiguation"]["required"])

    def test_the_party_matcher_has_its_file_and_values_from_the_pack_not_a_list(self):
        m = SCHEMAS["intent-node.v2.json"]["properties"]["disambiguation"]["properties"]["party_matcher"]
        self.assertEqual(m["required"], ["matcher_ref"])
        v1ref = SCHEMAS["intent-node.v1.json"]["properties"]["disambiguation"]["properties"]["matcher_ref"]
        self.assertEqual({k: v for k, v in m["properties"]["matcher_ref"].items() if k != "description"}, {k: v for k, v in v1ref.items() if k != "description"})
        ev = m["properties"]["expected_values"]
        self.assertNotIn("enum", json.dumps(ev))
        self.assertEqual(re.compile(ev["additionalProperties"]["pattern"]).match("OUTGOING") is not None, True)


class Fixtures(unittest.TestCase):
    def test_valid_fixtures_validate_and_invalid_ones_fail_for_the_named_keyword(self):
        from validate import keywords  # noqa: E402
        for name in NEW:
            valid = sorted((FIXTURES / "valid" / name).glob("*.json"))
            self.assertTrue(valid, name)
            for f in valid:
                with self.subTest(valid=f"{name}/{f.name}"):
                    definition = f.stem.split("__", 1)[0] if "__" in f.stem else None
                    self.assertEqual(errs(name, json.loads(f.read_text()), definition), [])
            folder = FIXTURES / "invalid" / name
            expectations = json.loads((folder / "expectations.json").read_text())
            self.assertEqual({p.name for p in folder.glob("*.json")} - {"expectations.json"}, set(expectations))
            for fname, keyword in expectations.items():
                with self.subTest(invalid=f"{name}/{fname}"):
                    definition = fname.split("__", 1)[0] if "__" in fname else None
                    found = {k for e in errs(name, json.loads((folder / fname).read_text()), definition) for k in keywords(e)}
                    self.assertIn(keyword, found)


if __name__ == "__main__":
    unittest.main()
