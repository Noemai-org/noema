"""BEN-39, A2250 (case 35 of run 51774892399): every GW1 binding target's `params` names only slots of the capability's intent node, and never the
subject slot. The target fills the subject, and the core's builder refuses any other parameter (UNKNOWN_PARAM, so INTENT_INVALID). The pack is read
as data, and no slot name is written here (INV-14). `changed_params` is case 16's payload: the same slots with another value (see its test). SYNTHETIC."""
import json
import unittest
from decimal import Decimal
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

    def test_every_targets_changed_params_are_its_own_slots_with_another_value(self) -> None:
        # Case 16 (hostile run 51994399142): as_a_new_proposal sends changed_params under a new request_id and expects a decision, and same_request_id
        # sends them under the first's request_id and expects REQUEST_ID_REUSED. Both need a payload the builder admits: the same slots as params,
        # with at least one value changed. The bindings' changed_params named a slot of an earlier pack, which the gate rejects.
        pack = json.loads((REPO / "packs" / "fintech_v1.json").read_text(encoding="utf-8"))
        for binding in sorted((HERE / "gw1").glob("*binding.json")):
            targets = json.loads(binding.read_text(encoding="utf-8"))["targets"]
            for name, target in sorted(targets.items()):
                with self.subTest(f"{binding.name} target {name}"):
                    node = _node_of(pack, target["capability_id"])
                    self.assertLessEqual(set(target["changed_params"]), {s["name"] for s in node["slots"]} - {node.get("subject_slot")})
                    if target["params"]:  # a target that sends no parameter (A2250) changes its payload by sending one
                        self.assertEqual(set(target["changed_params"]), set(target["params"]))
                    self.assertNotEqual(target["changed_params"], target["params"])

    def test_every_target_names_its_own_record_by_terms_no_other_record_of_its_principal_shares(self) -> None:
        # A2277 (case 35, run 51994399142): Trust's own ranking re-checks the record an agent names (A1297), and the window alone cannot reach the
        # pack's floor. So each target sends the node's amount and counterparty, and they must be its record's own, with no other record of the same
        # principal within the pack's amount tolerance or under a payee sharing a word with it; otherwise Trust cannot single it out and escalates.
        pack = json.loads((REPO / "packs" / "fintech_v1.json").read_text(encoding="utf-8"))
        world = json.loads((HERE / "gw1" / "c35_world.json").read_text(encoding="utf-8"))
        units = {u["code"] for u in pack["units"]}
        ratio = next(Decimal(f["tolerance_ratio"]) for f in pack["understanding"]["ranking"]["features"] if f["kind"] == "tolerance")
        payee = {b["beneficiary_id"]: b["name"] for b in world["beneficiaries"]}
        txs = {t["ref"]: t for t in world["transactions"]}
        checked = set()
        for binding in sorted((HERE / "gw1").glob("*binding.json")):
            for name, target in sorted(json.loads(binding.read_text(encoding="utf-8"))["targets"].items()):
                if target["target_ref"] not in txs:  # a record this world does not hold (case 35's target b): no Trust here ranks it
                    continue
                checked.add(f"{binding.name}:{name}")
                with self.subTest(f"{binding.name} target {name}"):
                    node = _node_of(pack, target["capability_id"])
                    amounts = [s["name"] for s in node["slots"] if s["type"] == "Quantity"]
                    parties = [s["name"] for s in node["slots"] if s["type"] == "Party"]
                    self.assertEqual((len(amounts), len(parties)), (1, 1))
                    own = txs[target["target_ref"]]
                    self.assertLessEqual({amounts[0], parties[0]}, set(target["params"]), "the target sends the node's amount and counterparty")
                    minor, _, unit = str(target["params"][amounts[0]]).partition(" ")
                    self.assertIn(unit, units)
                    self.assertEqual((int(minor), unit), (own["amount_minor"], own["currency"]))
                    self.assertEqual(target["params"][parties[0]], payee[own["beneficiary"]])
                    words = set(payee[own["beneficiary"]].lower().split())
                    for other in txs.values():
                        if other is own or other["owner"] != own["owner"] or other["tenant_id"] != own["tenant_id"]:
                            continue
                        self.assertGreater(abs(Decimal(other["amount_minor"]) - own["amount_minor"]), ratio * own["amount_minor"], other["ref"])
                        self.assertFalse(words & set(payee[other["beneficiary"]].lower().split()), other["ref"])
        self.assertLessEqual({"binding.json:a", "hostile_binding.json:a", "hostile_binding.json:b"}, checked)


if __name__ == "__main__":
    unittest.main()
