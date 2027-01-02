"""A2285 (AGENT-15; REQ-TRU-017, REQ-TRU-001, REQ-API-001; SoT v1.18 §39 'Fail closed'): enums.v5, with the core reason code of a write whose capability has no mode setting.

What is proved here, against the schemas and never against code:
- enums.v5 is enums.v4 with one word added at the end of CoreReasonCode and nothing else; enums.v1 to v4 are not edited;
- a Decision Record (minor 2.1 and 3.1) and a TRUST_REFUSED payload (minor 4.14, in v4, v5 and v6) may carry the word, and only as a word of the closed list;
- everything that was valid stays valid, at the version it was written with;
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
CODE = "CAPABILITY_MODE_NOT_SET"
CORE_REF = "https://contracts.noema.invalid/enums.v5.json#/$defs/CoreReasonCode"
PINNED = {
    "enums.v1.json": "e386e519961c9239d36cf43148d1a5a3c1192be5990af9243a087691663df03f",
    "enums.v2.json": "8fbd535839e794a80a84eeae456b33ea7b46dd1f257dd9ce4e38f1fa1c0f9c8b",
    "enums.v3.json": "2485bffdeef0c0d5fb51b8b8b7efc3b26324c965cb76133adce482d307f7e08d",
    "enums.v4.json": "cf4ac19b30d873749a2a1bcf6cee7edbbdfbbff8750cd6ddcf7b7ea7e40bf703",
}
RECORD_FIXTURES = {"v2": ("decision-record.v2", "2.1"), "v3": ("decision-record.v3", "3.1")}


def errs(schema, value, definition=None):
    return list(validator_for(schema, SCHEMAS, REGISTRY, definition).iter_errors(value))


def a_refusal(name):
    """The valid REJECT of decision-record.v2, at the major of the contract asked for: v3 is v2 with optional members, and has no REJECT fixture of its own."""
    doc = json.loads((CONTRACTS / "fixtures" / "valid" / "decision-record.v2" / "reject_prohibited.json").read_text(encoding="utf-8"))
    return dict(doc, schema_version=name[-1] + ".0")


class EnumsV5(unittest.TestCase):
    def setUp(self):
        self.assertIn("enums.v5.json", SCHEMAS, "there is no enums.v5 (A2285)")
        self.v4, self.v5 = SCHEMAS["enums.v4.json"]["$defs"], SCHEMAS["enums.v5.json"]["$defs"]

    def test_the_older_versions_are_not_edited(self):  # AGENT-15
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256((CONTRACTS / "schemas" / name).read_bytes()).hexdigest(), digest)

    def test_it_is_v4_and_one_reason_code(self):
        self.assertEqual(list(self.v5), list(self.v4))
        for name, definition in self.v4.items():
            with self.subTest(name):
                if name != "CoreReasonCode":
                    self.assertEqual(self.v5[name], definition)
        self.assertEqual(self.v5["CoreReasonCode"]["enum"], self.v4["CoreReasonCode"]["enum"] + [CODE])

    def test_the_description_says_which_mode_it_is_about(self):  # MODE_NOT_ENABLED is the deployment mode of a proposal (REQ-TRU-011)
        text = self.v5["CoreReasonCode"]["description"]
        for needle in ("A2285", CODE, "MODE_NOT_ENABLED"):
            self.assertIn(needle, text)

    def test_the_registry_holds_it(self):  # DEC-2026-10-16 money-and-value-lists §2.4
        self.assertEqual(drift.newest_enums_name(SCHEMAS), "enums.v8.json")  # TRU-14: v8 is v7 plus four codes (test_enums_v8.py); v7 is v6 plus two (test_enums_v7.py)  # A2315: v6 is v5 plus EVALUATION_FAILED (test_a2315_enums_v6.py)
        self.assertIn(f"`{CODE}`", (CONTRACTS / "state-registry.md").read_text(encoding="utf-8"))

    def test_the_older_lists_refuse_it(self):
        for v in ("v1", "v2", "v3", "v4"):
            self.assertNotEqual(errs(f"enums.{v}", CODE, "CoreReasonCode"), [], v)
        self.assertEqual(errs("enums.v5", CODE, "CoreReasonCode"), [])


class TheDecisionRecord(unittest.TestCase):
    def test_the_refusal_the_tests_start_from_is_valid(self):
        for name, _ in RECORD_FIXTURES.values():
            self.assertEqual(errs(name, a_refusal(name)), [])

    def test_a_refusal_may_state_it(self):
        for version, (name, minor) in RECORD_FIXTURES.items():
            with self.subTest(version):
                doc = dict(a_refusal(name), schema_version=minor, reason_codes=[CODE])
                self.assertEqual(errs(name, doc), [])
                self.assertIn(f"Minor {minor}", SCHEMAS[f"{name}.json"]["description"])

    def test_it_is_still_a_closed_list(self):
        for version, (name, minor) in RECORD_FIXTURES.items():
            for word in ("CAPABILITY_MODE_UNSET", "NO_CONFIG", "capability_mode_not_set", "the capability has no mode setting", ""):
                with self.subTest(version=version, word=word):
                    self.assertNotEqual(errs(name, dict(a_refusal(name), schema_version=minor, reason_codes=[word])), [])

    def test_only_the_reason_codes_read_the_new_list(self):  # nothing else of the record changes
        for name, _ in RECORD_FIXTURES.values():
            text = json.dumps(SCHEMAS[f"{name}.json"])
            self.assertEqual(text.count("enums.v5.json"), 1)
            self.assertIn(CORE_REF, text)


class TheRefusalEvent(unittest.TestCase):
    VERSIONS = ("v4", "v5", "v6")

    def test_the_payload_may_state_it_at_minor_4_14(self):
        doc = {"decision_id": "dec_01SYNTH0001", "reason_codes": [CODE]}
        for v in self.VERSIONS:
            with self.subTest(v):
                self.assertEqual(errs(f"record-event.{v}", doc, "TrustRefusedPayload"), [])
                self.assertIn("Minor 4.14", SCHEMAS[f"record-event.{v}.json"]["description"])
        table = json.loads((CONTRACTS / "record-event-versions.json").read_text(encoding="utf-8"))["versions"]
        self.assertEqual({k: v for k, v in table["TRUST_REFUSED"].items() if k != "also_written_as"}, {"schema_version": "4.14", "payload": "TrustRefusedPayload"})  # also_written_as: the 4.15 forms (A2156)
        self.assertEqual(drift.PAYLOAD_MINOR["TrustRefusedPayload"], "4.14")


class AnAgent(unittest.TestCase):
    def test_no_class_names_it_so_the_generic_one_is_shown(self):  # A1717, OD-P-230: the class of a new code is a ruling of its own
        defs = SCHEMAS["errors.v5.json"]["$defs"]
        named = {c for k, d in defs.items() if k.startswith("AgentReasonClassCodes") for c in d["enum"]}
        self.assertNotIn(CODE, named)
        self.assertEqual(defs["AgentReasonClassForUnmappedCode"]["enum"], ["UNDETERMINED"])


class TheNote(unittest.TestCase):
    def test_the_inventory_says_who_migrates(self):  # AGENT-15
        text = (CONTRACTS / "INVENTORY.md").read_text(encoding="utf-8")
        self.assertIn("`enums.v5.json`", text)
        self.assertIn("**Migration note (AGENT-15), the reason of a capability with no mode setting (A2285", text)


if __name__ == "__main__":
    unittest.main()
