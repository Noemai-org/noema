"""CON-10, rulings A889 and A909 (AGENT-15; OD-P-151, OD-P-164 closed): enums.v2 gains ActorKind and Assurance exactly as noema#1163 wrote them; common.v2 gains DelegationId and SlotKey;
decision-record.v3 is decision-record.v2 plus optional members (actor_kind, delegation_ref, assurance, effect_state, finality, slot_key, slot_epoch, connector_tier, approval_packet_hash)
under its own signing domain label. Nothing is edited in place: the old bytes are pinned. SYNTHETIC fixtures only (AGENT-25)."""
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
PINNED = {
    "common.v1.json": "f71ddaa3d2b1801b115f95f22ea7f41ba21449ca4f0821683a5f098105ea3f88",
    "decision-record.v2.json": "9f564505fc0636494bf5c93650f74994d4411baf2deb68e65ef080cf0baf3209",  # was 7cc2e53b... (A2285: minor 2.1, enums.v5) and efc51ee3... before it: the reason list of enums.v6 (A2315); test_a2315_enums_v6.py holds the change to that
}
# The text noema#1163 wrote for the two lists (A889: "exactly as noema#1163 wrote them").
ACTOR_KIND_DESCRIPTION = ("N3 (CON-09, OD-P-151): what kind of actor stands behind a principal. An optional member; absent means unspecified and is never read as HUMAN. "
                          "Nothing sets it before Mode 2 (POC-FR-16).")
ASSURANCE_DESCRIPTION = ("N3 (CON-09, A828.1): how strongly the actor was authenticated for this act. A closed enum, not an object; set only by the approval-evidence verification of N2 (TRU-15). "
                         "Absent means unspecified.")
NEW_MEMBERS = ["actor_kind", "delegation_ref", "assurance", "effect_state", "finality", "slot_key", "slot_epoch", "connector_tier", "approval_packet_hash", "evidence_finding_ref"]


def errs(name, doc, definition=None):
    return list(validator_for(name, SCHEMAS, REGISTRY, definition).iter_errors(doc))


def v3(**over):
    doc = json.loads((FIXTURES / "valid" / "decision-record.v2" / "allow.json").read_text())
    doc["schema_version"] = "3.0"
    doc.update(over)
    return doc


class OldVersionsAreUntouched(unittest.TestCase):
    def test_bytes(self):
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256((SCHEMA_DIR / name).read_bytes()).hexdigest(), digest)


class EnumsV2DelegationLists(unittest.TestCase):
    def test_actor_kind_and_assurance_are_the_lists_of_1163(self):
        d = SCHEMAS["enums.v2.json"]["$defs"]
        self.assertEqual(d["ActorKind"], {"description": ACTOR_KIND_DESCRIPTION, "type": "string", "enum": ["HUMAN", "SERVICE", "AGENT"]})
        self.assertEqual(d["Assurance"], {"description": ASSURANCE_DESCRIPTION, "type": "string", "enum": ["UNSPECIFIED", "SESSION", "STEP_UP"]})

    def test_a_value_outside_either_list_is_refused(self):
        for name, bad in (("ActorKind", "ROBOT"), ("ActorKind", "human"), ("Assurance", "MFA"), ("Assurance", None), ("ActorKind", None)):
            with self.subTest(name=name, bad=bad):
                self.assertTrue(errs("enums.v2", bad, name))
        for name, ok in (("ActorKind", "AGENT"), ("Assurance", "STEP_UP")):
            self.assertEqual(errs("enums.v2", ok, name), [])


class CommonV2(unittest.TestCase):
    def test_it_is_common_v1_plus_exactly_two_definitions(self):
        v1, v2 = SCHEMAS["common.v1.json"]["$defs"], SCHEMAS["common.v2.json"]["$defs"]
        for name, definition in v1.items():
            with self.subTest(name):
                self.assertEqual(v2[name], definition)
        self.assertEqual(sorted(set(v2) - set(v1)), ["DelegationId", "SlotKey"])
        self.assertEqual(v2["DelegationId"]["pattern"], "^dlg_[0-9A-Za-z]{2,32}$")
        self.assertEqual(v2["SlotKey"]["pattern"], "^[A-Za-z0-9_.:|-]{1,200}$")

    def test_delegation_id(self):
        for ok in ("dlg_ab", "dlg_01HZZZZZZZZZZZZZZZZZZZZZZZ", "dlg_" + "a" * 32):
            self.assertEqual(errs("common.v2", ok, "DelegationId"), [], ok)
        for bad in ("dlg_a", "dlg_" + "a" * 33, "DLG_ab", "dlg_a_b", "dlg_ab\n", "", 7, None):
            self.assertTrue(errs("common.v2", bad, "DelegationId"), repr(bad))

    def test_slot_key_is_the_character_set_of_the_connector_contract_and_of_0049(self):
        for ok in ("a", "ORIG:tx-123|v1", "a" * 200, "A.b_c:d|e-f"):
            self.assertEqual(errs("common.v2", ok, "SlotKey"), [], ok)
        for bad in ("", "a" * 201, "a b", "a/b", "a\n", "é", 7, None):
            self.assertTrue(errs("common.v2", bad, "SlotKey"), repr(bad))


