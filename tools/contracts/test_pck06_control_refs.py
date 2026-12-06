"""PCK-06 (N9, A863 to A877, plan v1.35; SoT AGENTS section 10; AGENT-15): policy-rule.v2 gives a policy rule an optional `control_refs` list of opaque strings, and
pack.v2 is pack.v1 with policy rules at policy-rule.v2. A control reference is a tag, never a compliance claim: no validation against any external standard.
SYNTHETIC fixtures only (AGENT-25)."""
import copy
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"
PINNED = {  # AGENT-15: the previous versions are never edited
    "pack.v1.json": "37b63ea67d7748df5681651e83f307e0911268df9b78e36fae6f38f2a6e2e189",
    "policy-rule.v1.json": "2f8c3e6085a6dacf23df4d04c4faee9531223e8cb845f48ff9c2f824b6504e5b",
}


def errs(name, doc):
    return list(validator_for(name, SCHEMAS, REGISTRY).iter_errors(doc))


def migrate_disambiguation(disambiguation):
    """A905: the one mechanical migration of a v1 intent node. `matcher_ref` moves under `party_matcher`; `expected_direction` becomes `expected_values: {direction: <value>}`
    (the pack attribute `direction`; the mapping is a default, named in the pull request for the Architect)."""
    if not isinstance(disambiguation, dict):
        return
    ref = disambiguation.pop("matcher_ref", None)
    direction = disambiguation.pop("expected_direction", None)
    if ref is not None:
        matcher = {"matcher_ref": ref}
        if direction is not None:
            matcher["expected_values"] = {"direction": direction}
        disambiguation["party_matcher"] = matcher


def migrate_pack(doc):
    """The migrations of a v1 pack: the version, each node's disambiguation (A905) and each v2 read name wrapped as `{name, comparison: EQUALS_GRANT}` (A922)."""
    doc = copy.deepcopy(doc)
    doc["schema_version"] = "2.0"
    for node in doc.get("intent_nodes", []):
        migrate_disambiguation(node.get("disambiguation"))
    for capability in doc.get("capabilities", []):
        reads = capability.get("revalidation_reads")
        if isinstance(reads, list):
            capability["revalidation_reads"] = [{"name": r, "comparison": "EQUALS_GRANT"} if isinstance(r, str) else r for r in reads]
    return doc


def load(rel):
    return json.loads((FIXTURES / rel).read_text(encoding="utf-8"))


class PreviousVersionsAreUntouched(unittest.TestCase):
    def test_bytes(self):
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256((SCHEMA_DIR / name).read_bytes()).hexdigest(), digest)


class PolicyRuleV2(unittest.TestCase):
    def test_every_v1_rule_is_a_valid_v2_rule(self):
        for f in sorted((FIXTURES / "valid" / "policy-rule").glob("*.json")):
            with self.subTest(f.name):
                self.assertEqual(errs("policy-rule.v2", json.loads(f.read_text())), [])

    def test_v1_refuses_control_refs(self):
        self.assertNotEqual(errs("policy-rule.v1", load("valid/policy-rule.v2/with_control_refs.json")), [])

    def test_control_refs_are_optional_opaque_strings_with_bounds(self):
        refs = SCHEMAS["policy-rule.v2.json"]["properties"]["control_refs"]
        self.assertEqual((refs["minItems"], refs["maxItems"], refs["uniqueItems"]), (1, 16, True))
        self.assertEqual((refs["items"]["minLength"], refs["items"]["maxLength"]), (1, 120))
        self.assertNotIn("control_refs", SCHEMAS["policy-rule.v2.json"]["required"])

    def test_the_description_says_a_reference_is_not_a_claim(self):  # AGENTS section 10: never a compliance claim
        text = SCHEMAS["policy-rule.v2.json"]["properties"]["control_refs"]["description"]
        self.assertIn("reference, not a claim", text)

    def test_a_reference_that_looks_like_a_standard_is_just_a_string(self):  # no validation against any external standard
        doc = load("valid/policy-rule.v2/with_control_refs.json")
        doc["control_refs"] = ["ISO 27001 A.5.1", "SOC 2 CC6.1", "anything at all"]
        self.assertEqual(errs("policy-rule.v2", doc), [])


class PackV2(unittest.TestCase):
    def test_every_v1_pack_is_a_valid_v2_pack_at_version_two_once_its_read_names_are_wrapped(self):
        """A922: pack.v2 reads capabilities at capability-descriptor.v3, whose `revalidation_reads` entries are `{name, comparison}`; the one mechanical migration of a v1 pack is to wrap each
        v2 read name as `{name, comparison: EQUALS_GRANT}` (the migration #1162 states); A905 adds the move of each node's `matcher_ref` and `expected_direction` under `party_matcher`. Nothing else changes."""
        for f in sorted((FIXTURES / "valid" / "pack").glob("*.json")):
            doc = migrate_pack(json.loads(f.read_text()))
            with self.subTest(f.name):
                self.assertEqual(errs("pack.v2", doc), [])

    def test_v1_refuses_control_refs_and_v2_refuses_a_v1_document(self):
        doc = load("valid/pack.v2/with_control_refs.json")
        self.assertNotEqual(errs("pack.v1", doc), [])
        v1 = copy.deepcopy(doc)
        v1["schema_version"] = "1.0"
        self.assertNotEqual(errs("pack.v2", v1), [])

    def test_the_pack_reads_its_rules_at_policy_rule_v2(self):
        rules = SCHEMAS["pack.v2.json"]["properties"]["policy"]["properties"]["rules"]["items"]
        self.assertEqual(rules, {"$ref": "https://contracts.noema.invalid/policy-rule.v2.json"})

    def test_the_pack_reads_its_intent_nodes_at_intent_node_v2(self):  # A905
        items = SCHEMAS["pack.v2.json"]["properties"]["intent_nodes"]["items"]
        self.assertEqual(items, {"$ref": "https://contracts.noema.invalid/intent-node.v2.json"})

    def test_a_v1_node_with_matcher_ref_and_expected_direction_migrates_to_party_matcher(self):  # A905
        doc = load("valid/pack/with_matcher_and_expected_direction.json")
        self.assertEqual(errs("pack.v1", doc), [])
        self.assertNotEqual(errs("pack.v2", {**doc, "schema_version": "2.0"}), [])
        migrated = migrate_pack(doc)
        party = migrated["intent_nodes"][0]["disambiguation"]["party_matcher"]
        self.assertEqual(party, {"matcher_ref": "fintech/lexicons/recipient_matcher.json", "expected_values": {"direction": "OUTGOING"}})
        self.assertEqual(errs("pack.v2", migrated), [])


if __name__ == "__main__":
    unittest.main()
