"""TRU-RELEASE-2b, record-event.v4 minor 4.15 (A2026, A1828, A1062, Interim; PERD REQ-TRU-001, REQ-TRU-017, REQ-AUD-001; SoT v1.18 §39, §43.6; AGENT-15): DECISION_MADE records the mode in force
and whether the request needed a write.

A2026: DECISION_MADE records the mode and whether a write was needed; SHADOW records the decision it would have made. The two members go into the Record event's payload and NOT into the signed
decision record: decision-record.v1, v2 and v3 are unchanged, byte for byte (the pins below), so a signature over a decision record stays valid. Before this minor DECISION_MADE had no payload
definition (it was written as 3.0, free-form under the payload guard); this minor defines the whole payload, closed, with every member the writer has written since SEC-20. PRODUCER_PAYLOADS
are the payloads trust/recorder's own tests expect. The definition goes into v5 byte for byte (A1062) and into v6 with the references read from common.v3 (A1828). SYNTHETIC data only (AGENT-25)."""
import hashlib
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

TYPE = "DECISION_MADE"
PAYLOAD = "DecisionMadePayload"
VERSIONS = ("v4", "v5", "v6")
MEMBERS = {"decision_id", "decision_outcome", "reason_codes", "sig_key_id", "policy_id", "policy_version", "disposition_decision_id", "confirmation_event_id", "confirmation_binding_hash",
           "clarification_id", "confirmation_request_id", "write_needed", "mode"}
REQUIRED = {"decision_id", "decision_outcome", "reason_codes", "sig_key_id"}
HASH = "sha256:" + "ab" * 32
PRODUCER_PAYLOADS = [
    # a read: no write was needed, so no mode was consulted
    {"decision_id": "dec_01SYNTH0001", "decision_outcome": "ALLOW", "reason_codes": ["synth.reason.permitted"], "sig_key_id": "core-trust.ed25519.1", "policy_id": "synth.pol",
     "policy_version": "synth.pol@3.1", "write_needed": False},
    # an ASSISTED write the named approver approved
    {"decision_id": "dec_01SYNTH0002", "decision_outcome": "ALLOW", "reason_codes": ["synth.reason.permitted"], "sig_key_id": "core-trust.ed25519.1", "policy_id": "synth.pol",
     "policy_version": "synth.pol@3.1", "confirmation_event_id": "cfe_01SYNTH0002", "confirmation_binding_hash": HASH, "confirmation_request_id": "cfr_01SYNTH0002",
     "write_needed": True, "mode": "ASSISTED"},
    # a GOVERNED write
    {"decision_id": "dec_01SYNTH0003", "decision_outcome": "ALLOW", "reason_codes": ["synth.reason.permitted"], "sig_key_id": "core-trust.ed25519.1", "policy_id": "synth.pol",
     "policy_version": "synth.pol@3.1", "write_needed": True, "mode": "GOVERNED"},
    # SHADOW: the decision it would have made (ALLOW), with no grant: the mode says so
    {"decision_id": "dec_01SYNTH0004", "decision_outcome": "ALLOW", "reason_codes": ["synth.reason.permitted"], "sig_key_id": "core-trust.ed25519.1", "policy_id": "synth.pol",
     "policy_version": "synth.pol@3.1", "write_needed": True, "mode": "SHADOW"},
    # a CONFIRM, a CLARIFY and an escalation that names its disposition
    {"decision_id": "dec_01SYNTH0005", "decision_outcome": "CONFIRM", "reason_codes": ["synth.reason.confirmation_required"], "sig_key_id": "core-trust.ed25519.1", "policy_id": "synth.pol",
     "policy_version": "synth.pol@3.1", "confirmation_request_id": "cfr_01SYNTH0005", "write_needed": True, "mode": "ASSISTED"},
    {"decision_id": "dec_01SYNTH0006", "decision_outcome": "CLARIFY", "reason_codes": ["AMBIGUOUS_COUNTERPARTY"], "sig_key_id": "core-trust.ed25519.1", "clarification_id": "clr_01SYNTH0006",
     "write_needed": False},
    {"decision_id": "dec_01SYNTH0007", "decision_outcome": "ESCALATE", "reason_codes": [], "sig_key_id": "core-trust.ed25519.1", "policy_id": "synth.pol", "policy_version": "synth.pol@3.1",
     "disposition_decision_id": "dec_01SYNTH0003", "write_needed": True, "mode": "GOVERNED"},
]
# The decision record is what Trust signs; this minor does not touch it (A2026). Pins of the files as they were on the base of this change.
DECISION_RECORD_SHA256 = {
    "decision-record.v1.json": "d8a89c75719a08994ee147a5e6cb5d2403723cff02de92489071714eb56d5a18",
    "decision-record.v2.json": "efc51ee3282fea8cfe8dedf5c8fb7ce960a7e972bdd24b8945fb37984c33a2bd",
    "decision-record.v3.json": "76826916c2fcb5ba1ea37d0e286dfa64054885db2c79d9891e4d412962fc7eaa",
}


def defs(version):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


class DecisionMade(unittest.TestCase):
    def setUp(self):
        for version in VERSIONS:
            self.assertIn(PAYLOAD, defs(version), f"record-event.{version} defines no payload for {TYPE} (A2026)")

    def errs(self, doc, version="v4"):
        return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, PAYLOAD).iter_errors(doc))

    def refused(self, doc):
        for version in VERSIONS:
            self.assertNotEqual(self.errs(doc, version), [], f"record-event.{version} admits {doc}")

    def payload(self, i=2, **over):
        return dict(PRODUCER_PAYLOADS[i], **over)


