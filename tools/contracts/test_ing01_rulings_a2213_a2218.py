"""ING-01: the Architect's rulings A2213 to A2218 (25 Dec 2026) in the agent-access contracts. Each test names its ruling and the design section.
Written before the contract changes and seen failing. SYNTHETIC values only (AGENT-25)."""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
FIXTURES = ROOT / "contracts" / "fixtures" / "valid"


def fixture(schema: str, name: str) -> dict:
    return json.loads((FIXTURES / schema / name).read_text())


def errors(schema: str, doc: dict, definition: str | None = None) -> list:
    return list(validator_for(f"{schema}.v1", SCHEMAS, REGISTRY, definition).iter_errors(doc))


def schema(name: str) -> dict:
    return SCHEMAS[f"{name}.v1.json"]


SIG_TRUST = {"key_id": "core-trust.ed25519.1", "value": "abababababababababababababababababababababababababababababababababababababababababababababababababababababababababababababababab"}
SIG_EXECUTION = {"key_id": "core-execution.ed25519.1", "value": "abababababababababababababababababababababababababababababababababababababababababababababababababababababababababababababababab"}
SIG_OUTCOME = {"key_id": "core-outcome.ed25519.1", "value": "abababababababababababababababababababababababababababababababababababababababababababababababababababababababababababababababab"}


class PassHeader(unittest.TestCase):
    """A2213: the attestation pass header is Noema-Attestation-Pass, always covered, read only by the door (§5.3)."""

    def test_the_covered_component_names_the_header(self):
        cc = schema("agent-request-signature")["$defs"]["CoveredComponent"]
        self.assertIn("noema-attestation-pass", cc["description"])
        self.assertNotIn("$comment", cc)

    def test_the_pass_contract_names_the_header_and_has_no_open_item(self):
        ap = schema("attestation-pass")
        self.assertIn("Noema-Attestation-Pass", ap["description"])
        self.assertNotIn("$comment", ap)


class Tag(unittest.TestCase):
    """A2215: the signature tag is noema-agent-v1; a signature without that tag is refused."""

    def test_the_tag_is_fixed(self):
        tag = schema("agent-request-signature")["properties"]["tag"]
        self.assertEqual(tag.get("const"), "noema-agent-v1")
        self.assertIn("tag", schema("agent-request-signature")["required"])

    def test_another_tag_is_refused(self):
        doc = fixture("agent-request-signature", "without_pass.json")
        self.assertEqual(errors("agent-request-signature", doc), [])
        for other in ("noema-agent-v2", "noema-agent-v1 ", "other", ""):
            bad = dict(doc, tag=other)
            with self.subTest(tag=other):
                self.assertNotEqual(errors("agent-request-signature", bad), [])
        missing = {k: v for k, v in doc.items() if k != "tag"}
        self.assertNotEqual(errors("agent-request-signature", missing), [])


class ConfirmationReasons(unittest.TestCase):
    """A2216: confirmation reasons are a closed list of codes in the contract; the pack holds the wording; no free text."""

    CODES = ["OPERATION_REQUIRES_CONFIRMATION", "ENTERPRISE_APPROVAL_REQUIRED", "STRONGER_SIGN_IN_REQUIRED", "NEW_OR_CHANGED_TARGET",
             "VALUE_SOURCE_NEEDS_CONFIRMATION", "OUTSIDE_STANDING_PERMISSION"]

    def test_the_list_is_exactly_the_six_codes(self):
        self.assertEqual(SCHEMAS["agent-access-common.v1.json"]["$defs"]["ConfirmationReason"]["enum"], self.CODES)

    def test_the_lock_carries_only_codes(self):
        lock = fixture("confirmation-lock", "lock.json")
        self.assertEqual(errors("confirmation-lock", lock), [])
        for code in self.CODES:
            with self.subTest(code=code):
                self.assertEqual(errors("confirmation-lock", dict(lock, why=[code])), [])
        for bad in (["WE_THINK_SO"], ["Please confirm this payment"], [], ["NEW_OR_CHANGED_TARGET", "NEW_OR_CHANGED_TARGET"], "NEW_OR_CHANGED_TARGET"):
            with self.subTest(why=bad):
                self.assertNotEqual(errors("confirmation-lock", dict(lock, why=bad)), [])


