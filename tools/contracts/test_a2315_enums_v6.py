"""A2315 (AGENT-15; REQ-TRU-010, REQ-TRU-001, REQ-API-001; OD-P-326): enums.v6, with the core reason code of an evaluation that failed.

What is proved here, against the schemas and never against code:
- enums.v6 is enums.v5 with one word added at the end of CoreReasonCode and nothing else; enums.v1 to v5 are not edited (the ruling is not an edit in place, AGENT-15);
- decision-record.v4 (minor 4.0 and 4.1) may carry the word, and only as a word of the closed list; decision-record.v2 and v3 are not edited (AGENT-15, ruling of 28 Dec 2026) and refuse it;
- the older lists refuse it, and no Record event payload reads the new list: a failed evaluation applies no rule, so nothing writes POLICY_EVALUATED for it;
- an agent is shown the one generic class for it (A1717) until its class is decided, never the word;
- INVENTORY.md has the migration note.
SYNTHETIC values only (AGENT-25)."""
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import drift  # noqa: E402
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
CONTRACTS = ROOT / "contracts"
CODE = "EVALUATION_FAILED"
CORE_REF = "https://contracts.noema.invalid/enums.v6.json#/$defs/CoreReasonCode"
PINNED = {
    "enums.v1.json": "e386e519961c9239d36cf43148d1a5a3c1192be5990af9243a087691663df03f",
    "enums.v2.json": "8fbd535839e794a80a84eeae456b33ea7b46dd1f257dd9ce4e38f1fa1c0f9c8b",
    "enums.v3.json": "2485bffdeef0c0d5fb51b8b8b7efc3b26324c965cb76133adce482d307f7e08d",
    "enums.v4.json": "cf4ac19b30d873749a2a1bcf6cee7edbbdfbbff8750cd6ddcf7b7ea7e40bf703",
    "enums.v5.json": "34a084a01b92141b9ba06e5490a85c4cbb1f461fa92ab17e3b634b8ece5c7bb0",
}
RECORD_FIXTURES = {"v4": ("decision-record.v4", "4.1")}


def errs(schema, value, definition=None):
    return list(validator_for(schema, SCHEMAS, REGISTRY, definition).iter_errors(value))


def an_escalate(name):
    """The valid ESCALATE of decision-record.v4 with the one reason, at the major of the contract asked for."""
    doc = json.loads((CONTRACTS / "fixtures" / "valid" / "decision-record.v4" / "escalate_evaluation_failed.json").read_text(encoding="utf-8"))
    return dict(doc, schema_version=name[-1] + ".0")


class EnumsV6(unittest.TestCase):
    def setUp(self):
        self.assertIn("enums.v6.json", SCHEMAS, "there is no enums.v6 (A2315)")
        self.v5, self.v6 = SCHEMAS["enums.v5.json"]["$defs"], SCHEMAS["enums.v6.json"]["$defs"]

    def test_the_older_versions_are_not_edited(self):  # AGENT-15
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256((CONTRACTS / "schemas" / name).read_bytes()).hexdigest(), digest)

    def test_it_is_v5_and_one_reason_code(self):
        self.assertEqual(list(self.v6), list(self.v5))
        for name, definition in self.v5.items():
            with self.subTest(name):
                if name != "CoreReasonCode":
                    self.assertEqual(self.v6[name], definition)
        self.assertEqual(self.v6["CoreReasonCode"]["enum"], self.v5["CoreReasonCode"]["enum"] + [CODE])

    def test_the_description_names_the_ruling(self):
        text = self.v6["CoreReasonCode"]["description"]
        for needle in ("A2315", CODE):
            self.assertIn(needle, text)

    def test_the_registry_holds_it(self):  # DEC-2026-10-16 money-and-value-lists §2.4
        self.assertEqual(drift.newest_enums_name(SCHEMAS), "enums.v8.json")  # TRU-14: v8 is v7 plus four codes (test_enums_v8.py); v7 is v6 plus two (test_enums_v7.py)
        self.assertIn(f"`{CODE}`", (CONTRACTS / "state-registry.md").read_text(encoding="utf-8"))

    def test_the_older_lists_refuse_it(self):
        for v in ("v1", "v2", "v3", "v4", "v5"):
            self.assertNotEqual(errs(f"enums.{v}", CODE, "CoreReasonCode"), [], v)
        self.assertEqual(errs("enums.v6", CODE, "CoreReasonCode"), [])


