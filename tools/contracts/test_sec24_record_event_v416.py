"""SEC-24, record-event.v4 minor 4.16 (rulings A2133, A2139, A2141, A2018, A2127; PERD REQ-AUD-001, REQ-SEC-001, REQ-EXE-006; SoT §43.6, INV-07; AGENT-15): SIGNING_OUTAGE_RECOVERED, the
one summary Record event written after a signing outage, giving its start, its end and what was refused.

A2133: one summary event after recovery, giving start, end and what was refused, an additive minor numbered after G2's chain (noema#1745, 4.8 to 4.14) and after the minors of the open
pull requests that are built on it (4.15, noema#1797). A2018: a signing failure before the write was sent refuses the work; a failure after it leaves the attempt open and the sweeper
writes OUTCOME_UNKNOWN once signing returns. The event names the CLASS of work that was refused and how many, from a closed set of classes the core has: it carries no provider text, no key
or key ID, no principal, no capability and no case word. The type and the definition go into v5 byte for byte (A1062) and into v6 (A1828). SYNTHETIC data only (AGENT-25)."""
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

TYPE = "SIGNING_OUTAGE_RECOVERED"
PAYLOAD = "SigningOutageRecoveredPayload"
VERSIONS = ("v4", "v5", "v6")
CLASSES = ["GRANT_ISSUANCE", "DECISION_RECORD_SIGNING", "RECEIPT_SIGNING", "RECORD_APPEND_SIGNING"]
GOOD = {"outage_id": "sgo_01HZZZZZZZZZZZZZZZZZZZZZZZ", "started_at": "2026-12-25T10:00:00.000Z", "ended_at": "2026-12-25T10:07:30.000Z", "refused": {"GRANT_ISSUANCE": 4, "RECORD_APPEND_SIGNING": 11}}


def defs(version):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


class Outage(unittest.TestCase):
    def setUp(self):
        for version in VERSIONS:
            self.assertIn(TYPE, defs(version)["RecordEventType"]["enum"], f"record-event.{version} has no event type of a signing outage (A2133)")
            self.assertIn(PAYLOAD, defs(version), f"record-event.{version} defines no payload for {TYPE}")

    def errs(self, doc, version="v4"):
        return list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, PAYLOAD).iter_errors(doc))

    def refused(self, doc):
        for version in VERSIONS:
            self.assertNotEqual(self.errs(doc, version), [], f"record-event.{version} admits {doc}")


class TheMinor(Outage):
    def test_the_table_names_the_minor_and_the_payload(self):  # A1136: a writer of the type puts 4.16 on it
        self.assertEqual(TABLE[TYPE], {"schema_version": "4.16", "payload": PAYLOAD})
        self.assertEqual(drift.PAYLOAD_MINOR[PAYLOAD], "4.16")

    def test_it_is_a_new_type_and_the_last_of_v4(self):  # AGENT-15: additive; a v3 event of the type never existed
        self.assertNotIn(TYPE, SCHEMAS["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"])
        self.assertEqual(defs("v4")["RecordEventType"]["enum"][-1], TYPE)
        self.assertEqual(drift.MINOR_EVENT_TYPES[-1], TYPE)

    def test_each_description_names_the_minor_and_the_rules(self):
        for version in VERSIONS:
            text = SCHEMAS[f"record-event.{version}.json"]["description"]
            for needle in ("Minor 4.16", "A2133", TYPE, PAYLOAD):
                with self.subTest(version=version, needle=needle):
                    self.assertIn(needle, text)
            for needle in ("one event for each outage", "no provider text", "ended_at is not before started_at"):
                with self.subTest(version=version, needle=needle):
                    self.assertIn(needle, defs(version)[PAYLOAD]["description"])


