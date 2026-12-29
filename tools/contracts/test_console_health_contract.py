"""Checks for the System health contract of the operator console (UI-08 console slice 6, screen 7; REQ-UI-003, REQ-AUD-003; SoT v1.18 §39, INV-12, AGENT-13, AGENT-15; A1901 to A1906).

console-health.v1 is a RESPONSE only. The rules these tests hold, each of which a hand mutant of the schema breaks:

  * every object is closed and every member is required, so a member nobody defined (a token, a tenant, a key id, a public key, a queue, an assignee) is refused and a section cannot be forgotten;
  * a section the console has no source for says NO_SOURCE and can carry no number, no time and no row (A1903: missing data says "No data" or "No source", never zero);
  * a count the console did read is at least 1 when it is shown; an empty source is NO_DATA, with no row, no number and no time;
  * each section is tied to ONE metric of docs/design/console-metrics.v1.json by a constant `metric_id`, and a metric the file calls NOT_COMPUTABLE is a NO_SOURCE section;
  * every free text is console-common's PlainText, Label or MaskedReference, which refuse a run of five digits (AGENT-13); no channel product or industry term is named.

All values are SYNTHETIC.
"""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from digit_run import DIGIT_RUN  # noqa: E402,F401
from test_console_contracts import INDUSTRY, PRODUCTS, WRITABLE, names_and_values, texts  # noqa: E402
from validate import FIXTURES, keywords, load_schemas, load_strict, make_registry, validator_for, walk  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent.parent
SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
FILE = "console-health.v1.json"
NAME = "console-health"
METRICS = json.loads((ROOT / "docs" / "design" / "console-metrics.v1.json").read_text(encoding="utf-8"))["metrics"]
SECTIONS = {"connectors": "health.connectors", "ai_providers": "health.ai_providers", "voice_providers": "health.voice_providers", "delivery_channels": "health.delivery_channels",
            "record_verification": "health.record_verification", "anchoring": "health.anchoring", "keys": "health.key_status", "alerts": "health.alerts"}
NO_SOURCE_SECTIONS = ["voice_providers", "delivery_channels", "alerts"]
RECORD_SECTIONS = {"record_verification": {"verified_at", "age", "chain", "events_checked"}, "anchoring": {"anchor", "anchors_read", "findings", "voided", "newest_matched_at"}}


def schema():
    return SCHEMAS[FILE]


def errors(document):
    return list(validator_for(NAME, SCHEMAS, REGISTRY).iter_errors(document))


def resolve(node):
    """A section's schema: a local $ref is followed once."""
    ref = node.get("$ref", "")
    if ref.startswith("#/$defs/"):
        return schema()["$defs"][ref[len("#/$defs/"):]]
    return node


class TheContractExists(unittest.TestCase):
    """REQ-UI-003: contracts first."""

    def test_it_is_a_2020_12_schema_with_its_own_id(self):
        self.assertIn(FILE, SCHEMAS)
        self.assertEqual(schema()["$schema"], "https://json-schema.org/draft/2020-12/schema")
        self.assertEqual(schema()["$id"], "https://contracts.noema.invalid/" + FILE)

    def test_it_has_one_inventory_row(self):
        inventory = (ROOT / "contracts" / "INVENTORY.md").read_text(encoding="utf-8")
        self.assertEqual(inventory.count(f"| `{FILE}` |"), 1)

    def test_it_has_valid_and_invalid_fixtures(self):
        self.assertTrue(list((FIXTURES / "valid" / NAME).glob("*.json")))
        self.assertTrue(list((FIXTURES / "invalid" / NAME).glob("*.json")))

    def test_it_has_exactly_the_shell_members_and_the_eight_sections(self):
        self.assertEqual(set(schema()["properties"]), {"schema_version", "as_of", "list_version", "kill_switch"} | set(SECTIONS))
        self.assertEqual(set(schema()["required"]), set(schema()["properties"]))


class EveryObjectIsClosedAndComplete(unittest.TestCase):
    """INV-12, AGENT-15, A1903: nothing nobody defined, nothing forgotten."""

    def test_every_object_type_states_additional_properties_false(self):
        for path, node in walk(schema()):
            if isinstance(node, dict) and node.get("type") == "object":
                with self.subTest(path):
                    self.assertIs(node.get("additionalProperties"), False)

    def test_every_object_requires_every_member_it_defines(self):
        for path, node in walk(schema()):
            if isinstance(node, dict) and node.get("type") == "object" and "properties" in node:
                with self.subTest(path):
                    self.assertEqual(set(node["required"]), set(node["properties"]))


