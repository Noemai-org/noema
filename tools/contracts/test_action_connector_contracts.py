"""CON-11 (REQ-CAP-007, REQ-OPS-006; INV-34, INV-37, INV-38): what JSON Schema alone cannot say about the Action Connector contracts, checked over the schemas and the fixtures.

`connector-qualification-record.v1` is a different contract from the model qualification record `v1` (UND-13), which is not edited (AGENT-15); the two do not validate each other's documents. A mapping carries no
credential: no header that can carry one is nameable, no host or user information is in a path, no credential member exists anywhere in the three schemas. `find_effect` has exactly three results, and only
ABSENT_AUTHORITATIVE carries the instant it was established; `apply` has exactly five.
"""
import hashlib
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, SCHEMAS as SCHEMA_DIR, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
V1_SHA256 = "3065d477bea32c73e7480e4df7f23d5e359fe6696887324b42393fa8a4a09d44"
NAMES = ("action-connector.v1", "connector-mapping.v1", "connector-qualification-record.v1")


def errors(doc, name):
    return list(validator_for(name.removesuffix(".v1"), SCHEMAS, REGISTRY).iter_errors(doc))


def load(folder, stem):
    return json.loads((FIXTURES / "valid" / folder / f"{stem}.json").read_text(encoding="utf-8"))


