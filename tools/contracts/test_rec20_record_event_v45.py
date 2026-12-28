"""REC-20, record-event.v4 minor 4.5 (A1154, A1182, A1187; REQ-EXE-003, REQ-EXE-010, REQ-AUD-001, REQ-TRU-014; INV-03, INV-32, INV-37; AGENT-15; [REC], OD-P-191): both refusal paths of Execution record one
contract-defined reason, and a voided grant that was never spent gives its room back as GRANT_VOIDED.

  * REVALIDATION_FAILED has the payload RevalidationFailedPayload with reason (an errors.v4 code, required) and capability_id (optional: a merged 4.4 definition never gains a required member, A1193(a); every 4.5 writer sets it),
    and an optional changed_fact, the name of the fact kind that changed and never a value (A1193(c), A1202);
  * the finding payload (VERIFICATION_READ, 4.2) gains an optional predicate_result, a $ref to the Verdict enum Outcome already writes, so that a replay reads the stored verdict from the Record (A1192, A1193(d));
  * GRANT_VOIDED has the payload GrantVoidedPayload: the stored members of the void (reason, from_status, to_status, receipt_id, policy_version) and, for a refusal, refusal_reason (an errors.v4 code) and capability_id;
  * EXPOSURE_RELEASED has the reason GRANT_VOIDED (A1182); the table contracts/record-event-versions.json gives the two events 4.5.

The definitions are `$defs` of record-event.v4.json and byte for byte of record-event.v5.json (A1062). SYNTHETIC fixtures only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, load_strict, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
TABLE = json.loads((ROOT / "contracts" / "record-event-versions.json").read_text(encoding="utf-8"))["versions"]
ERROR_CODES = SCHEMAS["errors.v4.json"]["$defs"]["ErrorCode"]["enum"]


def defs(version="v4"):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


def errs(version, definition, doc):
    return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, definition).iter_errors(doc))


VOID = {"grant_id": "grt_synth0001", "reason": "BINDING_MISMATCH", "from_status": "ISSUED", "to_status": "VOID"}


class TheTableAndTheDefinitions(unittest.TestCase):
    def test_the_two_events_carry_4_5_and_name_their_definitions(self):
        self.assertEqual((TABLE["REVALIDATION_FAILED"]["schema_version"], TABLE["REVALIDATION_FAILED"]["payload"]), ("4.5", "RevalidationFailedPayload"))
        self.assertEqual((TABLE["GRANT_VOIDED"]["schema_version"], TABLE["GRANT_VOIDED"]["payload"]), ("4.14", "GrantVoidedPayload"))  # 4.5 added the definition; 4.7 added principal_ref (A1530)
        self.assertNotIn("also_written_as", TABLE["GRANT_VOIDED"])

    def test_the_description_names_the_minor_and_its_rulings(self):
        text = SCHEMAS["record-event.v4.json"]["description"]
        for needle in ("Minor 4.5", "A1154", "A1182", "A1192", "A1193", "OD-P-191", "GrantVoidedPayload", "CONNECTOR_TIER_INSUFFICIENT"):
            self.assertIn(needle, text)

    def test_the_definitions_are_the_same_in_v4_and_v5_byte_for_byte(self):
        for name in ("GrantVoidedPayload", "RevalidationFailedPayload", "ExposureReleasedPayload"):
            with self.subTest(name):
                self.assertEqual(json.dumps(defs("v4")[name], sort_keys=True), json.dumps(defs("v5")[name], sort_keys=True))

    def test_a_revalidation_failure_carries_a_reason_and_an_optional_capability(self):  # A1154, A1182, A1193(a)
        d = defs()["RevalidationFailedPayload"]
        self.assertEqual(sorted(d["required"]), ["reason"])  # a merged 4.4 definition never gains a required member (AGENT-15)
        self.assertEqual(d["properties"]["capability_id"], {"$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PackId"})
        self.assertEqual(d["properties"]["reason"], {"$ref": "https://contracts.noema.invalid/errors.v4.json#/$defs/ErrorCode"})
        self.assertFalse(d["additionalProperties"])
        self.assertIn("CONNECTOR_TIER_INSUFFICIENT", ERROR_CODES)
        self.assertIn("EVIDENCE_STALE", ERROR_CODES)  # A1193(b): confirmed
        for version in ("v4", "v5"):
            with self.subTest(version):
                self.assertEqual(errs(version, "RevalidationFailedPayload", {"reason": "CONNECTOR_TIER_INSUFFICIENT", "capability_id": "syn.cap.write"}), [])
                self.assertEqual(errs(version, "RevalidationFailedPayload", {"reason": "CONNECTOR_TIER_INSUFFICIENT"}), [])  # an event from before 4.5 has no capability_id and stays valid
                self.assertEqual(errs(version, "RevalidationFailedPayload", {"reason": "EVIDENCE_STALE", "capability_id": "syn.cap.write", "changed_fact": "case_version"}), [])
                self.assertNotEqual(errs(version, "RevalidationFailedPayload", {"reason": "CONNECTOR_TIER_C", "capability_id": "syn.cap.write"}), [])  # the gate's own word is not an error code

    def test_changed_fact_is_a_fact_kind_name_and_never_a_value(self):  # A1193(c), A1202, AGENT-13
        p = defs()["RevalidationFailedPayload"]["properties"]["changed_fact"]
        self.assertEqual(p["type"], "string")
        self.assertEqual(p["pattern"], "^[a-z][a-z_.]{0,63}$")
        self.assertIsInstance(p["maxLength"], int)
        self.assertLessEqual(p["maxLength"], 64)
        for name in ("case_status", "case_version", "open_cases", "existing_complaint_reference", "reversal_observed", "a", "policy.bound_limit"):
            with self.subTest(accepted=name):
                for version in ("v4", "v5"):
                    self.assertEqual(errs(version, "RevalidationFailedPayload", {"reason": "EVIDENCE_STALE", "changed_fact": name}), [])
        refused = {
            "digits": "1234",
            "an amount": "250000.00",
            "an amount with a currency": "NGN 5000",
            "an account number": "0123456789",
            "an account fragment, masked": "****1234",
            "an account fragment with a prefix": "acct-4521",
            "upper case": "Case_Version",
            "a space": "case version",
            "a value in a sentence": "balance is 5000",
            "empty": "",
            "too long": "a" * (p["maxLength"] + 1),
        }
        for why, value in refused.items():
            with self.subTest(refused=why):
                for version in ("v4", "v5"):
                    self.assertNotEqual(errs(version, "RevalidationFailedPayload", {"reason": "EVIDENCE_STALE", "changed_fact": value}), [])

    def test_a_finding_carries_the_stored_predicate_result_by_the_existing_verdict_enum(self):  # A1192, A1193(d)
        d = defs()["EffectFindingPayload"]
        self.assertEqual(d["properties"]["predicate_result"], {"$ref": "https://contracts.noema.invalid/enums.v3.json#/$defs/Verdict"})
        self.assertNotIn("predicate_result", d["required"])  # a 4.2 finding has none and stays valid
        finding = {"finding_answer": "FOUND", "capability": "syn.cap.write", "target_ref": "fin.transaction:txn_synth1", "as_of": "2026-12-11T10:00:00Z", "in_flight_horizon_seconds": 60}
        for version in ("v4", "v5"):
            with self.subTest(version):
                self.assertEqual(errs(version, "EffectFindingPayload", finding), [])
                for verdict in SCHEMAS["enums.v3.json"]["$defs"]["Verdict"]["enum"]:
                    self.assertEqual(errs(version, "EffectFindingPayload", dict(finding, predicate_result=verdict)), [])
                self.assertNotEqual(errs(version, "EffectFindingPayload", dict(finding, predicate_result="MAYBE")), [])

    def test_a_void_carries_the_reason_of_a_refusal_as_an_errors_v4_code(self):  # A1154: at bind the void writes a Record event with a contract-defined reason
        d = defs()["GrantVoidedPayload"]
        self.assertEqual(d["properties"]["refusal_reason"], {"$ref": "https://contracts.noema.invalid/errors.v4.json#/$defs/ErrorCode"})
        self.assertEqual(sorted(d["required"]), ["from_status", "grant_id", "reason", "to_status"])
        self.assertEqual(d["properties"]["reason"], {"$ref": "#/$defs/GrantVoidReason"})
        self.assertFalse(d["additionalProperties"])
        for version in ("v4", "v5"):
            with self.subTest(version):
                self.assertEqual(errs(version, "GrantVoidedPayload", dict(VOID, refusal_reason="CONNECTOR_TIER_INSUFFICIENT", capability_id="syn.cap.write")), [])
                self.assertEqual(errs(version, "GrantVoidedPayload", VOID), [])
                for bad in ("CONNECTOR_TIER_C", "connector_tier_insufficient", ""):
                    self.assertNotEqual(errs(version, "GrantVoidedPayload", dict(VOID, refusal_reason=bad)), [])

    def test_a_voided_grant_that_was_never_spent_releases_its_room_as_grant_voided(self):  # A1182: the Record must not mislabel what happened
        d = defs()["ExposureReleasedPayload"]
        self.assertEqual(d["properties"]["reason"]["enum"], ["WATCH_CLOSED", "REMEDY_UNDONE", "GRANT_EXPIRED", "GRANT_VOIDED"])
        for needle in ("A1182", "GRANT_VOIDED", "never as GRANT_EXPIRED"):
            self.assertIn(needle, d["properties"]["reason"]["description"])


class TheFixtures(unittest.TestCase):
    def test_every_fixture_of_the_minor_is_valid_or_refused_for_the_keyword_it_names(self):
        expectations = load_strict(FIXTURES / "invalid" / "record-event.v4" / "expectations.json")
        for name in ("GrantVoidedPayload",):
            valid = sorted((FIXTURES / "valid" / "record-event.v4").glob(f"{name}__*.json"))
            invalid = sorted((FIXTURES / "invalid" / "record-event.v4").glob(f"{name}__*.json"))
            self.assertGreaterEqual(len(valid), 3)
            self.assertGreaterEqual(len(invalid), 3)
            for path in valid:
                with self.subTest(path.name):
                    self.assertEqual(errs("v4", name, load_strict(path)), [])
            for path in invalid:
                with self.subTest(path.name):
                    found = errs("v4", name, load_strict(path))
                    self.assertNotEqual(found, [])
                    self.assertIn(expectations[path.name], {e.validator for e in found})
        self.assertEqual(errs("v4", "ExposureReleasedPayload", load_strict(FIXTURES / "valid" / "record-event.v4" / "ExposureReleasedPayload__grant_voided.json")), [])
        self.assertEqual(errs("v4", "RevalidationFailedPayload", load_strict(FIXTURES / "valid" / "record-event.v4" / "RevalidationFailedPayload__pre_4_5_no_capability.json")), [])  # A1193(a)
        self.assertNotEqual(errs("v4", "RevalidationFailedPayload", load_strict(FIXTURES / "invalid" / "record-event.v4" / "RevalidationFailedPayload__changed_fact_value.json")), [])


if __name__ == "__main__":
    unittest.main()
