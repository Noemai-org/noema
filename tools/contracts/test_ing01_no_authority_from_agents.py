"""ING-01, the finished-when of design v4.3 §24 step 0: "SR cannot change principal, target or authority through any field".
REQ-TRU-020 (acceptance: changing the protocol, the channel or any request field SHALL NOT change the principal, the scope or the authority), REQ-TRU-024,
REQ-API-009; design §6 step 7, §8.1, §8.2, §9.2; A2063, A2064, A2070, A2075; INV-12, AGENT-09, AGENT-10. SYNTHETIC values only (AGENT-25).

What an agent supplies is three things: the verb body (agent-verb-request.v1), the signature parameters (agent-request-signature.v1) and, inside a
compiled proposal, the propose body as received (compiled-proposal.v1 /properties/agent_supplied, a reference to the verb body). The tests walk every
schema node reachable from those roots, through every $ref, and prove that:
  1. no property, at any depth, is named for a principal, tenant, permission, delegation, grant, confirmation, proof of intent, origin or other authority fact;
  2. every object reached is closed (additionalProperties false, or a map whose keys are field names), so an unnamed member cannot carry one either;
  3. no server-side authority contract is reachable from an agent-supplied root;
  4. inserting any authority member at any object level of every valid agent-supplied fixture is refused;
  5. every server-side contract says in its description that it is never accepted from an agent.
The attestation pass is carried by a shared agent but written and signed by the enterprise's attestation service (design §5.2); it is not agent-supplied and
any change to it breaks that signature, so it is in the server-side list."""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ID_BASE, ROOT, load_schemas, load_strict, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
AGENT_FIELD_NAME = {"$ref": f"{ID_BASE}agent-access-common.v1.json#/$defs/AgentFieldName"}
RESERVED = SCHEMAS["agent-access-common.v1.json"]["$defs"]["AgentFieldName"]["allOf"][1]["not"]["enum"]
TYPED = {"kind": "TEXT", "text": "usr_SYNTHETIC02"}
# The two maps an agent fills, keyed by the operation contract's field names: a closed list of names cannot be stated for them, so their keys exclude the
# reserved authority names (AgentFieldName), and an unknown field is refused by the compiler against the operation contract (design §8.1).
MAPS = {"values", "annotations"}

AGENT_SUPPLIED_ROOTS = [("agent-verb-request.v1.json", ""), ("agent-request-signature.v1.json", ""), ("compiled-proposal.v1.json", "/properties/agent_supplied")]
SERVER_SIDE = ["agent-deployment.v1.json", "agent-authority.v1.json", "agent-evidence-fact.v1.json", "attestation-pass.v1.json", "operation-contract.v1.json",
               "compiled-proposal.v1.json", "proof-of-intent.v1.json", "decision-envelope.v1.json", "commitment.v1.json", "effect-identity.v1.json",
               "confirmation-lock.v1.json", "agent-receipt.v1.json", "audit-operation.v1.json"]
AUTHORITY_CONTRACTS = {"agent-deployment.v1.json", "agent-authority.v1.json", "agent-evidence-fact.v1.json", "attestation-pass.v1.json", "proof-of-intent.v1.json",
                       "decision-envelope.v1.json", "commitment.v1.json", "confirmation-lock.v1.json", "operation-contract.v1.json", "decision-grant.v1.json",
                       "decision-grant.v2.json", "confirmation-event.v1.json", "confirmation-event.v2.json", "intent-object.v3.json", "intent-object.v4.json", "intent-object.v5.json"}

