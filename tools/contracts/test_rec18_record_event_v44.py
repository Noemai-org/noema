"""REC-18, record-event.v4 minor 4.4 (A1114, A1110, A1113; REQ-AUD-001, REQ-AUD-004, REQ-AUD-008, REQ-TRU-014, REQ-EXE-009, REQ-VER-007; INV-14, INV-31, INV-32, INV-37; AGENT-15; [REC], OD-P-184): the payloads.

Part A defines, as closed objects, the payload of the nine events that had none: EFFECT_SLOT_APPLIED, EFFECT_SLOT_UNKNOWN, EFFECT_SLOT_RELEASED, EXPOSURE_RESERVED, EXPOSURE_RELEASED, EXPOSURE_RECORDED,
POST_REMEDY_WATCH_OPENED, POST_REMEDY_WATCH_CLOSED and INCIDENT_OPENED. Part B defines the SERVED SUBSET of seven events whose writers already store a payload (an open object: the stored payload may carry
more members, and only these are served, A1110). The definitions are `$defs` of `record-event.v4.json` and byte for byte of `record-event.v5.json` (A1062); a fixture named `<Def>__<case>.json` targets one
(the pattern of 4.1 to 4.3). A minor adds definitions and never changes one: the five payload definitions of 4.1 to 4.3 are pinned below, and the 4.0 content by test_con10_record_event_v41.py. The chain
writer is untouched. SYNTHETIC fixtures only (AGENT-25)."""
import hashlib
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, load_strict, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
V4, V5 = SCHEMAS["record-event.v4.json"], SCHEMAS["record-event.v5.json"]
COMMON1 = "https://contracts.noema.invalid/common.v1.json#/$defs/"
COMMON2 = "https://contracts.noema.invalid/common.v2.json#/$defs/"
BIG = 9007199254740991

# The definitions of 4.1 to 4.3, as they were when 4.4 was added (sha256 of the sorted, compact JSON). A minor never changes one (AGENT-15).
PINNED = {
    "EffectSlotReservedPayload": "c670bcef3470ea51000878e3b2e50dd00cf1d3421eef7060e54c1354aec17725",
    "EffectSlotDispatchedPayload": "5cf20d927b03f54473f5cd5ab3495edd5c26dd90fcb4415a51c8303ebec6c19d",  # 4.6 (A1662) adds six optional members: the only change to this definition (test_gw1_record_event_v46.py)
    "EffectFindingPayload": "1cba4b0eaf375c09b823a04233562cc93822b135438ac6dd1d37dc7ae032eda1",  # 4.5 (A1192, A1193(d)) adds the optional predicate_result: the only change to this definition since 4.2 (test_rec20 holds it)
    "ConnectorQualifiedPayload": "80f1297b6fb6dbafde3a7ca55005a93ea26d4c4ba7485d91279fe02624b41e25",
    "WorkOrderIssuedPayload": "2c3cc241a74f9f00de1eaf7079f343b8ec4b0cbd294f92cf6488c824bb92fbe2",
}
OLD = {"RecordEventType", "SecurityKind", "GrantVoidReason", "ProviderFailoverReason", "RecordEvent", "Emitter", "PrincipalKind", "Principal"} | set(PINNED)

