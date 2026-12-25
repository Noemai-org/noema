"""ING-01 (design v4.3 §4 to §14; A2060 to A2105; AGENT-15, AGENT-16; REQ-TRU-018 to REQ-TRU-025, REQ-EXE-013, REQ-EXE-014, REQ-API-009, REQ-API-010,
REQ-SEC-010, REQ-SEC-011): the seventeen agent-access contracts. Each test names the rule it proves. SYNTHETIC values only (AGENT-25).
The authority rule of the finished-when is test_ing01_no_authority_from_agents.py."""
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, SCHEMAS as SCHEMA_DIR, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
NEW = ["agent-access-common", "agent-verb-request", "agent-request-signature", "agent-evidence-fact", "attestation-pass", "agent-deployment", "agent-authority",
       "operation-contract", "compiled-proposal", "proof-of-intent", "decision-envelope", "commitment", "effect-identity", "confirmation-lock", "agent-receipt",
       "audit-operation", "agent-reply"]
COMMON = SCHEMAS["agent-access-common.v1.json"]["$defs"]
# Not edited by ING-01 (the task card): their bytes are main's.
PINNED = {
    "decision-grant.v1.json": "02e2723411a99bd8a0aacb16f7ef317abeeeb861849b6509aa4ec61a0fe4cd56",
    "confirmation-event.v1.json": "5516b23e8ad1a465b0d09c13a46320ab45ef682c07a2c9be6419e0afdd047cc7",
    "confirmation-event.v2.json": "dd98802e86a299fdcc643b4631dfee90de1b6006ac2a5fd9683126f1ee77ac26",
    "intent-object.v3.json": "f308103acb74e205dae802a48388359ea0241752cab287097fa13563e658d6bf",
    "common.v1.json": "f71ddaa3d2b1801b115f95f22ea7f41ba21449ca4f0821683a5f098105ea3f88",
    "enums.v1.json": "e386e519961c9239d36cf43148d1a5a3c1192be5990af9243a087691663df03f",
    "common.v3.json": "92638320d366c50d5273ec0ba46302b5fabb0cad31da84f05063785caa3f6b25",
    "enums.v4.json": "cf4ac19b30d873749a2a1bcf6cee7edbbdfbbff8750cd6ddcf7b7ea7e40bf703",
    "errors.v5.json": "e2ae3de5fcdc02a29616fc2b3a01a128c0ec15e7591c02cbb7c878930cb9692b",
    "action-proposal.v1.json": "6378fd8ab5fd1942294c4220fa69c8d3f52635e9e3103fcd1c07f4d4c3f74750",
    "proposal-reply.v1.json": "a1444fe37d4890a4da50e1d11276717f19e1f182cc577f40f1f33ca7d9daf407",
}


def walk(node, where=""):
    if isinstance(node, dict):
        yield where, node
        for k, v in node.items():
            yield from walk(v, f"{where}/{k}")
    elif isinstance(node, list):
        for i, v in enumerate(node):
            yield from walk(v, f"{where}/{i}")


def enum_of(name):
    return COMMON[name]["enum"]


def errs(schema, doc, definition=None):
    return list(validator_for(schema, SCHEMAS, REGISTRY, definition).iter_errors(doc))