# Exact member names that carry or change identity or authority. The edge's body guard (services/core/edge/session/bodyidentity.go) names some of them too.
FORBIDDEN_NAMES = {
    "principal", "principal_id", "acting_principal", "principal_kind", "principal_source", "affected_party", "on_behalf_of", "represented", "subject", "sub", "iss", "aud",
    "tenant", "tenant_id", "user", "user_id", "actor", "actor_kind", "role", "roles", "session", "session_id", "token", "login", "assurance",
    "permission", "permission_id", "permission_version", "permissions", "scope", "resource_scope", "delegation", "delegation_id", "delegation_ref", "delegation_chain",
    "grant", "grant_id", "confirmation", "confirmation_id", "confirmation_event_id", "confirmation_result", "confirmed", "approval", "approver", "approved",
    "proof_of_intent", "intent_proof", "proof", "picked", "delegated", "assigned", "origin", "value_origin", "origins", "evidence", "record_evidence",
    "authority", "authorized", "authorised", "decision", "outcome", "verdict", "limit", "limits", "policy", "policy_version", "mode", "switch", "switches",
    "deployment", "deployment_id", "publisher", "publisher_id", "agent_id", "profile", "attestation", "attestation_pass", "attestation_pass_id", "sign_in", "signed_in_at",
    "contract_version", "operation_contract_version", "alg", "algorithm", "target_version", "effect_id", "attempt_id", "commitment_id", "send_by",
}
# Fragments no agent-supplied member name may contain.
FORBIDDEN_FRAGMENTS = ["principal", "tenant", "permission", "delegat", "grant", "confirm", "approv", "proof", "intent", "origin", "authori", "attest", "deploy",
                       "publisher", "assurance", "affected", "acting", "sign_in", "signed_in", "decision", "verdict", "policy", "role"]


def resolve(file, pointer):
    node = SCHEMAS[file]
    for part in [p for p in pointer.split("/") if p]:
        node = node[part.replace("~1", "/").replace("~0", "~")]
    return node


def split_ref(current_file, ref):
    target, _, pointer = ref.partition("#")
    file = target[len(ID_BASE):] if target.startswith(ID_BASE) else (target or current_file)
    return file, pointer


def reachable(file, pointer):
    """Every (file, pointer, node) reachable from a root, through $ref, properties, items, additionalProperties, $defs referenced, allOf/anyOf/oneOf/if/then/else/not."""
    seen, out, todo = set(), [], [(file, pointer)]
    while todo:
        f, p = todo.pop()
        if (f, p) in seen:
            continue
        seen.add((f, p))
        stack = [(resolve(f, p), p)]
        while stack:
            node, where = stack.pop()
            if isinstance(node, dict):
                out.append((f, where, node))
                if "$ref" in node:
                    todo.append(split_ref(f, node["$ref"]))
                for key, sub in node.items():
                    if key in ("$defs", "description", "$comment", "title", "const", "enum", "pattern", "required"):
                        continue
                    if key == "properties":
                        for name, s in sub.items():
                            stack.append((s, f"{where}/properties/{name}"))
                    elif isinstance(sub, (dict, list)):
                        stack.append((sub, f"{where}/{key}"))
            elif isinstance(node, list):
                for i, item in enumerate(node):
                    stack.append((item, f"{where}/{i}"))
    return seen, out