class TheDefinition(Outage):
    def test_it_is_a_closed_object_with_four_required_members(self):
        d = defs("v4")[PAYLOAD]
        self.assertEqual(d["type"], "object")
        self.assertEqual(list(d["properties"]), ["outage_id", "started_at", "ended_at", "refused"])
        self.assertEqual(sorted(d["required"]), ["ended_at", "outage_id", "refused", "started_at"])
        self.assertIs(d["additionalProperties"], False)
        for version in VERSIONS:
            self.assertEqual(self.errs(GOOD, version), [])

    def test_the_classes_are_a_closed_set_of_the_ones_the_core_has(self):  # A2133: only classes that exist
        refused = defs("v4")["SigningRefusedCounts"]
        self.assertEqual(sorted(refused["properties"]), sorted(CLASSES))
        self.assertIs(refused["additionalProperties"], False)
        self.assertEqual(refused["minProperties"], 1)
        for c in CLASSES:
            self.assertEqual((refused["properties"][c]["type"], refused["properties"][c]["minimum"]), ("integer", 1))

    def test_v5_and_v6_carry_it(self):  # A1062, A1828
        for name in (PAYLOAD, "SigningOutageId", "SigningRefusedCounts"):
            self.assertEqual(defs("v5")[name], defs("v4")[name])
            # v6 reads the common definitions from common.v3 (A1828); nothing else differs
            self.assertEqual(json.dumps(defs("v6")[name]), json.dumps(defs("v4")[name]).replace("common.v1.json", "common.v3.json"))

    def test_every_class_alone_is_valid(self):
        for c in CLASSES:
            with self.subTest(c=c):
                for version in VERSIONS:
                    self.assertEqual(self.errs(dict(GOOD, refused={c: 1}), version), [])

    def test_a_summary_of_nothing_refused_is_not_admitted(self):  # A2133: one event after an outage that refused something; none for an outage that refused nothing
        self.refused({k: v for k, v in GOOD.items() if k != "refused"})
        self.refused(dict(GOOD, refused={}))
        self.refused(dict(GOOD, refused=None))
        self.refused(dict(GOOD, refused=[]))

    def test_a_count_is_a_whole_number_of_one_or_more(self):
        for count in (0, -1, 1.5, "3", None, True, [3]):
            with self.subTest(count=count):
                self.refused(dict(GOOD, refused={"GRANT_ISSUANCE": count}))

    def test_a_class_outside_the_set_is_refused(self):  # no provider text and no free class name
        for name in ("CONFIRMATION_SIGNING", "grant_issuance", "ANYTHING", "", "GRANT_ISSUANCE ", "KEY_SERVICE_DOWN"):
            with self.subTest(name=name):
                self.refused(dict(GOOD, refused={name: 1}))
                self.refused(dict(GOOD, refused={"GRANT_ISSUANCE": 1, name: 1}))

    def test_the_outage_has_an_id_of_its_own_kind(self):
        for ref in ("", "sgo_", "sgo_01", "out_01HZZZZZZZZZZZZZZZZZZZZZZZ", "sgo_01HZZZZZZZZZZZZZZZZZZZZZZ", "sgo_01HZZZZZZZZZZZZZZZZZZZZZZZZ", "sgo_01hzzzzzzzzzzzzzzzzzzzzzzz", "sgo_8ZZZZZZZZZZZZZZZZZZZZZZZZZ", 7, None):
            with self.subTest(ref=ref):
                self.refused(dict(GOOD, outage_id=ref))
        self.refused({k: v for k, v in GOOD.items() if k != "outage_id"})

    def test_the_start_and_the_end_are_instants_with_a_zone(self):
        for member in ("started_at", "ended_at"):
            self.refused({k: v for k, v in GOOD.items() if k != member})
            for value in ("", "yesterday", "2026-12-25", "2026-12-25T10:00:00", "2026-12-25 10:00:00Z", 1766656800, None):
                with self.subTest(member=member, value=value):
                    self.refused(dict(GOOD, **{member: value}))

    def test_no_provider_text_key_person_or_case_word_is_admitted(self):  # A2018; AGENT-13: nothing a provider said, nothing that names a person or a case
        for member in ("reason", "message", "error", "detail", "provider", "provider_text", "key_id", "sig_key_id", "key_version", "tenant_id", "principal_id", "capability_id", "grant_id",
                       "decision_id", "case_id", "operator", "queue", "priority", "note", "refused_total"):
            with self.subTest(member=member):
                self.refused(dict(GOOD, **{member: "synthetic"}))


if __name__ == "__main__":
    unittest.main()