SLOT = {"slot_key", "slot_epoch", "grant_id", "capability_id"}
EXPOSURE = {"decision_id", "unit", "magnitude"}
METER = {"used_magnitude", "limit_magnitude"}
# Part A: the new events, closed objects, every member required unless it is listed in OPTIONAL.
NEW = {
    "EffectSlotAppliedPayload": SLOT | {"finding_id"},
    "EffectSlotUnknownPayload": SLOT,
    "EffectSlotReleasedPayload": {"slot_key", "slot_epoch", "capability_id", "grant_id", "decision_id", "finding_id"},
    "ExposureReservedPayload": EXPOSURE | METER,
    "ExposureReleasedPayload": EXPOSURE | METER | {"reason"},
    "ExposureRecordedPayload": EXPOSURE | METER | {"incident_id"},
    "PostRemedyWatchOpenedPayload": {"post_remedy_watch_id", "decision_id", "slot_key", "grant_id", "opens_at", "closes_at"},
    "PostRemedyWatchClosedPayload": {"post_remedy_watch_id", "decision_id", "slot_key", "closed_at", "result", "incident_id", "evidence_hash"},
    "IncidentOpenedPayload": {"incident_id", "decision_id", "slot_key", "unit", "magnitude", "opened_at", "kind"},
    "RevalidationFailedPayload": {"reason", "policy_version", "capability_id", "changed_fact"},  # A1139: the reason of a failed revalidation is a contract-defined member; 4.5 (A1154, A1182, A1193) adds capability_id and changed_fact, both optional
}
# A1133: incident_id and evidence_hash of POST_REMEDY_WATCH_CLOSED are required exactly when the result is LATE_SUCCESS and refused otherwise, so neither is unconditionally required.
OPTIONAL = {"PostRemedyWatchClosedPayload": {"incident_id", "evidence_hash"}, "RevalidationFailedPayload": {"policy_version", "capability_id", "changed_fact"}}  # optional from 4.5 (A1193(a), (c))
# Part B: the served subsets, open objects (the members the reconstruction view serves, A1110), every member required.
SERVED = {
    "DispatchAttemptedServedPayload": {"idempotency_key", "attempt", "params_hash", "capability", "target_ref"},
    "GrantSpentServedPayload": {"grant_id", "idempotency_key", "attempt"},
    "ReceiptServedPayload": {"receipt_id", "grant_id", "attempt", "idempotency_key"},
    "VerificationReadTargetServedPayload": {"receipt_id", "verdict_id", "attempt", "page", "status", "read_at"},
    "VerdictServedPayload": {"reason", "verification_id", "verdict"},
    "WatchCreatedServedPayload": {"watch_id", "verdict_id", "next_check_at", "deadline_at"},
    "RecoveryRequestedServedPayload": {"recovery_request_id", "verdict_id", "reason"},
}
UNION = "VerificationReadServedPayload"  # VERIFICATION_READ: the target-read form (above) or the find_effect finding of 4.2
HELPERS = {"ExposureUnit", "PostRemedyWatchId", "IncidentId", "FindingId", "VerifierReason", "VerdictServedDocument"}
ALL_NEW = set(NEW) | set(SERVED) | {UNION} | HELPERS | {"GrantVoidedPayload"}  # GrantVoidedPayload joined at 4.5 (A1154)
ALL_NEW |= {"CircuitStateChangedPayload", "CircuitState", "CircuitChangeReason"}  # joined at 4.8 (A1548; test_cap01_record_event_v48.py); names only
ALL_NEW |= {"TripwireFiredPayload"}  # joined at 4.9 (A1768; test_exe13_record_event_v49.py); names only
ALL_NEW |= {"ConnectionChangedPayload"}  # joined at 4.20 (PGE-02; test_pge02_record_event_v420.py); names only
ALL_NEW |= {"HoldDecisionRecordedPayload", "HoldRef", "HoldVersion"}  # joined at 4.19 (O9; test_ui08_record_event_v419.py); names only
ALL_NEW |= {"PolicyEvaluatedPayload"}  # joined at 4.10 (A1593; test_tru08_record_event_v410.py); names only
ALL_NEW |= {"TrustRefusedPayload"}  # joined at 4.11 (A205; test_tru14_record_event_v411.py); names only
ALL_NEW |= {"SlaEvaluatedPayload"}  # joined at 4.12 (A1862; test_tru06_record_event_v412.py); names only
ALL_NEW |= {"PolicyNoRuleMatchedPayload"}  # joined at 4.14 (A2303; test_a2303_policy_no_rule_matched.py); names only
ALL_NEW |= {"HandoffOpenedPayload", "HandoffRef"}  # joined at 4.13 (A1891; test_exe18_record_event_v413.py); names only
ALL_NEW |= {"PlanCreatedPayload", "ConfirmationReceivedPayload", "ExplanationRenderedPayload", "ConfirmationApproval", "ApprovalSignature", "ShownText"}  # joined at 4.14 (test_g2_record_event_v414.py); names only
ALL_NEW |= {"TrustRefusedNoIntentPayload", "TrustRefusedSummaryPayload", "TrustRefusedServedPayload", "ExplanationNoClaimPayload", "ExplanationRenderedServedPayload"}  # joined at 4.15 (test_g2_record_event_v415.py); names only
# What the writers store and the view must never serve: a single-use secret, target data, a signature, a logical-action text, the watch's trigger list.
NEVER_SERVED = {"nonce", "logical_action", "query", "items", "receipt_signature", "sig", "triggers"}
REASONS = ["PREDICATE_TRUE", "VERIFIED_ABSENT", "PREDICATE_FALSE", "POSTCONDITION_UNVERIFIED", "PENDING_CONDITION", "READS_EXHAUSTED", "INCOMPLETE_READ", "MALFORMED_READ", "READ_REFUSED",
           "INCONSISTENT_EVIDENCE", "PREDICATE_UNKNOWN", "NOT_QUERYABLE_BY_KEY", "RECEIPT_UNVERIFIABLE", "WATCH_UNUSABLE"]  # outcome/verifier/types.go: the closed set of Reason