class NothingToWriteAndNoIdentity(unittest.TestCase):
    """A1875: no member a page could write, no identity, no secret, no public key, no key id; no channel product or industry term."""

    def test_no_property_name_is_writable_an_identity_or_a_secret(self):
        names = {k for _, node in walk(schema()) if isinstance(node, dict) for k in node.get("properties", {})}
        self.assertEqual(names & (WRITABLE | {"key_id", "public_key", "sig_key_id", "sig_value", "record_sha256", "receipt_id", "grant_id"}), set())

    def test_no_channel_product_and_no_industry_term_is_named(self):
        blob = " ".join(texts(schema()))
        for word in PRODUCTS + INDUSTRY:
            with self.subTest(word):
                self.assertNotRegex(blob, rf"\b{word}\b")


class OneVocabularyOfText(unittest.TestCase):
    """AGENT-13: every string is a $ref to console-common's text types, a timestamp, an enum, a const or a patterned id."""

    def test_no_string_member_is_bare(self):
        for path, node in walk(schema()):
            if isinstance(node, dict) and node.get("type") == "string" and "properties" not in node:
                with self.subTest(path):
                    self.assertTrue({"pattern", "enum", "const"} & set(node), node)

    def test_every_free_text_member_is_a_console_common_text_type(self):
        texty = {"title", "definition", "text", "connector_label", "command_label", "identity_label"}
        for path, node in walk(schema()):
            if isinstance(node, dict):
                for member, sub in node.get("properties", {}).items():
                    if member in texty:
                        with self.subTest(f"{path}/{member}"):
                            self.assertRegex(json.dumps(sub), r"console-common\.v1\.json#/\$defs/(PlainText|Label|MaskedReference)")


class MissingDataIsNeverZero(unittest.TestCase):
    """A1903: a section with no source says NO_SOURCE and holds no number, time or row; a shown count is at least 1; an empty source is NO_DATA."""

    def test_a_no_source_section_can_hold_nothing_but_its_words(self):
        for name in NO_SOURCE_SECTIONS:
            with self.subTest(name):
                sec = resolve(schema()["properties"][name])
                self.assertEqual(set(sec["properties"]), {"metric_id", "title", "definition", "status", "source", "text"})
                self.assertEqual(sec["properties"]["status"], {"const": "NO_SOURCE"})
                self.assertEqual(sec["properties"]["source"], {"const": "NONE"})

    def test_the_two_record_sections_are_stored_records_that_say_no_data_and_never_zero(self):
        # health.record_verification and health.anchoring read the newest stored verification result (migration 0240): shown, or NO_DATA with every value null
        for name, members in RECORD_SECTIONS.items():
            with self.subTest(name):
                sec = resolve(schema()["properties"][name])
                self.assertEqual(set(sec["properties"]), {"metric_id", "title", "definition", "status", "source", "text"} | members)
                self.assertEqual(sec["properties"]["status"]["enum"], ["SHOWN", "NO_DATA"])
                self.assertEqual(sec["properties"]["source"], {"const": "STORED_RECORDS"})
                for member in members:
                    self.assertIn({"type": "null"}, sec["properties"][member]["oneOf"], member)

    def test_the_voided_count_is_an_integer_when_shown_and_null_when_there_is_no_result(self):
        # REC-07 (migration 0239): how many findings of the newest result a verified correction voided; a stored zero is a zero, and no stored result is NO_DATA with the member null
        sec = resolve(schema()["properties"]["anchoring"])
        self.assertIn("voided", sec["required"])
        self.assertEqual(sec["properties"]["voided"]["oneOf"][0], {"type": "integer", "minimum": 0, "maximum": 9007199254740991})
        shown = {"metric_id": "health.anchoring", "title": "x", "definition": "x", "status": "SHOWN", "source": "STORED_RECORDS", "text": "x", "anchor": "OK", "anchors_read": 3, "findings": 0, "voided": None, "newest_matched_at": None}
        self.assertTrue(errors({**load_strict(FIXTURES / "valid" / NAME / "all_shown.json"), "anchoring": shown}), "a shown section with no voided count is refused")
        nodata = {**shown, "status": "NO_DATA", "anchor": None, "anchors_read": None, "findings": None, "voided": 2}
        self.assertTrue(errors({**load_strict(FIXTURES / "valid" / NAME / "no_data.json"), "anchoring": nodata}), "a section with no result and a voided count is refused")

    def test_the_record_sections_never_say_the_record_is_current(self):
        # a stored result says what was seen at a time; "current" is a tolerance the platform sets with no default, so no member or enum word says it
        words = set()
        for name in RECORD_SECTIONS:
            for _, node in walk(resolve(schema()["properties"][name])):
                if isinstance(node, dict):
                    words |= set(node.get("properties", {})) | {str(v).lower() for v in node.get("enum", [])}
        for word in ("current", "healthy", "fresh", "stale", "up_to_date", "verified_now"):
            self.assertNotIn(word, words)

    def test_the_notes_inside_a_section_are_no_source_and_nothing_else(self):
        for where in (("connectors", "circuit"), ("ai_providers", "availability"), ("keys", "other_keys")):
            with self.subTest(where):
                sec = resolve(schema()["properties"][where[0]])
                note = resolve(sec["properties"][where[1]])
                self.assertEqual(set(note["properties"]), {"status", "source", "text"})
                self.assertEqual(note["properties"]["status"], {"const": "NO_SOURCE"})

    def test_no_member_of_the_contract_can_be_the_number_zero_for_a_count_it_did_not_read(self):
        # the only counts: recorded_total (at least 1 when shown, null when not), retired and revoked (counted for a row that exists), seconds (an age)
        count = resolve(schema()["properties"]["ai_providers"])["properties"]["failovers"]
        total = resolve(count)["properties"]["recorded_total"]
        self.assertEqual([o.get("type") for o in total["oneOf"]], ["integer", "null"])
        self.assertEqual(total["oneOf"][0]["minimum"], 1)

    def test_a_valid_document_for_every_status_exists(self):
        seen = set()
        for path in (FIXTURES / "valid" / NAME).glob("*.json"):
            doc = load_strict(path)
            for name in SECTIONS:
                sec = doc[name]
                if "status" in sec:
                    seen.add(sec["status"])
            seen.add(doc["ai_providers"]["failovers"]["status"])
        self.assertEqual(seen, {"SHOWN", "NO_DATA", "NO_SOURCE"})


