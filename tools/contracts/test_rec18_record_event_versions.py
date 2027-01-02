"""REC-18, the table from every Record event type to the version that defines its payload (A1136, D8; REQ-AUD-001, REQ-AUD-004; INV-14; AGENT-15; [REC], OD-P-187).

An event carries the minor version that defines its payload (A1136). The contract gains ONE table, `contracts/record-event-versions.json`, shaped by `contracts/schemas/record-event-versions.v1.json`: for each of the 73 event types
of record-event.v4 the `schema_version` a writer puts on the event, the payload definition (a `$defs` name of record-event.v4) that defines it, and, where one type has two payload forms, the earlier version still written. The Go
lookup (`contracts.EventMinor`, `contracts.EventSchemaVersions`) and its Python twin are generated from the file (`tools/codegen`), and `services/core/record/chain/writer_versions_test.go` checks every writer against it.

How a version is derived (the rules this test holds):
  1. a type whose payload is defined by a payload definition of minors 4.1 to 4.5 carries the minor of the definition (4.5 for the two that A1154 changed or added);
  2. a type with no such definition carries the version the chain writer gives it when the caller names none: "3.0" for a type of record-event.v3 (its hashed bytes do not change, A1089), "4.0" for a type only v4 has;
  3. the seven served subsets of 4.4 (Part B) describe what the reconstruction view serves of payloads that writers already store as "3.0"; they are not a version of the writer, so those types stay "3.0" and name the subset in `served`;
  4. VERIFICATION_READ has two payload forms: the find_effect finding (EffectFindingPayload, minor 4.5, A1192) and the target read of the verifier (a "3.0" writer), so it carries "4.5" and lists "3.0" in `also_written_as`.
SYNTHETIC fixtures only (AGENT-25)."""
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, load_strict, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
TABLE_FILE = ROOT / "contracts" / "record-event-versions.json"
SCHEMA_NAME = "record-event-versions.v1"
# A1732 (BEN-39 P1d): the table is a document of the v2 schema, which admits major 6; v1 is unchanged and keeps its fixtures (test_a1732_record_event_versions_v2.py).
TABLE_SCHEMA = "record-event-versions.v2"
V3_TYPES = SCHEMAS["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"]
V4_TYPES = SCHEMAS["record-event.v4.json"]["$defs"]["RecordEventType"]["enum"]
V4_DEFS = SCHEMAS["record-event.v4.json"]["$defs"]
# A1680 (BEN-39 P1d, SR finding 2): the table also lists the three types only record-event.v6 has, each at 6.0, the version the chain writer gives them by default.
V6_ONLY = sorted(set(SCHEMAS["record-event.v6.json"]["$defs"]["RecordEventType"]["enum"]) - set(V4_TYPES))

