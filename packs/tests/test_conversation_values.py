"""PCK-08 (REQ-AMB-005, AGENT-16, INV-14): the pack gives the words a typed answer to "which one?" may hold beside the part that chooses, and the form of a payment's reference."""

import json
import unittest
from pathlib import Path

PACK = json.loads((Path(__file__).resolve().parents[1] / "fintech_v1.json").read_text(encoding="utf-8"))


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
            self.assertTrue(all(w.isalpha() and w == w.lower() for w in words), "a number or a name would hide what the person chose")

    def test_a_reference_has_a_form_and_a_bound(self) -> None:
        form = PACK.get("resource_kinds", {}).get("fin.transaction", {}).get("reference_format")
        self.assertIsNotNone(form)
        self.assertTrue(form["prefix"].isalpha() and 0 < form["min_digits"] <= form["max_digits"])


if __name__ == "__main__":
    unittest.main()
