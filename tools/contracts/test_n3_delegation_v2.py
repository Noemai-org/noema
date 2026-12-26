"""CON-09, ruling A889 (AGENT-15; OD-P-151; plan v1.35 N3): the delegation members and the slot members arrive as new versions, and nothing is edited in place.

decision-grant.v2 is decision-grant.v1 plus six optional members (actor_kind, delegation_ref, assurance, slot_key, slot_epoch, approval_packet_hash); confirmation-event.v2 is v1 plus the three
delegation members; intent-object.v4 is intent-object.v3 plus the three delegation members on the sealed principal. A signed version names its own signing domain label in the form of the version
before it. SYNTHETIC fixtures only (AGENT-25)."""
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from ruled_additions import before_a2315  # noqa: E402
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"
PINNED = {
    "common.v1.json": "f71ddaa3d2b1801b115f95f22ea7f41ba21449ca4f0821683a5f098105ea3f88",
    "enums.v1.json": "e386e519961c9239d36cf43148d1a5a3c1192be5990af9243a087691663df03f",
    "decision-grant.v1.json": "02e2723411a99bd8a0aacb16f7ef317abeeeb861849b6509aa4ec61a0fe4cd56",
    "confirmation-event.v1.json": "5516b23e8ad1a465b0d09c13a46320ab45ef682c07a2c9be6419e0afdd047cc7",
    "intent-object.v3.json": "f308103acb74e205dae802a48388359ea0241752cab287097fa13563e658d6bf",
}
DELEGATION = ["actor_kind", "delegation_ref", "assurance"]
SLOT = ["slot_key", "slot_epoch", "approval_packet_hash"]
GOOD = {"actor_kind": "AGENT", "delegation_ref": "dlg_01HZZZZZZZZZZZZZZZZZZZZZZZ", "assurance": "STEP_UP", "slot_key": "ORIG:tx-123|v1", "slot_epoch": 1,
        "approval_packet_hash": "sha256:" + "ab" * 32}
BAD = {"actor_kind": "ROBOT", "delegation_ref": "dlg_a", "assurance": "MFA", "slot_key": "a b", "slot_epoch": 0, "approval_packet_hash": "sha256:xyz"}
# (new schema, old schema, fixture folder of the old version's base document, members added, major)
VERSIONS = (
    ("decision-grant.v2", "decision-grant.v1", "decision-grant", DELEGATION + SLOT, 2),
    ("confirmation-event.v2", "confirmation-event.v1", "confirmation-event", DELEGATION, 2),
)


def errs(name, doc, definition=None):
    return list(validator_for(name, SCHEMAS, REGISTRY, definition).iter_errors(doc))


def load(kind, folder, name):
    return json.loads((FIXTURES / kind / folder / name).read_text(encoding="utf-8"))


class OldVersionsAreUntouched(unittest.TestCase):
    def test_bytes(self):
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256(before_a2315(name, (SCHEMA_DIR / name).read_bytes())).hexdigest(), digest)

    def test_the_old_versions_do_not_declare_the_members(self):
        for name in ("decision-grant.v1.json", "confirmation-event.v1.json"):
            with self.subTest(name):
                self.assertFalse(set(DELEGATION + SLOT) & set(SCHEMAS[name]["properties"]))
        self.assertFalse(set(DELEGATION) & set(SCHEMAS["intent-object.v3.json"]["properties"]["principal"]["properties"]))