WORDS = re.compile(r"ledger|customer|payment|refund|debit|credit|beneficiar|settlement|dispute|\bloan|reversal|\bNGN\b|account", re.I)


def canonical_digest(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def errs(version, definition, doc):
    return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, definition).iter_errors(doc))


def fixtures(kind, definition):
    return sorted((FIXTURES / kind / "record-event.v4").glob(f"{definition}__*.json"))


def defs(version="v4"):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


class TheEarlierContentIsUnchanged(unittest.TestCase):
    def test_the_payload_definitions_of_4_1_to_4_3_are_what_they_were(self):  # AGENT-15: a minor adds definitions, never changes one
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(canonical_digest(defs()[name]), digest)

    def test_the_definitions_are_the_old_ones_plus_the_new_ones_and_nothing_else(self):
        self.assertEqual(set(defs()), OLD | ALL_NEW)

    def test_the_description_names_the_minor_the_rulings_and_the_label(self):  # A1114: [REC] until a decision record adopts it (PERD P.2)
        text = V4["description"]
        for needle in ("4.4", "A1114", "A1110", "OD-P-184", "[REC]", "4.0, 4.1, 4.2 and 4.3", "A1133", "A1130", "A1134", "A1139"):
            self.assertIn(needle, text)

    def test_the_event_type_list_is_not_touched(self):  # no event type is added by a payload minor; 4.9 (A1768) adds one new type, TRIPWIRE_FIRED, and 4.11 (A205) one, TRUST_REFUSED; 4.13 (A1891) one, HANDOFF_OPENED; 4.14 (A2303) one, POLICY_NO_RULE_MATCHED, last
        self.assertEqual(len(defs()["RecordEventType"]["enum"]), 79)
        self.assertEqual(defs()["RecordEventType"]["enum"][73:], ["TRIPWIRE_FIRED", "TRUST_REFUSED", "HANDOFF_OPENED", "POLICY_NO_RULE_MATCHED", "HOLD_DECISION_RECORDED", "CONNECTION_CHANGED"])  # 4.19 (O9) and 4.20 (PGE-02) append the last
        self.assertEqual(defs("v5")["RecordEventType"]["enum"], defs()["RecordEventType"]["enum"])


