"""Record-event.v4 minor 4.14 (A1956, A1957, A1960, A1062, A1828, Interim; TRU-15; CAP-01; PERD REQ-PLN-001, REQ-TRU-011, REQ-EXP-003, REQ-CAP-003, REQ-AUD-001; INV-03, INV-14; AGENT-15).

Three event types of v3 gain a contract-defined payload (PLAN_CREATED, CONFIRMATION_RECEIVED, EXPLANATION_RENDERED), SecurityKind gains TRIPWIRE_RULES_REFUSED and GrantVoidReason gains
CIRCUIT_OPEN. STORED_* are the payloads the writers store today at 3.0 (trustpg2 record_events.go, explanation/recorder recorder.go): they must be of the new definitions, because no writer changes
with this minor. SYNTHETIC data only (AGENT-25)."""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import drift  # noqa: E402
from validate import FIXTURES, ROOT, load_schemas, load_strict, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
TABLE = json.loads((ROOT / "contracts" / "record-event-versions.json").read_text(encoding="utf-8"))["versions"]
VERSIONS = ("v4", "v5", "v6")
PAYLOADS = {"PLAN_CREATED": "PlanCreatedPayload", "CONFIRMATION_RECEIVED": "ConfirmationReceivedPayload", "EXPLANATION_RENDERED": "ExplanationRenderedPayload"}
NEW_DEFS = [*PAYLOADS.values(), "ConfirmationApproval", "ApprovalSignature", "ShownText"]
KIND, REASON = "TRIPWIRE_RULES_REFUSED", "CIRCUIT_OPEN"
H = "sha256:" + "ab" * 32
STORED_CONFIRMATION = {"confirmation_request_id": "cfr_synth0001", "confirmation_id": "cfe_synth0001", "accepted": True}
STORED_EXPLANATION = {"claims": [{"text": "We are checking.", "disclosed_refs": [], "bound_fact_status": None}], "validator_result": "PASSED",
                      "template_id": "en/synth.done/DONE", "template_version": H}


def defs(version):
    return SCHEMAS[f"record-event.{version}.json"]["$defs"]


def fixture(definition, name, kind="valid"):
    return load_strict(FIXTURES / kind / "record-event.v4" / f"{definition}__{name}.json")


class TheMinor(unittest.TestCase):
    def test_every_schema_defines_the_new_payloads(self):
        for version in VERSIONS:
            for name in NEW_DEFS:
                self.assertIn(name, defs(version), f"record-event.{version} does not define {name}")

    def test_v5_and_v6_carry_the_same_definitions(self):  # A1062, A1828
        for name in NEW_DEFS + ["GrantVoidReason"]:
            self.assertEqual(defs("v5")[name], defs("v4")[name])
            self.assertEqual(json.dumps(defs("v6")[name]), json.dumps(defs("v4")[name]).replace("/common.v1.json", "/common.v3.json"))

    def test_the_table_names_the_version_and_the_version_still_written(self):  # A1136: no writer changes with this minor
        self.assertEqual(TABLE["PLAN_CREATED"], {"schema_version": "4.14", "payload": "PlanCreatedPayload"})
        for event_type, also in (("CONFIRMATION_RECEIVED", ["3.0"]), ("EXPLANATION_RENDERED", ["3.0", "4.15"])):  # 4.15 adds a form with no claim (A2157)
            self.assertEqual(TABLE[event_type], {"schema_version": "4.14", "payload": PAYLOADS[event_type], "also_written_as": also})
        self.assertEqual(TABLE["SECURITY_EVENT"], {"schema_version": "3.0", "also_written_as": ["4.14", "4.17"]})  # minor 4.17 (A2135) adds the kind PRINCIPAL_REFUSED to the same writer list
        self.assertEqual(TABLE["GRANT_VOIDED"], {"schema_version": "4.14", "payload": "GrantVoidedPayload"})
        for definition in [*PAYLOADS.values(), "GrantVoidedPayload"]:
            self.assertEqual(drift.PAYLOAD_MINOR[definition], "4.14")

    def test_each_description_names_the_minor(self):
        for version in VERSIONS:
            text = SCHEMAS[f"record-event.{version}.json"]["description"]
            for needle in ("Minor 4.14", "A1956", "A1957", "A1960", *PAYLOADS, *NEW_DEFS, KIND, REASON):
                self.assertIn(needle, text, version)

    def test_its_one_new_event_type_is_not_one_of_the_three(self):  # POLICY_NO_RULE_MATCHED (A2303): test_a2303_policy_no_rule_matched.py; minor 4.18 (A2133) appends SIGNING_OUTAGE_RECOVERED after it
        self.assertEqual(drift.MINOR_EVENT_TYPES, ["TRIPWIRE_FIRED", "TRUST_REFUSED", "HANDOFF_OPENED", "POLICY_NO_RULE_MATCHED", "SIGNING_OUTAGE_RECOVERED"])
        for event_type in PAYLOADS:
            self.assertIn(event_type, SCHEMAS["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"])

    def test_every_fixture_is_valid_or_refused_for_the_keyword_it_names(self):
        for version in ("v4", "v6"):
            expectations = load_strict(FIXTURES / "invalid" / f"record-event.{version}" / "expectations.json")
            for name in PAYLOADS.values():
                check = validator_for(f"record-event.{version}", SCHEMAS, REGISTRY, name)
                valid = sorted((FIXTURES / "valid" / f"record-event.{version}").glob(f"{name}__*.json"))
                invalid = sorted((FIXTURES / "invalid" / f"record-event.{version}").glob(f"{name}__*.json"))
                self.assertGreaterEqual(min(len(valid), len(invalid)), 3)
                for path in valid:
                    self.assertEqual(list(check.iter_errors(load_strict(path))), [], path.name)
                for path in invalid:
                    self.assertIn(expectations[path.name], {e.validator for e in check.iter_errors(load_strict(path))}, path.name)


