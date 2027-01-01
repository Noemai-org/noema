"""REC-19, reconstruction.v4 (A1110, A1114; REQ-AUD-003, REQ-AUD-001, REQ-AUD-004, REQ-SEC-003; INV-12, INV-14; AGENT-15, AGENT-13; [REC], OD-P-184): the payloads in the reconstruction view.

reconstruction.v3 is digest-pinned (test_con10_governed_lists.py) and unchanged; v4 is a new file that equals it except the six things named here: the `events` of record-event.v3 or v4, the
timeline's event types of record-event.v4, the optional `payloads` array, its entry definition, the bound of a claim's text (300, as the view's own), and the names an observed classification may have. Each entry's payload is bound, by event type, to the `$defs` of record-event.v4.json that defines
it (REC-18), and a definition is bound once. The golden payloads of the Go view (services/core/record/reconstruct/testdata/payloads_served.json) are validated against the entry definition here.
SYNTHETIC fixtures only (AGENT-25)."""
import copy
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
V3, V4 = SCHEMAS["reconstruction.v3.json"], SCHEMAS["reconstruction.v4.json"]
RE4 = SCHEMAS["record-event.v4.json"]
RE_ID = "https://contracts.noema.invalid/record-event.v4.json#/$defs/"
ENUMS_V1 = "https://contracts.noema.invalid/enums.v1.json#/$defs/TransactionClassification"
GOLDEN = ROOT / "services" / "core" / "record" / "reconstruct" / "testdata" / "payloads_served.json"

# The event types that have a contract payload in record-event.v4.json (4.1 to 4.5, REVALIDATION_FAILED of A1139, GRANT_VOIDED of A1182), and the definition that holds each. VERIFICATION_READ is the union of the target-read form and the find_effect finding.
CHOICES = set()  # minor 4.15 gives each of the two its own definition with every form (TrustRefusedServedPayload, ExplanationRenderedServedPayload)
BOUND = {
    "EFFECT_SLOT_RESERVED": "EffectSlotReservedPayload", "EFFECT_SLOT_DISPATCHED": "EffectSlotDispatchedPayload", "EFFECT_SLOT_APPLIED": "EffectSlotAppliedPayload",
    "EFFECT_SLOT_UNKNOWN": "EffectSlotUnknownPayload", "EFFECT_SLOT_RELEASED": "EffectSlotReleasedPayload", "CONNECTOR_QUALIFIED": "ConnectorQualifiedPayload",
    "WORK_ORDER_ISSUED": "WorkOrderIssuedPayload", "EXPOSURE_RESERVED": "ExposureReservedPayload", "EXPOSURE_RELEASED": "ExposureReleasedPayload",
    "EXPOSURE_RECORDED": "ExposureRecordedPayload", "POST_REMEDY_WATCH_OPENED": "PostRemedyWatchOpenedPayload", "POST_REMEDY_WATCH_CLOSED": "PostRemedyWatchClosedPayload",
    "INCIDENT_OPENED": "IncidentOpenedPayload", "DISPATCH_ATTEMPTED": "DispatchAttemptedServedPayload", "GRANT_SPENT": "GrantSpentServedPayload", "RECEIPT": "ReceiptServedPayload",
    "VERIFICATION_READ": "VerificationReadServedPayload", "VERDICT": "VerdictServedPayload", "WATCH_CREATED": "WatchCreatedServedPayload", "RECOVERY_REQUESTED": "RecoveryRequestedServedPayload",
    "REVALIDATION_FAILED": "RevalidationFailedPayload", "GRANT_VOIDED": "GrantVoidedPayload",
    "CIRCUIT_STATE_CHANGED": "CircuitStateChangedPayload",  # minor 4.8 (A1548)
    "TRIPWIRE_FIRED": "TripwireFiredPayload",  # minor 4.9 (A1768)
    "POLICY_EVALUATED": "PolicyEvaluatedPayload",  # minor 4.10 (A1593)
    "POLICY_NO_RULE_MATCHED": "PolicyNoRuleMatchedPayload",  # minor 4.14 (A2303)
    "HANDOFF_OPENED": "HandoffOpenedPayload",  # minor 4.13 (A1891)
    "TRUST_REFUSED": "TrustRefusedServedPayload",  # minor 4.11 (A205); the union of its three forms at 4.15 (A2156)
    "SLA_EVALUATED": "SlaEvaluatedPayload",  # minor 4.12 (A1862, A1887)
    "PLAN_CREATED": "PlanCreatedPayload", "CONFIRMATION_RECEIVED": "ConfirmationReceivedPayload", "EXPLANATION_RENDERED": "ExplanationRenderedServedPayload",  # minor 4.14 (A1956, TRU-15, A1957); the union of its two forms at 4.15 (A2157)
}
# v4's bytes are pinned (test_ben39_p11, AGENT-15): the payloads that record-event minors 4.16 (A2026) and 4.18 (A2133) added are bound by reconstruction.v7 only (TRU-RELEASE-2b, A2382).
V7_ONLY = {"DECISION_MADE": "DecisionMadePayload", "SIGNING_OUTAGE_RECOVERED": "SigningOutageRecoveredPayload"}
WORDS = re.compile(r"ledger|customer|payment|refund|debit|credit|beneficiar|settlement|dispute|\bloan|reversal|\bNGN\b|account", re.I)