class ThePartANewEventsAreClosedObjects(unittest.TestCase):
    def test_each_is_closed_and_has_exactly_its_members(self):  # AGENT-15, AGENT-09: no free text, no money, no other member
        for name, members in NEW.items():
            with self.subTest(name):
                d = defs()[name]
                self.assertEqual(d["type"], "object")
                self.assertEqual(set(d["properties"]), members)
                self.assertEqual(set(d["required"]), members - OPTIONAL.get(name, set()))
                self.assertIs(d["additionalProperties"], False)

    def test_the_effect_slot_members_are_typed_as_the_slot_events_of_4_1_type_them(self):  # decision-grant.v2 (A870, A890)
        for name in ("EffectSlotAppliedPayload", "EffectSlotUnknownPayload", "EffectSlotReleasedPayload"):
            with self.subTest(name):
                p = defs()[name]["properties"]
                self.assertEqual(p["slot_key"], {"$ref": COMMON2 + "SlotKey"})
                self.assertEqual(p["grant_id"], {"$ref": COMMON1 + "GrantId"})
                self.assertEqual(p["capability_id"], {"$ref": COMMON1 + "PackId"})
                self.assertEqual(p["slot_epoch"]["minimum"], 1)  # migration 0049: slot_epoch >= 1
                self.assertEqual((p["slot_epoch"]["type"], p["slot_epoch"]["maximum"]), ("integer", BIG))

    def test_the_decision_members_are_decision_ids(self):
        for name, members in NEW.items():
            if "decision_id" in members:
                with self.subTest(name):
                    self.assertEqual(defs()[name]["properties"]["decision_id"], {"$ref": COMMON1 + "DecisionId"})

    def test_the_exposure_magnitudes_have_the_bounds_of_migrations_0052_and_0063(self):  # exposure_entry.magnitude and envelope.limit_magnitude: 1 to 2^53-1; the used magnitude may be 0
        for name in ("ExposureReservedPayload", "ExposureReleasedPayload", "ExposureRecordedPayload"):
            with self.subTest(name):
                p = defs()[name]["properties"]
                self.assertEqual({k: p["magnitude"][k] for k in ("type", "minimum", "maximum")}, {"type": "integer", "minimum": 1, "maximum": BIG})
                self.assertEqual({k: p["limit_magnitude"][k] for k in ("type", "minimum", "maximum")}, {"type": "integer", "minimum": 1, "maximum": BIG})
                self.assertEqual({k: p["used_magnitude"][k] for k in ("type", "minimum", "maximum")}, {"type": "integer", "minimum": 0, "maximum": BIG})
                self.assertEqual(p["unit"], {"$ref": "#/$defs/ExposureUnit"})

    def test_the_unit_is_a_currency_code_or_a_pack_unit_as_money_v2_and_the_exposure_tables_have_it(self):  # 0063 exposure_entry_unit_check; INV-14: the pack declares the unit
        self.assertEqual(defs()["ExposureUnit"]["oneOf"], [{"$ref": "https://contracts.noema.invalid/money.v2.json#/$defs/CurrencyCode"}, {"$ref": "https://contracts.noema.invalid/money.v2.json#/$defs/PackUnit"}])

    def test_the_release_reasons_are_the_three_of_exposure_release(self):  # 0063 exposure_release: WATCH_CLOSED and REMEDY_UNDONE; A1130 adds the third release trigger, the expiry of a grant that was never spent
        d = defs()["ExposureReleasedPayload"]
        self.assertEqual(d["properties"]["reason"]["enum"], ["WATCH_CLOSED", "REMEDY_UNDONE", "GRANT_EXPIRED", "GRANT_VOIDED"])  # GRANT_VOIDED joined at 4.5 (A1182)
        for needle in ("A1130", "GRANT_EXPIRED", "never spent"):
            self.assertIn(needle, d["description"])
        for version in ("v4", "v5"):
            doc = json.loads(fixtures("valid", "ExposureReleasedPayload")[0].read_text())
            self.assertEqual(errs(version, "ExposureReleasedPayload", dict(doc, reason="GRANT_EXPIRED")), [])
            self.assertNotEqual(errs(version, "ExposureReleasedPayload", dict(doc, reason="EXPIRED")), [])

    def test_the_recorded_magnitude_is_the_excess_and_the_incident_magnitude_is_the_whole_realised_one(self):  # A1134: a real effect is never refused from the Record
        recorded = defs()["ExposureRecordedPayload"]
        text = recorded["description"] + recorded["properties"]["magnitude"]["description"]
        for needle in ("A1134", "excess", "the difference", "already released", "the whole realised"):
            self.assertIn(needle, text)
        self.assertNotIn("the reserved magnitude of the decision", text)
        incident = defs()["IncidentOpenedPayload"]
        text = incident["description"] + incident["properties"]["magnitude"]["description"]
        for needle in ("A1134", "full realised magnitude"):
            self.assertIn(needle, text)
        for name in ("ExposureRecordedPayload", "IncidentOpenedPayload"):  # no shape change: 1 to 2^53-1, an integer in the unit
            p = defs()[name]["properties"]["magnitude"]
            self.assertEqual({k: p[k] for k in ("type", "minimum", "maximum")}, {"type": "integer", "minimum": 1, "maximum": BIG})

    def test_a_revalidation_failure_carries_its_reason_as_an_errors_v4_code(self):  # A1139: BO reads the tier refusal from REVALIDATION_FAILED; the reconstruction view serves a contract-defined member
        d = defs()["RevalidationFailedPayload"]
        self.assertEqual(d["properties"]["reason"], {"$ref": "https://contracts.noema.invalid/errors.v4.json#/$defs/ErrorCode"})
        self.assertEqual(d["properties"]["policy_version"]["pattern"], SCHEMAS["decision-grant.v2.json"]["properties"]["policy_version"]["pattern"])
        for needle in ("A1139", "REVALIDATION_FAILED", "errors.v4", "CONNECTOR_TIER_INSUFFICIENT"):
            self.assertIn(needle, d["description"])
        codes = SCHEMAS["errors.v4.json"]["$defs"]["ErrorCode"]["enum"]
        self.assertIn("CONNECTOR_TIER_INSUFFICIENT", codes)
        for version in ("v4", "v5"):
            for code in codes:
                with self.subTest(version=version, code=code):
                    self.assertEqual(errs(version, "RevalidationFailedPayload", {"reason": code, "capability_id": "syn.cap.write"}), [])
            for refused in ("QUALIFICATION_MISSING", "CONNECTOR_TIER_C", "STATE_CHANGED", "connector_tier:CONNECTOR_TIER_C", ""):  # what the writer says today, and the void reason: none is an errors.v4 code
                with self.subTest(version=version, refused=refused):
                    self.assertNotEqual(errs(version, "RevalidationFailedPayload", {"reason": refused, "capability_id": "syn.cap.write"}), [])

    def test_the_watch_and_incident_ids_follow_the_id_shape_and_the_closing_result_is_two_values(self):  # PERD 32.3: <prefix>_<ULID>; the two prefixes are [REC] (OD-P-184)
        self.assertEqual(defs()["PostRemedyWatchId"]["pattern"], "^prw_[0-9A-Za-z]{2,32}$")
        self.assertEqual(defs()["IncidentId"]["pattern"], "^inc_[0-9A-Za-z]{2,32}$")
        self.assertEqual(defs()["FindingId"], {"description": defs()["FindingId"]["description"], "$ref": COMMON1 + "Id"})
        p = defs()["PostRemedyWatchClosedPayload"]["properties"]
        self.assertEqual(p["result"]["enum"], ["NO_LATE_SUCCESS", "LATE_SUCCESS"])
        self.assertEqual(defs()["IncidentOpenedPayload"]["properties"]["kind"]["enum"], ["LATE_SUCCESS"])
        self.assertEqual(defs()["PostRemedyWatchOpenedPayload"]["properties"]["post_remedy_watch_id"], {"$ref": "#/$defs/PostRemedyWatchId"})

    def test_a_late_success_names_its_incident_and_its_evidence_and_a_close_without_one_names_neither(self):  # A1133 (A1129 consequence): LATE_SUCCESS needs incident_id AND evidence_hash; NO_LATE_SUCCESS refuses both
        ok = {"post_remedy_watch_id": "prw_a1", "decision_id": "dec_a1", "slot_key": "k:1", "closed_at": "2026-12-11T10:00:00Z", "result": "NO_LATE_SUCCESS"}
        late = dict(ok, result="LATE_SUCCESS", incident_id="inc_a1", evidence_hash="sha256:" + "0" * 64)
        d = defs()["PostRemedyWatchClosedPayload"]
        self.assertEqual(d["properties"]["evidence_hash"], {"description": d["properties"]["evidence_hash"]["description"], "$ref": COMMON1 + "Hash"})
        for needle in ("A1133", "A1129", "evidence_hash", "incident_id"):
            self.assertIn(needle, d["description"])
        for version in ("v4", "v5"):
            with self.subTest(version):
                self.assertEqual(errs(version, "PostRemedyWatchClosedPayload", ok), [])
                self.assertEqual(errs(version, "PostRemedyWatchClosedPayload", late), [])
                for member in ("incident_id", "evidence_hash"):  # one without the other is refused, both ways
                    self.assertNotEqual(errs(version, "PostRemedyWatchClosedPayload", {k: v for k, v in late.items() if k != member}), [])
                    self.assertNotEqual(errs(version, "PostRemedyWatchClosedPayload", dict(ok, **{member: late[member]})), [])
                self.assertNotEqual(errs(version, "PostRemedyWatchClosedPayload", {k: v for k, v in late.items() if k not in ("incident_id", "evidence_hash")}), [])
                self.assertNotEqual(errs(version, "PostRemedyWatchClosedPayload", dict(ok, incident_id="inc_a1", evidence_hash="sha256:" + "0" * 64)), [])

    def test_a_member_may_not_be_left_out(self):
        for name, members in NEW.items():
            for member in members - OPTIONAL.get(name, set()):
                with self.subTest(name=name, member=member):
                    doc = json.loads(fixtures("valid", name)[0].read_text())
                    del doc[member]
                    self.assertNotEqual(errs("v4", name, doc), [])


