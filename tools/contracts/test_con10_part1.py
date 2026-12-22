"""CON-10 part 1, first slice (PERD v1.32 REQ-CAP-006, REQ-CAP-007, REQ-AUD-008 context; SoT v1.13 INV-31, INV-33, INV-34, INV-38; AGENT-15):
errors.v4, capability-descriptor.v3 and integration-contract.v2. Each is a new version beside the old one, which is not edited (a test pins its bytes).
SYNTHETIC fixtures only (AGENT-25)."""
import copy
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"

# The bytes of the previous versions when the new ones were added (AGENT-15: never edited).
PINNED = {
    "errors.v3.json": "ece0fc10f62c46bc146cefcc70b5560138b944a62785f87b0d55838aea318b61",
    "capability-descriptor.v2.json": "82f48afc57e3734f453dc499d889b881f62442487fc3255019d6b048826eb302",
    "integration-contract.v1.json": "d94a182f0f226d66028547a1aeb2fc8efa5231ba22a8d11dade831317133d574",
}
# Typed here from PERD v1.32 section 32.2 ("New reason codes"), not read from the schema.
NEW_CODES = ["REMEDY_SLOT_TAKEN", "ORIGINAL_EFFECT_CONFIRMED", "ALREADY_CORRECTED", "FINALITY_NOT_ESTABLISHED", "EXPOSURE_ENVELOPE_FULL",
             "CONNECTOR_TIER_INSUFFICIENT", "CONTACT_OWNERSHIP_UNVERIFIED", "MAGNITUDE_EXCEEDS_BOUND", "AMBIGUOUS_SUBJECT"]


def errs(name, doc):
    return list(validator_for(name, SCHEMAS, REGISTRY).iter_errors(doc))


def load(rel):
    return json.loads((FIXTURES / rel).read_text(encoding="utf-8"))


def fixtures(kind, name):
    return sorted((FIXTURES / kind / name).glob("*.json"))


class PreviousVersionsAreUntouched(unittest.TestCase):
    def test_bytes(self):  # AGENT-15
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256((SCHEMA_DIR / name).read_bytes()).hexdigest(), digest)


class ErrorsV4(unittest.TestCase):
    """REQ-AUD-008 context, PERD 32.2: the nine new reason codes are non-retryable codes of the public body; v3 is unchanged."""

    def test_the_catalogue_is_v3_plus_the_nine_codes_all_non_retryable(self):
        v3, v4 = SCHEMAS["errors.v3.json"]["$defs"], SCHEMAS["errors.v4.json"]["$defs"]
        self.assertEqual(v4["ErrorCode"]["enum"], v3["ErrorCode"]["enum"] + NEW_CODES)
        self.assertEqual(v4["RetryableErrorCode"]["enum"], v3["RetryableErrorCode"]["enum"])
        self.assertEqual(v4["NonRetryableErrorCode"]["enum"], v3["NonRetryableErrorCode"]["enum"] + NEW_CODES)
        self.assertEqual((len(v4["ErrorCode"]["enum"]), len(v4["RetryableErrorCode"]["enum"]), len(v4["NonRetryableErrorCode"]["enum"])), (43, 5, 38))

    def test_every_v3_valid_envelope_is_a_valid_v4_envelope_and_v3_refuses_the_new_codes(self):
        for f in fixtures("valid", "errors.v3"):
            with self.subTest(f.name):
                self.assertEqual(errs("errors.v4", json.loads(f.read_text())), [])
        for code in NEW_CODES:
            with self.subTest(code):
                doc = {"error": {"code": code, "message": "SYNTHETIC.", "retryable": False, "correlation_id": "corr_4c21f9"}}
                self.assertEqual(errs("errors.v4", doc), [])
                self.assertNotEqual(errs("errors.v3", doc), [])

    def test_the_text_rules_of_v3_still_hold(self):
        doc = {"error": {"code": "AMBIGUOUS_SUBJECT", "message": "Item 12345 is unclear.", "retryable": False, "correlation_id": "corr_4c21f9"}}
        self.assertNotEqual(errs("errors.v4", doc), [])


