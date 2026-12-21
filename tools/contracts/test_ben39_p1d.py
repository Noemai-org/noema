"""BEN-39 P1d (A1490 D3, D7, D13, D14; OD-P-228, A1507, A1518; A1089; REQ-AUD-001; AGENT-15): record-event.v6, the Mode 2 event types.
Each test names the rule it proves. SYNTHETIC values only (AGENT-25)."""
import copy
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"
V5_SHA256 = "c010e4dffc529b0412cee7ec3b862dce3488d095b1b55d1263fed3352d473827"
NEW_TYPES = {"PROPOSAL_RECEIVED", "PROPOSAL_DEDUPLICATED", "AGENT_KEY_LIST_STATE_CHANGED"}
NEW_KINDS = {"DELEGATION_INVALID", "CREDENTIAL_REVOKED", "PROPOSAL_REPLAYED"}
NEW_DEFS = {"ProposalReceivedPayload", "ProposalDeduplicatedPayload", "AgentKeyListState", "AgentKeyListInvalidReason", "AgentKeyListStateChangedPayload"}
FACTS = ["SIGNATURE_VALID", "KEY_BOUND_TO_TOKEN", "KEY_BOUND_TO_AGENT", "FRESHNESS_VALID", "AUDIENCE_MATCH", "TENANT_MATCH", "DELEGATION_PRESENT", "DELEGATION_UNEXPIRED", "DELEGATION_UNREVOKED"]
H = "sha256:" + "ab" * 32
RECEIVED = {"proposal_id": "prp_SYNTH01", "request_id": "0f6b2c3e-1a2b-4c3d-8e9f-0a1b2c3d4e5f", "agent_id": "agt_SYNTH01", "kid": "agk_SYNTH01",
            "delegation_ref": "dlg_SYNTH01", "capability_id": "work.item.move_to_review", "target_ref": "work.item:ITEM001", "body_sha256": H, "params_sha256": H, "signature_sha256": H,
            "key_list_digest": H, "key_list_generation": 1, "assurance": "SESSION", "agent_verification": {"facts": list(FACTS)}}


def raw(name):
    return json.loads((SCHEMA_DIR / name).read_text())


def errs(defname, value):
    v = validator_for("record-event.v6", SCHEMAS, REGISTRY)
    schema = {"$ref": "https://contracts.noema.invalid/record-event.v6.json#/$defs/" + defname}
    return list(v.evolve(schema=schema).iter_errors(value))