class ThePartBServedSubsetsAreOpenObjectsOfIdsHashesEnumsAndIntegers(unittest.TestCase):
    def test_each_is_an_open_object_that_says_only_these_members_are_served(self):  # A1110
        for name, members in SERVED.items():
            with self.subTest(name):
                d = defs()[name]
                self.assertEqual(d["type"], "object")
                self.assertEqual(set(d["properties"]), members)
                self.assertEqual(set(d["required"]), members)
                self.assertIs(d["additionalProperties"], True)
                for needle in ("A1110", "may carry more members", "never served"):
                    self.assertIn(needle, d["description"])

    def test_no_member_that_is_a_secret_target_data_a_signature_or_free_text_is_a_served_member(self):
        for name in list(SERVED) + [UNION, "VerdictServedDocument"]:
            with self.subTest(name):
                self.assertEqual(NEVER_SERVED & set(defs()[name].get("properties", {})), set())

    def test_the_member_types_are_the_writers_types(self):  # spend.go, complete.go, store.go
        p = defs()["DispatchAttemptedServedPayload"]["properties"]
        self.assertEqual(p["idempotency_key"], {"$ref": COMMON1 + "IdempotencyKeyId"})
        self.assertEqual(p["attempt"], {"$ref": COMMON1 + "PositiveInt"})
        self.assertEqual(p["params_hash"], {"$ref": COMMON1 + "Hash"})
        self.assertEqual(p["capability"], {"$ref": COMMON1 + "PackId"})
        self.assertEqual(p["target_ref"], {"$ref": COMMON1 + "ResourceRef"})
        self.assertEqual(defs()["ReceiptServedPayload"]["properties"]["receipt_id"], {"$ref": COMMON1 + "ReceiptId"})
        self.assertEqual(defs()["WatchCreatedServedPayload"]["properties"]["watch_id"], {"$ref": COMMON1 + "WatchId"})
        self.assertEqual(defs()["RecoveryRequestedServedPayload"]["properties"]["recovery_request_id"], {"$ref": COMMON1 + "RecoveryRequestId"})
        self.assertEqual(defs()["RecoveryRequestedServedPayload"]["properties"]["reason"], {"$ref": "#/$defs/VerifierReason"})

    def test_the_reason_is_the_verifiers_closed_set(self):  # outcome/verifier/types.go Reason; recovery-request.v1 fixes only the shape of a reason
        self.assertEqual(defs()["VerifierReason"]["enum"], REASONS)
        self.assertEqual(defs()["VerdictServedPayload"]["properties"]["reason"], {"$ref": "#/$defs/VerifierReason"})

    def test_the_target_read_status_is_the_five_values_the_writer_names(self):  # outcome/verifier/types.go ReadRecord.Status
        self.assertEqual(defs()["VerificationReadTargetServedPayload"]["properties"]["status"]["enum"], ["OK", "UNAVAILABLE", "MALFORMED", "REFUSED", "INCOMPLETE"])

    def test_verification_read_is_the_union_of_the_target_read_form_and_the_find_effect_finding_of_4_2(self):
        d = defs()[UNION]
        self.assertEqual(d["anyOf"], [{"$ref": "#/$defs/VerificationReadTargetServedPayload"}, {"$ref": "#/$defs/EffectFindingPayload"}])
        self.assertIn("union", d["description"])
        self.assertIn("A1110", d["description"])

    def test_the_served_verdict_has_the_six_members_and_not_the_signatures(self):  # A1110: verdict, verdict_id, receipt_id, evidence_reads, predicate_result, verified_at
        d = defs()["VerdictServedDocument"]
        self.assertEqual(set(d["properties"]), {"verdict", "verdict_id", "receipt_id", "evidence_reads", "predicate_result", "verified_at"})
        self.assertEqual(set(d["required"]), set(d["properties"]))
        self.assertIs(d["additionalProperties"], True)
        self.assertEqual(d["properties"]["verdict"], {"$ref": "https://contracts.noema.invalid/enums.v3.json#/$defs/Verdict"})
        self.assertEqual(d["properties"]["evidence_reads"]["items"], {"$ref": COMMON1 + "EvidenceId"})
        self.assertEqual(defs()["VerdictServedPayload"]["properties"]["verdict"], {"$ref": "#/$defs/VerdictServedDocument"})

    def test_a_member_may_not_be_left_out(self):
        for name, members in SERVED.items():
            for member in members:
                with self.subTest(name=name, member=member):
                    doc = json.loads(fixtures("valid", name)[0].read_text())
                    del doc[member]
                    self.assertNotEqual(errs("v4", name, doc), [])

    def test_the_stored_payload_may_carry_more_members(self):  # the view serves only the listed ones
        for name in SERVED:
            with self.subTest(name):
                doc = json.loads(fixtures("valid", name)[0].read_text())
                self.assertEqual(errs("v4", name, dict(doc, anything_else="x")), [])


