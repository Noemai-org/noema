"""CON-10, record-event.v4 minor 4.1 (A983; REQ-EXE-009, REQ-AUD-001; INV-31; AGENT-15): the payloads of EFFECT_SLOT_RESERVED and EFFECT_SLOT_DISPATCHED.

A minor change is made in place and keeps the file name (contracts/README.md; AGENT-15). The 4.0 content stays what it was: a test pins its canonical digest, everything except the description and the two new
payload definitions. The payloads are `$defs` of `record-event.v4.json` (a fixture named `<Def>__<case>.json` targets one). The chain writer is untouched: moving it to v4 is composed code, after G1
(A983, owner V). SYNTHETIC fixtures only (AGENT-25)."""
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
V4 = SCHEMAS["record-event.v4.json"]
NEW_DEFS = ["EffectSlotDispatchedPayload", "EffectSlotReservedPayload"]
LATER_OPTIONAL = {"EffectSlotDispatchedPayload": {"decision_id", "mode", "qualified_tier", "qualification_current", "correction", "rests_on_absence"}}  # minor 4.6 (A1662; test_gw1_record_event_v46.py)
LATER_DEFS = ["EffectFindingPayload", "ConnectorQualifiedPayload", "WorkOrderIssuedPayload"]  # minor 4.2 (A1047; test_con10_record_event_v42.py), minor 4.3 (A1090; test_rec16_record_event_v43.py): a later minor adds its own definitions; the 4.0 pin below leaves them out and nothing else
LATER_DEFS += ["EffectSlotAppliedPayload", "EffectSlotUnknownPayload", "EffectSlotReleasedPayload", "ExposureReservedPayload", "ExposureReleasedPayload", "ExposureRecordedPayload",
               "PostRemedyWatchOpenedPayload", "PostRemedyWatchClosedPayload", "IncidentOpenedPayload", "DispatchAttemptedServedPayload", "GrantSpentServedPayload", "ReceiptServedPayload",
               "VerificationReadTargetServedPayload", "VerificationReadServedPayload", "VerdictServedPayload", "WatchCreatedServedPayload", "RecoveryRequestedServedPayload", "RevalidationFailedPayload", "GrantVoidedPayload", "CircuitStateChangedPayload", "TripwireFiredPayload", "PolicyEvaluatedPayload", "TrustRefusedPayload", "SlaEvaluatedPayload", "HandoffOpenedPayload"]  # minor 4.4 (A1114; test_rec18_record_event_v44.py): the payload definitions
HELPER_DEFS = ["ExposureUnit", "PostRemedyWatchId", "IncidentId", "FindingId", "VerifierReason", "VerdictServedDocument"]  # minor 4.4: the definitions the new payloads use (none ends in "Payload"); names only, no assertion changed
LATER_DEFS += ["PlanCreatedPayload", "ConfirmationReceivedPayload", "ExplanationRenderedPayload"]  # minor 4.14 (A1956, A1957, TRU-15; test_g2_record_event_v414.py); names only
LATER_DEFS += ["TrustRefusedNoIntentPayload", "TrustRefusedSummaryPayload", "TrustRefusedServedPayload", "ExplanationNoClaimPayload", "ExplanationRenderedServedPayload"]  # minor 4.15 (A2156, A2157; test_g2_record_event_v415.py); names only
LATER_DEFS += ["DecisionMadePayload"]  # minor 4.16 (A2026; test_tru_record_event_v416.py); names only
LATER_DEFS += ["SigningOutageRecoveredPayload"]  # minor 4.18 (A2133; test_sec24_record_event_v418.py); names only
HELPER_DEFS += ["ConfirmationApproval", "ApprovalSignature", "ShownText"]  # minor 4.14, used by its payloads
HELPER_DEFS += ["CircuitState", "CircuitChangeReason"]  # minor 4.8 (A1548; test_cap01_record_event_v48.py), with CircuitStateChangedPayload above; names only, no assertion changed
LATER_DEFS += ["PolicyNoRuleMatchedPayload"]  # minor 4.14 (A2303; test_a2303_policy_no_rule_matched.py); names only
HELPER_DEFS += ["HandoffRef"]  # minor 4.13 (A1891; test_exe18_record_event_v413.py)
HELPER_DEFS += ["SigningOutageId", "SigningRefusedCounts"]  # minor 4.18, used by its payload (test_sec24_record_event_v418.py)
# The JSON of record-event.v4 (4.0) without its description: sorted keys, no spaces, ASCII escapes (json.dumps defaults). Computed from the file of main before 4.1 (noema#1203).
V4_0_DIGEST = "08c76378f168e46b6d65247a335bdb435deca373f7b4554151eaef9b095f3bcd"
MEMBERS = {"slot_key", "slot_epoch", "grant_id", "capability_id"}
GREEN_HASH = "sha256:bf335252619a5bde2634f91d988cca5d2ea8296fac9ea1f11937ea624777794c"


