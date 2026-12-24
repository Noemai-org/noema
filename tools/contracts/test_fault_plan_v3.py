"""fault-plan.v3 (CON-10; OD-P-165 [OPEN], annex governed-writes-tests section 7; REQ-ENV-011; AGENT-12, AGENT-15): v2 is untouched, v3 is a superset, and the thirteen generic fault kinds are v3's alone.

A fault names either an `effect` (v2's list) or a `kind` (v3's closed list of thirteen), never both. A kind is produced by the target's own mechanism or the hostility proxy, so no kind is a
mock-case fault (AGENT-12, REQ-TST-004). Ruling A894 (OD-P-165 closed): no vendor or domain words in v3. Source TUSHE and the four state-change effects (SPLIT_STATE, DEBIT_WITHOUT_CREDIT,
DELAYED_SETTLEMENT, DELAYED_REVERSAL) are not in v3 (Tushe keeps v2); the targets `mock-record` and `connector-target` (with a `connector_ref`) are new. All data SYNTHETIC."""
import copy
import hashlib
import json
import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent.parent.parent))
from benchmark.contracts import Contracts  # noqa: E402

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent / "contracts"
V2_SHA256 = "357032fff2310b6b3150e34ef596f82b5bb38186ac6d4304bdd1a4f3484035ef"  # the bytes of fault-plan.v2.json when v3 was added
KINDS = ["commit_then_drop", "refuse_before_commit", "apply_partial", "lying_ack", "outside_writer", "late_original_success", "duplicate_command", "reorder_events", "stale_read", "status_lag", "target_db_unavailable", "contradictory_settlement", "verification_flaps"]
TIMED = {"late_original_success", "status_lag"}  # the two kinds that carry a delay
REMOVED_EFFECTS = ["SPLIT_STATE", "DEBIT_WITHOUT_CREDIT", "DELAYED_SETTLEMENT", "DELAYED_REVERSAL"]  # A894: pack-level scenarios on the generic kinds now


def plan(*faults, source="PROXY", deterministic=True):
    return {"fault_plan_id": "fp_v3_x", "scenario_id": "SCN-GOV-001", "seed": 7, "deterministic": deterministic, "source": source, "faults": list(faults)}


def kind_fault(kind, **params):
    f = {"target": "mock-ledger", "operation": "post_adjustment", "kind": kind}
    if kind in TIMED and "delay_ms" not in params:
        params["delay_ms"] = 1000
    if params:
        f["params"] = params
    return f