class TheDefinitionsCarryNoFreeTextAndNoIndustryTerm(unittest.TestCase):
    def test_every_string_in_a_new_definition_is_an_id_a_hash_an_enum_a_timestamp_or_a_unit(self):  # AGENT-09, A1114: no free text
        def strings(node, path):
            if isinstance(node, dict):
                if node.get("type") == "string" and not ({"pattern", "enum", "const", "$ref"} & set(node)):
                    yield path
                for key, value in node.items():
                    if key not in ("description", "enum"):
                        yield from strings(value, f"{path}/{key}")
            elif isinstance(node, list):
                for index, value in enumerate(node):
                    yield from strings(value, f"{path}/{index}")

        # The one named exception (O9 of docs#485, the Founder's value of 31 Dec 2026): the operator's reason, masked by the standard redactor and capped at 500 characters, is carried in the Record event
        # beside the hash of the unmasked words, so the Record alone proves who gave what reason. It is the only free text of a person in a payload, and it is exempt by its exact path, not by its name.
        exempt = {"HoldDecisionRecordedPayload/properties/reason_masked"}
        for name in ALL_NEW:
            with self.subTest(name):
                self.assertEqual([p for p in strings(defs()[name], name) if p not in exempt], [])
        # the exception is the one member, and it is not free: it carries the digit-run pattern of the overlay's answer (carry-over item 3), which is why the walk above no longer meets it as bare text
        self.assertIn("pattern", defs()["HoldDecisionRecordedPayload"]["properties"]["reason_masked"])
        self.assertEqual(sorted(p for name in ALL_NEW for p in strings(defs()[name], name) if p in exempt), [])

    def test_the_new_definitions_name_no_industry_term_no_pack_id_and_no_currency(self):  # INV-14, A1050
        for name in ALL_NEW:
            with self.subTest(name):
                self.assertEqual(WORDS.findall(json.dumps(defs()[name])), [])
                self.assertNotRegex(json.dumps(defs()[name]), r"\b(fin|acct|tel)\.|\bNGN\b|\bUSD\b")

    def test_the_description_of_the_minor_names_no_industry_term(self):
        self.assertEqual(WORDS.findall(V4["description"]), [])