def v7_errors(doc, definition=None):
    return list(validator_for("reconstruction.v7", SCHEMAS, REGISTRY, definition).iter_errors(doc))


def v4_errors(doc, definition=None):
    return list(validator_for("reconstruction.v4", SCHEMAS, REGISTRY, definition).iter_errors(doc))


class ReconstructionV4(unittest.TestCase):
    def test_v4_equals_v3_except_the_six_named_changes(self):
        a, b = copy.deepcopy(V3), copy.deepcopy(V4)
        for key in ("$id", "title", "description"):
            self.assertNotEqual(a.pop(key), b.pop(key), key)
        self.assertEqual(list(b["properties"]), list(a["properties"]) + ["payloads"], "payloads is the one new member, after the timeline")
        b["properties"].pop("payloads")
        self.assertEqual(b["required"], a["required"], "payloads is optional: a body without it stays valid")
        for side in (a, b):
            side["properties"]["events"].pop("description")
            side["properties"]["events"].pop("items")
        self.assertEqual(b["properties"]["events"], a["properties"]["events"], "events keeps its type and its bound")
        self.assertEqual(V4["properties"]["events"]["items"], {"anyOf": [{"$ref": "https://contracts.noema.invalid/record-event.v3.json"}, {"$ref": RE_ID.split("#")[0]}]})
        for side, want in ((a, "record-event.v3.json"), (b, "record-event.v4.json")):
            self.assertEqual(side["$defs"]["TimelineEntry"]["properties"].pop("event_type"), {"$ref": f"https://contracts.noema.invalid/{want}#/$defs/RecordEventType"})
        self.assertEqual(set(b["$defs"]) - set(a["$defs"]), {"PayloadEntry"})
        b["$defs"].pop("PayloadEntry")
        facts = b["$defs"]["Item"]["properties"]["facts"]
        string = next(x for x in facts["additionalProperties"]["oneOf"] if x["type"] == "string")
        self.assertEqual(facts.pop("properties", None), {"text": {**string, "minLength": 1, "maxLength": 300}}, "a claim's text has the same pattern and 300 characters; every other fact keeps 200")
        for side, want in ((a, {"$ref": ENUMS_V1}), (b, {"anyOf": [{"$ref": ENUMS_V1}, {"$ref": ENUMS_V1.replace("v1", "v3")}]})):
            (rule,) = [r for r in side["$defs"]["Section"]["allOf"] if r["if"]["properties"]["kind"].get("const") == "OBSERVED_STATE"]
            self.assertEqual(rule["then"]["properties"]["items"]["items"]["properties"]["facts"]["properties"].pop("classification") | {"description": ""}, want | {"description": ""})
        self.assertEqual(b, a)

    def test_the_view_may_serve_every_classification_the_record_can_hold(self):
        # A1067 renamed four names; a Record written before it keeps the old ones (its history is never rewritten), so a reader meets both.
        body = json.loads((FIXTURES / "valid" / "reconstruction.v4" / "classification_as_the_core_records_it.json").read_text())
        (item,) = [i for s in body["sections"] if s["kind"] == "OBSERVED_STATE" for i in s["items"] if "classification" in i["facts"]]
        names = {n for v in ("v1", "v3") for n in SCHEMAS[f"enums.{v}.json"]["$defs"]["TransactionClassification"]["enum"]}
        self.assertEqual(len(names), 16)
        for name in sorted(names):
            item["facts"]["classification"] = name
            self.assertEqual(v4_errors(body), [], name)
        for name in ("OUTCOME_UNKNOWN", "SYNTHETIC_OTHER", "", None):
            item["facts"]["classification"] = name
            self.assertTrue(v4_errors(body), name)

    def test_the_bounds_of_a_claims_text_and_of_any_other_fact_are_the_ones_the_view_serves(self):
        source = (ROOT / "services" / "core" / "record" / "reconstruct" / "project.go").read_text(encoding="utf-8")
        served = {name: int(n) for name, n in re.findall(r"^\s*(maxFactString|maxClaimText)\s*=\s*(\d+)", source, re.M)}
        facts = V4["$defs"]["Item"]["properties"]["facts"]
        self.assertEqual(facts.get("properties", {}).get("text", {}).get("maxLength"), served["maxClaimText"])
        self.assertEqual({x["maxLength"] for x in facts["additionalProperties"]["oneOf"] if x["type"] == "string"}, {served["maxFactString"]})

    def test_the_payload_entry_binds_each_event_type_to_the_definition_of_the_record_event_contract(self):
        entry = V4["$defs"]["PayloadEntry"]
        self.assertIs(entry["additionalProperties"], False)
        self.assertEqual(entry["required"], ["record_event_id", "event_type", "payload"])
        self.assertEqual(set(entry["properties"]["event_type"]["enum"]), set(BOUND))
        self.assertEqual(len(entry["properties"]["event_type"]["enum"]), len(BOUND), "no event type twice")
        bound = {}
        for rule in entry["allOf"]:
            (event_type,) = [rule["if"]["properties"]["event_type"]["const"]]
            payload = rule["then"]["properties"]["payload"]
            if event_type in CHOICES:  # served as a choice with one form, so that a later form is a new branch and not another payload (AGENT-15, OBS-05)
                self.assertEqual(set(payload), {"description", "anyOf"}, event_type)
                (payload,) = payload["anyOf"]
            (ref,) = [payload["$ref"]]
            self.assertEqual(set(payload), {"$ref"}, event_type)
            self.assertTrue(ref.startswith(RE_ID), ref)
            bound[event_type] = ref[len(RE_ID):]
        self.assertEqual(bound, BOUND)
        self.assertEqual(len(set(bound.values())), len(bound), "a definition is bound to one event type")
        known = set(RE4["$defs"]["RecordEventType"]["enum"])
        for event_type, definition in BOUND.items():
            self.assertIn(event_type, known, event_type)
            self.assertIn(definition, RE4["$defs"], definition)
            self.assertIn(event_type, RE4["$defs"][definition]["description"], f"{definition} names the event type it is the payload of")

    def test_payloads_are_optional_and_bounded_and_the_view_names_no_industry(self):
        self.assertNotIn("payloads", V4["required"])
        self.assertEqual(V4["properties"]["payloads"]["maxItems"], 1000)
        self.assertEqual(V4["properties"]["payloads"]["items"], {"$ref": "#/$defs/PayloadEntry"})
        text = json.dumps({k: v for k, v in V4.items() if k != "$defs"}) + json.dumps(V4["$defs"]["PayloadEntry"])
        self.assertIsNone(WORDS.search(text), WORDS.search(text))

    def test_every_valid_fixture_cites_events_of_its_body_once_and_in_chain_order(self):
        paths = sorted((FIXTURES / "valid" / "reconstruction.v4").glob("*.json"))
        self.assertGreaterEqual(len(paths), 4)
        for path in paths:
            body = json.loads(path.read_text())
            order = {e["event_id"]: i for i, e in enumerate(body["events"])}
            cited = [p["record_event_id"] for p in body.get("payloads", [])]
            self.assertEqual(len(cited), len(set(cited)), path.name)
            self.assertEqual(cited, sorted(cited, key=order.__getitem__), f"{path.name}: payloads are in chain order, each of an event of the body")
            for p in body.get("payloads", []):
                self.assertEqual(p["event_type"], body["events"][order[p["record_event_id"]]]["event_type"], path.name)

    def test_a_body_without_payloads_is_the_v3_body_and_validates_under_both(self):
        v3 = validator_for("reconstruction.v3", SCHEMAS, REGISTRY)
        for path in sorted((FIXTURES / "valid" / "reconstruction.v3").glob("*.json")):
            body = json.loads(path.read_text())
            if all(e["schema_version"] == "3.0" for e in body["events"]):
                self.assertEqual(v4_errors(body), [], path.name)
                self.assertEqual(list(v3.iter_errors(body)), [], path.name)

    def test_a_member_the_contract_does_not_define_is_refused_by_the_entry(self):
        body = json.loads((FIXTURES / "valid" / "reconstruction.v4" / "full_write_case_with_payloads.json").read_text())
        self.assertEqual(v4_errors(body), [])
        body["payloads"][0]["payload"]["receipt_signature"] = "x"  # RECEIPT's served definition is open (A1110): the allow-list, not the schema, drops it
        self.assertEqual(v4_errors(body), [])
        body["payloads"][0]["stored"] = {}
        self.assertTrue(v4_errors(body))

    def test_a_revalidation_failed_entry_carries_an_error_code_and_never_text(self):
        # A1139: the reason is a code of errors.v4, so the view serves the refusal from a contract-defined member; the closed payload refuses the free text of the earlier writer.
        entry = {"record_event_id": "recev_2001", "event_type": "REVALIDATION_FAILED", "payload": {"reason": "CONNECTOR_TIER_INSUFFICIENT", "capability_id": "synth.cap.apply_effect", "policy_version": "synth.policy@1.0"}}
        self.assertEqual(v4_errors(entry, "PayloadEntry"), [])
        for payload in ({"reason": "QUALIFICATION_MISSING"}, {"reason": "CONNECTOR_TIER_INSUFFICIENT", "detail": "a fact changed"}, {"policy_version": "synth.policy@1.0"}, {"reason": "EVIDENCE_STALE", "changed_fact": "250000.00"}):
            self.assertTrue(v4_errors({**entry, "payload": payload}, "PayloadEntry"), payload)
        # A1193(a), (c): an event from before 4.5 has no capability_id and is accepted; a changed fact is a kind name
        for payload in ({"reason": "CONNECTOR_TIER_INSUFFICIENT"}, {"reason": "EVIDENCE_STALE", "capability_id": "synth.cap.apply_effect", "changed_fact": "case_version"}):
            self.assertEqual(v4_errors({**entry, "payload": payload}, "PayloadEntry"), [], payload)

    def test_the_golden_payloads_of_the_view_validate_and_cover_every_event_type(self):
        golden = json.loads(GOLDEN.read_text())
        self.assertEqual(list(golden), ["payloads"])
        self.assertEqual({p["event_type"] for p in golden["payloads"]}, (set(BOUND) - {"POLICY_EVALUATED"}) | set(V7_ONLY))  # the view serves v5, which names no POLICY_EVALUATED payload (REQ-UI-001; the Founder's ruling of 27 Dec 2026)
        for p in golden["payloads"]:
            check = v7_errors if p["event_type"] in V7_ONLY else v4_errors
            self.assertEqual(check(p, "PayloadEntry"), [], p["event_type"])
        for event_type in V7_ONLY:
            (p,) = [x for x in golden["payloads"] if x["event_type"] == event_type]
            self.assertNotEqual(v4_errors(p, "PayloadEntry"), [], f"{event_type} is bound by v7 only: v4 is not edited")
        for forbidden in ("nonce", "logical_action", "receipt_signature", "triggers", "\"sig\"", "\"query\"", "\"items\""):
            self.assertNotIn(forbidden, GOLDEN.read_text(), forbidden)

    def test_the_contracts_readme_carries_the_dated_migration_note(self):
        text = (ROOT / "contracts" / "README.md").read_text()
        head = "## reconstruction.v4: the payloads in the reconstruction view"
        self.assertIn(head, text)
        section = text[text.index(head):].split("\n## ", 1)[0]
        for needle in ("2026-12-10", "REC-19", "A1110", "A1139", "REVALIDATION_FAILED", "AGENT-15", "reconstruction.v3.json", "unchanged", "Migration note"):
            self.assertIn(needle, section)


if __name__ == "__main__":
    unittest.main()
