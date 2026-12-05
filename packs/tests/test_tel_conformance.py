"""TST-07 (SoT 15.4 v1.13 exception, FD-8; annex governed-writes-tests, CONFORMANCE): the `tel` pack's one executable capability and its DUP, UNKNOWN and CONC cases.
Run: python -m unittest discover -s packs/tests

Proves REQ-TST-011, REQ-CAP-001, REQ-NFR-005; INV-07, INV-14, INV-27, INV-37. SYNTHETIC. These tests check the pack and the case data against the contracts; they run nothing against a target.
"""
import json
import sys
import unittest
from pathlib import Path

import jsonschema

ROOT = Path(__file__).resolve().parent.parent.parent
PACKS = ROOT / "packs"
sys.path.insert(0, str(ROOT / "tools" / "packcheck"))
sys.path.insert(0, str(ROOT / "tools" / "contracts"))
import checks  # noqa: E402
from validate import load_schemas, make_registry, validator_for  # noqa: E402

PACK_PATH = PACKS / "conformance" / "conformance_telecom.json"
CASES_PATH = PACKS / "telecom" / "conformance" / "recredit_cases.v1.json"
CAP = "tel.cap.recredit_bundle"
SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)


def load(path):
    return json.loads(path.read_text(encoding="utf-8"))


def capability():
    found = [c for c in load(PACK_PATH)["capabilities"] if c["capability_id"] == CAP]
    assert len(found) == 1, f"{CAP} is not declared exactly once"
    return found[0]


def input_validator():
    schema = load(PACKS / capability()["input_schema"])
    jsonschema.Draft202012Validator.check_schema(schema)
    return jsonschema.Draft202012Validator(schema)


class Pack(unittest.TestCase):
    def test_the_pack_has_one_executable_write_and_it_is_not_money(self):  # SoT 15.4 exception, INV-27
        writes = [c for c in load(PACK_PATH)["capabilities"] if not c["prohibited"] and c["risk_class"] != "R0_read"]
        self.assertEqual([c["capability_id"] for c in writes], [CAP])
        c = writes[0]
        self.assertEqual((c["risk_class"], c["consequence_profile"]["financial"]), ("R2_non_monetary_write", "NONE"))
        self.assertEqual((c["concurrency_control"], c["retry_safety"]), ("CONDITIONAL_WRITE", "QUERYABLE_BY_KEY"))
        self.assertIn("subject_ref", c["idempotency"]["key_fields"])  # SoT 35.5
        self.assertEqual(c["retry"]["writes"], "only_under_new_grant_after_verification")

    def test_the_pack_passes_the_checker_as_a_conformance_pack(self):
        self.assertEqual(checks.run(PACK_PATH, conformance=True), [])

    def test_the_input_is_a_subject_and_a_whole_quantity_in_gigabytes(self):
        v = input_validator()
        self.assertTrue(v.is_valid({"subject": "BDL-1001", "quantity_gb": 10}))
        for bad in ({"subject": "BDL-1001"}, {"quantity_gb": 10}, {"subject": "BDL-1001", "quantity_gb": 0}, {"subject": "BDL-1001", "quantity_gb": 1.5},
                    {"subject": "", "quantity_gb": 1}, {"subject": "BDL-1001", "quantity_gb": 1, "tenant_id": "ten_synthetic01"}):
            self.assertFalse(v.is_valid(bad), bad)

    def test_only_a_failed_bundle_may_be_recredited(self):  # a PENDING bundle may still arrive: no second grant of it
        pack = load(PACK_PATH)
        want = "exists(bundle where bundle.id == subject_resource and bundle.status == 'FAILED')"
        self.assertEqual(capability()["preconditions"], [want])
        permits = [r for r in pack["policy"]["rules"] if CAP in r["applies_to"] and r["effect"] == "PERMIT"]
        self.assertEqual([r["condition"] for r in permits], [want])
        self.assertTrue(set(capability()["policy_templates"]) <= set(pack["trust_profiles"][0]["policy_templates"]))


