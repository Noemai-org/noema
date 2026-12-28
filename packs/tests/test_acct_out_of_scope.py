"""A1184: the acct pack has a node for what it does not cover, so a request outside it is not forced into the one it has (SoT §15.3; INV-14: pack data)."""
import json
import unittest
from pathlib import Path

PACK = json.loads((Path(__file__).resolve().parents[1] / "acct_v1.json").read_text(encoding="utf-8"))


class OutOfScope(unittest.TestCase):
    def test_there_is_one_node_that_asks_for_nothing_and_leads_to_no_action(self) -> None:
        nodes = [n for n in PACK["intent_nodes"] if n["node_id"] == "acct.meta.out_of_scope"]
        self.assertEqual(len(nodes), 1)
        node = nodes[0]
        self.assertEqual((node["slots"], node["outcome_definitions"], node["trust_profile"]), ([], [], None))
        self.assertTrue(node["examples"] and all(e.startswith("SYNTHETIC: ") for e in node["examples"]))


if __name__ == "__main__":
    unittest.main()