class CapabilityDescriptorV3(unittest.TestCase):
    """REQ-CAP-006 (the four governed writes carry an archetype, a slot key, a bound where they correct, a minimum tier and a blind-spot statement)."""

    def test_every_v2_valid_descriptor_is_a_valid_v3_descriptor(self):
        # A869 (CON-10 slice 2): the one change is that a `revalidation_reads` entry is {name, comparison}; a v2 entry (a bare name) is carried forward as EQUALS_GRANT.
        for f in fixtures("valid", "capability-descriptor.v2"):
            with self.subTest(f.name):
                doc = json.loads(f.read_text())
                if "revalidation_reads" in doc:
                    doc["revalidation_reads"] = [{"name": n, "comparison": "EQUALS_GRANT"} for n in doc["revalidation_reads"]]
                self.assertEqual(errs("capability-descriptor.v3", doc), [])

    def test_v2_refuses_what_only_v3_allows(self):
        for f in fixtures("valid", "capability-descriptor.v3"):
            doc = json.loads(f.read_text())
            if "governed_write" in doc:
                with self.subTest(f.name):
                    self.assertNotEqual(errs("capability-descriptor.v2", doc), [])

    def test_the_three_archetypes_and_three_tiers_are_the_closed_sets(self):
        gw = SCHEMAS["capability-descriptor.v3.json"]["$defs"]["GovernedWrite"]["properties"]
        self.assertEqual(gw["archetype"]["enum"], ["COMPENSATING", "CONTAINMENT", "GUARDED_UPDATE"])
        self.assertEqual(gw["min_connector_tier"]["enum"], ["A", "B", "C"])

    def test_each_archetype_has_a_valid_fixture(self):
        seen = {load(f"valid/capability-descriptor.v3/{p.name}").get("governed_write", {}).get("archetype") for p in fixtures("valid", "capability-descriptor.v3")}
        self.assertTrue({"COMPENSATING", "CONTAINMENT", "GUARDED_UPDATE"} <= seen)

    def test_the_bound_is_required_exactly_for_a_compensating_write(self):  # an amount is bounded only where a write corrects one
        doc = load("valid/capability-descriptor.v3/governed_compensating.json")
        del doc["governed_write"]["magnitude_bound"]
        self.assertNotEqual(errs("capability-descriptor.v3", doc), [])
        doc = load("valid/capability-descriptor.v3/governed_containment.json")
        doc["governed_write"]["magnitude_bound"] = {"parameter": "amount", "at_most": "ORIGINAL"}
        self.assertNotEqual(errs("capability-descriptor.v3", doc), [])

    def test_a_prohibited_capability_carries_no_governed_write(self):  # REQ-CAP-002
        doc = load("valid/capability-descriptor.v3/prohibited_no_compensation.json")
        doc["governed_write"] = copy.deepcopy(load("valid/capability-descriptor.v3/governed_compensating.json")["governed_write"])
        self.assertNotEqual(errs("capability-descriptor.v3", doc), [])


class IntegrationContractV2(unittest.TestCase):
    """REQ-CAP-007, PERD 39.5, INV-38: an optional write credential scoped per command, never able to originate a payment, never used for verification."""

    def test_the_v1_shaped_document_is_valid_at_version_two(self):
        self.assertEqual(errs("integration-contract.v2", load("valid/integration-contract.v2/synthetic_fintech.json")), [])

    def test_v1_refuses_the_write_credential_and_v2_refuses_a_v1_document(self):
        governed = load("valid/integration-contract.v2/synthetic_fintech_governed_writes.json")
        self.assertNotEqual(errs("integration-contract.v1", governed), [])
        self.assertNotEqual(errs("integration-contract.v2", load("valid/integration-contract/synthetic_fintech.json")), [])

    def test_the_write_credential_cannot_pay_and_cannot_verify(self):
        for member, bad in (("can_originate_payment", True), ("used_for_verification", True), ("scoped_per_command", False), ("scoped_to_authenticated_customer", False)):
            with self.subTest(member):
                doc = load("valid/integration-contract.v2/synthetic_fintech_governed_writes.json")
                doc["credentials"][2][member] = bad
                self.assertNotEqual(errs("integration-contract.v2", doc), [])

    def test_the_three_routes_are_closed(self):
        self.assertEqual(SCHEMAS["integration-contract.v2.json"]["properties"]["connector_route"]["enum"], ["NATIVE", "DECLARATIVE_MAPPING", "CODED_ADAPTER"])


if __name__ == "__main__":
    unittest.main()
