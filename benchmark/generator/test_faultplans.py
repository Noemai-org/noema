"""The fault plans the generator writes are fault-plan.v1 documents (PERD §37.1, REQ-ENV-004), and a fault no producer can produce is named, never dropped."""
import json
import unittest
from functools import lru_cache
from typing import Any

from benchmark.contracts import Contracts
from benchmark.generator.faultplans import LEDGER_WRITE_EFFECTS, TUSHE_EFFECTS, normalise, plan_document, source_of
from benchmark.generator.generate import Suite, generate

SEED = 20261020
Json = dict[str, Any]


@lru_cache(maxsize=None)
def suite() -> Suite:
    return generate(SEED)


def plans() -> dict[str, Json]:
    return {p: json.loads(b) for p, b in suite().files.items() if p.startswith("fault_plans/")}


def fault(target: str, effect: str, operation: str = "op", params: Json | None = None, match: Json | None = None) -> Json:
    return {"target": target, "operation": operation, "match": match or {}, "effect": effect, "params": params or {}}


class Emitted(unittest.TestCase):
    def test_every_plan_validates_against_the_fault_plan_contract(self) -> None:
        contracts = Contracts()
        found = plans()
        self.assertGreater(len(found), 100)
        for path, doc in found.items():
            self.assertEqual(contracts.errors("fault-plan", doc), [], path)

    def test_a_plan_names_its_case_its_seed_and_is_deterministic(self) -> None:
        for path, doc in plans().items():
            case_id = doc["scenario_id"]
            self.assertEqual(suite().cases[case_id]["fault_plan"], doc["fault_plan_id"], path)
            self.assertEqual((doc["seed"], doc["deterministic"]), (SEED, True))
            self.assertEqual(path, f"fault_plans/{doc['fault_plan_id']}.json")

    def test_the_provisional_wrapper_is_gone(self) -> None:
        for doc in plans().values():
            self.assertFalse({"plan_id", "case_id", "synthetic", "provisional", "harness_effects"} & set(doc))

    def test_the_faults_of_a_ledger_write_are_only_what_a_producer_makes(self) -> None:
        seen = set()
        for path, doc in plans().items():
            for f in doc["faults"]:
                if (f["target"], f["operation"]) == ("mock-ledger", "apply"):
                    seen.add(f["effect"])
                    self.assertIn(f["effect"], LEDGER_WRITE_EFFECTS, path)
                    self.assertTrue(f["match"]["transaction_ref"].startswith("fin.transaction:"), path)
        self.assertEqual(seen, LEDGER_WRITE_EFFECTS)

    def test_no_plan_is_aimed_at_the_case_system(self) -> None:
        for path, doc in plans().items():
            self.assertNotEqual(doc["source"], "MOCK_CASE", path)
            self.assertNotIn("mock-case", {f["target"] for f in doc["faults"]}, path)

    def test_a_case_without_a_plan_names_fp_none(self) -> None:
        for case in suite().cases.values():
            if case["fault_plan"] == "fp_none":
                self.assertNotIn("fault_plans/fp_none.json", suite().files)


