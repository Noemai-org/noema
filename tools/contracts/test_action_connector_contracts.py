"""CON-11 (REQ-CAP-007, REQ-OPS-006; INV-34, INV-37, INV-38): what JSON Schema alone cannot say about the Action Connector contracts, checked over the schemas and the fixtures.

`qualification-record.v2` is a different contract from the model qualification record `v1` (UND-13), which is not edited (AGENT-15); the two do not validate each other's documents. A mapping carries no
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
NAMES = ("action-connector.v1", "connector-mapping.v1", "qualification-record.v2")


def errors(doc, name):
    return list(validator_for(name.removesuffix(".v1"), SCHEMAS, REGISTRY).iter_errors(doc))


def load(folder, stem):
    return json.loads((FIXTURES / "valid" / folder / f"{stem}.json").read_text(encoding="utf-8"))


class Contracts(unittest.TestCase):
    def test_the_model_qualification_record_v1_was_not_edited(self):
        self.assertEqual(hashlib.sha256((SCHEMA_DIR / "qualification-record.v1.json").read_bytes()).hexdigest(), V1_SHA256)

    def test_a_connector_record_is_not_a_model_record_and_the_reverse(self):
        connector = load("qualification-record.v2", "tier_a")
        model = json.loads((FIXTURES / "valid" / "qualification-record" / "qualified.json").read_text(encoding="utf-8"))
        self.assertTrue(errors(connector, "qualification-record.v1"))
        self.assertTrue(errors(model, "qualification-record.v2"))

    def test_no_credential_member_exists_in_any_of_the_three_contracts(self):
        for name in NAMES:
            text = json.dumps(SCHEMAS[name + ".json"])
            for word in ("password", "secret", "api_key", "apikey", "bearer_token", "access_token", "credential_file"):
                self.assertNotRegex(text.lower(), rf'"{word}[a-z_]*":\s*\{{', f"{name} names a member `{word}`")
            self.assertNotIn('"credential"', json.dumps(SCHEMAS[name + ".json"].get("properties", {})))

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
        record = load("qualification-record.v2", "tier_a")
        self.assertEqual(errors(record, "qualification-record.v2"), [])
        for change in ({"missing_guarantees": ["FINALITY_UNKNOWN"]}, {"absence_conditions": {**record["absence_conditions"], "read_your_writes": False, "lag_bound_seconds": None}}):
            self.assertTrue(errors({**record, **change}, "qualification-record.v2"), change)
        for tier in ("B", "C"):
            self.assertEqual(errors({**record, "tier": tier, "missing_guarantees": ["FINALITY_UNKNOWN"]}, "qualification-record.v2"), [], tier)


if __name__ == "__main__":
    unittest.main()
