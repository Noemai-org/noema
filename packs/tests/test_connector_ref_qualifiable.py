"""A1368 (the first post of the kit's records through the ops route, SYNTHETIC): a governed capability is dispatched only when its connector holds a signed qualification record, and the core looks the
record up by the descriptor's `adapter_binding.connector_ref`. The record's `connector_id` has a narrower pattern than the descriptor's `connector_ref` (no dot), so a ref the record cannot carry
could never be qualified and every write on it would be handed off. REQ-CAP-006, REQ-OPS-006, INV-34."""
import json
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


class ConnectorRefsCanBeQualified(unittest.TestCase):
    def test_every_bound_connector_ref_matches_the_qualification_records_connector_id(self):
        pattern = json.loads((ROOT / "contracts" / "schemas" / "connector-qualification-record.v1.json").read_text())["properties"]["connector_id"]["pattern"]
        refs = []
        for pack in sorted((ROOT / "packs").glob("*_v1.json")):
            for c in json.loads(pack.read_text()).get("capabilities", []):
                b = c.get("adapter_binding")
                if b:
                    refs.append((pack.name, c["capability_id"], b["connector_ref"]))
        self.assertTrue(refs)
        for pack, cap, ref in refs:
            self.assertRegex(ref, re.compile(pattern), f"{pack} {cap}: connector_ref {ref!r} cannot be a qualification record's connector_id")


if __name__ == "__main__":
    unittest.main()