# The payload definitions of the minors 4.1 to 4.4, by the event they define and the minor that added them (test_con10_record_event_v41.py, test_con10_record_event_v42.py, test_rec16_record_event_v43.py, test_rec18_record_event_v44.py).
DEFINED = {
    "EFFECT_SLOT_RESERVED": ("4.1", "EffectSlotReservedPayload"),
    "EFFECT_SLOT_DISPATCHED": ("4.6", "EffectSlotDispatchedPayload"),  # A1662: the writer writes 4.6
    "VERIFICATION_READ": ("4.5", "EffectFindingPayload"),
    "CONNECTOR_QUALIFIED": ("4.3", "ConnectorQualifiedPayload"),
    "WORK_ORDER_ISSUED": ("4.3", "WorkOrderIssuedPayload"),
    "EFFECT_SLOT_APPLIED": ("4.4", "EffectSlotAppliedPayload"),
    "EFFECT_SLOT_UNKNOWN": ("4.4", "EffectSlotUnknownPayload"),
    "EFFECT_SLOT_RELEASED": ("4.4", "EffectSlotReleasedPayload"),
    "EXPOSURE_RESERVED": ("4.4", "ExposureReservedPayload"),
    "EXPOSURE_RELEASED": ("4.4", "ExposureReleasedPayload"),
    "EXPOSURE_RECORDED": ("4.4", "ExposureRecordedPayload"),
    "POST_REMEDY_WATCH_OPENED": ("4.4", "PostRemedyWatchOpenedPayload"),
    "POST_REMEDY_WATCH_CLOSED": ("4.4", "PostRemedyWatchClosedPayload"),
    "INCIDENT_OPENED": ("4.4", "IncidentOpenedPayload"),
    "REVALIDATION_FAILED": ("4.5", "RevalidationFailedPayload"),  # A1139 added it at 4.4; A1154 moved the writer to 4.5
    "GRANT_VOIDED": ("4.14", "GrantVoidedPayload"),  # A1154, A1182 at 4.5; A1530 principal_ref at 4.7; CIRCUIT_OPEN at 4.14 (CAP-01)
    "PLAN_CREATED": ("4.14", "PlanCreatedPayload"),  # A1956
    "CONFIRMATION_RECEIVED": ("4.14", "ConfirmationReceivedPayload"),  # TRU-15
    "EXPLANATION_RENDERED": ("4.14", "ExplanationRenderedPayload"),  # A1957
    "DECISION_MADE": ("4.16", "DecisionMadePayload"),  # A2026: a v3 type whose payload 4.16 defines (mode and write_needed)
    "CIRCUIT_STATE_CHANGED": ("4.8", "CircuitStateChangedPayload"),  # A1548
    "TRIPWIRE_FIRED": ("4.9", "TripwireFiredPayload"),  # A1768, a new type of minor 4.9
    "POLICY_EVALUATED": ("4.10", "PolicyEvaluatedPayload"),  # A1593: a v3 type whose payload 4.10 defines
    "SLA_EVALUATED": ("4.12", "SlaEvaluatedPayload"),  # A1862, A1887: a v3 type whose payload 4.12 defines
    "POLICY_NO_RULE_MATCHED": ("4.14", "PolicyNoRuleMatchedPayload"),  # A2303, a new type of minor 4.14
    "HANDOFF_OPENED": ("4.13", "HandoffOpenedPayload"),  # A1891, a new type of minor 4.13
    "SIGNING_OUTAGE_RECOVERED": ("4.18", "SigningOutageRecoveredPayload"),  # A2133, a new type of minor 4.18
    "TRUST_REFUSED": ("4.14", "TrustRefusedPayload"),  # A205 (Q4), a new type of minor 4.11; one core code more at 4.14 (A2285)
}
SERVED = {  # Part B of 4.4: the served subset, by event
    "DISPATCH_ATTEMPTED": "DispatchAttemptedServedPayload",
    "GRANT_SPENT": "GrantSpentServedPayload",
    "RECEIPT": "ReceiptServedPayload",
    "VERIFICATION_READ": "VerificationReadServedPayload",
    "VERDICT": "VerdictServedPayload",
    "WATCH_CREATED": "WatchCreatedServedPayload",
    "RECOVERY_REQUESTED": "RecoveryRequestedServedPayload",
}
ALSO = {"VERIFICATION_READ": ["3.0"], "CONFIRMATION_RECEIVED": ["3.0"], "EXPLANATION_RENDERED": ["3.0", "4.15"],  # 4.14 defines the payload their writers store at 3.0
        "DECISION_MADE": ["3.0"],  # TRU-RELEASE-2b (SR on #1797): 4.16 defines the payload; a DECISION_MADE stored before it is 3.0, as CONFIRMATION_RECEIVED's is
        "TRUST_REFUSED": ["4.15"],  # A2156: two further payload forms; EXPLANATION_RENDERED's 4.15 is A2157's
        "SECURITY_EVENT": ["4.14", "4.17"]}  # A1960: the kind TRIPWIRE_RULES_REFUSED is not one of record-event.v3, so its writer names 4.14; A2135: PRINCIPAL_REFUSED, 4.17
