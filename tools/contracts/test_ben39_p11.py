"""BEN-39 P11 (ruling A1681; REQ-AUD-003, REQ-AUD-001; AGENT-15, AGENT-13; A1383): reconstruction.v5, the reconstruction of a correlation of either mode.
v5 is v4 with its events widened to the majors the chain writes (record-event.v3, v4 and v6), its timeline and payload definitions read from record-event.v6, its common and enums
definitions read from common.v3 and enums.v4, and its schema_version pinned to major 5. The legacy-reference policy is edited narrowly (A1681): v5 may reference record-event.v3 and
v4, the two legacy majors the chain still signs, and nothing else that is legacy. The golden bodies of the Go view are checked in test_ben39_p11_goldens.py, with the view.
Each test names the rule it proves. SYNTHETIC values only (AGENT-25)."""
import copy
import hashlib
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, StrictValidator  # noqa: E402
import legacy_versions  # noqa: E402

SCHEMA_DIR = ROOT / "contracts" / "schemas"
V5 = SCHEMA_DIR / "reconstruction.v5.json"
V4_SHA256 = "645b92113929d0a6d17c514d24cbe8d9efc545b756a73635659185c1f084091d"
PREFIX = "https://contracts.noema.invalid/"
REQUEST_IDS = ["agent_id", "capability_id", "delegation_ref", "kid", "proposal_id", "request_id"]


def schemas():
    s = load_schemas()
    return s, make_registry(s)


def drop_policy_evaluated(node):
    """The one change besides Mode 2's (option (b) of the CONFLICT block on noema#1594, the Founder's ruling of 27 Dec 2026): v5 carries no POLICY_EVALUATED, whose reason codes are
    core reason codes the client bundle must never hold (REQ-UI-001, INV-02). Applied to v4's moved text so the pin test still proves that nothing else differs."""
    if isinstance(node, dict):
        te = node.get("$defs", {}).get("TimelineEntry", {}).get("properties", {}).get("event_type")
        if te is not None and "$ref" in te:
            node["$defs"]["TimelineEntry"]["properties"]["event_type"] = {"allOf": [te, {"not": {"const": "POLICY_EVALUATED"}}],
                "description": "Every event type of record-event.v6 except the one whose payload holds core reason codes (REQ-UI-001, INV-02): an entry of that type is refused."}
        for v in node.values():
            drop_policy_evaluated(v)
        if isinstance(node.get("enum"), list) and "POLICY_EVALUATED" in node["enum"]:
            node["enum"] = [x for x in node["enum"] if x != "POLICY_EVALUATED"]
        if isinstance(node.get("allOf"), list):
            node["allOf"] = [x for x in node["allOf"] if not (isinstance(x, dict) and x.get("if", {}).get("properties", {}).get("event_type", {}).get("const") == "POLICY_EVALUATED")]
    elif isinstance(node, list):
        for v in node:
            drop_policy_evaluated(v)


