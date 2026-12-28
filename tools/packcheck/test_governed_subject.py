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

    def test_the_acct_write_binds_its_subject_from_the_step_and_names_no_subject_slot(self):
        """A783, A1260, INV-19 (run 33): a node's `subject_slot` makes the Interpreter ask the epoch port, which serves the one resource kind of the process's case list, so the acct node,
        whose kind has no case list, is refused at interpretation. Its outcome binding reads the subject from the step parameter its descriptor's slot_key names, as `request` allows."""
        pack = _load("packs/acct_v1.json")
        node = next(n for n in pack["intent_nodes"] if n.get("action_graph"))
        self.assertNotIn("subject_slot", node, "the acct node names a subject_slot")
        cap = next(c for c in pack["capabilities"] if c.get("governed_write"))
        binding = next(b for b in pack["outcome_bindings"] if b["capability_id"] == cap["capability_id"])
        want = "PLAN_PARAM:" + cap["governed_write"]["slot_key"]["subject"]
        self.assertEqual(binding["variables"][binding["subject_variable"]], want)

    def test_a1522_the_verbatim_subject_param_is_the_resolved_resource_reference_never_typed_text(self):
        """A1522 privacy condition: the param the binding discloses VERBATIM is filled from the node's Resource slot, resolved from what the principal holds, and from no fact or
        free-text slot; a value the customer typed reaches the step only through other params (here `value`, from a fact)."""
        pack = _load("packs/acct_v1.json")
        node = next(n for n in pack["intent_nodes"] if n.get("action_graph"))
        cap = next(c for c in pack["capabilities"] if c.get("governed_write"))
        binding = next(b for b in pack["outcome_bindings"] if b["capability_id"] == cap["capability_id"])
        param = binding["variables"][binding["subject_variable"]].split(":", 1)[1]
        self.assertEqual(binding["disclosure"].get(param), "VERBATIM")
        graph = _load("packs/" + next(f for f in pack["action_graph_files"] if (ROOT / "packs" / f).exists() and "g1_contact" in f))
        sources = [p for n in graph["nodes"] for p in n.get("params", []) if p["name"] == param]
        self.assertEqual(len(sources), 1)
        self.assertNotIn("fact", sources[0])
        slot = next(sl for sl in node["slots"] if sl["name"] == sources[0]["slot"])
        self.assertEqual(slot["type"], "Resource")
        self.assertEqual(slot["resolution"], "principal_held")
        self.assertTrue(slot["resource_kind"])
        for other in (p for n in graph["nodes"] for p in n.get("params", []) if p["name"] == "value"):
            self.assertIn("fact", other)


if __name__ == "__main__":
    unittest.main()
