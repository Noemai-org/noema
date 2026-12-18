"""A1008, A916, REQ-CAP-006, REQ-EXE-001: the key's subject of a governed write is the step parameter its descriptor's slot_key names, so the node
that makes the step carries that parameter (run 30: a plan refused 'the key's subject', no dispatch)."""
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PACKS = ["packs/fintech_v1.json", "packs/acct_v1.json"]


def _load(rel):
    return json.loads((ROOT / rel).read_text())


class GovernedSubjectTest(unittest.TestCase):
    def test_every_governed_step_carries_its_subject_parameter(self):
        seen = 0
        for rel in PACKS:
            pack = _load(rel)
            governed = {c["capability_id"]: c for c in pack["capabilities"] if c.get("governed_write")}
            for gf in pack.get("action_graph_files", []):
                graph = _load("packs/" + gf)
                for node in graph["nodes"]:
                    cap = governed.get(node.get("capability_id"))
                    if cap is None:
                        continue
                    seen += 1
                    subject = cap["governed_write"]["slot_key"]["subject"]
                    names = [p["name"] for p in node.get("params", [])]
                    self.assertIn(subject, names, f"{rel} {node['node_id']}: the step has no parameter {subject!r}")
        self.assertGreaterEqual(seen, 4)

    def test_every_intent_node_that_writes_names_its_subject_slot(self):
        """A783, A785, A1260: the verification reads the intent's resolved subject from the slot the node names as `subject_slot`; with none, the subject binding is refused (run 32)."""
        seen = 0
        for rel in PACKS:
            pack = _load(rel)
            for node in pack["intent_nodes"]:
                if not node.get("action_graph"):
                    continue
                seen += 1
                slot = node.get("subject_slot")
                self.assertTrue(slot, f"{rel} {node['node_id']}: no subject_slot")
                kinds = {s["name"]: s["type"] for s in node["slots"]}
                self.assertEqual(kinds.get(slot), "Resource", f"{rel} {node['node_id']}: subject_slot is not a Resource slot")
        self.assertGreaterEqual(seen, 4)


if __name__ == "__main__":
    unittest.main()