def add_decision_events(node):
    """The record-event.v6 minors that came after v4's bytes were pinned (4.17 SIGNING_OUTAGE_RECOVERED, 4.18 DECISION_MADE; TRU-RELEASE-2b, SEC-24): they are added to v5 and never to v4 (AGENT-15).
    Applied to v4's moved text so the pin test still proves that nothing else differs. Each event's payload is the definition record-event.v6 holds for it."""
    if isinstance(node, dict):
        names = node.get("enum")
        if isinstance(names, list) and names and names[-1] == "EXPLANATION_RENDERED":
            names.extend(["DECISION_MADE", "SIGNING_OUTAGE_RECOVERED"])
        rules = node.get("allOf")
        if isinstance(rules, list) and any(isinstance(x, dict) and x.get("if", {}).get("properties", {}).get("event_type", {}).get("const") == "EXPLANATION_RENDERED" for x in rules):
            for event, definition in (("DECISION_MADE", "DecisionMadePayload"), ("SIGNING_OUTAGE_RECOVERED", "SigningOutageRecoveredPayload")):
                rules.append({"if": {"properties": {"event_type": {"const": event}}, "required": ["event_type"]},
                              "then": {"properties": {"payload": {"$ref": PREFIX + "record-event.v6.json#/$defs/" + definition}}}})
        for v in node.values():
            add_decision_events(v)
    elif isinstance(node, list):
        for v in node:
            add_decision_events(v)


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
        drop_policy_evaluated(moved)
        add_decision_events(moved)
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

    def test_v5_refuses_a_policy_evaluated_entry_and_names_none(self):
        """REQ-UI-001, INV-02, AGENT-27, the Founder's ruling of 27 Dec 2026 (option (b) on noema#1594): v5 carries the events that hold no core reason code. A timeline or payload
        entry of POLICY_EVALUATED, whose payload holds core reason codes, does not validate (fail closed), and v5 names neither the type nor its payload definition. The control: the
        same body with its own GRANT_VOIDED entry validates."""
        body = json.loads((ROOT / "contracts" / "fixtures" / "valid" / "reconstruction.v5" / "grant_voided_with_payload.json").read_text())
        self.assertEqual(errors(body), [], "the control body must validate")
        payload = json.loads((ROOT / "contracts" / "fixtures" / "valid" / "record-event.v6" / "PolicyEvaluatedPayload__a_core_reason.json").read_text())
        body["timeline"][0]["event_type"] = "POLICY_EVALUATED"
        body["payloads"][0].update({"event_type": "POLICY_EVALUATED", "payload": payload})
        self.assertNotEqual(errors(body), [], "a POLICY_EVALUATED entry must not validate under v5")
        text = V5.read_text()
        self.assertNotIn("PolicyEvaluatedPayload", text)

    def test_a_timeline_entry_alone_of_policy_evaluated_is_refused(self):
        """The Founder's probe of 28 Dec 2026 (REQ-UI-001, INV-02): changing only the timeline entry's event_type to POLICY_EVALUATED, with no payload entry, validates with 0 errors
        unless the timeline itself refuses the type. The same holds for a payload entry's event_type alone."""
        body = json.loads((ROOT / "contracts" / "fixtures" / "valid" / "reconstruction.v5" / "grant_voided_with_payload.json").read_text())
        self.assertEqual(errors(body), [])
        probe = copy.deepcopy(body)
        probe["timeline"][0]["event_type"] = "POLICY_EVALUATED"
        self.assertNotEqual(errors(probe), [], "a POLICY_EVALUATED timeline entry validated with 0 errors")
        probe = copy.deepcopy(body)
        probe["payloads"][0]["event_type"] = "POLICY_EVALUATED"
        self.assertNotEqual(errors(probe), [], "a POLICY_EVALUATED payload entry validated with 0 errors")


class TheMigrationTextsDescribeThisChange(unittest.TestCase):
    """AGENT-15: the migration note must be true at merge (SR on noema#1952, condition 2). This change is a contract beside v4; nothing serves it until the view that builds it merges.
    While the core's `SchemaVersion` is not a major 5 string, no migration text may say the core serves major 5 or that the evidence panel reads v5, and every test file the v5 note names must exist."""

    CLAIMS = ("serves major 5", "reads v5", "parses v5")

    def core_serves_v5(self):
        build = (ROOT / "services" / "core" / "record" / "reconstruct" / "build.go").read_text()
        m = re.search(r'const SchemaVersion = "(\d+)\.', build)
        return bool(m) and m.group(1) == "5"

    def texts(self):
        readme = (ROOT / "contracts" / "README.md").read_text()
        note = [l for l in readme.splitlines() if l.startswith("- **Migration note.**") and "major 5" in l]
        reg = json.loads((ROOT / "contracts" / "legacy-versions.json").read_text())
        reason = reg["legacy"]["contracts/schemas/reconstruction.v4.json"]["reason"]
        legacy_md = [l for l in (ROOT / "contracts" / "LEGACY.md").read_text().splitlines() if "reconstruction.v5.json" in l]
        return {"README migration note": " ".join(note), "legacy-versions.json reason": reason, "LEGACY.md row": " ".join(legacy_md)}

    def test_no_text_says_the_core_serves_v5_before_it_does(self):
        if self.core_serves_v5():
            self.skipTest("the core serves major 5; the claims are true")
        for name, text in self.texts().items():
            self.assertTrue(text, f"{name} not found")
            for claim in self.CLAIMS:
                self.assertNotIn(claim, text, f"{name} says '{claim}' but build.go still serves major 1")

    def test_every_test_file_the_v5_note_names_exists(self):
        readme = (ROOT / "contracts" / "README.md").read_text()
        line = [l for l in readme.splitlines() if l.startswith("- **Tests.**") and "reconstruction.v5" in l]
        self.assertEqual(len(line), 1)
        for path in re.findall(r"`((?:tools|services|ui)/[^`]+)`", line[0]):
            self.assertTrue((ROOT / path).exists(), f"the v5 note names {path}, which this change does not carry")