class TheNewVersionsAreTheOldPlusOptionalMembers(unittest.TestCase):
    def test_properties_required_and_closed_shape(self):
        for new, old, _, added, _ in VERSIONS:
            with self.subTest(new):
                s_new, s_old = SCHEMAS[new + ".json"], SCHEMAS[old + ".json"]
                for name, definition in s_old["properties"].items():
                    if name != "schema_version":
                        self.assertEqual(s_new["properties"][name], definition, name)
                self.assertEqual(sorted(set(s_new["properties"]) - set(s_old["properties"])), sorted(added))
                self.assertEqual(s_new["required"], s_old["required"])
                self.assertIs(s_new["additionalProperties"], False)

    def test_the_members_point_at_enums_v2_and_common_v2(self):
        base = "https://contracts.noema.invalid/"
        want = {"actor_kind": base + "enums.v2.json#/$defs/ActorKind", "assurance": base + "enums.v2.json#/$defs/Assurance",
                "delegation_ref": base + "common.v2.json#/$defs/DelegationId", "slot_key": base + "common.v2.json#/$defs/SlotKey",
                "approval_packet_hash": base + "common.v1.json#/$defs/Hash"}
        for new in ("decision-grant.v2", "confirmation-event.v2"):
            props = SCHEMAS[new + ".json"]["properties"]
            for member, ref in want.items():
                if member in props:
                    with self.subTest(new=new, member=member):
                        self.assertEqual(props[member], {"$ref": ref})
        self.assertEqual(SCHEMAS["decision-grant.v2.json"]["properties"]["slot_epoch"]["minimum"], 1)
        self.assertEqual(SCHEMAS["decision-grant.v2.json"]["properties"]["slot_epoch"]["type"], "integer")

    def test_intent_object_v4_is_v3_with_the_three_members_on_the_sealed_principal(self):
        s3, s4 = SCHEMAS["intent-object.v3.json"], SCHEMAS["intent-object.v4.json"]
        for name, definition in s3["properties"].items():
            if name not in ("schema_version", "principal"):
                with self.subTest(name):
                    self.assertEqual(s4["properties"][name], definition)
        self.assertEqual(sorted(s4["properties"]), sorted(s3["properties"]))
        self.assertEqual(s4["required"], s3["required"])
        self.assertEqual(s4["allOf"], s3["allOf"])
        p3, p4 = s3["properties"]["principal"], s4["properties"]["principal"]
        self.assertEqual(sorted(set(p4["properties"]) - set(p3["properties"])), sorted(DELEGATION))
        for name, definition in p3["properties"].items():
            self.assertEqual(p4["properties"][name], definition)
        self.assertEqual(p4["required"], p3["required"])
        self.assertIs(p4["additionalProperties"], False)


class VersionsAndLabels(unittest.TestCase):
    def test_the_version_is_the_new_major_and_the_old_major_is_refused(self):
        for new, _, folder, _, major in VERSIONS:
            with self.subTest(new):
                doc = load("valid", new, "accept.json" if folder == "confirmation-event" else "sot_example.json")
                self.assertEqual(errs(new, doc), [])
                doc["schema_version"] = "1.0"
                self.assertTrue(errs(new, doc))
        doc = load("valid", "intent-object.v4", "sot_example.json")
        self.assertEqual(errs("intent-object.v4", doc), [])
        for major in ("1.0", "2.0", "3.0", "5.0"):
            doc["schema_version"] = major
            self.assertTrue(errs("intent-object.v4", doc), major)

    def test_a_v1_document_is_not_a_v2_document(self):
        self.assertTrue(errs("decision-grant.v2", load("valid", "decision-grant", "sot_example.json")))

    def test_a_signed_version_names_its_own_signing_domain_label_in_the_form_of_the_one_before(self):
        d = SCHEMAS["decision-grant.v2.json"]["description"]
        self.assertIn("noema/decision-grant/v2", d)
        self.assertIn("one 0x00 byte", d)
        self.assertIn("RFC 8785", d)
        d4 = SCHEMAS["intent-object.v4.json"]["description"]
        self.assertIn("noema/intent-object/v4", d4)
        self.assertIn("one 0x00 byte", d4)
        self.assertIn("RFC 8785", d4)
        self.assertNotIn("sig", SCHEMAS["confirmation-event.v2.json"]["properties"])


