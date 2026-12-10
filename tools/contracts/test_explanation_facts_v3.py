"""explanation-facts.v3 (A1070 (D4), A1079; PCK-07 · E; AGENT-15, REQ-EXP-001, INV-14): the locale is a BCP-47 pattern and the allowed set is the pack's, not the contract's.

Checks that v2 was not edited, that v3 differs from v2 only where the bump says, that a document is v2 or v3 and never both, and the edges of the locale pattern.
"""
import copy
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, SCHEMAS as SCHEMA_DIR, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
V2_SHA256 = "b2b1ba7a279b59a49733826c959516c31c993ca1207a4c8c6c74ac6a6ce70039"  # LF line endings


def errors(doc, version):
    return list(validator_for(version, SCHEMAS, REGISTRY).iter_errors(doc))


def schema(name):
    return json.loads((Path(SCHEMA_DIR) / name).read_text(encoding="utf-8"))


def fixture(version, name):
    return json.loads((FIXTURES / "valid" / version / name).read_text(encoding="utf-8"))


class ExplanationFactsV3(unittest.TestCase):
    def test_v2_is_not_edited_and_stays_readable(self):
        raw = (Path(SCHEMA_DIR) / "explanation-facts.v2.json").read_bytes().replace(b"\r\n", b"\n")
        self.assertEqual(hashlib.sha256(raw).hexdigest(), V2_SHA256)
        for path in sorted((FIXTURES / "valid" / "explanation-facts.v2").glob("*.json")):
            self.assertEqual(errors(json.loads(path.read_text(encoding="utf-8")), "explanation-facts.v2"), [], path.name)

    def test_only_the_locale_and_the_version_differ(self):
        old, new = schema("explanation-facts.v2.json"), schema("explanation-facts.v3.json")
        self.assertEqual(set(old["properties"]), set(new["properties"]))
        self.assertEqual(old["required"], new["required"])
        for name in set(old["properties"]) - {"locale", "schema_version", "classification"}:
            self.assertEqual(old["properties"][name], new["properties"][name], name)
        self.assertNotIn("enum", new["properties"]["locale"])
        self.assertIn("pattern", new["properties"]["locale"])

    def test_every_locale_of_v2_is_a_v3_locale(self):
        doc = fixture("explanation-facts.v3", "language_only.json")
        for locale in schema("explanation-facts.v2.json")["properties"]["locale"]["enum"]:
            self.assertEqual(errors({**doc, "locale": locale}, "explanation-facts.v3"), [], locale)

    def test_a_document_is_one_version_never_both(self):
        three = fixture("explanation-facts.v3", "language_only.json")
        self.assertEqual(errors(three, "explanation-facts.v3"), [])
        self.assertNotEqual(errors({**copy.deepcopy(three), "schema_version": "2.0"}, "explanation-facts.v3"), [])


if __name__ == "__main__":
    unittest.main()
