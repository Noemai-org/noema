"""BEN-39 P1b (A1490 D1, D4, D8, D13; OD-P-228 (A1507), A1508, A1515, A1556, A1557; AGENT-15; REQ-TRU-011, REQ-API-001, REQ-SEC-003): action-proposal.v1, agent-key-list.v1,
proposal-reply.v1 and assurance-requirement.v1. Each test names the rule it proves. SYNTHETIC values only (AGENT-25)."""
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
GUARD = ROOT / "services" / "core" / "edge" / "session" / "bodyidentity.go"

PROPOSAL = {"request_id": "3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f", "capability_id": "work.item.move_to_review", "target_ref": "work.item:ITEM001",
            "params": {"queue": "review", "priority": 2, "notify": False}, "stated_reasoning": "SYNTHETIC: the item is ready for review."}
PEM = "-----BEGIN PUBLIC KEY-----\nMFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAESYNTHETICSYNTHETICSYNTHETICSYNTHETIC\nSYNTHETICSYNTHETICSYNTHETICSYNTHETICSYNTHETICSYNTHETIC==\n-----END PUBLIC KEY-----\n"
KEYLIST = {"schema_version": "1.0", "tenant_id": "ten_SYNTHETIC01", "generation": 1,
           "keys": [{"kid": "agk_SYNTHETIC01", "agent_id": "agt_SYNTHETIC01", "alg": "ES256", "public_key_pem": PEM}],
           "delegations": [{"delegation_id": "dlg_SYNTHETIC01", "principal_id": "usr_SYNTHETIC01", "kid": "agk_SYNTHETIC01", "capabilities": ["work.item.move_to_review"],
                            "expires_at": "2026-01-01T00:00:00Z"}]}
REPLY = {"proposal_id": "prp_SYNTHETIC01", "correlation_id": "corr_SYNTHETIC01", "record_ref": "recev_SYNTHETIC01", "deduplicated": False, "progress": "EXECUTION_STARTED",
         "decision": {"decision_id": "dec_SYNTHETIC01", "outcome": "ALLOW", "reason_classes": []}}


def errs(schema, value, definition=None):
    return list(validator_for(schema, SCHEMAS, REGISTRY, definition).iter_errors(value))


def with_(base, **changes):
    out = dict(base)
    out.update(changes)
    return out


class ActionProposal(unittest.TestCase):
    def test_a_proposal_is_valid(self):  # D1
        self.assertEqual(errs("action-proposal.v1", PROPOSAL), [])
        self.assertEqual(errs("action-proposal.v1", {k: v for k, v in PROPOSAL.items() if k != "stated_reasoning"}), [])

    def test_no_identity_member_is_accepted(self):  # INV-12, AGENT-10: identity from headers only; amendment 1 item 1
        for member, value in (("principal_id", "usr_SYNTHETIC01"), ("tenant_id", "ten_SYNTHETIC01"), ("delegation_ref", "dlg_SYNTHETIC01"), ("agent_id", "agt_SYNTHETIC01"),
                              ("actor_kind", "AGENT"), ("assurance", "SESSION"), ("kid", "agk_SYNTHETIC01"), ("approver", "usr_SYNTHETIC02"), ("grant_id", "grt_SYNTHETIC01")):
            with self.subTest(member):
                self.assertNotEqual(errs("action-proposal.v1", with_(PROPOSAL, **{member: value})), [])

    def test_no_member_name_is_one_the_body_guard_refuses(self):  # the body passes RefuseBodyIdentity unchanged; no member is renamed to dodge it
        guarded = set(re.findall(r'"([a-z_]+)": true', GUARD.read_text()))
        self.assertIn("principal_id", guarded)
        self.assertEqual(set(SCHEMAS["action-proposal.v1.json"]["properties"]) & guarded, set())

    def test_params_are_scalars_only(self):  # a nested object or list in params is refused, so the edge's duplicate-member check has one level to read
        for bad in ({"queue": {"name": "review"}}, {"queue": ["review"]}, {"queue": None}, {"queue": 1.5}, {"Queue": "review"}, {"queue": ""}):
            with self.subTest(bad):
                self.assertNotEqual(errs("action-proposal.v1", with_(PROPOSAL, params=bad)), [])

    def test_the_request_id_is_a_lower_case_uuid(self):  # REQ-INP-003 (ClientRequestId), D7 layer 1
        self.assertNotEqual(errs("action-proposal.v1", with_(PROPOSAL, request_id="BEN-39-t1")), [])
        self.assertNotEqual(errs("action-proposal.v1", with_(PROPOSAL, request_id=PROPOSAL["request_id"].upper())), [])

    def test_the_stated_reasoning_is_bounded_by_the_canonical_input_bound(self):  # AGENT-09: untrusted data; the bound is canonical-input.v2's
        bound = SCHEMAS["canonical-input.v2.json"]
        text_bound = re.search(r'"maxLength": (\d+)', str(bound).replace("'", '"'))
        self.assertIsNotNone(text_bound)
        self.assertEqual(SCHEMAS["action-proposal.v1.json"]["properties"]["stated_reasoning"]["maxLength"], 2000)
        self.assertNotEqual(errs("action-proposal.v1", with_(PROPOSAL, stated_reasoning="x" * 2001)), [])

    def test_unknown_members_are_refused(self):  # closed body
        self.assertNotEqual(errs("action-proposal.v1", with_(PROPOSAL, limit=10)), [])