class TheTwoValues(unittest.TestCase):
    """A1960 and CAP-01: each value is the last of its list, in v4, v5 and v6 and never in v3."""

    def test_the_kind(self):
        v3 = SCHEMAS["record-event.v3.json"]["$defs"]["SecurityKind"]["enum"]
        self.assertNotIn(KIND, v3)
        self.assertEqual(defs("v4")["SecurityKind"]["enum"], v3 + [KIND, "PRINCIPAL_REFUSED"])  # minor 4.17 (A2135) appends one kind after this one
        self.assertEqual(defs("v5")["SecurityKind"]["enum"], v3 + [KIND, "PRINCIPAL_REFUSED"])
        self.assertIn(KIND, defs("v6")["SecurityKind"]["enum"])

    def test_the_reason(self):
        v3 = SCHEMAS["record-event.v3.json"]["$defs"]["GrantVoidReason"]["enum"]
        self.assertNotIn(REASON, v3)
        for version in VERSIONS:
            self.assertEqual(defs(version)["GrantVoidReason"]["enum"], v3 + [REASON])
            self.assertIn(REASON, defs(version)["GrantVoidReason"]["description"])

    def test_the_drift_guard_names_the_one_added_reason(self):
        registry = drift.REGISTRY.read_text(encoding="utf-8")
        self.assertEqual(drift.check_governed(SCHEMAS, registry), [])
        for change in (lambda e: e.append("ANOTHER_REASON"), lambda e: e.remove(REASON), lambda e: e.reverse()):
            broken = copy.deepcopy(SCHEMAS)
            change(broken["record-event.v4.json"]["$defs"]["GrantVoidReason"]["enum"])
            self.assertTrue(any("GrantVoidReason" in p for p in drift.check_governed(broken, registry)))

    def test_an_event_with_either_is_valid_in_v4_v5_and_v6_and_refused_by_v3(self):
        for name in ("grant_voided_circuit_open.json", "security_event_tripwire_rules_refused.json"):
            for version in VERSIONS:
                doc = load_strict(FIXTURES / "valid" / f"record-event.{version}" / name)
                self.assertEqual(list(validator_for(f"record-event.{version}", SCHEMAS, REGISTRY).iter_errors(doc)), [], version)
            doc = dict(load_strict(FIXTURES / "valid" / "record-event.v4" / name), schema_version="3.0")
            self.assertEqual({e.validator for e in validator_for("record-event.v3", SCHEMAS, REGISTRY).iter_errors(doc)}, {"enum"})


