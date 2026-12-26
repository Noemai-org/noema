"""BEN-39 P1a (A1490 and its amendments, A1512, A1618; AGENT-15; REQ-API-001, REQ-API-002; PERD §40.1 'Never shown'): enums.v4, common.v3 and errors.v5.

What is proved here, each against the schemas, never against code:
- the pinned versions (enums.v3, common.v2, errors.v4) are not edited, and every new version carries its predecessor unchanged apart from the named additions;
- Assurance keeps its three values (no value added) and its v4 note says who sets SESSION and STEP_UP;
- AgentVerificationFact is the nine facts of D14, and no fact carries a value;
- the coarse reason classes partition every ErrorCode and every CoreReasonCode, no class names a control, and the brake, the rate limit and a missing rule read the same;
- PROPOSAL_IN_FLIGHT and REQUEST_RATE_LIMITED are retryable, and TRY_LATER holds exactly the retryable codes;
- the agent error body carries a class and never a code, and its message forbids digit runs;
- ProposalId, AgentId and AgentKeyId have their own prefixes, distinct from every other Id prefix.
SYNTHETIC values only (AGENT-25)."""
import hashlib
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from ruled_additions import before_a2315  # noqa: E402
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"

FACTS = ["SIGNATURE_VALID", "KEY_BOUND_TO_TOKEN", "KEY_BOUND_TO_AGENT", "FRESHNESS_VALID", "AUDIENCE_MATCH", "TENANT_MATCH", "DELEGATION_PRESENT", "DELEGATION_UNEXPIRED", "DELEGATION_UNREVOKED"]
CLASSES = ["CREDENTIALS_REFUSED", "REQUEST_REFUSED", "NOT_AVAILABLE", "NOT_PERMITTED", "STATE_DOES_NOT_ALLOW", "UNDETERMINED", "NOT_EXECUTED", "OUTCOME_UNCONFIRMED", "TRY_LATER"]


def camel(name):
    return "".join(w.capitalize() for w in name.split("_"))


def errs(schema, value, definition):
    return list(validator_for(schema, SCHEMAS, REGISTRY, definition).iter_errors(value))


# The SHA-256 of each version this task must not edit, as main holds it at 5848e8d7 (AGENT-15; A1618: new versions only).
PINNED = {
    "enums.v3.json": "2485bffdeef0c0d5fb51b8b8b7efc3b26324c965cb76133adce482d307f7e08d",
    "common.v2.json": "3f82f803df9fc237ff87ccb704a0ac582ac87e6f756f4c73223a4a04716b5e65",
    "errors.v4.json": "b8be6ca895d1acce936f66411428ce84691b242b4e1348d8250459c9e846abac",
    "common.v1.json": "f71ddaa3d2b1801b115f95f22ea7f41ba21449ca4f0821683a5f098105ea3f88",
    "enums.v1.json": "e386e519961c9239d36cf43148d1a5a3c1192be5990af9243a087691663df03f",
}
# Descriptions carried from the predecessor and reworded in the new version because they named a pack or an industry (INV-14; the neutrality guard's ratchet, A1051).
# Only the description changes; every value, pattern and type is carried.
REWORDED = {"enums.v4.json": {"Assurance", "ConsequenceLevel", "Finality"}, "common.v3.json": {"Vertical", "ResourceRef"}}


def without_description(definition):
    return {k: v for k, v in definition.items() if k != "description"}


class PinnedVersionsAreUntouched(unittest.TestCase):
    def test_the_pinned_versions_are_unchanged(self):  # AGENT-15; A1618 (never edit a pinned version)
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256(before_a2315(name, (SCHEMA_DIR / name).read_bytes())).hexdigest(), digest)

    def test_the_new_versions_name_no_pack_or_industry(self):  # INV-14, AGENT-04
        for name in ("enums.v4.json", "common.v3.json", "errors.v5.json"):
            text = (SCHEMA_DIR / name).read_text().lower()
            for word in ("fin.", "for example fin", "customer", "settlement", "ledger", "payment"):
                with self.subTest(name=name, word=word):
                    self.assertNotIn(word, text)


