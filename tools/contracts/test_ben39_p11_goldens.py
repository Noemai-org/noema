# Deliberate change, 1 Jan 2027 (EXP-01, A2382): the view serves reconstruction.v6, so the golden bodies are validated against v6; the same two bodies are checked, nothing is loosened.
"""BEN-39 P11 (ruling A1681; REQ-AUD-003, REQ-AUD-001; AGENT-13): the golden bodies the Go view writes (services/core/record/reconstruct/testdata) validate against reconstruction.v5.
They ship with the view (noema#1594); the schema and its own tests ship in the contracts change. SYNTHETIC values only (AGENT-25)."""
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
TESTDATA = ROOT / "services" / "core" / "record" / "reconstruct" / "testdata"
MODE2_GOLDEN = TESTDATA / "mode2_body.v5.json"
GOVERNED_GOLDEN = TESTDATA / "governed_body.v4.json"
PREFIX = "https://contracts.noema.invalid/"
REQUEST_IDS = ["agent_id", "capability_id", "delegation_ref", "kid", "proposal_id", "request_id"]


def schemas():
    s = load_schemas()
    return s, make_registry(s)


def errors(body):
    s, reg = schemas()
    return [e.message for e in StrictValidator(s["reconstruction.v6.json"], registry=reg).iter_errors(body)]

class Ben39P11Goldens(unittest.TestCase):
    def setUp(self):
        self.assertTrue(V5.exists(), "contracts/schemas/reconstruction.v5.json does not exist")

    def test_the_mode2_body_of_the_view_validates(self):
        """REQ-AUD-003: the body the Go view serves for a Mode 2 span (record-event.v3 and v6 events) is a reconstruction.v5 body."""
        body = json.loads(MODE2_GOLDEN.read_text())
        self.assertEqual(errors(body), [])
        self.assertEqual({e["schema_version"][0] for e in body["events"]}, {"3", "6"})

    def test_the_mode2_request_names_the_proposal_by_identifiers_only(self):
        """AGENT-13, A1681: the REQUEST item carries the six identifiers, served as written."""
        body = json.loads(MODE2_GOLDEN.read_text())
        request = [s for s in body["sections"] if s["kind"] == "REQUEST"][0]["items"]
        self.assertEqual(len(request), 1)
        self.assertEqual(sorted(request[0]["facts"]), REQUEST_IDS)
        self.assertEqual(request[0]["basis"], "PRINCIPAL_ACTION")

    def test_the_governed_body_of_the_view_validates(self):
        """A1681: the body of a Mode 1 governed run, with its payloads, is a reconstruction.v5 body too."""
        self.assertEqual(errors(json.loads(GOVERNED_GOLDEN.read_text())), [])

    def test_the_timeline_names_record_event_v6_types_only(self):
        """record-event.v6 RecordEventType: a Mode 2 type is accepted, a type the Record does not define is refused."""
        body = json.loads(MODE2_GOLDEN.read_text())
        bad = copy.deepcopy(body)
        bad["timeline"][0]["event_type"] = "PROPOSAL_INVENTED"
        self.assertTrue(errors(bad))
        self.assertIn("PROPOSAL_RECEIVED", {t["event_type"] for t in body["timeline"]})


if __name__ == "__main__":
    unittest.main()

    def test_v5_pins_major_5(self):
        """A1681: a body says which reconstruction major it is; v4's body (any major) is not a v5 body."""
        self.assertEqual(json.loads(V5.read_text())["properties"]["schema_version"]["pattern"], "^5\\.[0-9]+$")
        body = json.loads(MODE2_GOLDEN.read_text())
        for wrong in ("1.0", "4.0", "6.0"):
            self.assertTrue(errors(dict(body, schema_version=wrong)), wrong)