def errs(doc, definition=None):
    return list(validator_for("record-event.v4", SCHEMAS, REGISTRY, definition).iter_errors(doc))


def canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


def payload():
    return {"slot_key": "ref-0001|na", "slot_epoch": 1, "grant_id": "grt_3K9", "capability_id": "demo.cap.update_record"}


class TheFourPointZeroContentIsUntouched(unittest.TestCase):
    def test_everything_but_the_description_and_the_two_payload_definitions(self):  # AGENT-15
        rest = {key: value for key, value in V4.items() if key != "description"}
        rest["$defs"] = {name: definition for name, definition in V4["$defs"].items() if name not in NEW_DEFS + LATER_DEFS + HELPER_DEFS}
        types = rest["$defs"]["RecordEventType"]["enum"]
        self.assertEqual(types[-5:], ["TRIPWIRE_FIRED", "TRUST_REFUSED", "HANDOFF_OPENED", "POLICY_NO_RULE_MATCHED", "SIGNING_OUTAGE_RECOVERED"])  # minors 4.9 (A1768), 4.11 (A205), 4.13 (A1891) 4.14 (A2303) and 4.18 (A2133) append one type each and change no other (test_exe13_record_event_v49.py, test_tru14_record_event_v411.py)
        rest["$defs"]["RecordEventType"] = dict(rest["$defs"]["RecordEventType"], enum=types[:-5])
        kinds = rest["$defs"]["SecurityKind"]["enum"]
        self.assertEqual(kinds[-1], "PRINCIPAL_REFUSED")  # minor 4.17 (A2135) appends one kind (test_tru_release2c_principal_refused.py)
        rest["$defs"]["SecurityKind"] = dict(rest["$defs"]["SecurityKind"], enum=kinds[:-1])
        for name, value in (("SecurityKind", "TRIPWIRE_RULES_REFUSED"), ("GrantVoidReason", "CIRCUIT_OPEN")):  # minor 4.14 appends one value to each (test_g2_record_event_v414.py)
            values = rest["$defs"][name]["enum"]
            self.assertEqual(values[-1], value)
            rest["$defs"][name] = dict(rest["$defs"][name], enum=values[:-1])
        kinds = rest["$defs"]["SecurityKind"]["enum"]
        self.assertEqual(kinds[-1], "ANCHOR_CORRECTED")  # a kind of SECURITY_EVENT added in place (REC-07, REQ-AUD-007; AGENT-15), not an event type; minor 4.14's value follows it
        rest["$defs"]["SecurityKind"] = dict(rest["$defs"]["SecurityKind"], enum=kinds[:-1])
        description = rest["$defs"]["GrantVoidReason"]["description"]
        self.assertEqual(description.count(" Minor 4.14 adds CIRCUIT_OPEN"), 1)
        rest["$defs"]["GrantVoidReason"]["description"] = description.partition(" Minor 4.14 adds CIRCUIT_OPEN")[0]
        self.assertEqual(hashlib.sha256(json.dumps(rest, sort_keys=True, separators=(",", ":")).encode()).hexdigest(), V4_0_DIGEST)

    def test_the_description_names_the_minor_and_the_two_events(self):
        description = V4["description"]
        self.assertIn("4.1", description)
        self.assertIn("A983", description)
        for event_type in ("EFFECT_SLOT_RESERVED", "EFFECT_SLOT_DISPATCHED"):
            self.assertIn(event_type, description)


