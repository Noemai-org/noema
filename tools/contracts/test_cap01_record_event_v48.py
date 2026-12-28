"""CAP-01, record-event.v4 minor 4.8 (ruling A1548; PERD REQ-CAP-003, EC-E08; SoT §43.8; INV-30; AGENT-15, AGENT-16): the payload of CIRCUIT_STATE_CHANGED.

The event type is in the record-event enum since v1; this minor defines what it carries, in the pattern of 4.1 to 4.5 (a `$defs` member; a fixture named `<Def>__<case>.json`
targets it), and carries the definition into record-event.v5 byte for byte (A1062). A1548 fixes the members: the tenant, the capability, the state before and after, a closed
reason enum and the counts, and no target data. The tenant is the event's own tenant_id, required on every event and signed into its body: a tenant_id inside a
served payload is never served (A1110, SR's condition 2; record/reconstruct/payload_allow_test.go), so the payload does not repeat it (AGENT-20, to be confirmed). The reasons are the five changes the breaker of `services/core/execution/breaker` makes, and each reason admits only its own
change and its own counts. SYNTHETIC fixtures only (AGENT-25)."""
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

PAYLOAD = "CircuitStateChangedPayload"
MEMBERS = {"capability_id", "from_state", "to_state", "reason", "window_calls", "window_failures"}  # the tenant is the event's own tenant_id (see test_the_tenant_is_the_events_own)
STATES = ["CLOSED", "OPEN", "HALF_OPEN"]
# Each reason, the one change it names, and the counts it carries (the breaker empties its window at every change; a probe is one call).
CHANGES = {
    "ERROR_RATE_REACHED": [("CLOSED", "OPEN")],
    "COOLDOWN_ELAPSED": [("OPEN", "HALF_OPEN")],
    "PROBE_SUCCEEDED": [("HALF_OPEN", "CLOSED")],
    "PROBE_FAILED": [("HALF_OPEN", "OPEN")],
    "CHANGE_NOT_RECORDED": [("HALF_OPEN", "OPEN"), ("CLOSED", "OPEN")],
}
COUNTS = {"COOLDOWN_ELAPSED": (0, 0), "PROBE_SUCCEEDED": (1, 0), "PROBE_FAILED": (1, 1), "CHANGE_NOT_RECORDED": (0, 0)}


def errs(version, doc):
    return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, PAYLOAD).iter_errors(doc))


def opened(**over):
    doc = {"capability_id": "synth.cap.route_case", "from_state": "CLOSED", "to_state": "OPEN", "reason": "ERROR_RATE_REACHED",
           "window_calls": 4, "window_failures": 2}
    doc.update(over)
    return doc


def change(reason, frm, to):
    calls, failures = COUNTS.get(reason, (4, 2))
    return opened(reason=reason, from_state=frm, to_state=to, window_calls=calls, window_failures=failures)


