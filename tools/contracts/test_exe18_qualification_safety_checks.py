"""EXE-18 (A1889, REQ-OPS-006, REQ-EXE-010; INV-34; AGENT-15): connector-qualification-record.v1 minor 1.2, the signed statement that every safety check of the conformance run passed. SYNTHETIC records only."""

import unittest

from tools.contracts.test_action_connector_contracts import SCHEMAS, errors, load

NAME = "connector-qualification-record.v1"


def problems(record):
    return errors(record, NAME)


class SafetyChecks(unittest.TestCase):
    def setUp(self):
        self.record = load("connector-qualification-record", "tier_c_every_safety_check_passed")

    def test_the_member_is_optional_and_additive(self):  # AGENT-15
        schema = SCHEMAS[NAME + ".json"]
        self.assertEqual(schema["properties"].get("safety_checks_passed", {}).get("type"), "boolean")
        self.assertNotIn("safety_checks_passed", schema["required"])
        self.assertEqual(problems(self.record), [])
        for name in ("tier_a", "tier_b_on_an_attestation", "tier_c_no_authoritative_absence"):
            self.assertEqual(problems(load("connector-qualification-record", name)), [], name)

    def test_only_a_1_2_record_carries_it(self):  # A1889: an older record never states it
        for version in ("1.0", "1.1", "1.3"):
            for value in (True, False):
                self.assertTrue(problems({**self.record, "schema_version": version, "safety_checks_passed": value}), (version, value))

    def test_a_failed_safety_check_is_tier_c_only(self):  # INV-34: a connector that failed one never dispatches
        b = load("connector-qualification-record", "tier_b_on_an_attestation_with_the_safety_statement")
        self.assertEqual(problems(b), [])
        self.assertTrue(problems({**b, "safety_checks_passed": False}))
        self.assertEqual(problems({**b, "tier": "C", "safety_checks_passed": False}), [])
        a = {**load("connector-qualification-record", "tier_a"), "schema_version": "1.2"}
        self.assertEqual(problems({**a, "safety_checks_passed": True}), [])
        self.assertTrue(problems({**a, "safety_checks_passed": False}))

    def test_the_statement_never_raises_a_tier(self):  # A884 stands: the statement is beside the tier rule, not in it
        for missing in (["NO_DEDUP_WINDOW"], ["NO_AUTHORITATIVE_ABSENCE"]):
            self.assertTrue(problems({**self.record, "tier": "B", "missing_guarantees": missing}), missing)
            self.assertTrue(problems({**self.record, "tier": "A", "missing_guarantees": missing}), missing)

    def test_an_attestation_still_needs_1_1_or_later(self):
        b = load("connector-qualification-record", "tier_b_on_an_attestation")
        self.assertEqual(problems({**b, "schema_version": "1.2"}), [])
        self.assertTrue(problems({**b, "schema_version": "1.0"}))


if __name__ == "__main__":
    unittest.main()