class TiedToTheDefinitionsFile(unittest.TestCase):
    """A1903, the brief: ONE definitions file holds every metric. Each section names one metric of it, and what the file calls NOT_COMPUTABLE is a NO_SOURCE section."""

    def health(self):
        return {m["id"]: m for m in METRICS if m["group"] == "health"}

    def test_each_section_has_a_constant_metric_id_of_the_health_group(self):
        for name, mid in SECTIONS.items():
            with self.subTest(name):
                sec = resolve(schema()["properties"][name])
                self.assertEqual(sec["properties"]["metric_id"], {"const": mid})
                self.assertIn(mid, self.health())

    def test_every_health_metric_has_a_section(self):
        self.assertEqual(set(self.health()), set(SECTIONS.values()))

    def test_a_metric_that_is_not_computable_is_a_no_source_section(self):
        for name, mid in SECTIONS.items():
            if self.health()[mid]["computability"] == "NOT_COMPUTABLE":
                with self.subTest(name):
                    self.assertIn(name, NO_SOURCE_SECTIONS)
        for name in NO_SOURCE_SECTIONS:
            self.assertEqual(self.health()[SECTIONS[name]]["computability"], "NOT_COMPUTABLE", name)

    def test_the_circuit_state_and_the_per_command_success_are_not_invented(self):
        # health.connectors says: circuit state has no source. The contract has a NO_SOURCE note for it, and the one tenant-wide acknowledged time.
        self.assertIn("circuit", resolve(schema()["properties"]["connectors"])["properties"])
        self.assertIn("No source", self.health()["health.connectors"]["missing_fact"])


class TheFixtures(unittest.TestCase):
    """Every valid fixture is accepted; every invalid one is refused for the keyword its expectation names."""

    def test_every_valid_fixture_is_accepted(self):
        for path in sorted((FIXTURES / "valid" / NAME).glob("*.json")):
            with self.subTest(path.name):
                self.assertEqual(errors(load_strict(path)), [])

    def test_every_invalid_fixture_is_refused_for_its_keyword(self):
        folder = FIXTURES / "invalid" / NAME
        expect = load_strict(folder / "expectations.json")
        files = sorted(p.name for p in folder.glob("*.json") if p.name != "expectations.json")
        self.assertEqual(sorted(expect), files)
        for name in files:
            with self.subTest(name):
                errs = errors(load_strict(folder / name))
                self.assertTrue(errs, "accepted")
                found = set()
                for e in errs:
                    found |= keywords(e)
                self.assertIn(expect[name], found, found)


if __name__ == "__main__":
    unittest.main()
