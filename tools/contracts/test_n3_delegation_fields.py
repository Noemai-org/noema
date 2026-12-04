"""Checks for the N3 delegation members (CON-09; plan v1.35 N3, OD-P-151, A828.1, A828.3; REQ-AUD-004, INV-12, AGENT-15). All values are SYNTHETIC.

Three optional members, `actor_kind`, `delegation_ref` and `assurance`, are declared in place (additive, no new major) on four carriers: `decision-record.v2`, `decision-grant.v1`, `confirmation-event.v1`
and the sealed `principal` of `intent-object.v3`. Absent is the only way to say "unspecified": a JSON `null` in a hashed or signed document changes its canonical form, so `null` is refused, and a document
that omits the members validates and hashes exactly as before. Nothing sets a member in the POC (POC-FR-16), so no behaviour is attached and no existing fixture changes.
"""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
MEMBERS = ("actor_kind", "delegation_ref", "assurance")
GOOD = {"actor_kind": "HUMAN", "delegation_ref": "dlg_01HZZZZZZZZZZZZZZZZZZZZZZZ", "assurance": "STEP_UP"}
# carrier name -> (valid fixture folder and file, where the members sit in the document)
CARRIERS = {
    "decision-record.v2": ("decision-record.v2/allow.json", ()),
    "decision-grant": ("decision-grant/sot_example.json", ()),
    "confirmation-event": ("confirmation-event/accept.json", ()),
    "intent-object.v3": ("intent-object.v3/sot_example.json", ("principal",)),
}


def load(rel: str) -> dict:
    return json.loads((FIXTURES / "valid" / rel).read_text(encoding="utf-8"))


def holder(doc: dict, path: tuple) -> dict:
    for key in path:
        doc = doc[key]
    return doc


def errors(carrier: str, doc: dict) -> list:
    return list(validator_for(carrier, SCHEMAS, REGISTRY).iter_errors(doc))


class Enums(unittest.TestCase):
    """A828.1: `assurance` is a closed enum of three; `actor_kind` is a closed enum (OD-P-151)."""

    def test_assurance_is_exactly_three_values(self):
        self.assertEqual(SCHEMAS["enums.v1.json"]["$defs"]["Assurance"]["enum"], ["UNSPECIFIED", "SESSION", "STEP_UP"])

    def test_actor_kind_is_exactly_three_values(self):
        self.assertEqual(SCHEMAS["enums.v1.json"]["$defs"]["ActorKind"]["enum"], ["HUMAN", "SERVICE", "AGENT"])

    def test_a_delegation_id_is_dlg_then_the_id_body_of_every_other_id(self):
        self.assertEqual(SCHEMAS["common.v1.json"]["$defs"]["DelegationId"], {"type": "string", "pattern": "^dlg_[0-9A-Za-z]{2,32}$"})


class Carriers(unittest.TestCase):
    """A828.3: each carrier declares the three members, none required, none nullable."""

    def test_every_carrier_declares_the_three_members_and_requires_none(self):
        for carrier, (rel, path) in CARRIERS.items():
            with self.subTest(carrier=carrier):
                schema = SCHEMAS[carrier + ".json"] if carrier.endswith(".v2") or carrier.endswith(".v3") else SCHEMAS[carrier + ".v1.json"]
                node = schema
                for key in path:
                    node = node["properties"][key]
                for member in MEMBERS:
                    self.assertIn(member, node["properties"])
                    self.assertNotIn(member, node["required"])

    def test_the_base_fixture_without_the_members_still_validates(self):
        for carrier, (rel, path) in CARRIERS.items():
            with self.subTest(carrier=carrier):
                self.assertEqual(errors(carrier, load(rel)), [])

    def test_the_three_members_together_validate(self):
        for carrier, (rel, path) in CARRIERS.items():
            with self.subTest(carrier=carrier):
                doc = load(rel)
                holder(doc, path).update(GOOD)
                self.assertEqual(errors(carrier, doc), [])

    def test_each_member_alone_validates(self):
        for carrier, (rel, path) in CARRIERS.items():
            for member in MEMBERS:
                with self.subTest(carrier=carrier, member=member):
                    doc = load(rel)
                    holder(doc, path)[member] = GOOD[member]
                    self.assertEqual(errors(carrier, doc), [])

    def test_a_json_null_is_refused_on_every_member(self):
        for carrier, (rel, path) in CARRIERS.items():
            for member in MEMBERS:
                with self.subTest(carrier=carrier, member=member):
                    doc = load(rel)
                    holder(doc, path)[member] = None
                    self.assertNotEqual(errors(carrier, doc), [])

    def test_a_value_outside_the_lists_is_refused(self):
        bad = {"actor_kind": "ROBOT", "delegation_ref": "grt_01HZZZZZZZZZZZZZZZZZZZZZZZ", "assurance": "MFA"}
        for carrier, (rel, path) in CARRIERS.items():
            for member, value in bad.items():
                with self.subTest(carrier=carrier, member=member):
                    doc = load(rel)
                    holder(doc, path)[member] = value
                    self.assertNotEqual(errors(carrier, doc), [])

    def test_a_lower_case_or_empty_value_is_refused(self):
        for value in ("human", "", "Human"):
            with self.subTest(value=value):
                doc = load(CARRIERS["decision-grant"][0])
                doc["actor_kind"] = value
                self.assertNotEqual(errors("decision-grant", doc), [])


class NothingElseMoved(unittest.TestCase):
    """No existing document changes: the carriers keep their required lists and closed shape."""

    def test_the_required_lists_are_unchanged(self):
        for name, expected in (("decision-grant.v1.json", 21), ("confirmation-event.v1.json", 9)):
            self.assertEqual(len(SCHEMAS[name]["required"]), expected, name)
        for name in ("decision-record.v2.json", "decision-grant.v1.json", "confirmation-event.v1.json"):
            self.assertIs(SCHEMAS[name]["additionalProperties"], False, name)

    def test_the_principal_stays_closed(self):
        self.assertIs(SCHEMAS["intent-object.v3.json"]["properties"]["principal"]["additionalProperties"], False)
        self.assertEqual(SCHEMAS["intent-object.v3.json"]["properties"]["principal"]["required"], ["principal_id", "principal_type", "authn_ref", "asserted_by"])

    def test_the_valid_fixtures_carry_each_member_on_every_carrier(self):
        for carrier, (rel, path) in CARRIERS.items():
            folder = FIXTURES / "valid" / rel.split("/")[0]
            seen = set()
            for f in folder.glob("*.json"):
                seen |= set(holder(json.loads(f.read_text(encoding="utf-8")), path)) & set(MEMBERS)
            with self.subTest(carrier=carrier):
                self.assertEqual(seen, set(MEMBERS))


if __name__ == "__main__":
    unittest.main()
