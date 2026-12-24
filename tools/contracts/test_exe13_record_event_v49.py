"""EXE-13, record-event.v4 minor 4.9 (ruling A1768, Interim; A1528, A1721, A1529, A1530; PERD REQ-EXE-008, REQ-OPS-002; SoT §43.6; INV-12; AGENT-15, AGENT-16): TRIPWIRE_FIRED.

A tripwire firing is a Record event of its own type, written by Execution (A1768: INCIDENT_OPENED is not stretched). A1768 fixes the members: the rule id, the signal, the scope kind and
reference, the verified principal reference where the scope is a principal, the time and the rules hash, and no threshold value. The time is the event's own `at`, which every event
carries in its signed body, so the payload does not repeat it (the way 4.8 leaves the tenant to the event's own tenant_id). The signal list is the signals a rule can be loaded on
(only those a verified session carries, A1721); the scope is a capability or a principal and never the tenant (A1529). A principal-scoped rule is still refused at load (A1768), so no
writer reaches the principal form today; the contract carries it as ruled. The definition goes into record-event.v5 byte for byte (A1062). SYNTHETIC fixtures only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
ROOT = Path(__file__).resolve().parents[2]
TABLE = json.loads((ROOT / "contracts" / "record-event-versions.json").read_text(encoding="utf-8"))["versions"]

TYPE = "TRIPWIRE_FIRED"
PAYLOAD = "TripwireFiredPayload"
MEMBERS = {"rule_id", "signal", "scope_kind", "scope_ref", "principal_ref", "rules_hash"}
REQUIRED = {"rule_id", "signal", "scope_kind", "scope_ref", "rules_hash"}
HASH = "sha256:" + "ab" * 32


def errs(version, doc):
    return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, PAYLOAD).iter_errors(doc))


def capability(**over):
    doc = {"rule_id": "synth.stale_burst", "signal": "STALE_VERSION_REJECTIONS", "scope_kind": "CAPABILITY", "scope_ref": "synth.cap.apply_effect", "rules_hash": HASH}
    doc.update(over)
    return doc


def principal(**over):
    doc = capability(scope_kind="PRINCIPAL", scope_ref="usr_synth01", principal_ref="usr_synth01")
    doc.update(over)
    return doc


class TheType(unittest.TestCase):
    def test_it_is_a_type_of_v4_and_v5_and_not_of_v3(self):  # A1768: a new Record event type, an additive minor of v4
        for version in ("v4", "v5"):
            with self.subTest(version):
                self.assertIn(TYPE, SCHEMAS[f"record-event.{version}.json"]["$defs"]["RecordEventType"]["enum"])
        self.assertNotIn(TYPE, SCHEMAS["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"])

    def test_the_table_names_the_minor_and_the_payload(self):  # A1136: a writer of the type puts 4.9 on it
        self.assertEqual(TABLE[TYPE], {"schema_version": "4.9", "payload": PAYLOAD})

    def test_the_description_names_the_minor_and_the_writer(self):
        for version in ("v4", "v5"):
            text = SCHEMAS[f"record-event.{version}.json"]["description"]
            for needle in ("Minor 4.9", "A1768", TYPE, PAYLOAD):
                with self.subTest(version=version, needle=needle):
                    self.assertIn(needle, text)
            self.assertIn("Written by Execution", SCHEMAS[f"record-event.{version}.json"]["$defs"][PAYLOAD]["description"])


class TheDefinition(unittest.TestCase):
    def test_it_is_a_closed_object(self):  # AGENT-15, A1768
        for version in ("v4", "v5"):
            with self.subTest(version):
                d = SCHEMAS[f"record-event.{version}.json"]["$defs"][PAYLOAD]
                self.assertEqual(d["type"], "object")
                self.assertEqual(set(d["properties"]), MEMBERS)
                self.assertEqual(set(d["required"]), REQUIRED)
                self.assertIs(d["additionalProperties"], False)

    def test_v5_carries_the_definition_byte_for_byte(self):  # A1062
        self.assertEqual(SCHEMAS["record-event.v5.json"]["$defs"][PAYLOAD], SCHEMAS["record-event.v4.json"]["$defs"][PAYLOAD])


class ThePayload(unittest.TestCase):
    def test_a_capability_firing_is_valid(self):
        for version in ("v4", "v5"):
            with self.subTest(version):
                self.assertEqual(errs(version, capability()), [])

    def test_a_principal_firing_names_the_verified_principal(self):  # A1768: the verified principal reference where the scope is a principal (INV-12)
        self.assertEqual(errs("v4", principal()), [])
        doc = principal()
        del doc["principal_ref"]
        self.assertNotEqual(errs("v4", doc), [])

    def test_only_a_principal_scope_carries_a_principal(self):
        self.assertNotEqual(errs("v4", capability(principal_ref="usr_synth01")), [])

    def test_no_threshold_and_no_count(self):  # A1768: no threshold value (AGENT-16)
        for extra in ("threshold", "count", "window_ms", "distinct_principals", "principals"):
            with self.subTest(extra):
                self.assertNotEqual(errs("v4", capability(**{extra: 3})), [])

    def test_the_tenant_and_the_time_are_the_events_own(self):  # every event requires tenant_id and at in its signed body; the payload never repeats them
        required = SCHEMAS["record-event.v4.json"]["$defs"]["RecordEvent"]["required"]
        self.assertIn("tenant_id", required)
        self.assertIn("at", required)
        for extra, value in (("tenant_id", "ten_synth01"), ("at", "2026-12-22T10:00:00Z"), ("fired_at", "2026-12-22T10:00:00Z")):
            with self.subTest(extra):
                self.assertNotEqual(errs("v4", capability(**{extra: value})), [])

    def test_never_the_tenant_scope(self):  # A1529: a pack rule never engages the whole tenant
        self.assertNotEqual(errs("v4", capability(scope_kind="TENANT")), [])

    def test_only_a_signal_a_verified_session_carries(self):  # A1721, A1569, A1591
        for signal in ("CHAIN_VERIFICATION_FAILURE", "INJECTION_SURGE", "stale_version_rejections"):
            with self.subTest(signal):
                self.assertNotEqual(errs("v4", capability(signal=signal)), [])

    def test_refusals(self):
        bad = {"rule_id": "Stale Burst", "scope_ref": "", "rules_hash": "sha256:XYZ"}
        for member, value in bad.items():
            with self.subTest(member):
                self.assertNotEqual(errs("v4", capability(**{member: value})), [])
        self.assertNotEqual(errs("v4", principal(principal_ref="ses_synth01")), [])

    def test_no_free_text(self):  # AGENT-09: no free text, no target data, no money (INV-05)
        for extra in ("reason", "message", "note", "amount", "currency", "correlation_id"):
            with self.subTest(extra):
                self.assertNotEqual(errs("v4", capability(**{extra: "x"})), [])

    def test_a_required_member_may_not_be_left_out(self):
        for member in REQUIRED:
            with self.subTest(member):
                doc = capability()
                del doc[member]
                self.assertNotEqual(errs("v4", doc), [])


if __name__ == "__main__":
    unittest.main()