class TheDefinition(unittest.TestCase):
    def test_it_is_a_closed_object_with_every_member_required(self):  # AGENT-15, A1548
        for version in ("v4", "v5", "v6"):
            with self.subTest(version):
                d = SCHEMAS[f"record-event.{version}.json"]["$defs"][PAYLOAD]
                self.assertEqual(d["type"], "object")
                self.assertEqual(set(d["properties"]), MEMBERS)
                self.assertEqual(set(d["required"]), MEMBERS)
                self.assertIs(d["additionalProperties"], False)

    def test_v5_carries_the_definitions_byte_for_byte(self):  # A1062
        for name in (PAYLOAD, "CircuitState", "CircuitChangeReason"):
            with self.subTest(name):
                self.assertEqual(SCHEMAS["record-event.v5.json"]["$defs"][name], SCHEMAS["record-event.v4.json"]["$defs"][name])

    def test_v6_carries_the_definitions_byte_for_byte(self):  # A1828: a minor of v4 is carried into v5 and v6 in the same PR (v6 reads the same definitions from common.v3)
        for name in (PAYLOAD, "CircuitState", "CircuitChangeReason"):
            with self.subTest(name):
                v4 = json.loads(json.dumps(SCHEMAS["record-event.v4.json"]["$defs"][name]).replace("common.v1.json#", "common.v3.json#").replace("record-event.v4.json#", "record-event.v6.json#"))
                self.assertEqual(SCHEMAS["record-event.v6.json"]["$defs"][name], v4)

    def test_the_states_and_the_reasons_are_closed_enums(self):  # A1548: a closed reason enum
        v4 = SCHEMAS["record-event.v4.json"]["$defs"]
        self.assertEqual(v4["CircuitState"]["enum"], STATES)
        self.assertEqual(v4["CircuitChangeReason"]["enum"], list(CHANGES))

    def test_the_description_names_the_minor(self):
        for version in ("v4", "v5", "v6"):
            text = SCHEMAS[f"record-event.{version}.json"]["description"]
            for needle in ("Minor 4.8", "A1548", "CIRCUIT_STATE_CHANGED", PAYLOAD):
                with self.subTest(version=version, needle=needle):
                    self.assertIn(needle, text)

    def test_the_table_names_the_minor_and_the_payload(self):  # A1136: a writer of the type puts 4.8 on it
        self.assertEqual(TABLE["CIRCUIT_STATE_CHANGED"], {"schema_version": "4.8", "payload": PAYLOAD})


class ThePayload(unittest.TestCase):
    def test_every_change_the_breaker_makes_is_valid(self):
        for version in ("v4", "v5", "v6"):
            for reason, changes in CHANGES.items():
                for frm, to in changes:
                    with self.subTest(version=version, reason=reason, change=(frm, to)):
                        self.assertEqual(errs(version, change(reason, frm, to)), [])

    def test_a_reason_admits_no_other_change(self):
        for reason, changes in CHANGES.items():
            for frm in STATES:
                for to in STATES:
                    if (frm, to) in changes:
                        continue
                    with self.subTest(reason=reason, change=(frm, to)):
                        self.assertNotEqual(errs("v4", change(reason, frm, to)), [])

    def test_a_reason_admits_only_its_own_counts(self):
        for reason, (calls, failures) in COUNTS.items():
            frm, to = CHANGES[reason][0]
            for c, f in ((calls + 1, failures), (calls, failures + 1)):
                with self.subTest(reason=reason, counts=(c, f)):
                    self.assertNotEqual(errs("v4", dict(change(reason, frm, to), window_calls=c, window_failures=f)), [])

    def test_the_error_rate_was_reached_on_at_least_one_failed_call(self):
        self.assertNotEqual(errs("v4", opened(window_calls=0, window_failures=0)), [])
        self.assertNotEqual(errs("v4", opened(window_failures=0)), [])

    def test_refusals(self):
        bad = {"capability_id": "route_case", "from_state": "SHUT", "to_state": "open", "reason": "TIMEOUT", "window_calls": -1,
               "window_failures": 1.5}
        for member, value in bad.items():
            with self.subTest(member):
                self.assertNotEqual(errs("v4", opened(**{member: value})), [])

    def test_no_target_data(self):  # A1548: no target data; no free text (AGENT-09); no money (INV-05)
        for extra in ("target", "target_id", "url", "host", "error", "message", "amount", "currency", "correlation_id"):
            with self.subTest(extra):
                self.assertNotEqual(errs("v4", opened(**{extra: "x"})), [])

    def test_the_tenant_is_the_events_own(self):  # A1548 "tenant": every event requires tenant_id in its signed body; the payload never repeats it (A1110, SR condition 2)
        self.assertIn("tenant_id", SCHEMAS["record-event.v4.json"]["$defs"]["RecordEvent"]["required"])
        self.assertNotEqual(errs("v4", opened(tenant_id="ten_synth01")), [])

    def test_a_member_may_not_be_left_out(self):
        for member in MEMBERS:
            with self.subTest(member):
                doc = opened()
                del doc[member]
                self.assertNotEqual(errs("v4", doc), [])


if __name__ == "__main__":
    unittest.main()