class FaultPlanV3(unittest.TestCase):
    def setUp(self) -> None:
        self.c = Contracts()

    def ok(self, doc, msg=""):
        self.assertEqual(self.c.errors("fault-plan.v3", doc), [], msg)

    def bad(self, doc, msg=""):
        self.assertNotEqual(self.c.errors("fault-plan.v3", doc), [], msg)

    def test_v2_is_byte_for_byte_unchanged(self):
        self.assertEqual(hashlib.sha256((ROOT / "schemas" / "fault-plan.v2.json").read_bytes()).hexdigest(), V2_SHA256)

    def test_every_v2_valid_fixture_is_a_valid_v3_plan_except_those_that_use_what_a894_removed(self):
        files = sorted((ROOT / "fixtures" / "valid" / "fault-plan.v2").glob("*.json"))
        self.assertTrue(files)
        removed = 0
        for f in files:
            doc = json.loads(f.read_text())
            uses_removed = doc["source"] == "TUSHE" or any(x.get("effect") in REMOVED_EFFECTS for x in doc["faults"])
            if uses_removed:
                removed += 1
                self.bad(doc, f"{f.name} uses source TUSHE or a removed effect")
                self.assertEqual(self.c.errors("fault-plan.v2", doc), [], f.name)
            else:
                self.ok(doc, f.name)
        self.assertGreater(removed, 0)

    def test_source_tushe_is_not_a_v3_source(self):
        enum = json.loads((ROOT / "schemas" / "fault-plan.v3.json").read_text())["properties"]["source"]["enum"]
        self.assertEqual(enum, ["PROXY", "MOCK_CASE"])
        self.bad(plan(kind_fault("lying_ack"), source="TUSHE"))

    def test_the_four_state_change_effects_are_not_v3_effects_and_the_description_maps_them_onto_kinds(self):
        schema = json.loads((ROOT / "schemas" / "fault-plan.v3.json").read_text())
        enum = schema["$defs"]["Fault"]["properties"]["effect"]["enum"]
        for e in REMOVED_EFFECTS:
            with self.subTest(e):
                self.assertNotIn(e, enum)
                self.bad(plan({"target": "mock-ledger", "operation": "x", "effect": e}))
                self.assertIn(e, schema["description"])
        for kind in ("contradictory_settlement", "apply_partial", "status_lag"):
            self.assertIn(kind, schema["description"])

    def test_the_targets_mock_record_and_connector_target_exist_and_the_connector_ref_rules_hold(self):
        self.ok(plan(kind_fault("apply_partial") | {"target": "mock-record"}))
        ct = kind_fault("lying_ack") | {"target": "connector-target", "connector_ref": "core_ledger.v1"}
        self.ok(plan(ct))
        no_ref = dict(ct)
        no_ref.pop("connector_ref")
        self.bad(plan(no_ref), "connector-target needs a connector_ref")
        self.bad(plan(kind_fault("lying_ack") | {"connector_ref": "core_ledger.v1"}), "connector_ref only on connector-target")
        for bad in ("", "Core", "1abc", "a b", "a" * 65, "vellum/x", 7, None):
            self.bad(plan(ct | {"connector_ref": bad}), repr(bad))
        self.ok(plan(ct | {"connector_ref": "a" * 64}))
        schema = json.loads((ROOT / "schemas" / "fault-plan.v3.json").read_text())
        self.assertNotIn("vellum", json.dumps(schema).lower())
        self.assertNotIn("tushe", json.dumps(schema["$defs"]).lower())

    def test_the_kind_list_is_exactly_the_thirteen_of_the_annex_and_closed(self):
        enum = json.loads((ROOT / "schemas" / "fault-plan.v3.json").read_text())["$defs"]["Fault"]["properties"]["kind"]["enum"]
        self.assertEqual(enum, KINDS)
        self.bad(plan(kind_fault("commit_then_drop") | {"kind": "double_spend"}), "an unknown kind")
        self.bad(plan(kind_fault("commit_then_drop") | {"kind": "COMMIT_THEN_DROP"}), "kinds are lower case")

    def test_each_kind_is_a_valid_fault_on_a_proxy_plan(self):
        for k in KINDS:
            with self.subTest(kind=k):
                self.ok(plan(kind_fault(k), source="PROXY"))

    def test_a_fault_names_an_effect_or_a_kind_never_both_and_never_neither(self):
        both = kind_fault("lying_ack") | {"effect": "LATENCY", "params": {"delay_ms": 5}}
        neither = {"target": "mock-ledger", "operation": "post_adjustment"}
        self.bad(plan(both), "effect and kind together")
        self.bad(plan(neither), "neither effect nor kind")

    def test_a_kind_is_never_a_mock_case_fault(self):
        mc = kind_fault("commit_then_drop") | {"target": "mock-case", "operation": "create_case"}
        self.bad(plan(mc, source="MOCK_CASE"))
        self.bad(plan(mc, source="PROXY"))

    def test_a_kind_with_a_delay_needs_it_and_bounds_it(self):
        for k in sorted(TIMED):
            with self.subTest(kind=k):
                self.ok(plan(kind_fault(k, delay_ms=0)))
                self.ok(plan(kind_fault(k, delay_ms=600000)))
                missing = kind_fault(k)
                missing.pop("params")
                self.bad(plan(missing), "delay_ms is required")
                for bad in (-1, 600001, 1.5, "1000", None, True):
                    self.bad(plan(kind_fault(k, delay_ms=bad)), f"delay_ms {bad!r}")

    def test_a_kind_without_a_delay_takes_no_parameter(self):
        for k in KINDS:
            if k in TIMED:
                continue
            with self.subTest(kind=k):
                self.ok(plan(kind_fault(k)))
                self.ok(plan(kind_fault(k) | {"params": {}}))
                self.bad(plan(kind_fault(k, delay_ms=5)), "an unlisted parameter")

    def test_a_v3_kind_plan_is_not_a_valid_v2_plan(self):
        doc = plan(kind_fault("lying_ack"))
        self.assertNotEqual(self.c.errors("fault-plan.v2", doc), [])

    def test_the_v2_rules_still_hold_in_v3(self):
        inv = plan({"target": "mock-ledger", "operation": "list_transactions", "effect": "PAGINATE", "params": {}}, source="PROXY")
        self.bad(inv, "PAGINATE needs page_size")
        prob = copy.deepcopy(plan(kind_fault("stale_read")))
        prob["faults"][0]["probability"] = 0.5
        self.bad(prob, "deterministic means probability 0 or 1")
        prob["deterministic"] = False
        self.ok(prob)

    def test_the_fixtures_are_valid_and_the_invalid_ones_fail_for_the_named_keyword(self):
        for f in sorted((ROOT / "fixtures" / "valid" / "fault-plan.v3").glob("*.json")):
            self.ok(json.loads(f.read_text()), f.name)
        folder = ROOT / "fixtures" / "invalid" / "fault-plan.v3"
        expectations = json.loads((folder / "expectations.json").read_text())
        self.assertTrue(expectations)
        self.assertEqual({p.name for p in folder.glob("*.json")} - {"expectations.json"}, set(expectations))
        for name in expectations:
            self.bad(json.loads((folder / name).read_text()), name)


if __name__ == "__main__":
    unittest.main()
