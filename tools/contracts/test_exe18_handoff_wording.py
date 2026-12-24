"""EXE-18 (A1854, A1859, A1862, A1863, A1878, A1900; REQ-API-006; AGENT-15): `handoff.delivered` replaces `case.created`, and it names a target, not a case. SYNTHETIC only."""

import hashlib
import json
import unittest
from pathlib import Path

from tools.contracts.test_action_connector_contracts import SCHEMAS, errors, load

ROOT = Path(__file__).resolve().parents[2]
PINNED = {
    "integration-contract.v2.json": "f7b10be528b5aed5ccf3b9b05611114dce50449d998c76fedd7b582f5896e61d",
}
SERVICE_LEVEL = ("owner", "owner_queue", "queue", "priority", "category", "service_level", "clock", "deadline_at")


def current(node):
    """The schema part with its references on the current shared definitions: a new version may not point at a legacy one (A1383)."""
    return json.loads(json.dumps(node).replace("common.v1.json", "common.v3.json"))


class HandoffWording(unittest.TestCase):
    def test_the_old_versions_are_not_edited(self):  # AGENT-15
        for name, digest in PINNED.items():
            self.assertEqual(hashlib.sha256((ROOT / "contracts/schemas" / name).read_bytes()).hexdigest(), digest, name)

    def test_the_event_is_a_closed_list_of_references(self):  # A1854, A1862, A1878
        schema = SCHEMAS["handoff-delivered.v1.json"]
        members = {"schema_version", "event_id", "correlation_id", "target_ref", "target_label", "channel"}
        self.assertEqual(set(schema["properties"]), members)
        self.assertEqual(set(schema["required"]), members)
        event = load("handoff-delivered", "a_message")
        self.assertEqual(errors(event, "handoff-delivered.v1"), [])
        for extra in SERVICE_LEVEL + ("case_ref", "tenant_id", "text", "evidence_refs"):
            self.assertTrue(errors({**event, extra: "x"}, "handoff-delivered.v1"), extra)
        for member in members:
            self.assertTrue(errors({k: v for k, v in event.items() if k != member}, "handoff-delivered.v1"), member)

    def test_the_channel_is_the_tenants_own_name_for_it(self):  # A1900: the same name as in its setting, never a list of products
        channel = SCHEMAS["handoff-delivered.v1.json"]["properties"]["channel"]
        self.assertEqual(channel["pattern"], SCHEMAS["handoff-setting.v1.json"]["$defs"]["ChannelRef"]["pattern"])
        self.assertNotIn("enum", channel)

    def test_the_integration_contract_changes_one_event_name(self):  # A1859
        old = SCHEMAS["integration-contract.v2.json"]["properties"]
        new = SCHEMAS["integration-contract.v3.json"]["properties"]
        names = lambda p: p["listener"]["properties"]["signed_events"]["items"]["enum"]
        self.assertEqual(names(new), ["handoff.delivered" if n == "case.created" else n for n in names(old)])
        for member in set(old) - {"listener", "schema_version"}:
            self.assertEqual(new[member], current(old[member]), member)

    def test_a_document_is_of_one_version(self):  # A1863: the matrix in contracts/README.md
        before, after = load("integration-contract.v2", "synthetic_fintech"), load("integration-contract.v3", "synthetic_fintech")
        self.assertEqual(errors(before, "integration-contract.v2"), [])
        self.assertEqual(errors(after, "integration-contract.v3"), [])
        self.assertTrue(errors(after, "integration-contract.v2"))
        self.assertTrue(errors(before, "integration-contract.v3"))


if __name__ == "__main__":
    unittest.main()
