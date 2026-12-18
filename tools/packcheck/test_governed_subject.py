"""A1008, A916, REQ-CAP-006, REQ-EXE-001: the key's subject of a governed write is the step parameter its descriptor's slot_key names, so the node
that makes the step carries that parameter and the capability's input schema lists it (run 30: a plan refused 'the key's subject', no dispatch)."""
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
                    schema = _load("packs/" + cap["input_schema"].replace("schemas/", "schemas/", 1))
                    self.assertIn(subject, schema["properties"], f"{rel} {cap['capability_id']}: the input schema lacks {subject!r}")
                    self.assertIn(subject, cap["adapter_binding"]["param_map"], f"{rel} {cap['capability_id']}: the param map lacks {subject!r}")
        self.assertGreaterEqual(seen, 4)


if __name__ == "__main__":
    unittest.main()
