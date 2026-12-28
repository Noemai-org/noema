"""EXE-13, record-event.v4 minor 4.7 (A1530, A1562, A1586; REQ-EXE-008, REQ-AUD-001; INV-12; AGENT-15; [REC]): a GRANT_VOIDED event can name the verified principal the void belongs to.

A tripwire rule counts distinct VERIFIED principals, never sessions and never the service that wrote the event (A1530). The `actor` of GRANT_VOIDED{REJECTED_STALE_VERSION} is the
execution writer, a service, so the principal needs a member of its own:

  * GrantVoidedPayload gains the optional `principal_ref`, a `$ref` to the PrincipalId of common.v1 (the principal the enterprise's IdP session asserted; never a session id, never a service);
  * the member is optional: a 4.5 event has none and stays valid (AGENT-15; no merged definition gains a required member), and a rule that finds none does not fire (A1530);
  * no other payload gains it, and `actor` keeps its meaning;
  * `contracts/record-event-versions.json` moves GRANT_VOIDED to 4.7.

The definition is a `$defs` of record-event.v4.json and byte for byte of record-event.v5.json (A1062). SYNTHETIC fixtures only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, load_strict, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
TABLE = json.loads((ROOT / "contracts" / "record-event-versions.json").read_text(encoding="utf-8"))["versions"]
README = (ROOT / "contracts" / "README.md").read_text(encoding="utf-8")
VOID = {"grant_id": "grt_synth0001", "reason": "REJECTED_STALE_VERSION", "from_status": "SPENT", "to_status": "VOID", "receipt_id": "rcp_synth0001"}


def defs(version="v4"):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


def errs(version, definition, doc):
    return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, definition).iter_errors(doc))


class TheMemberAndTheTable(unittest.TestCase):
    def test_the_void_is_at_4_6_and_still_names_its_definition(self):  # AGENT-15: a version bump
        self.assertEqual((TABLE["GRANT_VOIDED"]["schema_version"], TABLE["GRANT_VOIDED"]["payload"]), ("4.14", "GrantVoidedPayload"))

    def test_the_member_is_the_principal_id_of_common_and_optional(self):  # A1530
        d = defs()["GrantVoidedPayload"]
        self.assertEqual(d["properties"]["principal_ref"], {"$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PrincipalId"})
        self.assertEqual(sorted(d["required"]), ["from_status", "grant_id", "reason", "to_status"])  # no merged definition gains a required member
        self.assertFalse(d["additionalProperties"])
        for needle in ("Minor 4.7", "A1530", "never a session", "does not fire"):
            self.assertIn(needle, d["description"])

    def test_the_definition_is_the_same_in_v4_and_v5_byte_for_byte(self):  # A1062
        self.assertEqual(json.dumps(defs("v4")["GrantVoidedPayload"], sort_keys=True), json.dumps(defs("v5")["GrantVoidedPayload"], sort_keys=True))

    def test_no_other_payload_gains_the_member(self):
        # The payloads that carry the member, each by its own ruling: GRANT_VOIDED at 4.7 (A1530) and TRIPWIRE_FIRED's own definition at 4.9 (A1768, required when the scope is
        # PRINCIPAL). Each is pinned to the same PrincipalId; every other payload still has no such member.
        # At 4.15 (A2156) the two forms of TRUST_REFUSED that have no Decision Record to name the principal.
        carriers = {"GrantVoidedPayload", "TripwireFiredPayload", "TrustRefusedNoIntentPayload", "TrustRefusedSummaryPayload"}
        for name, d in defs().items():
            with self.subTest(name):
                if name in carriers:
                    self.assertEqual(d["properties"]["principal_ref"], {"$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PrincipalId"})
                else:
                    self.assertNotIn("principal_ref", d.get("properties", {}))

    def test_the_description_and_the_readme_carry_the_version_note(self):  # AGENT-15: a migration note
        self.assertIn("Minor 4.7", SCHEMAS["record-event.v4.json"]["description"])
        self.assertIn("## record-event.v4, minor 4.7", README)
        self.assertIn("Migration note", README.split("## record-event.v4, minor 4.7", 1)[1])


class TheValidation(unittest.TestCase):
    def test_a_void_with_a_principal_is_valid_and_one_without_stays_valid(self):
        for version in ("v4", "v5"):
            with self.subTest(version):
                self.assertEqual(errs(version, "GrantVoidedPayload", dict(VOID, principal_ref="usr_synth0001")), [])
                self.assertEqual(errs(version, "GrantVoidedPayload", VOID), [])  # a 4.5 event

    def test_only_a_principal_id_is_accepted(self):  # A1530: a session, a service or free text is not a verified principal
        for why, value in {"a session": "ses_synth0001", "a service": "core-execution", "no prefix": "synth0001", "empty": "", "a null": None, "a number": 7, "too long": "usr_" + "a" * 33}.items():
            with self.subTest(why):
                for version in ("v4", "v5"):
                    self.assertNotEqual(errs(version, "GrantVoidedPayload", dict(VOID, principal_ref=value)), [])


class TheFixtures(unittest.TestCase):
    def test_the_fixtures_of_the_minor(self):
        expectations = load_strict(FIXTURES / "invalid" / "record-event.v4" / "expectations.json")
        valid = FIXTURES / "valid" / "record-event.v4" / "GrantVoidedPayload__with_principal_ref.json"
        self.assertEqual(errs("v4", "GrantVoidedPayload", load_strict(valid)), [])
        for name in ("GrantVoidedPayload__principal_ref_is_a_service.json", "GrantVoidedPayload__principal_ref_is_a_session.json"):
            with self.subTest(name):
                found = errs("v4", "GrantVoidedPayload", load_strict(FIXTURES / "invalid" / "record-event.v4" / name))
                self.assertIn(expectations[name], {e.validator for e in found})


if __name__ == "__main__":
    unittest.main()