WORDS = re.compile(r"ledger|customer|payment|refund|debit|credit|beneficiar|settlement|dispute|\bloan|reversal|\bNGN\b|account", re.I)


def table():
    return load_strict(TABLE_FILE)


def errs(doc, definition=None, schema=SCHEMA_NAME):
    return list(validator_for(schema, SCHEMAS, REGISTRY, definition).iter_errors(doc))


def fixtures(kind):
    return sorted(p for p in (FIXTURES / kind / "record-event-versions").glob("*.json") if p.name != "expectations.json")


class TheTableIsOneContractFile(unittest.TestCase):
    def test_the_file_is_valid_against_its_schema(self):  # AGENT-15: a contract file has a schema; A1732: the v2 schema
        self.assertEqual(errs(table(), schema=TABLE_SCHEMA), [])

    def test_it_has_a_row_for_every_event_type_of_record_event_v4_and_no_other(self):  # A1136: every record-event type; A1680: and the three types only v6 has
        self.assertEqual(sorted(table()["versions"]), sorted(V4_TYPES + V6_ONLY))
        self.assertEqual(len(table()["versions"]), 78 + 3)  # 73 to 74: TRIPWIRE_FIRED at 4.9 (A1768); 74 to 75: TRUST_REFUSED at 4.11 (A205); 75 to 76: HANDOFF_OPENED at 4.13 (A1891); 76 to 77: POLICY_NO_RULE_MATCHED at 4.14 (A2303); 77 to 78: SIGNING_OUTAGE_RECOVERED at 4.18 (A2133); + the three types only v6 has (A1680)
        self.assertEqual(V6_ONLY, ["AGENT_KEY_LIST_STATE_CHANGED", "PROPOSAL_DEDUPLICATED", "PROPOSAL_RECEIVED"])
        for event_type in V6_ONLY:
            self.assertEqual(table()["versions"][event_type], {"schema_version": "6.0"}, event_type)

    def test_a_type_with_a_payload_definition_carries_the_minor_that_added_it(self):  # rule 1
        for event_type, (minor, definition) in DEFINED.items():
            with self.subTest(event_type):
                entry = table()["versions"][event_type]
                self.assertEqual((entry["schema_version"], entry["payload"]), (minor, definition))
                self.assertIn(definition, V4_DEFS)

    def test_a_type_with_none_carries_the_version_the_chain_gives_it_by_default(self):  # rule 2 (record/chain/version.go versionOf)
        for event_type in V4_TYPES:
            if event_type in DEFINED or event_type in SERVED:
                continue
            with self.subTest(event_type):
                entry = table()["versions"][event_type]
                self.assertEqual(entry["schema_version"], "3.0" if event_type in V3_TYPES else "4.0")
                self.assertNotIn("payload", entry)
                self.assertNotIn("served", entry)
                self.assertEqual(entry.get("also_written_as"), ALSO.get(event_type))

    def test_a_served_only_type_stays_the_writers_version_and_names_its_subset(self):  # rule 3: the writers are unchanged and their hashed bytes too (A1089)
        for event_type, definition in SERVED.items():
            with self.subTest(event_type):
                entry = table()["versions"][event_type]
                self.assertEqual(entry["served"], definition)
                self.assertIn(definition, V4_DEFS)
                self.assertIn(event_type, V3_TYPES)
                if event_type not in DEFINED:
                    self.assertEqual(entry["schema_version"], "3.0")
                    self.assertNotIn("payload", entry)

    def test_a_type_that_has_two_payload_forms_lists_the_earlier_version(self):  # rule 4
        for event_type in V4_TYPES:
            with self.subTest(event_type):
                self.assertEqual(table()["versions"][event_type].get("also_written_as"), ALSO.get(event_type))

    def test_every_version_is_the_version_of_a_schema_that_has_the_type(self):  # a "3.x" type is in record-event.v3, every other type is in v4 or, at "6.x" only, a type only v6 has (A1680)
        for event_type, entry in table()["versions"].items():
            with self.subTest(event_type):
                if entry["schema_version"].startswith("3."):
                    self.assertIn(event_type, V3_TYPES)
                if entry["schema_version"].startswith("6."):
                    self.assertIn(event_type, V6_ONLY)
                else:
                    self.assertIn(event_type, V4_TYPES)

    def test_no_event_type_or_text_of_the_table_names_an_industry_term(self):  # INV-14, A1050
        self.assertEqual(WORDS.findall(TABLE_FILE.read_text(encoding="utf-8")), [])
        self.assertEqual(WORDS.findall(json.dumps(SCHEMAS[SCHEMA_NAME + ".json"])), [])

    def test_the_description_says_what_the_table_is_for_and_where_it_is_checked(self):
        text = table()["description"]
        for needle in ("A1136", "OD-P-187", "[REC]", "writer_versions_test.go", "3.0", "4.0"):
            self.assertIn(needle, text)