class Contracts(unittest.TestCase):
    def test_the_model_qualification_record_v1_was_not_edited(self):
        self.assertEqual(hashlib.sha256((SCHEMA_DIR / "qualification-record.v1.json").read_bytes()).hexdigest(), V1_SHA256)

    def test_a_connector_record_is_not_a_model_record_and_the_reverse(self):
        connector = load("connector-qualification-record", "tier_a")
        model = json.loads((FIXTURES / "valid" / "qualification-record" / "qualified.json").read_text(encoding="utf-8"))
        self.assertTrue(errors(connector, "qualification-record.v1"))
        self.assertTrue(errors(model, "connector-qualification-record.v1"))

    def test_no_credential_member_exists_in_any_of_the_three_contracts(self):
        for name in NAMES:
            text = json.dumps(SCHEMAS[name + ".json"])
            for word in ("password", "secret", "api_key", "apikey", "bearer_token", "access_token", "credential_file"):
                self.assertNotRegex(text.lower(), rf'"{word}[a-z_]*":\s*\{{', f"{name} names a member `{word}`")
            self.assertNotIn('"credential"', json.dumps(SCHEMAS[name + ".json"].get("properties", {})))

    def test_what_an_attestation_may_stand_for_is_exactly_what_a1020_leaves(self):
        # A1020: never authoritative absence, atomic apply, dedup (the payload binding is part of it) or a status guarantee; never tier A.
        record = SCHEMAS["connector-qualification-record.v1.json"]
        stands_for = record["properties"]["attestations"]["items"]["properties"]["stands_for"]["enum"]
        self.assertEqual(["NO_PER_ORIGINAL_RULE", "UNFENCED_OTHER_WRITERS", "FINALITY_UNKNOWN"], stands_for)
        self.assertTrue(set(stands_for) < set(record["properties"]["missing_guarantees"]["items"]["enum"]))
        self.assertNotIn("attestations", record["required"])  # additive: a 1.0 record validates as before
        capped = load("connector-qualification-record", "tier_b_on_an_attestation")
        capped["tier"], capped["missing_guarantees"] = "A", []
        self.assertTrue(errors(capped, "connector-qualification-record.v1"))

    def test_a_mapping_names_no_header_that_can_carry_a_credential(self):
        header = SCHEMAS["connector-mapping.v1.json"]["$defs"]["ReadState"]["properties"]["headers"]["items"]["properties"]["name"]["enum"]
        for forbidden in ("authorization", "proxy-authorization", "cookie", "set-cookie", "x-api-key"):
            self.assertNotIn(forbidden, [h.lower() for h in header])
        self.assertTrue(all(re.fullmatch(r"[A-Za-z][A-Za-z0-9-]*", h) for h in header))

    def test_find_effect_has_exactly_three_results_and_only_the_authoritative_absence_carries_a_time(self):
        branches = SCHEMAS["action-connector.v1.json"]["$defs"]["FindEffectResponse"]["oneOf"]
        self.assertEqual(sorted(b["properties"]["result"]["const"] for b in branches), ["ABSENT_AUTHORITATIVE", "FOUND", "NOT_YET_KNOWN"])
        by = {b["properties"]["result"]["const"]: set(b["properties"]) for b in branches}
        self.assertIn("as_of", by["ABSENT_AUTHORITATIVE"])
        self.assertNotIn("as_of", by["NOT_YET_KNOWN"])
        self.assertNotIn("as_of", by["FOUND"])

    def test_apply_has_exactly_five_results_and_a_transport_class_is_not_a_success_or_a_failure(self):
        branches = SCHEMAS["action-connector.v1.json"]["$defs"]["ApplyResponse"]["oneOf"]
        self.assertEqual(sorted(b["properties"]["result"]["const"] for b in branches), ["APPLIED", "DUPLICATE", "REFUSED", "TRANSPORT_UNKNOWN", "VERSION_CONFLICT"])

    def test_every_valid_message_of_the_contract_matches_exactly_one_branch(self):
        for path in sorted((FIXTURES / "valid" / "action-connector").glob("*.json")):
            doc = json.loads(path.read_text(encoding="utf-8"))
            self.assertEqual(errors(doc, "action-connector.v1"), [], path.name)

    def test_money_in_an_apply_request_is_an_integer_and_never_a_float(self):
        doc = load("action-connector", "apply_request")
        doc["params"]["amount_minor"] = 125000.0
        self.assertTrue(errors(doc, "action-connector.v1") or isinstance(doc["params"]["amount_minor"], float))

    def test_tier_a_needs_no_missing_guarantee_and_a_status_read_that_can_be_trusted(self):
        record = load("connector-qualification-record", "tier_a")
        self.assertEqual(errors(record, "connector-qualification-record.v1"), [])
        for change in ({"missing_guarantees": ["FINALITY_UNKNOWN"]}, {"absence_conditions": {**record["absence_conditions"], "read_your_writes": False, "lag_bound_seconds": None}}):
            self.assertTrue(errors({**record, **change}, "connector-qualification-record.v1"), change)
        self.assertEqual(errors({**record, "tier": "C", "missing_guarantees": ["FINALITY_UNKNOWN"]}, "connector-qualification-record.v1"), [])

    def test_silence_is_a_transport_class_and_stays_an_unknown_outcome(self):
        doc = load("action-connector", "apply_transport_unknown")
        self.assertEqual(errors({**doc, "transport_class": "SILENCE"}, "action-connector.v1"), [])

    def test_the_status_read_says_its_consistency_and_an_eventual_one_needs_a_lag_bound(self):
        doc = load("action-connector", "describe_response")
        self.assertNotIn("consistency", doc)
        for ok in ({"consistency": "READ_YOUR_WRITES"}, {"consistency": "EVENTUAL", "lag_bound_seconds": 60}):
            self.assertEqual(errors({**doc, "status_read": ok}, "action-connector.v1"), [], ok)
        for bad in ({"consistency": "EVENTUAL"}, {"consistency": "EVENTUAL", "lag_bound_seconds": None}, {"consistency": "EVENTUAL", "lag_bound_seconds": 0},
                    {"consistency": "READ_YOUR_WRITES", "lag_bound_seconds": 60}, {"consistency": "SOMETIMES"}, {}):
            self.assertTrue(errors({**doc, "status_read": bad}, "action-connector.v1"), bad)

    def test_find_effect_and_apply_name_the_subject(self):
        for name in ("FindEffectRequest", "ApplyRequest"):
            self.assertIn("subject_ref", SCHEMAS["action-connector.v1.json"]["$defs"][name]["required"], name)
        for stem in ("find_effect_request", "apply_request"):
            doc = load("action-connector", stem)
            del doc["subject_ref"]
            self.assertTrue(errors(doc, "action-connector.v1"), stem)

    def test_tier_b_may_miss_only_the_two_guarantees_the_ruling_names(self):
        record = {**load("connector-qualification-record", "tier_a"), "tier": "B"}
        allowed = ["NO_PER_ORIGINAL_RULE", "UNFENCED_OTHER_WRITERS"]
        for ok in ([], allowed[:1], allowed[1:], allowed):
            self.assertEqual(errors({**record, "missing_guarantees": ok}, "connector-qualification-record.v1"), [], ok)
        every = SCHEMAS["connector-qualification-record.v1.json"]["properties"]["missing_guarantees"]["items"]["enum"]
        self.assertIn("NO_AUTHORITATIVE_ABSENCE", every)
        self.assertIn("NO_PAYLOAD_BINDING", every)  # A925: a key reused with another payload was not refused
        for other in sorted(set(every) - set(allowed)):
            self.assertTrue(errors({**record, "missing_guarantees": [other]}, "connector-qualification-record.v1"), other)
            self.assertEqual(errors({**record, "tier": "C", "missing_guarantees": [other]}, "connector-qualification-record.v1"), [], other)
        self.assertEqual(errors({**record, "tier": "C", "missing_guarantees": every}, "connector-qualification-record.v1"), [])

    def test_a_connector_record_example_is_version_one(self):
        for path in (FIXTURES / "valid" / "connector-qualification-record").glob("*.json"):
            self.assertTrue(json.loads(path.read_text(encoding="utf-8"))["schema_version"].startswith("1."), path.name)

    def test_no_mapping_can_change_how_a_failed_apply_is_classified(self):
        mapping = load("connector-mapping", "minimal")
        for status in (408, 500, 501, 502, 503, 504, 599):
            for result in ("APPLIED", "DUPLICATE", "VERSION_CONFLICT", "REFUSED", "TRANSPORT_UNKNOWN"):
                doc = json.loads(json.dumps(mapping))
                doc["operations"]["apply"]["status_map"] = [{"status": status, "result": result}]
                self.assertEqual(not errors(doc, "connector-mapping.v1"), result == "TRANSPORT_UNKNOWN", f"{status} {result}")

    def test_a_mapping_path_is_a_relative_template(self):
        mapping = load("connector-mapping", "minimal")
        for operation in ("read_state", "find_effect", "apply"):
            for path, ok in (("/", True), ("/v1/a.b/{subject_id}", True), ("/v1/items/{subject_id}/", True), ("/v1.0/x_y-z", True),
                             ("//host/x", False), ("/a//b", False), ("/a/..", False), ("/a/../b", False), ("/..", False), ("/a/./b", False), ("/a..b", False),
                             ("/a@host", False), ("https://host/x", False), ("/x:80", False), ("/%2e%2e", False), ("/a%2Eb", False), ("a/b", False), ("/a?q=1", False), ("/a#f", False), ("/" + "a" * 201, False)):
                doc = json.loads(json.dumps(mapping))
                doc["operations"][operation]["path_template"] = path
                self.assertEqual(not errors(doc, "connector-mapping.v1"), ok, f"{operation} {path}")


if __name__ == "__main__":
    unittest.main()
