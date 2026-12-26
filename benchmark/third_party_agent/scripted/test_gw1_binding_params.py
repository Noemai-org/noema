"""BEN-39, A2250 (case 35 of run 51774892399): every GW1 binding target's `params` names only slots of the capability's intent node, and never the
subject slot. The target fills the subject, and the core's builder refuses any other parameter (UNKNOWN_PARAM, so INTENT_INVALID). The pack is read
as data, and no slot name is written here (INV-14). `changed_params` is not checked: the cases that send it expect a refusal. SYNTHETIC."""
import json
import unittest
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[2]


def _node_of(pack: dict[str, Any], capability: str) -> dict[str, Any]:
    outcome = next(c["expected_outcome"] for c in pack["capabilities"] if c["capability_id"] == capability)
    nodes = [n for n in pack["intent_nodes"] if outcome in n.get("outcome_definitions", [])]
    if len(nodes) != 1:
        raise AssertionError(f"{capability}: {len(nodes)} nodes answer its outcome")
    node: dict[str, Any] = nodes[0]
    return node


class BindingParams(unittest.TestCase):
    def test_every_target_sends_only_slots_of_its_node_other_than_the_subject(self) -> None:
        pack = json.loads((REPO / "packs" / "fintech_v1.json").read_text(encoding="utf-8"))
        for binding in sorted((HERE / "gw1").glob("*binding.json")):
            targets = json.loads(binding.read_text(encoding="utf-8"))["targets"]
            for name, target in sorted(targets.items()):
                with self.subTest(f"{binding.name} target {name}"):
                    node = _node_of(pack, target["capability_id"])
                    allowed = {s["name"] for s in node["slots"]} - {node.get("subject_slot")}
                    self.assertLessEqual(set(target["params"]), allowed)
                    # A2277: a window names a TimeRef slot of the node, never one the params already fill
                    times = {s["name"] for s in node["slots"] if s["type"] == "TimeRef"}
                    self.assertLessEqual(set(target.get("window_params", {})), times - set(target["params"]))


if __name__ == "__main__":
    unittest.main()
