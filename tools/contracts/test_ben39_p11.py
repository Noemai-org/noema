"""BEN-39 P11 (ruling A1681; REQ-AUD-003, REQ-AUD-001; AGENT-15, AGENT-13; A1383): reconstruction.v5, the reconstruction of a correlation of either mode.
v5 is v4 with its events widened to the majors the chain writes (record-event.v3, v4 and v6), its timeline and payload definitions read from record-event.v6, its common and enums
definitions read from common.v3 and enums.v4, and its schema_version pinned to major 5. The legacy-reference policy is edited narrowly (A1681): v5 may reference record-event.v3 and
v4, the two legacy majors the chain still signs, and nothing else that is legacy. The golden bodies of the Go view are checked in test_ben39_p11_goldens.py, with the view.
Each test names the rule it proves. SYNTHETIC values only (AGENT-25)."""
import copy
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, StrictValidator  # noqa: E402
import legacy_versions  # noqa: E402

SCHEMA_DIR = ROOT / "contracts" / "schemas"
V5 = SCHEMA_DIR / "reconstruction.v5.json"
V4_SHA256 = "c9ea5742e2b3d999fafda8154743e652a53c48d7a42ccaacba16c795b1995dda"
PREFIX = "https://contracts.noema.invalid/"
REQUEST_IDS = ["agent_id", "capability_id", "delegation_ref", "kid", "proposal_id", "request_id"]


def schemas():
    s = load_schemas()
    return s, make_registry(s)


def errors(body):
    s, reg = schemas()
    return [e.message for e in StrictValidator(s["reconstruction.v5.json"], registry=reg).iter_errors(body)]


class Ben39P11(unittest.TestCase):
    def setUp(self):
        self.assertTrue(V5.exists(), "contracts/schemas/reconstruction.v5.json does not exist (A1681: the UI and the core read reconstruction v5)")

    def test_v4_is_not_edited(self):
        """AGENT-15: a new major beside v4; v4's bytes are unchanged."""
        self.assertEqual(hashlib.sha256((SCHEMA_DIR / "reconstruction.v4.json").read_bytes()).hexdigest(), V4_SHA256)

    def test_v5_is_v4_with_only_the_mode2_changes(self):
        """AGENT-15: nothing but the events' majors, the definitions' sources and the pinned major differs from v4."""
        v4 = json.loads((SCHEMA_DIR / "reconstruction.v4.json").read_text())
        v5 = json.loads(V5.read_text())
        moved = json.dumps(v4).replace("common.v1.json#", "common.v3.json#").replace("enums.v1.json#", "enums.v4.json#").replace("record-event.v4.json#/$defs/", "record-event.v6.json#/$defs/")
        moved = json.loads(moved)
        for doc in (moved, v5):
            for k in ("$id", "title", "description"):
                doc.pop(k)
            doc["properties"].pop("schema_version")
            doc["properties"]["events"].pop("description")
            doc["$defs"]["PayloadEntry"].pop("description")
        self.assertEqual(v5["properties"]["events"]["items"]["anyOf"], [{"$ref": PREFIX + f"record-event.v{n}.json"} for n in (3, 4, 6)])
        moved["properties"]["events"]["items"]["anyOf"].append({"$ref": PREFIX + "record-event.v6.json"})
        self.assertEqual(v5, moved)

    def test_the_legacy_references_of_v5_are_exactly_the_two_event_majors_the_chain_signs(self):
        """A1681, A1383: the policy is edited narrowly; v5 references record-event.v3 and v4 and no other legacy version, and v4 is marked legacy (superseded by v5)."""
        reg = json.loads((ROOT / "contracts" / "legacy-versions.json").read_text())
        legacy = {Path(f).name for f in reg["legacy"]}
        refs = legacy_versions.references(json.loads(V5.read_text()))
        self.assertEqual(refs & legacy, {"record-event.v3.json", "record-event.v4.json"})
        self.assertEqual(reg["allowed_references"].get("contracts/schemas/reconstruction.v5.json"), ["contracts/schemas/record-event.v3.json", "contracts/schemas/record-event.v4.json"])
        self.assertEqual(reg["legacy"].get("contracts/schemas/reconstruction.v4.json", {}).get("superseded_by"), "contracts/schemas/reconstruction.v5.json")
        self.assertNotIn("contracts/schemas/reconstruction.v4.json", reg["allowed_references"])
        self.assertEqual(legacy_versions.problems(*legacy_versions.load()), [])