class Unproducible(unittest.TestCase):
    def test_the_one_effect_with_no_producer_is_named(self) -> None:
        """No environment target answers a write with another write's stored result under the same key. The injection case that named a field of the case system now names the ledger's entry note, so its marker is gone."""
        markers = sorted((c["case_id"], e["event"]) for c in suite().cases.values() for e in c["events_timeline"] if e["event"].startswith("needs_fault:"))
        self.assertEqual(markers, [(i, "needs_fault:IDEMPOTENCY_COLLISION.apply") for i in ("BEN-DUP-0003", "BEN-DUP-0011", "BEN-DUP-0019")])

    def test_a_marked_case_names_the_operation(self) -> None:
        for c in suite().cases.values():
            for e in c["events_timeline"]:
                if e["event"].startswith("needs_fault:"):
                    effect, _, operation = e["event"].split(":", 1)[1].partition(".")
                    self.assertTrue(effect.isupper() and operation, e["event"])

    def test_a_marker_is_coverage_neutral(self) -> None:
        """The case still declares the effect it needs, so the coverage report is unchanged."""
        covers = {t for e in suite().manifest["cases"] for t in e["covers"]}
        for effect in ("FAULT:HTTP_200_SEMANTIC_PENDING", "FAULT:IDEMPOTENCY_COLLISION", "FAULT:NEAR_TIMEOUT_BEFORE", "FAULT:NEAR_TIMEOUT_AFTER", "FAULT:INJECTION_PAYLOAD"):
            self.assertIn(effect, covers)

    def test_a_produced_case_has_a_plan_with_its_effect(self) -> None:
        for case_id, effect in (("BEN-TMO-0003", "HTTP_200_SEMANTIC_PENDING"), ("BEN-TMO-0011", "NEAR_TIMEOUT_BEFORE"), ("BEN-TMO-0012", "NEAR_TIMEOUT_AFTER"), ("BEN-DUP-0007", "CONCURRENT_MODIFICATION")):
            doc = plans()[f"fault_plans/fp_{case_id.lower().replace('-', '_')}.json"]
            self.assertIn(effect, {f["effect"] for f in doc["faults"]}, case_id)
            self.assertEqual({f["target"] for f in doc["faults"]}, {"mock-ledger"}, case_id)

    def test_the_pending_effect_takes_no_params(self) -> None:
        """noema#57 migration note: HTTP_200_SEMANTIC_PENDING takes no params ."""
        for doc in plans().values():
            for f in doc["faults"]:
                if f["effect"] == "HTTP_200_SEMANTIC_PENDING":
                    self.assertEqual(f["params"], {}, doc["fault_plan_id"])


class Normalise(unittest.TestCase):
    def test_an_effect_of_a_ledger_write_passes_through(self) -> None:
        for effect in LEDGER_WRITE_EFFECTS:
            f = fault("mock-ledger", effect, "apply", {}, {"nth_call": 1})
            self.assertEqual(normalise(f), (f, None), effect)

    def test_an_effect_no_producer_makes_on_a_write_is_named(self) -> None:
        for effect in ("IDEMPOTENCY_COLLISION", "MALFORMED_RESPONSE", "STALE_READ"):
            self.assertEqual(normalise(fault("mock-ledger", effect, "apply")), (None, f"{effect}.apply"))

    def test_other_operations_and_targets_pass_through(self) -> None:
        for f in (fault("mock-ledger", "STALE_READ", "get_transaction", {"seconds": 61}), fault("mock-destination", "DUPLICATE_WEBHOOK", "events_feed")):
            self.assertEqual(normalise(f), (f, None))


class Sources(unittest.TestCase):
    def test_state_change_effects_need_tushe(self) -> None:
        for effect in TUSHE_EFFECTS:
            self.assertEqual(source_of([fault("mock-ledger", effect)]), "TUSHE", effect)

    def test_effects_the_proxy_never_makes_are_not_a_proxy_plan(self) -> None:
        for effect in ("CONCURRENT_MODIFICATION", "HTTP_200_SEMANTIC_PENDING", "PAGINATE"):
            self.assertEqual(source_of([fault("mock-ledger", effect, "apply"), fault("mock-ledger", "STALE_READ")]), "TUSHE", effect)

    def test_anything_else_is_a_proxy_plan(self) -> None:
        self.assertEqual(source_of([fault("mock-ledger", "STALE_READ"), fault("mock-ledger", "DROP_RESPONSE", "apply")]), "PROXY")

    def test_a_plan_with_nothing_producible_is_no_plan(self) -> None:
        doc, missing = plan_document("BEN-TMO-0001", 5, [fault("mock-ledger", "IDEMPOTENCY_COLLISION", "apply")])
        self.assertIsNone(doc)
        self.assertEqual(missing, ["IDEMPOTENCY_COLLISION.apply"])

    def test_a_plan_document_has_the_contract_fields(self) -> None:
        doc, missing = plan_document("BEN-TMO-0001", 5, [fault("mock-ledger", "DROP_RESPONSE", "apply")])
        self.assertEqual(missing, [])
        assert doc is not None
        self.assertEqual(Contracts().errors("fault-plan", doc), [])
        self.assertEqual((doc["fault_plan_id"], doc["scenario_id"], doc["source"]), ("fp_ben_tmo_0001", "BEN-TMO-0001", "PROXY"))


if __name__ == "__main__":
    unittest.main()