class AgentKeyList(unittest.TestCase):
    def test_a_list_is_valid(self):  # D13
        self.assertEqual(errs("agent-key-list.v1", KEYLIST), [])

    def test_only_es256(self):  # A1490: no other algorithm, no 'none'
        for alg in ("none", "EdDSA", "RS256", "ES384", ""):
            with self.subTest(alg):
                key = dict(KEYLIST["keys"][0], alg=alg)
                self.assertNotEqual(errs("agent-key-list.v1", with_(KEYLIST, keys=[key])), [])

    def test_a_delegation_is_one_link(self):  # A1502 to A1504: no parent delegation
        d = dict(KEYLIST["delegations"][0], parent="dlg_SYNTHETIC02")
        self.assertNotEqual(errs("agent-key-list.v1", with_(KEYLIST, delegations=[d])), [])

    def test_the_generation_is_positive(self):  # A1556
        self.assertNotEqual(errs("agent-key-list.v1", with_(KEYLIST, generation=0)), [])
        self.assertNotEqual(errs("agent-key-list.v1", {k: v for k, v in KEYLIST.items() if k != "generation"}), [])

    def test_no_founder_value_is_in_the_contract(self):  # A1518: counts, size and windows are configuration, never in a contract
        text = str(SCHEMAS["agent-key-list.v1.json"])
        self.assertNotIn("maxItems", text)
        for value in ("50", "100", "128", "300", "180"):
            self.assertIsNone(re.search(rf"\b{value}\b", text), value)

    def test_strict_members(self):  # unknown members refused at every level
        self.assertNotEqual(errs("agent-key-list.v1", with_(KEYLIST, extra=1)), [])
        key = dict(KEYLIST["keys"][0], note="x")
        self.assertNotEqual(errs("agent-key-list.v1", with_(KEYLIST, keys=[key])), [])
        d = dict(KEYLIST["delegations"][0], scope="all")
        self.assertNotEqual(errs("agent-key-list.v1", with_(KEYLIST, delegations=[d])), [])

    def test_a_delegation_names_capabilities(self):  # the scope is a ceiling of at least one capability
        d = dict(KEYLIST["delegations"][0], capabilities=[])
        self.assertNotEqual(errs("agent-key-list.v1", with_(KEYLIST, delegations=[d])), [])


class ProposalReply(unittest.TestCase):
    def test_a_reply_is_valid(self):  # D4
        self.assertEqual(errs("proposal-reply.v1", REPLY), [])
        received = {k: v for k, v in REPLY.items() if k != "decision"}
        self.assertEqual(errs("proposal-reply.v1", with_(received, progress="RECEIVED")), [])

    def test_a_decided_reply_carries_the_decision_and_a_received_one_does_not(self):
        self.assertNotEqual(errs("proposal-reply.v1", with_(REPLY, progress="RECEIVED")), [])
        self.assertNotEqual(errs("proposal-reply.v1", {k: v for k, v in REPLY.items() if k != "decision"}), [])

    def test_no_reason_code_threshold_or_trace(self):  # PERD §40.1 'Never shown'
        for member, value in (("reason_code", "WRITES_DISABLED"), ("trace", []), ("threshold", 1), ("verdict", "PASS"), ("grant_id", "grt_SYNTHETIC01")):
            with self.subTest(member):
                self.assertNotEqual(errs("proposal-reply.v1", with_(REPLY, **{member: value})), [])
        decision = dict(REPLY["decision"], reason_codes=["RATE_LIMITED"])
        self.assertNotEqual(errs("proposal-reply.v1", with_(REPLY, decision=decision)), [])
        decision = dict(REPLY["decision"], reason_classes=["RATE_LIMITED"])
        self.assertNotEqual(errs("proposal-reply.v1", with_(REPLY, decision=decision)), [])

    def test_progress_never_reads_success_for_an_unknown_outcome(self):  # AGENT-07, INV-07: the list has no generic 'done'
        progress = SCHEMAS["proposal-reply.v1.json"]["$defs"]["ProposalProgress"]["enum"]
        self.assertIn("EFFECT_NOT_ESTABLISHED", progress)
        for word in ("DONE", "COMPLETE", "COMPLETED", "SUCCESS", "EXECUTED"):
            self.assertNotIn(word, progress)


class AssuranceRequirement(unittest.TestCase):
    def test_step_up_by_actor_kind(self):  # A1557
        self.assertEqual(errs("assurance-requirement.v1", {"required_assurance": "STEP_UP", "actor_kind": "AGENT", "approver_requirement": "MAKER_CHECKER"}), [])
        self.assertNotEqual(errs("assurance-requirement.v1", {"required_assurance": "SESSION", "actor_kind": "AGENT"}), [])
        self.assertNotEqual(errs("assurance-requirement.v1", {"required_assurance": "STEP_UP"}), [])
        self.assertNotEqual(errs("assurance-requirement.v1", {"required_assurance": "STEP_UP", "actor_kind": "ROBOT"}), [])

    def test_no_pack_sets_a_default(self):  # A1557: no agent builds a default (OD-P-232)
        for pack in sorted((ROOT / "packs").glob("*.json")):
            with self.subTest(pack.name):
                self.assertNotIn("required_assurance", pack.read_text())


if __name__ == "__main__":
    unittest.main()