class TheDriftGuardHoldsTheTableToRecordEventV4(unittest.TestCase):
    """validate.py runs drift.check_record_event_versions on the real table; each test mutates a copy in memory and requires the guard to report it."""

    def mutated(self, change):
        import copy
        import drift

        doc = copy.deepcopy(table())
        change(doc["versions"])
        return drift.check_record_event_versions(SCHEMAS, doc)

    def test_the_real_table_passes(self):
        import drift

        self.assertEqual(drift.check_record_event_versions(SCHEMAS, table()), [])
        self.assertIn(drift.check_record_event_versions, [fn for _, fn in drift.TABLE_CHECKS])

    def test_a_missing_type_is_reported(self):
        self.assertTrue(any("GRANT_ISSUED" in p for p in self.mutated(lambda v: v.pop("GRANT_ISSUED"))))

    def test_a_type_record_event_v4_does_not_have_is_reported(self):
        self.assertTrue(any("NOT_AN_EVENT" in p for p in self.mutated(lambda v: v.update(NOT_AN_EVENT={"schema_version": "3.0"}))))

    def test_a_payload_definition_that_does_not_exist_is_reported(self):
        self.assertTrue(any("NoSuchPayload" in p for p in self.mutated(lambda v: v["EXPOSURE_RESERVED"].update(payload="NoSuchPayload"))))
        self.assertTrue(any("NoSuchServedPayload" in p for p in self.mutated(lambda v: v["RECEIPT"].update(served="NoSuchServedPayload"))))

    def test_a_type_with_no_definition_must_carry_the_default_version(self):
        self.assertTrue(any("APPROVAL_GRANTED" in p for p in self.mutated(lambda v: v["APPROVAL_GRANTED"].update(schema_version="4.4"))))  # v4-only: 4.0
        self.assertTrue(any("GRANT_ISSUED" in p for p in self.mutated(lambda v: v["GRANT_ISSUED"].update(schema_version="4.0"))))  # a v3 type: 3.0
        self.assertTrue(any("APPROVAL_GRANTED" in p for p in self.mutated(lambda v: v["APPROVAL_GRANTED"].update(schema_version="3.0"))))  # a v4-only type is not in record-event.v3

    def test_a_type_with_a_definition_must_carry_a_minor_of_four_point_one_or_later(self):
        self.assertTrue(any("EXPOSURE_RESERVED" in p for p in self.mutated(lambda v: v["EXPOSURE_RESERVED"].update(schema_version="4.0"))))
        self.assertTrue(any("EXPOSURE_RESERVED" in p for p in self.mutated(lambda v: v["EXPOSURE_RESERVED"].update(schema_version="3.0"))))

    def test_the_definition_must_be_the_one_the_minor_added(self):  # the minor of 4.4 is not the minor of a 4.1 definition
        self.assertTrue(any("EFFECT_SLOT_RESERVED" in p for p in self.mutated(lambda v: v["EFFECT_SLOT_RESERVED"].update(schema_version="4.4"))))

    def test_an_earlier_form_may_not_repeat_the_version(self):
        self.assertTrue(any("VERIFICATION_READ" in p for p in self.mutated(lambda v: v["VERIFICATION_READ"].update(also_written_as=["4.5"]))))

    def test_a_change_of_the_defining_minor_of_a_payload_is_reported(self):  # the drift guard pins the minor of every payload definition
        self.assertTrue(any("RevalidationFailedPayload" in p for p in self.mutated(lambda v: v["REVALIDATION_FAILED"].update(schema_version="4.3"))))