class Members(unittest.TestCase):
    def test_each_member_alone_is_valid_each_bad_value_and_null_are_refused(self):
        for new, _, folder, added, _ in VERSIONS:
            base = load("valid", new, "accept.json" if folder == "confirmation-event" else "sot_example.json")
            for member in added:
                with self.subTest(new=new, member=member):
                    self.assertEqual(errs(new, {**base, member: GOOD[member]}), [])
                    self.assertTrue(errs(new, {**base, member: BAD[member]}))
                    self.assertTrue(errs(new, {**base, member: None}), "null is not allowed")

    def test_the_slot_epoch_is_an_integer_of_at_least_one(self):
        base = load("valid", "decision-grant.v2", "sot_example.json")
        for bad in (0, -1, 1.5, "1", True):
            self.assertTrue(errs("decision-grant.v2", {**base, "slot_epoch": bad}), repr(bad))

    def test_the_principal_members_of_intent_object_v4(self):
        base = load("valid", "intent-object.v4", "sot_example.json")
        for member in DELEGATION:
            with self.subTest(member):
                self.assertEqual(errs("intent-object.v4", {**base, "principal": {**base["principal"], member: GOOD[member]}}), [])
                self.assertTrue(errs("intent-object.v4", {**base, "principal": {**base["principal"], member: BAD[member]}}))
                self.assertTrue(errs("intent-object.v4", {**base, "principal": {**base["principal"], member: None}}))
        self.assertTrue(errs("intent-object.v4", {**base, "principal": {**base["principal"], "slot_key": "k"}}))

    def test_a_confirmation_event_carries_no_slot_member(self):
        base = load("valid", "confirmation-event.v2", "accept.json")
        for member in SLOT:
            with self.subTest(member):
                self.assertTrue(errs("confirmation-event.v2", {**base, member: GOOD[member]}))

    def test_every_valid_old_fixture_is_valid_in_the_new_version_once_its_version_says_so(self):
        for new, old_folder, major in (("decision-grant.v2", "decision-grant", "2.0"), ("confirmation-event.v2", "confirmation-event", "2.0"), ("intent-object.v4", "intent-object.v3", "4.0")):
            files = sorted((FIXTURES / "valid" / old_folder).glob("*.json"))
            self.assertTrue(files)
            for f in files:
                doc = json.loads(f.read_text(encoding="utf-8"))
                doc["schema_version"] = major
                with self.subTest(new=new, file=f.name):
                    self.assertEqual(errs(new, doc), [])


class Fixtures(unittest.TestCase):
    def test_the_valid_fixtures_are_valid_and_the_invalid_ones_fail_for_the_named_keyword(self):
        for new in ("decision-grant.v2", "confirmation-event.v2", "intent-object.v4"):
            for f in sorted((FIXTURES / "valid" / new).glob("*.json")):
                with self.subTest(valid=new + "/" + f.name):
                    self.assertEqual(errs(new, json.loads(f.read_text(encoding="utf-8"))), [])
            folder = FIXTURES / "invalid" / new
            expectations = json.loads((folder / "expectations.json").read_text(encoding="utf-8"))
            files = sorted(p.name for p in folder.glob("*.json") if p.name != "expectations.json")
            self.assertEqual(files, sorted(expectations))
            for name, keyword in expectations.items():
                with self.subTest(invalid=new + "/" + name):
                    found = {e.validator for e in errs(new, json.loads((folder / name).read_text(encoding="utf-8")))}
                    self.assertIn(keyword, found)

    def test_each_new_member_is_carried_by_a_valid_fixture_of_every_carrier(self):
        for new, members in (("decision-grant.v2", DELEGATION + SLOT), ("confirmation-event.v2", DELEGATION)):
            seen = set()
            for f in (FIXTURES / "valid" / new).glob("*.json"):
                seen |= set(json.loads(f.read_text(encoding="utf-8")))
            self.assertTrue(set(members) <= seen, new)
        seen = set()
        for f in (FIXTURES / "valid" / "intent-object.v4").glob("*.json"):
            seen |= set(json.loads(f.read_text(encoding="utf-8"))["principal"])
        self.assertTrue(set(DELEGATION) <= seen)


if __name__ == "__main__":
    unittest.main()
