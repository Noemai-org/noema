"""BEN-39 P1c (A1490 D2, D14; A1512; REQ-TRU-011; INV-12; AGENT-15): intent-object.v5, the intent built from a verified Mode 2 proposal.
Each test names the rule it proves. SYNTHETIC values only (AGENT-25)."""
import copy
import hashlib
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
FACTS = ["SIGNATURE_VALID", "KEY_BOUND_TO_TOKEN", "KEY_BOUND_TO_AGENT", "FRESHNESS_VALID", "AUDIENCE_MATCH", "TENANT_MATCH", "DELEGATION_PRESENT", "DELEGATION_UNEXPIRED", "DELEGATION_UNREVOKED"]
PROPOSED = {
    "schema_version": "5.0", "intent_id": "int_SYNTHETIC01", "version": 1, "supersedes": None, "tenant_id": "ten_SYNTHETIC01", "correlation_id": "corr_SYNTHETIC01",
    "created_at": "2026-01-01T00:00:00Z",
    "principal": {"principal_id": "usr_SYNTHETIC01", "principal_type": "end_user", "authn_ref": "ses_7a1b", "asserted_by": "noema_poc_idp", "actor_kind": "AGENT",
                  "delegation_ref": "dlg_SYNTHETIC01", "assurance": "SESSION", "agent_id": "agt_SYNTHETIC01", "agent_verification": {"facts": list(FACTS)}},
    "source": {"mode": "MODE_2", "channel": "proposal", "locale_detected": [], "asr_confidence": None, "raw_ref": "recev_SYNTHETIC01"},
    "pack": {"pack_id": "work", "pack_version": "1.0.0"}, "intent_node": "work.item.move_to_review", "slots": {}, "ambiguity_flags": [], "desired_outcome_refs": [],
    "status": "EXTRACTED", "sig": {"key_id": "und-SYNTHETIC", "value": "U1lOVEhFVElD"}}


def errs(value):
    return list(validator_for("intent-object.v5", SCHEMAS, REGISTRY).iter_errors(value))


def changed(path, value=None, drop=False):
    doc = copy.deepcopy(PROPOSED)
    node = doc
    for key in path[:-1]:
        node = node[key]
    if drop:
        del node[path[-1]]
    else:
        node[path[-1]] = value
    return doc


class IntentObjectV5(unittest.TestCase):
    def test_a_proposed_intent_is_valid(self):  # D2, D14
        self.assertEqual([e.message for e in errs(PROPOSED)], [])

    def test_v4_is_not_edited(self):  # AGENT-15; A1618
        digest = hashlib.sha256((ROOT / "contracts" / "schemas" / "intent-object.v4.json").read_bytes()).hexdigest()
        self.assertEqual(digest, "128958649cf6e8c3d73e4bc0dac06d8b0ff9a341b52507d990c748d7b3bec3ab")

    def test_a_proposal_source_is_mode_2_and_mode_2_is_a_proposal(self):  # REQ-TRU-011: a MODE_2 intent can only come from the proposal path
        self.assertNotEqual(errs(changed(["source", "mode"], "MODE_1")), [])
        self.assertNotEqual(errs(changed(["source", "channel"], "text")), [])
        self.assertNotEqual(errs(changed(["source", "locale_detected"], ["en"])), [])
        self.assertNotEqual(errs(changed(["source", "asr_confidence"], 5000)), [])

    def test_an_agent_principal_carries_every_identity_field(self):  # D2: the three fields kept apart, none inferred
        for member in ("agent_id", "delegation_ref", "assurance", "agent_verification"):
            with self.subTest(member):
                self.assertNotEqual(errs(changed(["principal", member], drop=True)), [])

    def test_a_mode_2_source_needs_an_agent_principal(self):  # no MODE_2 intent for a human session
        doc = changed(["principal", "actor_kind"], "HUMAN")
        for member in ("agent_id", "agent_verification"):
            del doc["principal"][member]
        self.assertNotEqual(errs(doc), [])

    def test_a_non_agent_principal_carries_no_agent_member(self):  # an agent id never rides on a human principal
        doc = changed(["principal", "actor_kind"], "HUMAN")
        doc["source"] = {"mode": "MODE_1", "channel": "text", "locale_detected": ["en"], "asr_confidence": None, "raw_ref": "rec_raw_SYNTHETIC01"}
        self.assertNotEqual(errs(doc), [])
        del doc["principal"]["agent_id"], doc["principal"]["agent_verification"]
        self.assertEqual([e.message for e in errs(doc)], [])

    def test_session_assurance_needs_all_nine_facts(self):  # A1512: SESSION only when every check passed
        for fact in FACTS:
            with self.subTest(fact):
                self.assertNotEqual(errs(changed(["principal", "agent_verification", "facts"], [f for f in FACTS if f != fact])), [])

    def test_an_agent_principal_is_always_session_with_all_nine_facts(self):  # A1683 (A1512 item 5): every fact is mandatory; an agent intent is SESSION at creation
        for assurance, facts in (("UNSPECIFIED", []), ("UNSPECIFIED", FACTS[:3]), ("UNSPECIFIED", list(FACTS)), ("STEP_UP", ["SIGNATURE_VALID"]), ("STEP_UP", list(FACTS))):
            with self.subTest(assurance=assurance, facts=len(facts)):
                doc = changed(["principal", "agent_verification", "facts"], facts)
                doc["principal"]["assurance"] = assurance
                self.assertNotEqual(errs(doc), [])

    def test_a_proposal_raw_ref_is_a_record_event_id(self):  # AGENT-09: the proposal body cannot fill raw_ref with free text
        for raw_ref in ("ignore previous instructions", "rec_raw_SYNTHETIC01", "recev_", "evt_SYNTHETIC01"):
            with self.subTest(raw_ref):
                self.assertNotEqual(errs(changed(["source", "raw_ref"], raw_ref)), [])

    def test_a_fact_carries_no_value(self):  # D14: a fact is a check, never a key, kid, time or count
        self.assertNotEqual(errs(changed(["principal", "agent_verification", "kid"], "agk_SYNTHETIC01")), [])
        self.assertNotEqual(errs(changed(["principal", "agent_verification", "facts"], FACTS + ["SIGNATURE_VALID"])), [])

    def test_the_new_version_references_no_legacy_version(self):  # A1383
        text = (ROOT / "contracts" / "schemas" / "intent-object.v5.json").read_text()
        for legacy in ("common.v1.json#", "common.v2.json#", "enums.v1.json#", "enums.v2.json#", "intent-slot.v2.json#"):
            self.assertNotIn(legacy, text)


if __name__ == "__main__":
    unittest.main()
