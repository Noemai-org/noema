"""Record-event.v4 minor 4.15 (A2156, A2157, A1062, A1828, Interim; TRU-14; PERD REQ-TRU-001, REQ-TRU-002, REQ-EXP-003, REQ-AUD-001; INV-12, INV-13; AGENT-13, AGENT-15).

TRUST_REFUSED gains two payload forms beside 4.11's: a refusal at T1 with no admitted intent, and the one summary that counts one principal's refusals beyond the enterprise's limit.
EXPLANATION_RENDERED gains one beside 4.14's: a REJECT with no evidence read and no slot, named by its template and its decision, with no claim. No type is added, and no definition of an earlier
minor changes. SYNTHETIC data only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import drift  # noqa: E402
from validate import FIXTURES, ROOT, load_schemas, load_strict, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
TABLE = json.loads((ROOT / "contracts" / "record-event-versions.json").read_text(encoding="utf-8"))["versions"]
VERSIONS = ("v4", "v5", "v6")
REF = "#/$defs/"
NO_INTENT, SUMMARY, NO_CLAIM = "TrustRefusedNoIntentPayload", "TrustRefusedSummaryPayload", "ExplanationNoClaimPayload"
UNIONS = {"TRUST_REFUSED": ("TrustRefusedServedPayload", ["TrustRefusedPayload", NO_INTENT, SUMMARY]),
          "EXPLANATION_RENDERED": ("ExplanationRenderedServedPayload", ["ExplanationRenderedPayload", NO_CLAIM])}
FORMS = (NO_INTENT, SUMMARY, NO_CLAIM)
NEW_DEFS = [*FORMS, *(name for name, _ in UNIONS.values())]
H = "sha256:" + "ab" * 32
GOOD = {
    NO_INTENT: {"reason_codes": ["INTENT_INVALID"], "principal_ref": "usr_synth0001", "reference_hash": H},
    SUMMARY: {"principal_ref": "usr_synth0001", "refused_count": 12345, "counted_from": "2026-12-25T09:00:00Z", "counted_to": "2026-12-25T09:59:59Z"},
    NO_CLAIM: {"decision_id": "dec_synth0001", "claims": [], "validator_result": "PASSED", "template_id": "en/synth.no/NOT_DONE", "template_version": H},
}
DECIDED = {"decision_id": "dec_synth0001", "reason_codes": ["NOT_AUTHORIZED"]}
CLAIMED = {"claims": [{"text": "It is done.", "disclosed_refs": [], "bound_fact_status": None}], "validator_result": "PASSED", "template_id": "en/synth.no/NOT_DONE", "template_version": H}


def defs(version):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


def errs(definition, doc, version="v4"):
    return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, definition).iter_errors(doc))


class Minor415(unittest.TestCase):
    def setUp(self):
        for version in VERSIONS:
            for name in NEW_DEFS:
                self.assertIn(name, defs(version), f"record-event.{version} does not define {name}")


class TheMinor(Minor415):
    def test_v5_and_v6_carry_the_same_definitions(self):  # A1062, A1828
        for name in NEW_DEFS:
            self.assertEqual(defs("v5")[name], defs("v4")[name])
            self.assertEqual(json.dumps(defs("v6")[name]), json.dumps(defs("v4")[name]).replace("/common.v1.json", "/common.v3.json"))

    def test_each_description_names_the_minor(self):
        for version in VERSIONS:
            text = SCHEMAS[f"record-event.{version}.json"]["description"]
            for needle in ("Minor 4.15", "A2156", "A2157", *NEW_DEFS):
                self.assertIn(needle, text, version)

    def test_it_adds_no_event_type(self):
        self.assertEqual(drift.MINOR_EVENT_TYPES, ["TRIPWIRE_FIRED", "TRUST_REFUSED", "HANDOFF_OPENED", "POLICY_NO_RULE_MATCHED", "HOLD_DECISION_RECORDED", "CONNECTION_CHANGED"])  # 4.19 (O9) appends its type after the last of 4.14; this minor adds none

    def test_the_table_keeps_what_the_writers_write_and_lists_the_new_minor(self):  # A1136: no writer changes with this minor
        self.assertEqual(TABLE["TRUST_REFUSED"], {"schema_version": "4.14", "payload": "TrustRefusedPayload", "also_written_as": ["4.15"]})
        self.assertEqual(TABLE["EXPLANATION_RENDERED"],
                         {"schema_version": "4.14", "payload": "ExplanationRenderedPayload", "also_written_as": ["3.0", "4.15"]})

    def test_a_union_is_exactly_the_forms_of_its_type(self):
        for union, forms in UNIONS.values():
            self.assertEqual(defs("v4")[union]["anyOf"], [{"$ref": REF + f} for f in forms])

    def test_every_fixture_is_valid_or_refused_for_the_keyword_it_names(self):
        for version in ("v4", "v6"):
            expectations = load_strict(FIXTURES / "invalid" / f"record-event.{version}" / "expectations.json")
            for name in FORMS:
                valid = sorted((FIXTURES / "valid" / f"record-event.{version}").glob(f"{name}__*.json"))
                invalid = sorted((FIXTURES / "invalid" / f"record-event.{version}").glob(f"{name}__*.json"))
                self.assertGreaterEqual(len(valid), 1)
                self.assertGreaterEqual(len(invalid), 3)
                for path in valid:
                    self.assertEqual(errs(name, load_strict(path), version), [], path.name)
                for path in invalid:
                    self.assertIn(expectations[path.name], {e.validator for e in errs(name, load_strict(path), version)}, path.name)


class TheForms(Minor415):
    def test_each_is_closed_and_asks_for_every_member_but_the_answer(self):
        for name in FORMS:
            d = defs("v4")[name]
            self.assertEqual((d["type"], d["additionalProperties"]), ("object", False))
            self.assertEqual(set(d["properties"]) - set(d["required"]), {"answer"} if name == NO_CLAIM else set())
            self.assertEqual(set(d["required"]), set(GOOD[name]))
            self.assertEqual(errs(name, GOOD[name]), [])
            for member in GOOD[name]:
                self.assertTrue(errs(name, {k: v for k, v in GOOD[name].items() if k != member}), f"{name} without {member}")

    def test_a_payload_is_of_one_form_only(self):  # a reader tells the forms apart by their members
        every = {"TrustRefusedPayload": DECIDED, "ExplanationRenderedPayload": CLAIMED, **GOOD}
        for union, forms in UNIONS.values():
            for form in forms:
                self.assertEqual(errs(union, every[form]), [])
                self.assertEqual([f for f in forms if not errs(f, every[form])], [form])

    def test_a_refusal_with_no_intent_names_no_decision_no_grant_and_no_reference(self):  # A2156, AGENT-13
        for extra in ("decision_id", "grant_id", "intent_id", "reference", "message", "tenant_id", "correlation_id"):
            self.assertTrue(errs(NO_INTENT, dict(GOOD[NO_INTENT], **{extra: "dec_synth0001"})), extra)
        for value in ("int_synth0001@1", "sha256:", H.upper(), None):
            self.assertTrue(errs(NO_INTENT, dict(GOOD[NO_INTENT], reference_hash=value)))

    def test_the_refusal_code_and_the_principal_have_the_shapes_the_contracts_already_have(self):
        d = defs("v4")
        # the decision form reads enums.v5 since 4.14 (A2285: one code more, CAPABILITY_MODE_NOT_SET, which a refusal with no intent never has); the other form keeps enums.v3
        decision = json.loads(json.dumps(d["TrustRefusedPayload"]["properties"]["reason_codes"]["items"]).replace("enums.v5.json", "enums.v3.json"))
        self.assertEqual(d[NO_INTENT]["properties"]["reason_codes"]["items"], decision)
        for name in (NO_INTENT, SUMMARY):
            self.assertTrue(d[name]["properties"]["principal_ref"]["$ref"].endswith("/PrincipalId"))

    def test_a_summary_counts_at_least_one_and_carries_no_limit(self):  # AGENT-16
        for count in (0, -1, 1.5, "3", None):
            self.assertTrue(errs(SUMMARY, dict(GOOD[SUMMARY], refused_count=count)), count)
        self.assertTrue(errs(SUMMARY, dict(GOOD[SUMMARY], limit=3)))

    def test_the_explanation_carries_no_claim_at_all(self):  # A2157, INV-13
        for claims in (CLAIMED["claims"], ["It is done."], None):
            self.assertTrue(errs(NO_CLAIM, dict(GOOD[NO_CLAIM], claims=claims)))
        answer = load_strict(FIXTURES / "valid" / "record-event.v4" / "ExplanationRenderedPayload__with_the_structured_answer.json")["answer"]
        self.assertEqual(errs(NO_CLAIM, dict(GOOD[NO_CLAIM], answer=answer)), [])

    def test_an_explanation_with_no_decision_still_needs_a_claim(self):  # every other text without a fact keeps the empty status
        self.assertTrue(errs("ExplanationRenderedServedPayload", dict(CLAIMED, claims=[])))
        self.assertTrue(errs("ExplanationRenderedServedPayload", dict(CLAIMED, decision_id="dec_synth0001")))

    def test_no_definition_names_an_industry(self):  # INV-14
        import re
        words = re.compile(r"ledger|customer|payment|refund|debit|credit|beneficiar|settlement|dispute|\bloan|reversal|\bNGN\b|account", re.I)
        for name in NEW_DEFS:
            self.assertIsNone(words.search(json.dumps(defs("v4")[name])), name)


if __name__ == "__main__":
    unittest.main()