class Cases(unittest.TestCase):
    def setUp(self):
        self.doc = load(CASES_PATH)
        self.cases = self.doc["cases"]

    def valid(self, message):
        self.assertEqual([e.message for e in validator_for("action-connector.v1", SCHEMAS, REGISTRY).iter_errors(message)], [], message)

    def test_the_three_families_and_their_faults_are_covered(self):
        self.assertEqual({c["family"] for c in self.cases}, {"DUP", "UNKNOWN", "CONC"})
        faults = {(c["family"], s.get("fault")) for c in self.cases for s in c["steps"]}
        for want in (("DUP", "duplicate_command"), ("UNKNOWN", "commit_then_drop"), ("UNKNOWN", "refuse_before_commit"), ("UNKNOWN", "status_lag"),
                     ("UNKNOWN", "target_db_unavailable"), ("CONC", "outside_writer")):
            self.assertIn(want, faults)
        self.assertEqual(len({c["id"] for c in self.cases}), len(self.cases))
        self.assertEqual(self.doc["synthetic"], True)

    def test_every_message_is_a_contract_message_of_this_capability(self):
        inputs = input_validator()
        for case in self.cases:
            for step in case["steps"]:
                if "request" not in step:
                    continue
                with self.subTest(case["id"]):
                    request = step["request"]
                    self.valid(request)
                    self.assertEqual(request["kind"], "request")
                    self.valid(step["expect"])
                    self.assertEqual((step["expect"]["operation"], step["expect"]["kind"]), (request["operation"], "response"))
                    if request["operation"] == "apply":
                        self.assertEqual(request["command"], CAP)
                        self.assertEqual([e.message for e in inputs.iter_errors(request["params"])], [])
                        self.assertEqual(request["slot_key"], f"tel.bundle:{request['params']['subject']}")

    def test_no_case_ever_allows_a_second_effect(self):  # annex 9: zero duplicate effects
        for case in self.cases:
            with self.subTest(case["id"]):
                applied = [s for s in case["steps"] if s.get("expect", {}).get("result") == "APPLIED"]
                self.assertLessEqual(len(applied), 1)
                self.assertIn(case["effects_by_noema"], (0, 1))
                if applied:
                    self.assertEqual(case["effects_by_noema"], 1)

    def test_an_unknown_apply_is_resent_only_after_authoritative_absence(self):  # INV-07, INV-37
        for case in self.cases:
            with self.subTest(case["id"]):
                unknown = False
                for step in case["steps"]:
                    if "request" not in step:
                        continue
                    op, result = step["request"]["operation"], step["expect"]["result"]
                    if op == "apply":
                        self.assertFalse(unknown, "an apply follows an unknown outcome with no ABSENT_AUTHORITATIVE")
                        unknown = result == "TRANSPORT_UNKNOWN"
                    elif result in ("FOUND", "ABSENT_AUTHORITATIVE"):
                        unknown = False

    def test_every_subject_is_seeded_and_every_stale_version_is_made_by_an_outside_writer(self):  # CONC
        for case in self.cases:
            with self.subTest(case["id"]):
                seeded = {b["id"]: b for b in case["seed"]}
                for step in case["steps"]:
                    request = step.get("request", {})
                    if request.get("operation") == "apply":
                        self.assertIn(request["params"]["subject"], seeded)
                        self.assertLessEqual(request["params"]["quantity_gb"], seeded[request["params"]["subject"]]["quantity_gb"])
                    if step.get("expect", {}).get("result") == "VERSION_CONFLICT":
                        self.assertEqual(case["family"], "CONC")
                        self.assertIn("outside_writer", [s.get("fault") for s in case["steps"]])
                        self.assertNotEqual(request["expected_version"], step["expect"]["current_version"])


if __name__ == "__main__":
    unittest.main()