class ReceiptSigners(unittest.TestCase):
    """A2217, SoT §47.4: each part of an agent receipt is signed by the power that produced it; the outer receipt by the power that ended the proposal
    (Outcome when there is a result, including unknown; Trust when there is a refusal). No power signs another's fact."""

    def test_the_two_valid_receipts(self):
        for name in ("happened.json", "refusal.json", "unknown.json"):
            with self.subTest(name):
                self.assertEqual(errors("agent-receipt", fixture("agent-receipt", name)), [])

    def test_a_result_is_ended_and_signed_by_outcome(self):
        doc = fixture("agent-receipt", "happened.json")
        self.assertEqual(doc["ended_by"], "OUTCOME")
        for wrong in (SIG_TRUST, SIG_EXECUTION):
            with self.subTest(outer=wrong["key_id"]):
                self.assertNotEqual(errors("agent-receipt", dict(doc, sig=wrong)), [])
        self.assertNotEqual(errors("agent-receipt", dict(doc, ended_by="TRUST", sig=SIG_TRUST)), [])

    def test_an_unknown_result_is_still_outcomes(self):
        doc = fixture("agent-receipt", "unknown.json")
        self.assertEqual(doc["parts"]["verdict"]["result"], "UNKNOWN")
        self.assertEqual(doc["ended_by"], "OUTCOME")

    def test_a_refusal_is_ended_and_signed_by_trust(self):
        doc = fixture("agent-receipt", "refusal.json")
        self.assertEqual(doc["ended_by"], "TRUST")
        for wrong in (SIG_OUTCOME, SIG_EXECUTION):
            with self.subTest(outer=wrong["key_id"]):
                self.assertNotEqual(errors("agent-receipt", dict(doc, sig=wrong)), [])
        self.assertNotEqual(errors("agent-receipt", dict(doc, ended_by="OUTCOME", sig=SIG_OUTCOME)), [])

    def test_each_part_is_signed_only_by_its_own_power(self):
        doc = fixture("agent-receipt", "happened.json")
        cases = {"decision": (SIG_EXECUTION, SIG_OUTCOME), "dispatch": (SIG_TRUST, SIG_OUTCOME), "verdict": (SIG_TRUST, SIG_EXECUTION)}
        for part, wrongs in cases.items():
            for wrong in wrongs:
                bad = copy.deepcopy(doc)
                bad["parts"][part]["sig"] = wrong
                with self.subTest(part=part, signer=wrong["key_id"]):
                    self.assertNotEqual(errors("agent-receipt", bad), [])

    def test_a_refusal_has_no_dispatch_and_no_verdict(self):
        doc = fixture("agent-receipt", "refusal.json")
        happened = fixture("agent-receipt", "happened.json")
        for part in ("dispatch", "verdict"):
            bad = copy.deepcopy(doc)
            bad["parts"][part] = happened["parts"][part]
            with self.subTest(part=part):
                self.assertNotEqual(errors("agent-receipt", bad), [])

    def test_a_commitment_has_both_a_dispatch_and_a_verdict(self):
        doc = fixture("agent-receipt", "happened.json")
        for part in ("dispatch", "verdict"):
            bad = copy.deepcopy(doc)
            del bad["parts"][part]
            with self.subTest(missing=part):
                self.assertNotEqual(errors("agent-receipt", bad), [])

    def test_the_open_item_is_gone(self):
        self.assertNotIn("$comment", schema("agent-receipt"))


class Readings(unittest.TestCase):
    """A2218: noema#1860's safer readings as the Architect ruled them."""

    def test_4_timestamps_are_utc_ending_in_z(self):
        lock = fixture("confirmation-lock", "lock.json")
        self.assertEqual(errors("confirmation-lock", lock), [])
        for t in ("2026-12-25T10:00:00+01:00", "2026-12-25T09:00:00+00:00", "2026-12-25T09:00:00", "2026-12-25 09:00:00Z", "2026-12-25T09:00:00z"):
            with self.subTest(expires_at=t):
                self.assertNotEqual(errors("confirmation-lock", dict(lock, expires_at=t)), [])

    def test_5_four_options_is_a_ceiling_in_the_contract(self):
        tap = schema("proof-of-intent")["$defs"]["OneTap"]["properties"]["options"]
        question = schema("agent-reply")["$defs"]["Question"]["properties"]["options"]
        self.assertEqual(tap.get("maxItems"), 4)
        self.assertEqual(question.get("maxItems"), 4)

    def test_5_two_rounds_is_a_ceiling_in_the_contract(self):
        for where in (schema("proof-of-intent")["$defs"]["OneTap"], schema("agent-reply")["$defs"]["Question"]):
            with self.subTest(where.get("description", "")[:40]):
                self.assertIn("round", where["required"])
                self.assertEqual(where["properties"]["round"], {"$ref": "https://contracts.noema.invalid/agent-access-common.v1.json#/$defs/QuestionRound"})
        rnd = SCHEMAS["agent-access-common.v1.json"]["$defs"]["QuestionRound"]
        self.assertEqual((rnd["type"], rnd["minimum"], rnd["maximum"]), ("integer", 1, 2))

    def test_5_a_fifth_option_or_a_third_round_is_refused(self):
        reply = fixture("agent-reply", "resolve_question.json")
        self.assertEqual(errors("agent-reply", reply), [])
        q = reply["next"]["question"]
        five = copy.deepcopy(reply)
        five["next"]["question"]["options"] = [dict(q["options"][0], option_token=f"otk_SYNTHETICOPT{c}") for c in "ABCDE"]
        self.assertNotEqual(errors("agent-reply", five), [])
        four = copy.deepcopy(reply)
        four["next"]["question"]["options"] = [dict(q["options"][0], option_token=f"otk_SYNTHETICOPT{c}") for c in "ABCD"]
        self.assertEqual(errors("agent-reply", four), [])
        for r in (0, 3):
            bad = copy.deepcopy(reply)
            bad["next"]["question"]["round"] = r
            with self.subTest(round=r):
                self.assertNotEqual(errors("agent-reply", bad), [])

    def test_9_no_commitment_carries_a_failed_check(self):
        text = json.dumps(schema("commitment"))
        self.assertNotIn("FAILED", text)
        checks = schema("commitment")["$defs"]["Checks"]["properties"]
        recheck = schema("commitment")["$defs"]["AuthorityRecheck"]["properties"]
        for name, check in list(checks.items()) + list(recheck.items()):
            if "$ref" in check:
                continue
            with self.subTest(check=name):
                values = {check["const"]} if "const" in check else set(check["enum"])
                self.assertLessEqual(values, {"PASSED", "NOT_APPLICABLE"})

    def test_10_the_limits_list_is_closed(self):
        limits = schema("agent-receipt")["$defs"]["CheckLimit"]
        self.assertEqual(limits["enum"], ["TARGET_HONESTY_NOT_PROVEN", "OTHER_ROUTES_NOT_COVERED"])
        doc = fixture("agent-receipt", "happened.json")
        bad = copy.deepcopy(doc)
        bad["parts"]["verdict"]["check"]["limits"] = ["SOMETHING_ELSE"]
        self.assertNotEqual(errors("agent-receipt", bad), [])


if __name__ == "__main__":
    unittest.main()