class TheMinor(DecisionMade):
    def test_the_table_names_the_minor_and_the_payload(self):  # A1136: a writer of the type puts 4.15 on it
        self.assertEqual(TABLE[TYPE]["schema_version"], "4.15")
        self.assertEqual(TABLE[TYPE]["payload"], PAYLOAD)
        self.assertEqual(drift.PAYLOAD_MINOR[PAYLOAD], "4.15")

    def test_no_event_type_is_added(self):  # AGENT-15: additive; DECISION_MADE is a type of record-event.v3
        self.assertIn(TYPE, SCHEMAS["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"])
        self.assertEqual(len(defs("v4")["RecordEventType"]["enum"]), 76)

    def test_each_description_names_the_minor_and_the_ruling(self):
        for version in VERSIONS:
            text = SCHEMAS[f"record-event.{version}.json"]["description"]
            for needle in ("Minor 4.15", "A2026", TYPE, PAYLOAD):
                with self.subTest(version=version, needle=needle):
                    self.assertIn(needle, text)

    def test_the_signed_decision_record_is_not_touched(self):  # A2026: members go to the Record event, not to the decision record
        for name, want in DECISION_RECORD_SHA256.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256((ROOT / "contracts" / "schemas" / name).read_bytes()).hexdigest(), want)
        for name in ("decision-record.v2.json", "decision-record.v3.json"):
            props = SCHEMAS[name]["properties"]
            self.assertNotIn("write_needed", props)
            self.assertNotIn("mode", props)


class TheDefinition(DecisionMade):
    def test_it_is_a_closed_object_with_five_required_members(self):
        d = defs("v4")[PAYLOAD]
        self.assertEqual((d["type"], set(d["properties"]), set(d["required"]), d["additionalProperties"]), ("object", MEMBERS, REQUIRED, False))

    def test_v5_and_v6_carry_it(self):  # A1062, A1828
        self.assertEqual(defs("v5")[PAYLOAD], defs("v4")[PAYLOAD])
        self.assertEqual(json.dumps(defs("v6")[PAYLOAD]), json.dumps(defs("v4")[PAYLOAD]).replace("/common.v1.json", "/common.v3.json"))

    def test_the_two_new_members_are_the_contracts_own_shapes(self):  # no shape and no limit is invented here (AGENT-16)
        props = defs("v4")[PAYLOAD]["properties"]
        self.assertEqual(props["write_needed"]["type"], "boolean")
        self.assertEqual(props["mode"]["$ref"], "https://contracts.noema.invalid/mode-config.v1.json#/$defs/WriteMode")


class ThePayload(DecisionMade):
    def test_every_payload_the_producers_tests_expect_is_valid(self):
        for version in VERSIONS:
            for doc in PRODUCER_PAYLOADS:
                with self.subTest(version=version, doc=doc["decision_id"]):
                    self.assertEqual(self.errs(doc, version), [])

    def test_a_required_member_may_not_be_left_out(self):
        for member in sorted(REQUIRED):
            with self.subTest(member):
                doc = self.payload()
                del doc[member]
                self.refused(doc)

    def test_write_needed_is_a_boolean_never_a_word_or_a_number(self):
        for value in ("true", "yes", 1, 0, None, "NEEDED"):
            with self.subTest(value):
                self.refused(self.payload(write_needed=value))

    def test_the_mode_is_one_of_the_write_modes_and_never_text(self):  # SoT v1.18 §39
        for mode in ("ASSISTED", "GOVERNED", "SHADOW", "OFF"):
            self.assertEqual(self.errs(self.payload(mode=mode)), [], mode)
        for mode in ("READ", "assisted", "AUTO", "", None, 3, "the operator said so"):
            with self.subTest(mode):
                self.refused(self.payload(mode=mode))

    def test_a_decision_that_needed_no_write_or_did_not_ask_names_no_mode(self):  # no capability was asked about, so there is no mode to record
        self.refused(self.payload(0, mode="GOVERNED"))
        doc = self.payload(2)
        del doc["write_needed"]
        self.refused(doc)  # a mode with no write_needed: unknown is not a write

    def test_an_early_decision_that_never_reached_the_write_question_leaves_write_needed_out(self):  # unknown, never false
        doc = self.payload(5)
        del doc["write_needed"]
        for version in VERSIONS:
            self.assertEqual(self.errs(doc, version), [])

    def test_it_is_closed(self):  # no identity, no target, no free text; the time and the tenant are the event's own
        for extra, value in (("tenant_id", "ten_synth01"), ("principal_id", "usr_synth01"), ("target_ref", "synth:1"), ("at", "2026-12-23T10:00:00Z"), ("message", "x"),
                             ("capability_id", "synth.cap.x"), ("would_have_outcome", "ALLOW"), ("grant_id", "grt_synth01")):
            with self.subTest(extra):
                self.refused(self.payload(**{extra: value}))

    def test_an_outcome_outside_the_closed_set_is_refused(self):
        for value in ("allow", "SHADOW", "", None, "MAYBE"):
            with self.subTest(value):
                self.refused(self.payload(decision_outcome=value))

    def test_the_key_is_a_signing_key_id_and_the_ids_are_ids(self):
        for member, value in (("sig_key_id", "hmac.1"), ("sig_key_id", ""), ("decision_id", "int_synth0001"), ("confirmation_event_id", "cfr_01SYNTH0002"),
                              ("confirmation_request_id", "cfe_01SYNTH0002"), ("clarification_id", "cfr_01SYNTH0002"), ("confirmation_binding_hash", "abc"), ("policy_version", "synth.pol")):
            with self.subTest(member=member, value=value):
                self.refused(self.payload(1, **{member: value}))


if __name__ == "__main__":
    unittest.main()