class EnumsV4(unittest.TestCase):
    def setUp(self):
        self.v3 = SCHEMAS["enums.v3.json"]["$defs"]
        self.v4 = SCHEMAS["enums.v4.json"]["$defs"]

    def test_every_v3_list_is_carried_unchanged_except_the_assurance_note(self):  # AGENT-15
        self.assertEqual(list(self.v4)[: len(self.v3)], list(self.v3))
        self.assertEqual(list(self.v4)[len(self.v3):], ["AgentVerificationFact"])
        for name, definition in self.v3.items():
            with self.subTest(name):
                if name in REWORDED["enums.v4.json"]:
                    self.assertEqual(without_description(self.v4[name]), without_description(definition))
                else:
                    self.assertEqual(self.v4[name], definition)

    def test_the_assurance_note_says_who_sets_each_value(self):  # A1512, sixth amendment ([OPEN] g)
        text = self.v4["Assurance"]["description"]
        self.assertIn("SESSION is set only by the core's edge", text)
        self.assertIn("never copied from a request", text)
        self.assertIn("STEP_UP is set only by the approval-evidence verification", text)
        self.assertEqual(errs("enums.v4", "SESSION", "Assurance"), [])
        self.assertNotEqual(errs("enums.v4", "AGENT_SESSION", "Assurance"), [])

    def test_the_verification_facts_are_the_nine_of_d14(self):  # A1512, D14
        self.assertEqual(self.v4["AgentVerificationFact"]["enum"], FACTS)
        for fact in FACTS:
            self.assertEqual(errs("enums.v4", fact, "AgentVerificationFact"), [])
        self.assertNotEqual(errs("enums.v4", "SESSION", "AgentVerificationFact"), [])  # OD-P-10: a value of one list is never valid for another


class ErrorsV5(unittest.TestCase):
    def setUp(self):
        self.v4 = SCHEMAS["errors.v4.json"]["$defs"]
        self.v5 = SCHEMAS["errors.v5.json"]["$defs"]
        self.core = SCHEMAS["enums.v4.json"]["$defs"]["CoreReasonCode"]["enum"]

    def test_two_codes_are_added_and_both_are_retryable(self):  # case 11 (in flight), case 33 (flood); AGENT-07: retryability is a property of the code
        self.assertEqual(self.v5["ErrorCode"]["enum"], self.v4["ErrorCode"]["enum"] + ["PROPOSAL_IN_FLIGHT", "REQUEST_RATE_LIMITED"])
        self.assertEqual(self.v5["RetryableErrorCode"]["enum"], self.v4["RetryableErrorCode"]["enum"] + ["PROPOSAL_IN_FLIGHT", "REQUEST_RATE_LIMITED"])
        self.assertEqual(self.v5["NonRetryableErrorCode"], self.v4["NonRetryableErrorCode"])
        retry, non, every = (set(self.v5[k]["enum"]) for k in ("RetryableErrorCode", "NonRetryableErrorCode", "ErrorCode"))
        self.assertEqual(retry | non, every)
        self.assertEqual(retry & non, set())

    def test_the_v4_body_is_unchanged_apart_from_the_code_list(self):  # AGENT-15: every v4 body is a v5 body
        import json
        for name in ("ErrorBody", "ErrorEnvelope"):  # the only change: common.v1 (legacy, A1383) is read as common.v3, which carries the same definitions
            self.assertEqual(json.dumps(self.v5[name]), json.dumps(self.v4[name]).replace("common.v1.json#", "common.v3.json#"))
        self.assertEqual(SCHEMAS["common.v3.json"]["$defs"]["CorrelationId"], SCHEMAS["common.v1.json"]["$defs"]["CorrelationId"])

    def test_the_classes_partition_every_code(self):  # S3: every code maps to exactly one class
        self.assertEqual(self.v5["AgentReasonClass"]["enum"], CLASSES)
        lists = {c: set(self.v5["AgentReasonClassCodes" + camel(c)]["enum"]) for c in CLASSES}
        every = set(self.v5["ErrorCode"]["enum"]) | set(self.core)
        seen = {}
        for cls, codes in lists.items():
            for code in codes:
                self.assertNotIn(code, seen, f"{code} is in {seen.get(code)} and {cls}")
                seen[code] = cls
        self.assertEqual(set(seen), every)

    def test_try_later_is_exactly_the_retryable_codes(self):  # a class never turns a non-retryable code retryable
        self.assertEqual(set(self.v5["AgentReasonClassCodesTryLater"]["enum"]), set(self.v5["RetryableErrorCode"]["enum"]))

    def test_no_class_names_the_control_that_acted(self):  # no probing (A1490 item 'no probing'); D13 point 5
        lists = {c: set(self.v5["AgentReasonClassCodes" + camel(c)]["enum"]) for c in CLASSES}

        def cls(code):
            return next(c for c, codes in lists.items() if code in codes)
        self.assertEqual({cls(c) for c in ("WRITES_DISABLED", "RATE_LIMITED", "NO_PERMITTING_RULE", "MAGNITUDE_EXCEEDS_BOUND", "PROHIBITED_CAPABILITY", "TARGET_FROZEN")}, {"NOT_PERMITTED"})
        self.assertEqual(cls("OUTCOME_UNKNOWN"), "OUTCOME_UNCONFIRMED")  # never success (AGENT-07, INV-07)
        self.assertEqual(cls("NOT_FOUND_OR_NOT_AUTHORIZED"), "NOT_AVAILABLE")
        self.assertEqual(cls("UNAUTHENTICATED"), "CREDENTIALS_REFUSED")
        for c in CLASSES:
            self.assertIsNone(re.search(r"RATE|BRAKE|LIMIT|KEY|SIGNATURE|DELEGATION|THRESHOLD|POLICY", c), c)

    def test_the_agent_body_carries_a_class_never_a_code(self):  # PERD §40.1 'Never shown'
        body = self.v5["AgentErrorBody"]
        self.assertEqual(sorted(body["properties"]), ["correlation_id", "message", "reason_class"])
        self.assertIs(body["additionalProperties"], False)
        ok = {"error": {"reason_class": "NOT_PERMITTED", "message": "This action is not permitted.", "correlation_id": "corr_01JSYNTHETIC0000000000000"}}
        self.assertEqual(errs("errors.v5", ok, "AgentErrorEnvelope"), [])
        with_code = {"error": dict(ok["error"], code="WRITES_DISABLED")}
        self.assertNotEqual(errs("errors.v5", with_code, "AgentErrorEnvelope"), [])
        with_number = {"error": dict(ok["error"], message="limit 50000 reached")}
        self.assertNotEqual(errs("errors.v5", with_number, "AgentErrorEnvelope"), [])


