"""A1393 (GW1): the fin write nodes get their subject by candidate search, with the investigate node's own disambiguation. Run: python -m unittest discover -s packs/tests

Proves REQ-AMB-002, REQ-AMB-003, REQ-INT-005 and INV-14 for the three write nodes. SYNTHETIC. Red first: these fail until the nodes declare the search, the slots it reads and the one disambiguation.
"""
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
PACK = json.loads((ROOT / "packs" / "fintech_v1.json").read_text(encoding="utf-8"))
NODES = {n["node_id"]: n for n in PACK["intent_nodes"]}
INVESTIGATE = NODES["fin.payments.exception.investigate"]
WRITES = [n for n in PACK["intent_nodes"] if n.get("action_graph") and n["node_id"] != INVESTIGATE["node_id"] and n.get("write_when") == "subject_resource != null"]
SEARCH_SLOTS = ("subject_resource", "amount", "counterparty", "when")


def slot(node, name):
    return next((s for s in node["slots"] if s["name"] == name), None)


class FinWriteNodesSearch(unittest.TestCase):
    def test_there_are_three_write_nodes(self):
        self.assertEqual(len(WRITES), 3)

    def test_each_write_node_searches_candidates_for_its_subject(self):
        for n in WRITES:
            self.assertEqual(slot(n, "subject_resource").get("resolution"), "candidate_search", n["node_id"])

    def test_each_write_node_has_the_disambiguation_of_the_investigate_node_exactly(self):
        for n in WRITES:
            self.assertEqual(n.get("disambiguation"), INVESTIGATE["disambiguation"], n["node_id"])

    def test_each_write_node_reads_the_amount_party_and_time_the_search_needs_as_the_investigate_node_declares_them(self):
        for n in WRITES:
            for name in SEARCH_SLOTS:
                self.assertEqual(slot(n, name), slot(INVESTIGATE, name), (n["node_id"], name))

    def test_no_write_node_asks_for_what_only_the_investigate_node_needs(self):
        for n in WRITES:
            self.assertEqual({s["name"] for s in n["slots"]}, set(SEARCH_SLOTS), n["node_id"])


if __name__ == "__main__":
    unittest.main()