class ThePayloadDefinitions(unittest.TestCase):
    def test_the_two_definitions_exist_and_no_other_event_has_one(self):  # A983
        names = sorted(name for name in V4["$defs"] if name.endswith("Payload"))
        self.assertEqual(names, sorted(NEW_DEFS + LATER_DEFS))  # 4.1 added two; 4.2 added the finding payload (test_con10_record_event_v42.py pins it)

    def test_each_has_the_four_members_all_required_and_no_other(self):
        for name in NEW_DEFS:
            with self.subTest(name):
                definition = V4["$defs"][name]
                self.assertEqual(definition["type"], "object")
                self.assertEqual(set(definition["properties"]), MEMBERS | LATER_OPTIONAL.get(name, set()))  # minor 4.6 (A1662) adds optional members to the dispatched payload only
                self.assertEqual(set(definition["required"]), MEMBERS)
                self.assertIs(definition["additionalProperties"], False)

    def test_each_member_is_typed_as_the_grant_types_it(self):  # decision-grant.v2 (A870, A890)
        for name in NEW_DEFS:
            with self.subTest(name):
                properties = V4["$defs"][name]["properties"]
                self.assertEqual(properties["grant_id"]["$ref"], "https://contracts.noema.invalid/common.v1.json#/$defs/GrantId")
                self.assertEqual(properties["capability_id"]["$ref"], "https://contracts.noema.invalid/common.v1.json#/$defs/PackId")
                self.assertEqual(properties["slot_key"]["$ref"], "https://contracts.noema.invalid/common.v2.json#/$defs/SlotKey")
                epoch = properties["slot_epoch"]
                self.assertEqual((epoch["type"], epoch["minimum"], epoch["maximum"]), ("integer", 1, 9007199254740991))  # payload numbers are integers within 2^53-1 (PERD 32.1)

    def test_a_valid_payload_validates_against_each(self):
        for name in NEW_DEFS:
            with self.subTest(name):
                self.assertEqual(errs(payload(), name), [])

    def test_no_money_and_no_free_text_member(self):  # INV-05, AGENT-09
        for name in NEW_DEFS:
            with self.subTest(name):
                for extra in ("amount", "currency", "note", "reason"):
                    self.assertNotEqual(errs(dict(payload(), **{extra: "x"}), name), [])


class TheEnvelopeCarriesTheMinor(unittest.TestCase):
    def test_a_four_point_one_event_validates_and_its_payload_hash_is_the_payload_digest(self):
        digest = "sha256:" + hashlib.sha256(canonical(payload()).encode()).hexdigest()
        self.assertEqual(digest, GREEN_HASH)
        for fixture in ("effect_slot_reserved_4_1", "effect_slot_dispatched_4_1"):
            with self.subTest(fixture):
                doc = json.loads((FIXTURES / "valid" / "record-event.v4" / f"{fixture}.json").read_text())
                self.assertEqual(doc["schema_version"], "4.1")
                self.assertEqual(doc["payload_hash"], digest)
                self.assertEqual(errs(doc), [])

    def test_a_three_point_x_event_is_still_refused(self):
        doc = json.loads((FIXTURES / "valid" / "record-event.v4" / "effect_slot_reserved_4_1.json").read_text())
        self.assertNotEqual(errs(dict(doc, schema_version="3.1")), [])


class TheWriterIsNotMoved(unittest.TestCase):
    def test_no_core_code_writes_a_v4_event_yet(self):  # A983: the chain writer moves after G1 (owner V)
        sources = [p for p in (ROOT / "services" / "core").rglob("*.go") if not p.name.endswith(("_gen.go", "_test.go"))]
        offenders = [str(p.relative_to(ROOT)) for p in sources if "record_event_v4" in p.read_text(errors="replace") and "internal/contracts" not in str(p)]
        self.assertEqual(offenders, [])


if __name__ == "__main__":
    unittest.main()