class ThePayloads(unittest.TestCase):
    def errs(self, definition, doc):
        return list(validator_for("record-event.v4", SCHEMAS, REGISTRY, definition).iter_errors(doc))

    def test_what_the_writers_store_today_is_of_the_definitions(self):  # AGENT-15: a stored event is not invalidated
        self.assertEqual(self.errs("ConfirmationReceivedPayload", STORED_CONFIRMATION), [])
        self.assertEqual(self.errs("ExplanationRenderedPayload", STORED_EXPLANATION), [])
        bound = dict(STORED_EXPLANATION["claims"][0], bound_fact_status="KNOWN", fact_ids=["a", "b"])
        self.assertEqual(self.errs("ExplanationRenderedPayload", dict(STORED_EXPLANATION, claims=[bound])), [])
        self.assertEqual(self.errs("ExplanationRenderedPayload", dict(STORED_EXPLANATION, claims=[dict(STORED_EXPLANATION["claims"][0], text="UAA 12,345.00")])), [], "a whole money string is a claim the writer may store (A331)")

    def test_a_shown_text_has_the_verdict_of_every_shared_vector(self):  # REQ-SEC-003: the rule the Record's guard holds the text of a claim to, a whole money string included (A331)
        check = validator_for("record-event.v4", SCHEMAS, REGISTRY, "ShownText")
        vectors = load_strict(FIXTURES / "digit_run_vectors.json")["vectors"]
        self.assertGreater(len(vectors), 100)
        for v in vectors:
            if 0 < len(v["input"]) <= 300:
                self.assertEqual(check.is_valid(v["input"]), not v["refused"], v["name"])
        for text, ok in (("", False), ("x" * 300, True), ("x" * 301, False)):
            self.assertIs(check.is_valid(text), ok)

    def test_the_additions_are_optional_members(self):
        self.assertNotIn("admitting_edges", defs("v4")["PlanCreatedPayload"]["required"])
        self.assertNotIn("approval", defs("v4")["ConfirmationReceivedPayload"]["required"])
        self.assertNotIn("answer", defs("v4")["ExplanationRenderedPayload"]["required"])

    def test_every_object_is_closed(self):
        def walk(node, where):
            if isinstance(node, dict):
                if node.get("type") == "object":
                    self.assertIs(node.get("additionalProperties"), False, where)
                for key, value in node.items():
                    walk(value, f"{where}/{key}")
        for name in NEW_DEFS:
            walk(defs("v4")[name], name)

    def test_the_plan_event_binds_the_plan_as_the_plan_and_the_graph_name_it(self):  # A1956: plan.v1 and its hash are untouched
        d = defs("v4")["PlanCreatedPayload"]["properties"]
        plan = SCHEMAS["plan.v1.json"]["properties"]
        self.assertEqual((d["graph_version"], d["intent_node"]), (plan["graph_version"], plan["intent_node"]))
        self.assertEqual(d["steps"]["items"]["properties"]["capability_id"], plan["steps"]["items"]["properties"]["capability_id"])
        edge = SCHEMAS["action-graph.v2.json"]["properties"]["edges"]["items"]["properties"]
        got = d["admitting_edges"]["items"]["properties"]
        self.assertEqual((got["from_node"]["$ref"], got["to_node"]["$ref"]), (edge["depends_on"]["$ref"], edge["node_id"]["$ref"]))
        self.assertNotIn("params", d["steps"]["items"]["properties"], "a parameter value is not on the Record")

    def test_the_approval_names_every_signed_member_and_the_event_carries_them(self):  # TRU-15: verifiable from the event and Trust's public key alone
        text = defs("v4")["ConfirmationApproval"]["description"]
        self.assertIn("noema/confirmation-approval/v1", text)
        event = set(SCHEMAS["record-event.v4.json"]["$defs"]["RecordEvent"]["properties"]) if "properties" in defs("v4")["RecordEvent"] else set(SCHEMAS["record-event.v4.json"]["properties"])
        for member in ("tenant_id", "correlation_id", "actor"):
            self.assertIn(member, text)
            self.assertIn(member, event)
        payload = defs("v4")["ConfirmationReceivedPayload"]["properties"]
        for member in ("confirmation_request_id", "confirmation_id", "accepted"):
            self.assertIn(member, text)
            self.assertIn(member, payload)
        for member in set(defs("v4")["ConfirmationApproval"]["properties"]) - {"sig"} | {"key_id"}:
            self.assertIn(member, text)
        self.assertEqual(set(defs("v4")["ApprovalSignature"]["required"]), set(SCHEMAS["common.v1.json"]["$defs"]["Sig"]["required"]))
        for key in ("grant-hmac-2026-10", "trust.hmac.1", "trust.ed25519.0", "core-execution.ed25519.1"):
            doc = fixture("ConfirmationReceivedPayload", "with_signed_approval")
            doc["approval"]["sig"]["key_id"] = key
            self.assertTrue(self.errs("ConfirmationReceivedPayload", doc), key)

    def test_the_answer_is_the_answer_that_is_sent(self):  # A1957: one definition of the answer
        ref = defs("v4")["ExplanationRenderedPayload"]["properties"]["answer"]["$ref"]
        self.assertEqual(ref, "https://contracts.noema.invalid/investigation-response.v1.json#/properties/last_answer")
        doc = fixture("ExplanationRenderedPayload", "with_the_structured_answer")
        sent = {"schema_version": "1.0", "state": "RESOLVED", "last_answer": doc["answer"]}
        errors = [e for e in validator_for("investigation-response.v1", SCHEMAS, REGISTRY).iter_errors(sent) if "last_answer" in e.absolute_path]
        self.assertEqual(errors, [])


if __name__ == "__main__":
    unittest.main()
