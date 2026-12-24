"""CON-12 / UND-GW1, approval-packet.v3 (A1598, A1606; REQ-TRU-015, REQ-TRU-017; INV-25; AGENT-15): the version 2 packet with `value` optional and the schema_version bumped. Every other member is byte for byte as in version 2.

The fixtures of `contracts/fixtures/{valid,invalid}/approval-packet.v3/` cover what a packet may and may not hold. They cannot say that no OTHER member changed (a bound, a pattern or a description edited in v3 would pass them), so this test compares the two schemas whole:
the only differences are the three the ruling names (the `$id`, the text that says so, and the major of `schema_version`) and `value` leaving `required`. Written after the contract (EL's edf1fe4bd); it is proved by hand mutants, not by a red run. SYNTHETIC fixtures only (AGENT-25)."""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, load_schemas, load_strict, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
V2 = SCHEMAS["approval-packet.v2.json"]
V3 = SCHEMAS["approval-packet.v3.json"]


def errs(version, doc):
    return list(validator_for(f"approval-packet.{version}", SCHEMAS, REGISTRY).iter_errors(doc))


def normalised(schema):
    """The schema with what the ruling allows to differ taken out: the id, the description, the text and pattern of schema_version, and `value` among the required members."""
    s = copy.deepcopy(schema)
    for key in ("$id", "description"):
        s.pop(key)
    s["properties"]["schema_version"].pop("description")
    s["properties"]["schema_version"].pop("pattern")
    s["required"] = [r for r in s["required"] if r != "value"]
    return s


class TheVersionDiffersOnlyWhereTheRulingSays(unittest.TestCase):
    def test_no_other_member_changed(self):  # A1606: every other member byte for byte
        self.assertEqual(json.dumps(normalised(V2), sort_keys=True), json.dumps(normalised(V3), sort_keys=True))

    def test_value_is_optional_in_v3_and_still_required_in_v2(self):
        self.assertIn("value", V2["required"])
        self.assertNotIn("value", V3["required"])
        self.assertEqual(json.dumps(V2["properties"]["value"], sort_keys=True), json.dumps(V3["properties"]["value"], sort_keys=True))

    def test_the_major_is_bumped_and_each_version_refuses_the_other(self):
        self.assertEqual(V3["properties"]["schema_version"]["pattern"], r"^3\.[0-9]+$")
        self.assertEqual(V2["properties"]["schema_version"]["pattern"], r"^2\.[0-9]+$")
        v2_packet = load_strict(FIXTURES / "valid" / "approval-packet.v2" / "without_delegation_or_signals.json")
        v3_packet = load_strict(FIXTURES / "valid" / "approval-packet.v3" / "without_delegation_or_signals.json")
        self.assertEqual(errs("v2", v2_packet), [])
        self.assertEqual(errs("v3", v3_packet), [])
        self.assertNotEqual(errs("v3", v2_packet), [])  # a version 2 packet is not valid as version 3
        self.assertNotEqual(errs("v2", v3_packet), [])

    def test_a_packet_with_no_value_is_valid_in_v3_and_not_in_v2(self):  # a write that moves no money shows no invented zero amount
        packet = load_strict(FIXTURES / "valid" / "approval-packet.v3" / "non_monetary_without_value.json")
        self.assertNotIn("value", packet)
        self.assertEqual(errs("v3", packet), [])
        v2 = dict(packet, schema_version="2.0")
        self.assertNotEqual(errs("v2", v2), [])

    def test_a_value_that_is_present_is_still_checked(self):  # optional is not unchecked: a value with no derivation is refused
        bad = load_strict(FIXTURES / "invalid" / "approval-packet.v3" / "value_without_derivation.json")
        self.assertIn("value", bad)
        self.assertNotEqual(errs("v3", bad), [])


if __name__ == "__main__":
    unittest.main()