class Ben39P1d(unittest.TestCase):
    def test_v5_is_not_edited(self):
        """AGENT-15: a new major beside v5; v5's bytes are unchanged."""
        self.assertEqual(hashlib.sha256((SCHEMA_DIR / "record-event.v5.json").read_bytes()).hexdigest(), V5_SHA256)

    def test_v6_carries_every_v5_definition_unchanged(self):
        """AGENT-15, A1062: v6 is v5 plus the Mode 2 additions; nothing else changes (common.v1 read from common.v3, which carries the same definitions)."""
        v5 = json.dumps(raw("record-event.v5.json")["$defs"]).replace("common.v1.json#", "common.v3.json#").replace("record-event.v5.json#", "record-event.v6.json#")
        v5 = json.loads(v5)
        v6 = raw("record-event.v6.json")["$defs"]
        self.assertEqual(set(v6) - set(v5), NEW_DEFS)
        for name, d in v5.items():
            if name in ("RecordEventType", "SecurityKind", "RecordEvent"):
                continue
            self.assertEqual(v6[name], d, name)
        self.assertEqual(set(v6["RecordEventType"]["enum"]) - set(v5["RecordEventType"]["enum"]), NEW_TYPES)
        self.assertEqual(set(v5["RecordEventType"]["enum"]) - set(v6["RecordEventType"]["enum"]), set())
        self.assertEqual(set(v6["SecurityKind"]["enum"]) - set(v5["SecurityKind"]["enum"]), NEW_KINDS)
        self.assertEqual(set(v5["SecurityKind"]["enum"]) - set(v6["SecurityKind"]["enum"]), set())

    def test_no_reference_to_a_legacy_common(self):
        """legacy-versions.json: a new schema references no legacy version."""
        self.assertNotIn("common.v1.json", (SCHEMA_DIR / "record-event.v6.json").read_text())

    def test_received_payload_is_valid(self):
        self.assertEqual(errs("ProposalReceivedPayload", RECEIVED), [])

    def test_received_payload_never_carries_the_reasoning_a_token_or_a_principal(self):
        """A1490: stated reasoning is stored hashed only; no secret; the principal is the actor, never a body member (D2)."""
        for member in ("stated_reasoning", "token", "signature", "principal_id", "tenant_id", "public_key_pem"):
            doc = dict(RECEIVED, **{member: "x"})
            self.assertTrue(errs("ProposalReceivedPayload", doc), member)

    def test_received_payload_requires_all_nine_facts(self):
        """A1512: PROPOSAL_RECEIVED is written only after every check passed."""
        for n in range(9):
            doc = copy.deepcopy(RECEIVED)
            doc["agent_verification"]["facts"] = FACTS[:n] + FACTS[n + 1:]
            self.assertTrue(errs("ProposalReceivedPayload", doc), FACTS[n])
        doc = copy.deepcopy(RECEIVED)
        doc["agent_verification"]["facts"] = FACTS[:8] + [FACTS[0]]
        self.assertTrue(errs("ProposalReceivedPayload", doc))

    def test_received_payload_carries_the_replay_key(self):
        """A1518: every accepted signature is recorded; the replay lookup finds it by the hash of its bytes, never the bytes."""
        doc = dict(RECEIVED)
        del doc["signature_sha256"]
        self.assertTrue(errs("ProposalReceivedPayload", doc))

    def test_received_payload_names_the_key_list_it_read(self):
        """OD-P-228: the digest and generation of the VALID list the checks read."""
        for member in ("key_list_digest", "key_list_generation"):
            doc = dict(RECEIVED)
            del doc[member]
            self.assertTrue(errs("ProposalReceivedPayload", doc), member)
        self.assertTrue(errs("ProposalReceivedPayload", dict(RECEIVED, key_list_generation=0)))

    def test_received_assurance_is_session_and_nothing_else(self):
        """A1680 (SR finding 5), tied to #1579: for an AGENT the assurance is SESSION, set only by the edge once every check passed (enums.v4 Assurance);
        a PROPOSAL_RECEIVED is written only then, so its assurance is the constant SESSION. UNSPECIFIED and STEP_UP are refused, and so is an absent member."""
        self.assertEqual(errs("ProposalReceivedPayload", dict(RECEIVED, assurance="SESSION")), [])
        for value in ("UNSPECIFIED", "STEP_UP"):
            self.assertTrue(errs("ProposalReceivedPayload", dict(RECEIVED, assurance=value)), value)
        doc = dict(RECEIVED)
        del doc["assurance"]
        self.assertTrue(errs("ProposalReceivedPayload", doc))

    def test_key_list_transition_shapes(self):
        """OD-P-228 point 5, A1556: VALID names digest and generation; INVALID names a reason and no digest."""
        self.assertEqual(errs("AgentKeyListStateChangedPayload", {"to_state": "VALID", "digest": H, "generation": 1}), [])
        self.assertEqual(errs("AgentKeyListStateChangedPayload", {"from_state": "VALID", "to_state": "INVALID", "reason": "TOO_LARGE"}), [])
        self.assertTrue(errs("AgentKeyListStateChangedPayload", {"to_state": "VALID", "generation": 1}))
        self.assertTrue(errs("AgentKeyListStateChangedPayload", {"to_state": "INVALID"}))
        self.assertTrue(errs("AgentKeyListStateChangedPayload", {"to_state": "INVALID", "reason": "TOO_LARGE", "digest": H}))

    def test_the_agent_is_never_the_actor(self):
        """D2: the actor is the represented principal; 'agent' is not a principal kind."""
        kinds = raw("record-event.v6.json")["$defs"]["PrincipalKind"]["enum"]
        self.assertNotIn("agent", kinds)
        self.assertIn("end_user", kinds)
        self.assertNotIn("customer", kinds)


if __name__ == "__main__":
    unittest.main()