class NoSettingValue(unittest.TestCase):
    """A2101, AGENT-16: no setting, limit, lifetime, threshold, budget, count or time has a value in a contract. The bounds that remain are structural."""

    STRUCTURAL = {"minLength": {1}, "minItems": {0, 1}, "maxItems": {0, 1, 4}, "minimum": {0, 1, 400}, "maximum": {2}}

    def test_no_default_example_or_product_bound(self):
        for name in NEW:
            for where, node in walk(SCHEMAS[f"{name}.v1.json"]):
                with self.subTest(schema=name, at=where):
                    banned = {"default", "examples", "maximum", "exclusiveMaximum", "exclusiveMinimum", "maxLength", "maxProperties", "minProperties"}
                    if f"{name}{where}" == "agent-access-common/$defs/QuestionRound":  # A2073, A2218 point 5: two rounds is a ruling's ceiling
                        banned.discard("maximum")
                    self.assertFalse(banned & set(node))

    def test_every_remaining_bound_is_structural(self):
        """minLength 1 (not empty), minItems 0 or 1, maxItems 0 (a rule that a list is empty) or 1 (one record per action, the ruling A2084), minimum 0 (a count or
        a duration is not negative) or 400 (an RFC 9457 problem is an error status)."""
        for name in NEW:
            for where, node in walk(SCHEMAS[f"{name}.v1.json"]):
                for key, allowed in self.STRUCTURAL.items():
                    if key in node and not where.endswith("/properties"):
                        with self.subTest(schema=name, at=where, keyword=key):
                            self.assertIn(node[key], allowed)

    def test_max_items_one_is_only_the_one_record_ruling(self):
        """A2084: the first release accepts exactly one record per action; the list form stays for later releases."""
        ones = sorted(f"{name}{where}" for name in NEW for where, node in walk(SCHEMAS[f"{name}.v1.json"]) if node.get("maxItems") == 1 and not where.endswith("/properties"))
        self.assertEqual(ones, ["agent-verb-request/$defs/Targets", "commitment/$defs/Command/properties/records", "confirmation-lock/properties/targets"])

    def test_the_interaction_ceilings_are_only_where_the_ruling_puts_them(self):
        """A2073 as A2218 point 5 rules it: four options and two rounds are ceilings from a ruling, in the contracts; nowhere else."""
        fours = sorted(f"{name}{where}" for name in NEW for where, node in walk(SCHEMAS[f"{name}.v1.json"]) if node.get("maxItems") == 4 and not where.endswith("/properties"))
        self.assertEqual(fours, ["agent-reply/$defs/Question/properties/options", "proof-of-intent/$defs/OneTap/properties/options"])
        maxima = sorted(f"{name}{where}" for name in NEW for where, node in walk(SCHEMAS[f"{name}.v1.json"]) if "maximum" in node and not where.endswith("/properties"))
        self.assertEqual(maxima, ["agent-access-common/$defs/QuestionRound"])

    def test_settings_are_required_where_they_appear(self):
        """A setting is a required field with no default; a missing one means no action (A2059)."""
        cm = SCHEMAS["commitment.v1.json"]["$defs"]["AbsenceRule"]
        self.assertEqual(set(cm["required"]), {"send_by", "target_processing_seconds", "target_settle_seconds", "allowed_clock_difference_seconds"})
        rec = SCHEMAS["operation-contract.v1.json"]["$defs"]["RecordEvidenceNeed"]
        self.assertIn("freshness_limit_seconds", rec["required"])
        lim = SCHEMAS["agent-authority.v1.json"]["$defs"]["Limit"]
        self.assertEqual(set(lim["required"]), {"limit_ref", "unit", "ceiling", "period_seconds"})
        dep = SCHEMAS["agent-deployment.v1.json"]
        self.assertIn("text_and_autonomy", dep["required"])


