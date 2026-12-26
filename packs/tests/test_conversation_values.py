"""PCK-08 (REQ-AMB-005, AGENT-16, INV-14): the pack gives the words a typed answer to "which one?" may hold beside the part that chooses, and the form of a payment's reference."""

import json
import unittest
from pathlib import Path

PACK = json.loads((Path(__file__).resolve().parents[1] / "fintech_v1.json").read_text(encoding="utf-8"))
ENGLISH = ["the", "one", "that", "ending", "ends", "end", "in", "with", "for", "to", "at", "account", "transfer", "payment", "recipient", "please"]


def asking(doc: object) -> list[dict[str, object]]:
    """Every member that asks a person to choose between options."""
    if isinstance(doc, dict):
        return ([doc] if "options_key" in doc else []) + [n for v in doc.values() for n in asking(v)]
    return [n for v in doc for n in asking(v)] if isinstance(doc, list) else []


class ConversationValues(unittest.TestCase):
    def test_every_question_with_options_says_which_words_choose_nothing(self) -> None:
        nodes = asking(PACK)
        self.assertGreaterEqual(len(nodes), 4)
        for node in nodes:
            words = node.get("answer_words", [])
            self.assertTrue(words)
            self.assertEqual(sorted(set(words)), sorted(words))
            self.assertEqual(words, ENGLISH, "one language only: English (A2262, A2271)")
            self.assertTrue(all(w.isalpha() and w == w.lower() for w in words), "a number or a name would hide what the person chose")

    def test_a_reference_has_a_form_and_a_bound(self) -> None:
        form = PACK.get("resource_kinds", {}).get("fin.transaction", {}).get("reference_format")
        self.assertIsNotNone(form)
        self.assertTrue(form["prefix"].isalpha() and 0 < form["min_digits"] <= form["max_digits"])

    def test_an_option_shows_the_account_a_payment_went_to_and_has_words_without_it(self) -> None:
        keys = [f["key"] for f in PACK["candidate_features"] if f.get("source_role") == "PARTY_CONTAINER_SUFFIX"]
        self.assertEqual(len(keys), 1)
        slot = "{attr:" + keys[0] + "}"
        for node in (n for n in asking(PACK) if "attribute_order" in n):
            self.assertIn(slot, node["display_template"])
            self.assertNotIn(slot, node["display_template_fallback"])
            self.assertIn(keys[0], [a["name"] for a in node["attribute_order"]])


if __name__ == "__main__":
    unittest.main()
