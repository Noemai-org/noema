"""EXE-18 (A1853, A1855, A1868, A1884): the `acct` pack says how it hands a matter to a person. Run: python -m unittest discover -s packs/tests

Proves REQ-TRU-010, REQ-TRU-017, INV-05, INV-14 for the pack that has a governed write and had no way to hand a matter over. SYNTHETIC. Red first: these fail until packs/acct_v1.json declares `handoff`.
"""
import json
import sys
import unittest
from pathlib import Path

from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parent.parent.parent
sys.path.insert(0, str(ROOT / "tools" / "packcheck"))
import checks  # noqa: E402

PACK = ROOT / "packs" / "acct_v1.json"
CAP = "acct.cap.deliver_handoff"
PARAMS = {"handoff_ref", "decision_ref", "reason", "unresolved", "evidence_refs", "target_ref"}
SENT = {"handoff_ref": "hof_1a", "decision_ref": "dec_1a", "reason": "acct.reason.ownership_not_verified", "unresolved": "INSUFFICIENT_EVIDENCE", "evidence_refs": "ev_1,ev_2", "target_ref": "acct.customer:****1234"}


def pack():
    return json.loads(PACK.read_text(encoding="utf-8"))


def capability():
    return next(c for c in pack()["capabilities"] if c["capability_id"] == CAP)


class AcctHandoff(unittest.TestCase):
    def test_the_pack_hands_over_through_one_delivery_and_the_console(self):  # A1868, REQ-TRU-017
        p = pack()
        self.assertEqual(p["schema_version"], "3.1")
        self.assertEqual(p["handoff"], {"steps": [{"capability_id": CAP}], "destinations": ["CONSOLE", "CONNECTOR"], "destination_has_status": False})
        self.assertEqual(p["archetype_bindings"], [{"capability_id": CAP, "archetype": "DELIVER_HANDOFF"}])

    def test_the_pack_is_sound_with_its_labels_and_templates(self):
        self.assertEqual([], checks.run(PACK, templates="enforce"))

    def test_the_delivery_moves_nothing_and_names_no_channel(self):  # INV-05, A1884, A1900
        c = capability()
        self.assertEqual((c["consequence_profile"]["financial"], c["consequence_profile"]["access"], c["side_effect_class"]), ("NONE", "NONE", "CREATES_RECORD"))
        self.assertNotIn("governed_write", c)
        self.assertEqual((c["adapter_binding"]["connector_ref"], c["adapter_binding"]["command"]), ("tenant_setting", "deliver_handoff"))
        self.assertEqual(c["adapter_binding"]["param_map"], {k: k for k in PARAMS})

    def test_the_input_takes_references_and_codes_and_no_text(self):  # A1854: no customer data, no user or model text, no mention
        schema = json.loads((ROOT / "packs" / capability()["input_schema"]).read_text(encoding="utf-8"))
        v = Draft202012Validator(schema)
        self.assertTrue(v.is_valid(SENT), list(v.iter_errors(SENT)))
        self.assertEqual(set(schema["properties"]), PARAMS)
        for name, bad in {"reason": "please call them back", "unresolved": "<!channel>", "evidence_refs": "a@b.example", "target_ref": "acct.customer:0123456789", "handoff_ref": "1", "decision_ref": "dec_"}.items():
            self.assertFalse(v.is_valid(SENT | {name: bad}), name)
        for extra in ("owner_queue", "priority", "due_at", "text"):
            self.assertFalse(v.is_valid(SENT | {extra: "x"}), extra)

    def test_a_rule_of_the_tenants_policy_permits_the_delivery_and_nothing_else_new(self):  # REQ-TRU-010
        policy = pack()["policy"]
        self.assertEqual([(r["rule_id"], r["effect"]) for r in policy["rules"] if CAP in r["applies_to"]], [("acct.pol.handoff.permit", "PERMIT")])
        self.assertEqual([r["applies_to"] for r in policy["rules"] if r["rule_id"] == "acct.pol.handoff.permit"], [[CAP]])
        self.assertEqual(policy["version"], "1.1", "a policy that changed keeps no old version: a tenant's published 1.0 would no longer match it")

    def test_arrival_is_read_back_and_belongs_to_no_request(self):  # REQ-VER-001, INV-04
        p, c = pack(), capability()
        o = next(o for o in p["outcome_definitions"] if o["outcome_id"] == c["expected_outcome"])
        self.assertEqual((o["intent_nodes"], o["success_predicate"]), ([], "exists(handoff where handoff.handoff_ref == handoff_ref)"))
        self.assertEqual(c["verification"], {"method": "independent_read", "source": o["verification_sources"][0]["source"]})
        for profile in p["trust_profiles"]:
            self.assertNotIn(c["verification"]["source"], profile["evidence_required"], "a decision about the matter never waits for the handoff's destination")

    def test_the_benchmark_stack_is_told_that_it_has_no_destination(self):  # no outbound route: an empty list, said, and not a missing setting
        gw1 = ROOT / "deploy" / "compose"
        self.assertEqual(json.loads((gw1 / "gw1" / "handoff_targets.json").read_text(encoding="utf-8")), {"schema_version": "1.0", "targets": []})
        text = (gw1 / "bench-gw1.yml").read_text(encoding="utf-8")
        self.assertIn("NOEMA_HANDOFF_TARGETS_FILE: /run/gw1/handoff_targets.json", text)
        self.assertIn("./gw1/handoff_targets.json:/run/gw1/handoff_targets.json:ro", text)


if __name__ == "__main__":
    unittest.main()