class NoAuthorityFromAgents(unittest.TestCase):
    def test_the_agent_supplied_part_of_a_compiled_proposal_is_the_verb_body(self):
        node = resolve("compiled-proposal.v1.json", "/properties/agent_supplied")
        self.assertEqual(node, {"$ref": f"{ID_BASE}agent-verb-request.v1.json#/$defs/ProposeBody"})

    def test_no_member_at_any_depth_names_an_authority_fact(self):
        for root in AGENT_SUPPLIED_ROOTS:
            _, nodes = reachable(*root)
            for f, where, node in nodes:
                for name in node.get("properties", {}) if isinstance(node.get("properties"), dict) else {}:
                    with self.subTest(root=root, file=f, at=where, member=name):
                        self.assertNotIn(name, FORBIDDEN_NAMES)
                        self.assertFalse([frag for frag in FORBIDDEN_FRAGMENTS if frag in name], name)

    def test_every_object_reached_is_closed(self):
        for root in AGENT_SUPPLIED_ROOTS:
            _, nodes = reachable(*root)
            for f, where, node in nodes:
                if node.get("type") == "object":
                    with self.subTest(root=root, file=f, at=where):
                        ap = node.get("additionalProperties")
                        if ap is False:
                            continue
                        self.assertIsInstance(ap, dict, "an object an agent fills is closed, or a map")
                        self.assertEqual(node.get("propertyNames"), AGENT_FIELD_NAME, "a map an agent fills is keyed by a field name that is no reserved authority name")

    def test_no_authority_contract_is_reachable_from_an_agent_root(self):
        for root in AGENT_SUPPLIED_ROOTS:
            seen, _ = reachable(*root)
            with self.subTest(root=root):
                self.assertEqual({f for f, _ in seen} & AUTHORITY_CONTRACTS, set())

    def test_no_member_name_is_one_the_edge_body_guard_refuses(self):
        import re
        guard = ROOT / "services" / "core" / "edge" / "session" / "bodyidentity.go"
        guarded = set(re.findall(r'"([a-z_]+)": true', guard.read_text()))
        self.assertIn("principal_id", guarded)
        self.assertLessEqual(guarded, FORBIDDEN_NAMES, "every name the edge refuses is in this test's list")
        self.assertLessEqual(guarded, set(RESERVED), "every name the edge refuses is reserved in the contract's field names")

    def test_the_reserved_names_cover_the_authority_facts(self):
        for name in ("acting_principal", "affected_party", "permission_version", "delegation_chain", "grant_id", "confirmation_result", "proof_of_intent", "value_origin", "authority"):
            self.assertIn(name, RESERVED)

    def test_an_authority_member_inserted_anywhere_in_a_valid_request_is_refused(self):
        """The done-when, by construction: every valid agent-supplied fixture, every object in it, every authority name."""
        cases = 0
        for schema, folder in (("agent-verb-request.v1", "agent-verb-request"), ("agent-request-signature.v1", "agent-request-signature")):
            validator = validator_for(schema, SCHEMAS, REGISTRY)
            for path in sorted((FIXTURES / "valid" / folder).glob("*.json")):
                doc = load_strict(path)
                self.assertEqual(list(validator.iter_errors(doc)), [], path.name)
                for at in objects_in(doc):
                    in_map = bool(at) and at[-1] in MAPS
                    for name in sorted(set(RESERVED) if in_map else FORBIDDEN_NAMES):
                        for value in ("usr_SYNTHETIC02", TYPED) if name in RESERVED else ("usr_SYNTHETIC02",):
                            smuggled = copy.deepcopy(doc)
                            place(smuggled, at)[name] = value
                            cases += 1
                            with self.subTest(fixture=path.name, at=at, member=name, value=value):
                                self.assertNotEqual(list(validator.iter_errors(smuggled)), [])
        self.assertGreater(cases, 1000)

    def test_every_request_schema_has_a_smuggling_fixture(self):
        expectations = {folder: json.loads((FIXTURES / "invalid" / folder / "expectations.json").read_text()) for folder in ("agent-verb-request", "agent-request-signature", "compiled-proposal")}
        self.assertTrue({"principal_in_body.json", "tenant_in_body.json", "acting_principal_in_propose.json", "affected_party_in_propose.json", "permission_in_propose.json",
                         "delegation_in_propose.json", "grant_in_propose.json", "confirmation_result_in_propose.json", "proof_of_intent_assigned_claim.json",
                         "origin_claim_in_value.json"} <= set(expectations["agent-verb-request"]))
        self.assertIn("principal_in_signature.json", expectations["agent-request-signature"])
        self.assertIn("algorithm_from_request.json", expectations["agent-request-signature"])
        self.assertTrue({"principal_smuggled_in_agent_part.json", "proof_smuggled_in_agent_part.json"} <= set(expectations["compiled-proposal"]))

    def test_every_server_side_contract_says_it_is_never_accepted_from_an_agent(self):
        for name in SERVER_SIDE:
            with self.subTest(name):
                self.assertIn("never accepted from an agent", SCHEMAS[name]["description"])

    def test_the_server_side_authority_lives_where_the_agent_cannot_write(self):
        """The principal, affected party, permission, delegation chain and proof of intent exist only in server-side contracts."""
        envelope = SCHEMAS["decision-envelope.v1.json"]["properties"]
        self.assertEqual(envelope["authority"], {"$ref": f"{ID_BASE}agent-authority.v1.json"})
        self.assertIn("proof_of_intent", envelope)
        authority = SCHEMAS["agent-authority.v1.json"]
        self.assertTrue({"acting_principal", "affected_party", "permission_id", "permission_version", "delegation_chain"} <= set(authority["required"]))


def objects_in(doc, at=()):
    """Paths of every JSON object in doc, maps of values included."""
    if isinstance(doc, dict):
        yield at
        for k, v in doc.items():
            yield from objects_in(v, at + (k,))
    elif isinstance(doc, list):
        for i, v in enumerate(doc):
            yield from objects_in(v, at + (i,))


def place(doc, at):
    for step in at:
        doc = doc[step]
    return doc


if __name__ == "__main__":
    unittest.main()