class DecisionRecordV3(unittest.TestCase):
    def test_it_is_v2_plus_the_ten_optional_members_and_nothing_required(self):
        p2 = SCHEMAS["decision-record.v2.json"]["properties"]
        s3 = SCHEMAS["decision-record.v3.json"]
        p3 = s3["properties"]
        for name, definition in p2.items():
            if name != "schema_version":
                with self.subTest(name):
                    self.assertEqual(p3[name], definition)
        self.assertEqual(sorted(set(p3) - set(p2)), sorted(NEW_MEMBERS))
        self.assertEqual(s3["required"], SCHEMAS["decision-record.v2.json"]["required"])
        self.assertIs(s3["additionalProperties"], False)
        self.assertEqual(s3["allOf"], SCHEMAS["decision-record.v2.json"]["allOf"])

    def test_a_v3_record_names_its_own_signing_domain_label_in_the_form_of_v2(self):
        d3, d2 = SCHEMAS["decision-record.v3.json"]["description"], SCHEMAS["decision-record.v2.json"]["description"]
        self.assertIn("noema/decision-record/v3", d3)
        self.assertNotIn("noema/decision-record/v2", d3.replace("noema/decision-record/v2 label", ""))
        self.assertIn("one 0x00 byte", d3)
        self.assertIn("RFC 8785", d3)
        self.assertIn("noema/decision-record/v2", d2)

    def test_the_version_is_major_3_and_a_v2_record_is_not_a_v3_record(self):
        self.assertEqual(errs("decision-record.v3", v3()), [])
        self.assertTrue(errs("decision-record.v3", v3(schema_version="2.0")))
        v2doc = json.loads((FIXTURES / "valid" / "decision-record.v2" / "allow.json").read_text())
        self.assertTrue(errs("decision-record.v3", v2doc))
        self.assertTrue(errs("decision-record.v2", v3()))

    def test_every_valid_v2_fixture_is_a_valid_v3_record_once_its_version_says_3(self):
        files = sorted((FIXTURES / "valid" / "decision-record.v2").glob("*.json"))
        self.assertTrue(files)
        for f in files:
            doc = json.loads(f.read_text())
            doc["schema_version"] = "3.0"
            with self.subTest(f.name):
                self.assertEqual(errs("decision-record.v3", doc), [])

    def test_all_ten_members_together_are_valid(self):
        doc = v3(actor_kind="HUMAN", delegation_ref="dlg_01HZZZZZZZZZZZZZZZZZZZZZZZ", assurance="STEP_UP", effect_state="EFFECT_ABSENT_CONFIRMED", finality="REVOCABLE_WITHIN",
                 slot_key="ORIG:tx-123", slot_epoch=1, connector_tier="B", approval_packet_hash="sha256:" + "ab" * 32, evidence_finding_ref="FIND:tx-123|v1")
        self.assertEqual(errs("decision-record.v3", doc), [])

    def test_each_member_alone_is_valid_and_each_bad_value_is_refused(self):
        good = {"actor_kind": "SERVICE", "delegation_ref": "dlg_ab", "assurance": "SESSION", "effect_state": "CONTRADICTORY", "finality": "IRREVOCABLE", "slot_key": "k",
                "slot_epoch": 3, "connector_tier": "C", "approval_packet_hash": "sha256:" + "0" * 64, "evidence_finding_ref": "f"}
        bad = {"actor_kind": "ROBOT", "delegation_ref": "dlg_a", "assurance": "MFA", "effect_state": "DONE", "finality": "FINAL", "slot_key": "a b", "slot_epoch": 0,
               "connector_tier": "D", "approval_packet_hash": "sha256:xyz", "evidence_finding_ref": "a b"}
        self.assertEqual(sorted(good), sorted(NEW_MEMBERS))
        for name in NEW_MEMBERS:
            with self.subTest(name):
                self.assertEqual(errs("decision-record.v3", v3(**{name: good[name]})), [])
                self.assertTrue(errs("decision-record.v3", v3(**{name: bad[name]})))
                self.assertTrue(errs("decision-record.v3", v3(**{name: None})), "null is not allowed")

    def test_the_slot_epoch_is_an_integer_of_at_least_one_as_in_0049(self):
        for bad in (0, -1, 1.5, "1", True):
            self.assertTrue(errs("decision-record.v3", v3(slot_epoch=bad)), repr(bad))

    def test_the_evidence_finding_ref_is_one_to_two_hundred_characters_of_the_slot_key_set(self):
        """A921: the releasing decision's `evidence_finding_ref` must equal the finding ID stored with a release (effect_slot_finding.finding_id is 1 to 200 characters)."""
        for ok in ("f", "FIND:tx-123|v1", "a" * 200):
            self.assertEqual(errs("decision-record.v3", v3(evidence_finding_ref=ok)), [], ok)
        for bad in ("", "a" * 201, "a b", "a\n", "é", 7, None):
            self.assertTrue(errs("decision-record.v3", v3(evidence_finding_ref=bad)), repr(bad))

    def test_the_old_nine_member_fixture_stays_valid_without_the_new_member(self):
        self.assertNotIn("evidence_finding_ref", SCHEMAS["decision-record.v3.json"]["required"])
        self.assertEqual(errs("decision-record.v3", v3(actor_kind="HUMAN")), [])

    def test_an_unknown_member_is_refused(self):
        self.assertTrue(errs("decision-record.v3", v3(slot_owner="x")))

    def test_the_fixtures_are_valid_and_the_invalid_ones_fail_for_the_named_keyword(self):
        for f in sorted((FIXTURES / "valid" / "decision-record.v3").glob("*.json")):
            self.assertEqual(errs("decision-record.v3", json.loads(f.read_text())), [], f.name)
        folder = FIXTURES / "invalid" / "decision-record.v3"
        expectations = json.loads((folder / "expectations.json").read_text())
        self.assertEqual({p.name for p in folder.glob("*.json")} - {"expectations.json"}, set(expectations))
        for name in expectations:
            self.assertTrue(errs("decision-record.v3", json.loads((folder / name).read_text())), name)


if __name__ == "__main__":
    unittest.main()
