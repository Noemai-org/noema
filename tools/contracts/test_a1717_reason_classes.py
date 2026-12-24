"""BEN-39 P1a, ruling A1717 (DEC-2026-12-22-rulings-a1717-a1723 section 1; OD-P-230; PERD §40.1 'Never shown'): the agent's reason classes are a closed set.

What is proved here, against errors.v5.json and enums.v4.json only, never against code:
- AgentReasonClass is exactly the nine classes A1717 names, in that order; no tenth class (A1734: NOT_AUTHORIZED reads NOT_PERMITTED);
- there is one AgentReasonClassCodes* list per class and no other, so the map never names a value that is not a class;
- every CoreReasonCode (enums.v4) and every ErrorCode (errors.v5) is in exactly one list, counted with repeats, and every listed name is a code;
- a code the lists do not name maps to one generic class, named in the contract (AgentReasonClassForUnmappedCode), never to itself;
- the agent's error body refuses every value that is not a class: each code, a lower-case class, an empty string and an invented class (fixture
  invalid/errors.v5/AgentErrorEnvelope__rejects_a_non_class_value.json).
SYNTHETIC values only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
FIXTURES = ROOT / "contracts" / "fixtures"

# A1717: the nine names the Founder approves by merging DEC-2026-12-22-rulings-a1717-a1723.
CLASSES = ["CREDENTIALS_REFUSED", "REQUEST_REFUSED", "NOT_AVAILABLE", "NOT_PERMITTED", "STATE_DOES_NOT_ALLOW", "UNDETERMINED", "NOT_EXECUTED", "OUTCOME_UNCONFIRMED", "TRY_LATER"]
LIST_PREFIX = "AgentReasonClassCodes"
OK = {"error": {"reason_class": "NOT_PERMITTED", "message": "This action is not permitted.", "correlation_id": "corr_01JSYNTHETIC0000000000000"}}


def camel(name):
    return "".join(w.capitalize() for w in name.split("_"))


def errs(value):
    return list(validator_for("errors.v5", SCHEMAS, REGISTRY, "AgentErrorEnvelope").iter_errors(value))


class A1717ClosedClassSet(unittest.TestCase):
    def setUp(self):
        self.v5 = SCHEMAS["errors.v5.json"]["$defs"]
        self.core = SCHEMAS["enums.v4.json"]["$defs"]["CoreReasonCode"]["enum"]
        self.codes = set(self.v5["ErrorCode"]["enum"]) | set(self.core)

    def test_the_class_enum_is_exactly_the_nine(self):  # A1717: a closed enumeration; A1734: no tenth class
        self.assertEqual(self.v5["AgentReasonClass"]["enum"], CLASSES)
        self.assertEqual(self.v5["AgentReasonClass"]["type"], "string")

    def test_one_code_list_per_class_and_no_other(self):  # A1717: the map never names a non-class value
        lists = sorted(k for k in self.v5 if k.startswith(LIST_PREFIX))
        self.assertEqual(lists, sorted(LIST_PREFIX + camel(c) for c in CLASSES))

    def test_every_code_is_mapped_exactly_once(self):  # A1717: every CoreReasonCode maps to exactly one class
        count = {}
        for c in CLASSES:
            for code in self.v5[LIST_PREFIX + camel(c)]["enum"]:
                count.setdefault(code, []).append(c)
        for code in sorted(self.core):
            with self.subTest(core_reason_code=code):
                self.assertEqual(len(count.get(code, [])), 1, f"{code} is mapped to {count.get(code, [])}")
        for code in sorted(self.codes):
            with self.subTest(code=code):
                self.assertEqual(len(count.get(code, [])), 1, f"{code} is mapped to {count.get(code, [])}")
        self.assertEqual(set(count) - self.codes, set(), "a list names a value that is not a code")

    def test_an_unmapped_code_maps_to_one_generic_class_never_to_itself(self):  # A1717: an unmapped code maps to a generic class
        self.assertTrue("AgentReasonClassForUnmappedCode" in self.v5, "errors.v5 names no generic class for an unmapped code")
        generic = self.v5["AgentReasonClassForUnmappedCode"]["enum"]
        self.assertEqual(len(generic), 1)
        self.assertIn(generic[0], CLASSES)
        self.assertEqual(generic, ["UNDETERMINED"])  # the class whose meaning is 'Noema could not decide safely' (contracts/README.md, errors.v5)
        self.assertNotIn(generic[0], self.codes)  # a class is never a code, so an unmapped code never reads as itself

    def test_a_reply_carrying_a_non_class_value_is_refused(self):  # A1717: a test fails if a reply carries a non-class value
        self.assertEqual(errs(OK), [])
        for value in sorted(self.codes - set(CLASSES)) + ["not_permitted", "", "GENERIC", "UNDETERMINED "]:
            with self.subTest(reason_class=value):
                bad = {"error": dict(OK["error"], reason_class=value)}
                self.assertNotEqual(errs(bad), [], f"{value!r} was accepted as a class")
        self.assertEqual(set(self.codes) & set(CLASSES), set(), "a code that is also a class name would let a code through as a class")

    def test_the_non_class_fixture_is_in_the_contract_fixtures(self):  # A1717: the invalid fixture pins the refusal for every consumer
        folder = FIXTURES / "invalid" / "errors.v5"
        expectations = json.loads((folder / "expectations.json").read_text())
        self.assertEqual(expectations.get("AgentErrorEnvelope__rejects_a_non_class_value.json"), "enum")
        fixture = folder / "AgentErrorEnvelope__rejects_a_non_class_value.json"
        self.assertTrue(fixture.exists())
        self.assertNotEqual(errs(json.loads(fixture.read_text())), [])


if __name__ == "__main__":
    unittest.main()
