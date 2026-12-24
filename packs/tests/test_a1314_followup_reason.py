"""A1314 (PERD 27.2, A916): the follow-up nodes of the escalation graph carry the case's reason code as create does, byte for byte, and their input schemas accept it as an optional string. SYNTHETIC."""
import json
import pathlib
import unittest

PACKS = pathlib.Path(__file__).resolve().parents[1]
GRAPH = json.loads((PACKS / "fintech/graph/g2_escalate.json").read_text())
NODES = {n["node_id"]: n for n in GRAPH["nodes"]}
FOLLOW_UPS = ("record_investigation_evidence", "route_to_internal_owner")


def reason_param(node):
    found = [p for p in node["params"] if p["name"] == "reason_code"]
    return found[0] if len(found) == 1 else None


class FollowUpReasonCode(unittest.TestCase):
    def test_the_follow_up_nodes_carry_the_creates_reason_map(self):
        create = reason_param(NODES["create_escalation_case"])
        self.assertIsNotNone(create)
        for node_id in FOLLOW_UPS:
            self.assertEqual(reason_param(NODES[node_id]), create, node_id)

    def test_the_schemas_accept_it_optionally_as_creates_does(self):
        create = json.loads((PACKS / "schemas/fin/create_escalation_case.v1.json").read_text())["properties"]["reason_code"]
        for node_id in FOLLOW_UPS:
            schema = json.loads((PACKS / f"schemas/fin/{node_id}.v1.json").read_text())
            prop = schema["properties"]["reason_code"]
            self.assertEqual({k: prop[k] for k in ("type", "minLength", "maxLength")}, {k: create[k] for k in ("type", "minLength", "maxLength")})
            self.assertNotIn("reason_code", schema["required"])
            self.assertIs(schema["additionalProperties"], False)


if __name__ == "__main__":
    unittest.main()