class TheVersionFiveCarriesTheSameDefinitions(unittest.TestCase):
    def test_every_new_definition_is_v4s_byte_for_byte(self):  # A1062: v5 is v4 plus the four named changes
        for name in ALL_NEW:
            with self.subTest(name):
                self.assertEqual(defs("v5")[name], defs("v4")[name])

    def test_the_valid_fixtures_validate_in_v5_too(self):
        for name in ALL_NEW:
            for path in fixtures("valid", name):
                with self.subTest(path.name):
                    self.assertEqual(errs("v5", name, load_strict(path)), [])


class TheFixtures(unittest.TestCase):
    def test_every_new_definition_has_valid_and_invalid_fixtures(self):
        for name in set(NEW) | set(SERVED) | {UNION}:
            with self.subTest(name):
                self.assertGreaterEqual(len(fixtures("valid", name)), 1)
                self.assertGreaterEqual(len(fixtures("invalid", name)), 3)

    def test_the_valid_fixtures_validate_and_the_invalid_ones_are_refused_for_the_named_keyword(self):
        expectations = load_strict(FIXTURES / "invalid" / "record-event.v4" / "expectations.json")
        for name in set(NEW) | set(SERVED) | {UNION}:
            for path in fixtures("valid", name):
                with self.subTest(path.name):
                    self.assertEqual(errs("v4", name, load_strict(path)), [])
            for path in fixtures("invalid", name):
                with self.subTest(path.name):
                    found = errs("v4", name, load_strict(path))
                    self.assertNotEqual(found, [])
                    self.assertIn(path.name, expectations)

    def test_the_first_error_of_each_invalid_fixture_is_the_keyword_it_names(self):
        expectations = load_strict(FIXTURES / "invalid" / "record-event.v4" / "expectations.json")

        def keywords(error):
            found = {error.validator}
            for cause in error.context or []:
                found |= keywords(cause)
            return found

        for name in set(NEW) | set(SERVED) | {UNION}:
            for path in fixtures("invalid", name):
                with self.subTest(path.name):
                    seen = set().union(*(keywords(e) for e in errs("v4", name, load_strict(path))))
                    self.assertIn(expectations[path.name], seen)


class TheMigrationNote(unittest.TestCase):
    def test_the_readme_has_the_dated_section_with_the_note(self):  # AGENT-15: a version note, regenerated models; [REC] until adopted
        text = (ROOT / "contracts" / "README.md").read_text()
        self.assertIn("## record-event.v4, minor 4.4", text)
        section = text.split("## record-event.v4, minor 4.4", 1)[1].split("\n## ", 1)[0]
        for needle in ("Migration note", "Additive", "every valid 4.3 event is a valid 4.4 event", "[REC]", "OD-P-184", "A1114", "A1110", "2026-12-10", "test_rec18_record_event_v44.py",
                       "A1133", "A1130", "A1134", "A1139", "GRANT_EXPIRED", "evidence_hash", "RevalidationFailedPayload"):
            self.assertIn(needle, section)


if __name__ == "__main__":
    unittest.main()