class ClosedLists(unittest.TestCase):
    """The design's closed lists, exactly (A2067 and the sections named)."""

    def test_the_lists(self):
        self.assertEqual(enum_of("Verb"), ["DISCOVER", "RESOLVE", "CHECK", "PROPOSE", "FOLLOW"])  # §7.1, A2064
        self.assertEqual(enum_of("NextStep"), ["SUPPLY_DETAIL", "CHOOSE", "OPEN_CONFIRMATION", "SIGN_IN_AGAIN", "WAIT", "STOP", "HUMAN_HAS_IT"])  # §7.3
        self.assertEqual(enum_of("ValueOrigin"), ["RECORD", "PRINCIPAL", "CONTRACT", "AGENT"])  # §8.2
        self.assertEqual(enum_of("TextClass"), ["ACTION_VALUE", "ANNOTATION", "DISPLAY", "EXTERNAL_CONTENT"])  # §8.3
        self.assertEqual(enum_of("ProofOfIntentKind"), ["PICKED", "DELEGATED", "ASSIGNED"])  # §9.2, A2070
        self.assertEqual(enum_of("YesKind"), ["STANDING_PERMISSION", "CONFIRMATION", "ENTERPRISE_APPROVAL", "SECOND_APPROVER", "STRONGER_SIGN_IN"])  # §13.1
        self.assertEqual(enum_of("TargetFence"), ["VERSION_CHECK", "REPEAT_KEY_PER_EFFECT", "EXPIRY_AT_TARGET"])  # §11.2, A2080
        self.assertEqual(enum_of("EffectResult"), ["HAPPENED", "DID_NOT_HAPPEN", "UNKNOWN"])  # §11, §12
        self.assertEqual(enum_of("Profile"), ["PERSONAL", "WORKFORCE", "SHARED"])  # §4
        self.assertEqual(enum_of("NoemaMode"), ["OFF", "READ", "SHADOW", "ASSISTED", "GOVERNED"])  # A2097
        self.assertEqual(SCHEMAS["audit-operation.v1.json"]["$defs"]["AuditKind"]["enum"], ["VERIFY", "RECOMPUTE_DECISION", "VIEW_HISTORY", "CHECK_AGAIN_NOW"])  # §14.2
        self.assertEqual(SCHEMAS["agent-deployment.v1.json"]["$defs"]["TextAndAutonomy"]["enum"], ["NEITHER", "READS_FREE_TEXT", "ACTS_ALONE", "BOTH_CONFIRMATION_REQUIRED"])  # §15.2

    def test_evidence_is_six_separate_facts_and_no_score(self):  # §5.1
        facts = SCHEMAS["agent-evidence-fact.v1.json"]["properties"]["facts"]
        self.assertEqual(len(facts["properties"]), 6)
        self.assertEqual(set(facts["required"]), set(facts["properties"]))
        text = json.dumps(SCHEMAS["agent-evidence-fact.v1.json"])
        self.assertNotIn('"number"', text)

    def test_the_operation_contract_has_all_ten_groups(self):  # §7.2: an operation with a missing item is not offered
        oc = SCHEMAS["operation-contract.v1.json"]
        groups = {"meaning", "authority", "target", "consequence", "yes", "effect", "acting", "proof", "text"}
        self.assertLessEqual(groups, set(oc["required"]))
        value = oc["$defs"]["ValueSpec"]  # the tenth group, Values, is held per value in meaning.values
        self.assertTrue({"accepted_origins", "sensitive"} <= set(value["required"]))
        self.assertIn("record_evidence", value["properties"])

    def test_replies_use_the_existing_outcomes_and_classes(self):  # A2067, POC-FR-06: no Trust outcome is added
        rp = SCHEMAS["agent-reply.v1.json"]["$defs"]["ProposeReply"]["properties"]
        self.assertEqual(rp["decision"], {"$ref": "https://contracts.noema.invalid/enums.v4.json#/$defs/DecisionOutcome"})
        self.assertEqual(rp["reason_classes"]["items"], {"$ref": "https://contracts.noema.invalid/errors.v5.json#/$defs/AgentReasonClass"})

    def test_the_signature_profile_has_no_algorithm_member(self):  # §5.3: taken from the registered key
        self.assertNotIn("alg", SCHEMAS["agent-request-signature.v1.json"]["properties"])
        key = SCHEMAS["agent-deployment.v1.json"]["$defs"]["RegisteredKey"]["properties"]["algorithm"]
        self.assertEqual(key["const"], "ecdsa-p256-sha256")