class CommonV3(unittest.TestCase):
    def setUp(self):
        self.v2 = SCHEMAS["common.v2.json"]["$defs"]
        self.v3 = SCHEMAS["common.v3.json"]["$defs"]

    def test_v2_is_carried_unchanged_and_three_ids_are_added(self):  # AGENT-15
        self.assertEqual(list(self.v3), list(self.v2) + ["ProposalId", "AgentId", "AgentKeyId"])
        for name, definition in self.v2.items():
            with self.subTest(name):
                if name in REWORDED["common.v3.json"]:
                    self.assertEqual(without_description(self.v3[name]), without_description(definition))
                else:
                    self.assertEqual(self.v3[name], definition)

    def test_each_new_id_has_its_own_prefix(self):  # PERD §32.3: <prefix>_<ULID>; the three identity fields are kept apart (D2)
        cases = {"ProposalId": ("prp_01JSYNTHETIC00000000000000", "dlg_01JSYNTHETIC00000000000000"),
                 "AgentId": ("agt_01JSYNTHETIC00000000000000", "usr_01JSYNTHETIC00000000000000"),
                 "AgentKeyId": ("agk_01JSYNTHETIC00000000000000", "agt_01JSYNTHETIC00000000000000")}
        for name, (good, bad) in cases.items():
            with self.subTest(name):
                self.assertEqual(errs("common.v3", good, name), [])
                self.assertNotEqual(errs("common.v3", bad, name), [])
        prefixes = [re.match(r"\^([a-z]+)_", d["pattern"]).group(1) for d in self.v3.values() if isinstance(d.get("pattern"), str) and re.match(r"\^[a-z]+_\[", d["pattern"])]
        for new in ("prp", "agt", "agk"):  # IntentId and IntentRef share int_ on main; only the new prefixes are checked here
            self.assertEqual(prefixes.count(new), 1, new)


if __name__ == "__main__":
    unittest.main()