class TheSchemaRefusesAWrongTable(unittest.TestCase):
    def test_the_schema_is_closed_and_its_version_is_one_point_zero(self):
        schema = SCHEMAS[SCHEMA_NAME + ".json"]
        self.assertIs(schema["additionalProperties"], False)
        self.assertEqual(schema["properties"]["schema_version"], {"const": "1.0"})
        self.assertEqual(set(schema["required"]), {"schema_version", "description", "versions"})

    def test_an_entry_is_closed_and_needs_only_a_version(self):
        entry = SCHEMAS[SCHEMA_NAME + ".json"]["$defs"]["Entry"]
        self.assertIs(entry["additionalProperties"], False)
        self.assertEqual(entry["required"], ["schema_version"])
        self.assertEqual(set(entry["properties"]), {"schema_version", "payload", "served", "also_written_as"})

    def test_the_version_is_a_three_or_four_point_minor_and_nothing_else(self):  # v1 is unchanged (A1732); v2 admits major 6 (test_a1732_record_event_versions_v2.py)
        pattern = SCHEMAS[SCHEMA_NAME + ".json"]["$defs"]["Entry"]["properties"]["schema_version"]["pattern"]
        for good in ("3.0", "4.0", "4.4", "4.12"):
            self.assertTrue(re.fullmatch(pattern, good), good)
        for bad in ("5.0", "4", "4.x", "v4.4", "4.4.1", "", "2.0", "4.4\n", "6.0", "7.0", "6", "6.x", "56.0"):
            self.assertFalse(re.fullmatch(pattern, bad), bad)


class TheFixtures(unittest.TestCase):
    def test_there_are_valid_and_invalid_fixtures(self):
        self.assertGreaterEqual(len(fixtures("valid")), 1)
        self.assertGreaterEqual(len(fixtures("invalid")), 8)

    def test_the_valid_ones_validate_and_the_invalid_ones_are_refused_for_the_named_keyword(self):
        expectations = load_strict(FIXTURES / "invalid" / "record-event-versions" / "expectations.json")

        def keywords(error):
            found = {error.validator}
            for cause in error.context or []:
                found |= keywords(cause)
            return found

        for path in fixtures("valid"):
            with self.subTest(path.name):
                self.assertEqual(errs(load_strict(path)), [])
        for path in fixtures("invalid"):
            with self.subTest(path.name):
                seen = set().union(*(keywords(e) for e in errs(load_strict(path)))) if errs(load_strict(path)) else set()
                self.assertIn(expectations[path.name], seen)


class TheMigrationNote(unittest.TestCase):
    def test_the_readme_says_where_the_table_lives_and_why(self):  # AGENT-15
        text = (ROOT / "contracts" / "README.md").read_text(encoding="utf-8")
        section = text.split("## record-event.v4, minor 4.4", 1)[1].split("\n## ", 1)[0]
        for needle in ("A1136", "OD-P-187", "record-event-versions.json", "record-event-versions.v1.json", "EventMinor", "currencies.json", "writer_versions_test.go"):
            self.assertIn(needle, section)
        self.assertIn("record-event-versions.v1.json", (ROOT / "contracts" / "INVENTORY.md").read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