class TheDecisionRecord(unittest.TestCase):
    def test_an_escalate_may_state_it(self):
        for version, (name, minor) in RECORD_FIXTURES.items():
            with self.subTest(version):
                self.assertEqual(errs(name, an_escalate(name)), [])
                self.assertEqual(errs(name, dict(an_escalate(name), schema_version=minor)), [])

    def test_it_is_still_a_closed_list(self):
        for version, (name, minor) in RECORD_FIXTURES.items():
            for word in ("EVALUATION_FAILURE", "evaluation_failed", "the evaluation failed", ""):
                with self.subTest(version=version, word=word):
                    self.assertNotEqual(errs(name, dict(an_escalate(name), schema_version=minor, reason_codes=[word])), [])

    def test_v4_reads_the_newest_lists_and_no_legacy_one(self):  # A1383: a new schema depends on no legacy version, and v6 holds every list of v1 to v5
        import re
        for name, _ in RECORD_FIXTURES.values():
            text = json.dumps(SCHEMAS[f"{name}.json"])
            self.assertIn(CORE_REF, text)
            self.assertEqual(sorted(set(re.findall(r"enums\.v[0-9]+\.json", text))), ["enums.v6.json"])

    def test_v2_and_v3_are_not_edited_and_refuse_the_word(self):  # AGENT-15: a merged version is never edited in place
        for name in ("decision-record.v2", "decision-record.v3"):
            with self.subTest(name):
                self.assertNotIn("enums.v6.json", json.dumps(SCHEMAS[f"{name}.json"]))
                self.assertNotEqual(errs(name, dict(an_escalate("decision-record.v4"), schema_version=name[-1] + ".1")), [])

    def test_v4_is_v3_with_the_major_and_the_list_changed(self):
        v3, v4 = SCHEMAS["decision-record.v3.json"], SCHEMAS["decision-record.v4.json"]
        self.assertEqual(list(v3["properties"]), list(v4["properties"]))
        self.assertEqual(v3["required"], v4["required"])
        self.assertEqual(errs("decision-record.v4", dict(an_escalate("decision-record.v4"), schema_version="3.1")) != [], True)

    def test_no_record_event_payload_reads_the_new_list(self):  # a failed evaluation applies no rule, so no POLICY_EVALUATED exists for it
        for v in ("v4", "v5", "v6"):
            with self.subTest(v):
                self.assertNotIn("enums.v6.json", json.dumps(SCHEMAS[f"record-event.{v}.json"]))


class AnAgent(unittest.TestCase):
    def test_no_class_names_it_so_the_generic_one_is_shown(self):  # A1717, OD-P-230: the class of a new code is a ruling of its own
        defs = SCHEMAS["errors.v5.json"]["$defs"]
        named = {c for k, d in defs.items() if k.startswith("AgentReasonClassCodes") for c in d["enum"]}
        self.assertNotIn(CODE, named)
        self.assertEqual(defs["AgentReasonClassForUnmappedCode"]["enum"], ["UNDETERMINED"])


class TheNote(unittest.TestCase):
    def test_the_inventory_says_who_migrates(self):  # AGENT-15
        text = (CONTRACTS / "INVENTORY.md").read_text(encoding="utf-8")
        self.assertIn("`enums.v6.json`", text)
        self.assertIn("**Migration note (AGENT-15), the reason of an evaluation that failed (A2315", text)


if __name__ == "__main__":
    unittest.main()
