"""UI-08, record-event.v4 minor 4.19 (the Steward's O9 of docs#485; PERD REQ-AUD-001, REQ-TRU-017, REQ-TRU-007; SoT INV-03, INV-04, INV-07, INV-12, INV-17; AGENT-13, AGENT-15; A2381):
HOLD_DECISION_RECORDED, the one Record event an operator's decision on a held action writes (override, refuse, re-check, or a recorded outcome).

O9: the Record keeps the hold reason, the evidence snapshot, the override reason, the approver, the time, the policy version and the resulting decision. The approver and the time are the event's own
actor and `at`. The hold reason and the evidence snapshot are in the hold's own stored row (migration 0243); the event carries their hash, so the Record proves what the operator was shown. The operator's
words are carried as a hash (AGENT-13: no free text of a person in the Record; the text itself is the decision row's, checked against this hash). A recorded outcome is the operator's attestation and
never a verdict (INV-04). The type and the definition go into v5 byte for byte (A1062) and into v6 (A1828). The minor is numbered after 4.18 (noema#1797), the highest claimed on an open pull
request on 30 Dec 2026; the pull request that merges second renumbers (A2304). SYNTHETIC data only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import drift  # noqa: E402
from validate import load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
ROOT = Path(__file__).resolve().parents[2]
TABLE = json.loads((ROOT / "contracts" / "record-event-versions.json").read_text(encoding="utf-8"))["versions"]

TYPE = "HOLD_DECISION_RECORDED"
PAYLOAD = "HoldDecisionRecordedPayload"
VERSIONS = ("v4", "v5", "v6")
H = "sha256:" + "ab" * 32
GOOD = {"hold_ref": "hld_aa1", "hold_version": "v1_0123456789abcdef", "decision": "OVERRIDE", "reason_hash": H, "reason_masked": "Checked by hand.", "evidence_hash": H, "policy_version": "refunds@1.2"}
REASON_CAP = 500  # O9: the Founder-approved cap of the operator's words, as the contract's outer bound; the enterprise's own cap is configuration and may be lower


def defs(version):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


class Held(unittest.TestCase):
    def setUp(self):
        for version in VERSIONS:
            self.assertIn(TYPE, defs(version)["RecordEventType"]["enum"], f"record-event.{version} has no event type for an operator's decision on a held action")
            self.assertIn(PAYLOAD, defs(version), f"record-event.{version} defines no payload for {TYPE}")

    def errs(self, doc, version="v4"):
        return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, PAYLOAD).iter_errors(doc))

    def refused(self, doc):
        for version in VERSIONS:
            self.assertNotEqual(self.errs(doc, version), [], f"record-event.{version} admits {doc}")


class TheMinor(Held):
    def test_the_table_names_the_minor_and_the_payload(self):  # A1136
        self.assertEqual(TABLE[TYPE], {"schema_version": "4.19", "payload": PAYLOAD})
        self.assertEqual(drift.PAYLOAD_MINOR[PAYLOAD], "4.19")

    def test_it_is_a_new_type_and_the_last_of_v4(self):  # AGENT-15: additive; a v3 event of the type never existed
        self.assertNotIn(TYPE, SCHEMAS["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"])
        self.assertEqual(defs("v4")["RecordEventType"]["enum"][-2], TYPE)  # the last of 4.19; 4.20 (PGE-02) appends CONNECTION_CHANGED after it
        self.assertEqual(drift.MINOR_EVENT_TYPES[-2], TYPE)

    def test_each_description_names_the_minor_and_the_rules(self):
        for version in VERSIONS:
            text = SCHEMAS[f"record-event.{version}.json"]["description"]
            for needle in ("Minor 4.19", "O9", TYPE, PAYLOAD):
                with self.subTest(version=version, needle=needle):
                    self.assertIn(needle, text)
            for needle in ("never a verdict", "a hash", "never the unmasked words"):
                with self.subTest(version=version, needle=needle):
                    self.assertIn(needle, defs(version)[PAYLOAD]["description"])


class TheDefinition(Held):
    def test_it_is_a_closed_object_with_six_required_members_and_two_optional(self):
        d = defs("v4")[PAYLOAD]
        self.assertEqual(d["type"], "object")
        self.assertEqual(list(d["properties"]), ["hold_ref", "hold_version", "decision", "reason_hash", "reason_masked", "evidence_hash", "policy_version", "observed"])
        self.assertEqual(sorted(d["required"]), ["decision", "evidence_hash", "hold_ref", "hold_version", "policy_version", "reason_hash"])
        self.assertIs(d["additionalProperties"], False)
        for version in VERSIONS:
            self.assertEqual(self.errs(GOOD, version), [])

    def test_the_decisions_are_the_four_a_hold_takes(self):  # O9: override, refuse; for a sent-result-unknown hold only re-check and record outcome
        self.assertEqual(defs("v4")[PAYLOAD]["properties"]["decision"]["enum"], ["OVERRIDE", "REFUSE", "RECHECK", "RECORD_OUTCOME"])
        for decision in ("OVERRIDE", "REFUSE", "RECHECK"):
            for version in VERSIONS:
                self.assertEqual(self.errs(dict(GOOD, decision=decision), version), [])
        for decision in ("APPROVE", "override", "EXECUTE", "RELEASE", "", None, 1, "VERIFIED"):
            with self.subTest(decision=decision):
                self.refused(dict(GOOD, decision=decision))

    def test_a_recorded_outcome_carries_what_the_operator_saw_and_nothing_stronger(self):  # INV-04: attested, never verified
        for seen in ("HAPPENED", "DID_NOT_HAPPEN"):
            for version in VERSIONS:
                self.assertEqual(self.errs(dict(GOOD, decision="RECORD_OUTCOME", observed=seen), version), [])
        for seen in ("VERIFIED", "ACHIEVED", "happened", "", None, True):
            with self.subTest(seen=seen):
                self.refused(dict(GOOD, decision="RECORD_OUTCOME", observed=seen))
        self.assertIn("never a verdict", defs("v4")[PAYLOAD]["description"])

    def test_the_operators_words_are_a_hash_and_the_masked_text_and_no_other_member_carries_them(self):  # AGENT-13, O9: the Record alone proves who gave what reason
        for name in ("reason", "reason_text", "note", "comment", "text", "message", "operator", "approver", "principal_id", "tenant_id", "verdict", "allowed", "override_allowed"):
            with self.subTest(member=name):
                self.refused(dict(GOOD, **{name: "synthetic"}))
        for value in ("", "sha256:abc", "ab" * 32, "sha256:" + "AB" * 32, "plain words", None, 7):
            with self.subTest(value=value):
                self.refused(dict(GOOD, reason_hash=value))
                self.refused(dict(GOOD, evidence_hash=value))

    def test_the_masked_words_are_text_within_the_cap_and_never_more(self):  # O9: masked by the standard redactor and capped; the hash is of the unmasked text
        for value in ("Checked by hand.", "x", "é" * REASON_CAP, "x" * REASON_CAP, ""):  # empty only for a re-check: the writer's tests say so, a schema cannot
            for version in VERSIONS:
                with self.subTest(value=value[:10], version=version):
                    self.assertEqual(self.errs(dict(GOOD, reason_masked=value), version), [])
        for value in ("x" * (REASON_CAP + 1), None, 7, ["a"], {"a": 1}, True):
            with self.subTest(value=str(value)[:10]):
                self.refused(dict(GOOD, reason_masked=value))
        self.assertEqual(defs("v4")[PAYLOAD]["properties"]["reason_masked"]["maxLength"], REASON_CAP)

    def test_the_masked_words_carry_the_digit_run_pattern_of_the_answer_the_overlay_reads(self):  # the Architect's ruling of 31 Dec 2026, carry-over item 3: the same pattern as customer-answer.v1 `found`
        answer = SCHEMAS["customer-answer.v1.json"]["properties"]["found"]["items"]["pattern"]
        for version in VERSIONS:
            self.assertEqual(defs(version)[PAYLOAD]["properties"]["reason_masked"]["pattern"], answer, version)
        for text in ("1234567890", "1234 5678 9", "12-34-56-78-9", "12345", "\u0661\u0662\u0663\u0664\u0665"):
            with self.subTest(text=text):
                self.refused(dict(GOOD, reason_masked=text))
        for text in ("*****6789 was checked", "Order 1234 checked", "Checked by hand."):
            for version in VERSIONS:
                self.assertEqual(self.errs(dict(GOOD, reason_masked=text), version), [], text)

    def test_the_masked_words_are_optional_in_the_schema_so_the_change_is_additive(self):  # AGENT-15: the writer always writes them; the writer's tests, not a schema, say so
        doc = {k: v for k, v in GOOD.items() if k != "reason_masked"}
        for version in VERSIONS:
            self.assertEqual(self.errs(doc, version), [])
        self.assertNotIn("reason_masked", defs("v4")[PAYLOAD]["required"])

    def test_the_hold_and_its_version_are_of_their_own_shapes(self):
        for ref in ("", "hld_", "hld_a", "hof_aa1", "dec_aa1", "hld_" + "a" * 33, "HLD_aa1", None, 3):
            with self.subTest(ref=ref):
                self.refused(dict(GOOD, hold_ref=ref))
        for version in ("", "short", "has space 0123456789", "x" * 129, None, 1):
            with self.subTest(version=version):
                self.refused(dict(GOOD, hold_version=version))

    def test_the_policy_version_is_a_policy_and_a_version(self):
        for value in ("", "1.2", "refunds", "@1.2", None):
            with self.subTest(value=value):
                self.refused(dict(GOOD, policy_version=value))

    def test_every_required_member_is_required(self):
        for name in ("hold_ref", "hold_version", "decision", "reason_hash", "evidence_hash", "policy_version"):
            with self.subTest(name=name):
                self.refused({k: v for k, v in GOOD.items() if k != name})

    def test_v5_and_v6_carry_it(self):  # A1062, A1828
        for name in (PAYLOAD, "HoldRef", "HoldVersion"):
            self.assertEqual(defs("v5")[name], defs("v4")[name])
            self.assertEqual(json.dumps(defs("v6")[name]), json.dumps(defs("v4")[name]).replace("common.v1.json", "common.v3.json"))


if __name__ == "__main__":
    unittest.main()