class Behaviour(unittest.TestCase):
    def test_state_and_result_are_separate_and_a_result_needs_a_send(self):  # §7.3, §11: committed never means successful
        base = {"verb": "FOLLOW", "request_id": "3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f", "correlation_id": "corr_SYNTHETIC01", "repeat": False}
        for state in ("PROPOSED", "DECIDED", "COMMITTED"):
            with self.subTest(state):
                self.assertTrue(errs("agent-reply.v1", dict(base, follow={"proposal_id": "prp_SYNTHETIC01", "state": state, "result": "HAPPENED"})))
        self.assertEqual(errs("agent-reply.v1", dict(base, follow={"proposal_id": "prp_SYNTHETIC01", "state": "SENT", "result": "UNKNOWN"})), [])

    def test_without_a_fence_no_automatic_second_attempt(self):  # §11.2 point 3, G6
        cm = json.loads((ROOT / "contracts/fixtures/valid/commitment/no_fence.json").read_text())
        self.assertEqual(errs("commitment.v1", cm), [])
        self.assertTrue(errs("commitment.v1", dict(cm, automatic_second_attempt=True)))

    def test_a_typed_value_has_exactly_its_own_members(self):  # §8.1: nothing ambiguous
        for kind, member in (("TEXT", {"text": "SYNTHETIC"}), ("INTEGER", {"integer": 1}), ("BOOLEAN", {"boolean": True}), ("DECIMAL", {"decimal": "1.5"}), ("REFERENCE", {"ref": "tgt_SYNTHETIC01"})):
            with self.subTest(kind):
                self.assertEqual(errs("agent-access-common.v1", dict(kind=kind, **member), "TypedValue"), [])
                self.assertTrue(errs("agent-access-common.v1", dict(kind=kind, **member, integer=2) if kind != "INTEGER" else dict(kind=kind, **member, text="x"), "TypedValue"))

    def test_text_in_any_script_is_accepted_and_direction_overrides_are_refused(self):  # §8.1
        for text in ("SYNTHETIC Ọ̀rẹ́", "SYNTHETIC Ἀθηνᾶ", "SYNTHETIC 東京", "SYNTHETIC \u0645\u0631\u062d\u0628\u0627", "SYNTHETIC \u0928\u092e\u0938\u094d\u200d\u0924\u0947"):
            self.assertEqual(errs("agent-access-common.v1", {"kind": "TEXT", "text": text}, "TypedValue"), [], text)
        for bad in ("\u202e", "\u2066", "\u202a", "\u0000", "\u0085"):
            self.assertTrue(errs("agent-access-common.v1", {"kind": "TEXT", "text": f"SYNTHETIC{bad}x"}, "TypedValue"), repr(bad))

    def test_the_receipt_holds_no_principal(self):  # §14.3: no personal data
        props = SCHEMAS["agent-receipt.v1.json"]["properties"]
        self.assertFalse({"principal_id", "acting_principal", "affected_party", "target_ref", "tenant_id"} & set(props))

    def test_effect_identity_has_no_agent_member(self):  # §12: an agent's ID never enters it
        props = SCHEMAS["effect-identity.v1.json"]["properties"]
        self.assertFalse({"agent_id", "deployment_id", "request_id", "attempt_id"} & set(props))


class Versioning(unittest.TestCase):
    def test_no_existing_schema_is_edited(self):  # AGENT-15; the task card
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256((SCHEMA_DIR / name).read_bytes()).hexdigest(), digest)

    def test_the_open_questions_are_ruled_not_invented(self):  # AGENT-20; A2213 to A2217 answered the five open items, and no OPEN is left on them
        sig = SCHEMAS["agent-request-signature.v1.json"]
        self.assertNotIn("$comment", sig["$defs"]["CoveredComponent"])
        self.assertNotIn("$comment", sig["properties"]["tag"])
        self.assertNotIn("$comment", SCHEMAS["attestation-pass.v1.json"])
        self.assertNotIn("$comment", SCHEMAS["confirmation-lock.v1.json"]["properties"]["why"])
        self.assertNotIn("$comment", SCHEMAS["agent-receipt.v1.json"])

    def test_no_neutrality_term(self):  # INV-14: the guard's own terms, in every new contract
        config = json.loads((ROOT / "tools/ci/neutrality_guard.json").read_text())
        terms = [t.lower() for t in config["terms"] + config["other_industry_terms"]]
        for name in NEW:
            text = (SCHEMA_DIR / f"{name}.v1.json").read_text().lower()
            for term in terms:
                with self.subTest(schema=name, term=term):
                    self.assertNotIn(term, text)


if __name__ == "__main__":
    unittest.main()
