"""packcheck against a pack's explanation vocabulary (A1151; REQ-EXP-002, REQ-TST-006; INV-14, AGENT-04). SYNTHETIC.

`<pack folder>/explanation/vocabulary.json` (schema `packs/schemas/explanation_vocabulary.v2.json`) names the pack's explanation fact kinds and its identifier-suffix word per locale. packcheck holds it
to the closed schema and to the pack: its pack id, one fact kind per place the explainer fills, a unit the pack declares, locales the pack has, a word for every locale that has templates, and a fact
kind for every `{fact:...}` slot those templates use.
"""
import copy
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
SCHEMA = ROOT / "packs/schemas/explanation_vocabulary.v2.json"

PACK = {"pack_id": "zz", "understanding": {"locales": [{"code": "en-NG"}, {"code": "yo"}]}, "units": [{"code": "XTS"}]}
KINDS = [("order.total", "subject.amount"), ("order.holder", "subject.identifier_suffix"), ("order.placed", "subject.time")]


def good() -> dict:
    kinds = [{"id": i, "grouping": g} for i, g in KINDS]
    kinds[0]["unit_ref"] = "XTS"
    return {"schema_version": "2.0", "pack_id": "zz", "label": "SYNTHETIC", "fact_kinds": kinds, "identifier_suffix_word": {"en-NG": "ending"}}


def problems(doc: dict, pack: dict = PACK, templates: dict | None = None) -> list:
    return checks.check_explanation_vocabulary(doc, pack, {"en-NG": {"a": "{fact:order.total} {fact:order.holder}"}} if templates is None else templates)


class TheVocabularyIsHeldToItsSchemaAndItsPack(unittest.TestCase):
    def test_a_good_vocabulary_has_no_problem(self):
        self.assertEqual(problems(good()), [])

    def test_every_departure_is_refused(self):
        def edit(f):
            d = copy.deepcopy(good())
            f(d)
            return d

        cases = {
            "an unknown member": edit(lambda d: d.update(note="x")),
            "an unknown member of a kind": edit(lambda d: d["fact_kinds"][0].update(label="x")),
            "another pack's": edit(lambda d: d.update(pack_id="yy")),
            "a grouping twice": edit(lambda d: d["fact_kinds"][1].update(grouping="subject.time")),
            "one id twice": edit(lambda d: d["fact_kinds"][1].update(id="order_total")),
            "a place missing": edit(lambda d: d["fact_kinds"].pop()),
            "a fact about a work item (A2307)": edit(lambda d: d["fact_kinds"].append({"id": "ticket.ref", "grouping": "case.reference"})),
            "version 1": edit(lambda d: d.update(schema_version="1.0")),
            "an amount with no unit": edit(lambda d: d["fact_kinds"][0].pop("unit_ref")),
            "a unit the pack lacks": edit(lambda d: d["fact_kinds"][0].update(unit_ref="ZZZ")),
            "a unit on another kind": edit(lambda d: d["fact_kinds"][1].update(unit_ref="XTS")),
            "a word with a figure": edit(lambda d: d.update(identifier_suffix_word={"en-NG": "ending 12"})),
            "a locale the pack lacks": edit(lambda d: d["identifier_suffix_word"].update(fr="fin")),
            "no word for a locale with templates": edit(lambda d: d.update(identifier_suffix_word={"yo": "x"})),
        }
        for name, doc in cases.items():
            with self.subTest(name):
                self.assertNotEqual(problems(doc), [])

    def test_a_template_slot_no_fact_kind_fills_is_refused(self):
        self.assertNotEqual(problems(good(), templates={"en-NG": {"a": "{fact:order.weight}"}}), [])

    def test_a_pack_with_no_amount_needs_no_unit(self):
        d = good()
        del d["fact_kinds"][0]
        self.assertEqual(problems(d, {"pack_id": "zz", "understanding": PACK["understanding"]}, {}), [])


class TheContractIsClosedAndNeutral(unittest.TestCase):
    def test_every_object_with_named_members_is_closed(self):
        def walk(node):
            if isinstance(node, dict):
                if "properties" in node and node.get("type") == "object":
                    self.assertIs(node.get("additionalProperties"), False, sorted(node["properties"]))
                for v in node.values():
                    walk(v)
            elif isinstance(node, list):
                for v in node:
                    walk(v)

        walk(json.loads(SCHEMA.read_text(encoding="utf-8")))

    def test_the_schema_names_no_pack_and_no_domain_thing(self):
        """INV-14: the contract is core. Every pack id of the tree and the domain nouns of those packs stay out of it."""
        text = SCHEMA.read_text(encoding="utf-8").replace("so version 1's three `case.*` places are gone", "").lower()  # the migration note names what version 1 had
        ids = {json.loads(p.read_text(encoding="utf-8"))["pack_id"] for p in (ROOT / "packs").glob("*_v*.json")}
        for word in [*(f"{i}\\." for i in ids), "payment", "transaction", "account", "ledger", "currency", "customer", "naira", "ngn", "contact", "case"]:
            self.assertIsNone(re.search(rf"\b{word}", text), word)

    def test_the_manifest_can_list_it(self):
        # A1210: the vocabulary is pinned from manifest version 3; v2 is kept as main has it.
        manifest = json.loads((ROOT / "packs/schemas/manifest.v3.json").read_text(encoding="utf-8"))
        self.assertIn("explanation_vocabulary", manifest["properties"]["files"]["items"]["properties"]["kind"]["enum"])


if __name__ == "__main__":
    unittest.main()
