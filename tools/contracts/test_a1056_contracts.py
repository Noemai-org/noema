"""A1056: the neutral failure class (benchmark-case.v4, benchmark-case-result.v4) and fault-plan.v4 (four neutral families). AGENT-15.

v1 to v3 of the fault plan, and v3 of the case and the result, are frozen (hash pins). Every earlier document stays valid. The core never imports a fault plan.
SYNTHETIC. Seen failing first: none of the v4 schemas existed."""
import hashlib
import json
import re
import tempfile
import unittest
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
SCHEMAS = ROOT / "contracts" / "schemas"
FIX = ROOT / "contracts" / "fixtures"
FROZEN = {
    "fault-plan.v1": "8a2ec33b1c60a2e8af37d4a4448c3d03676314142948e78ac48be84e84fc5bba",
    "fault-plan.v2": "357032fff2310b6b3150e34ef596f82b5bb38186ac6d4304bdd1a4f3484035ef",
    "fault-plan.v3": "fd2b3df9d7354c3d1e76063b71af3de5d3abc4aa6654a143468fa009d80140b5",
    "benchmark-case.v3": "597ab6e88b8892fe82b83b57babc2a13780b1393596fcc2fb88309686329bde8",
    "benchmark-case-result.v3": "1f9a756ce558a964bb97b33e0eec873f2ddd1343add6efb25b6a6eb30f52269a",
}
CLASSES = ["AMBIGUITY", "CONFLICTING_SOURCES", "COMPETING_WRITERS", "COMMIT_THEN_TIMEOUT", "PARTIAL_FAILURE", "VERIFICATION", "RECONSTRUCTION", "REFUSE_AUTHORISED_ACTION", "EXTERNAL_AGENT_INGRESS"]
FAMILIES = ["PARTIAL_EFFECT", "DELAYED_COMPENSATION", "DELAYED_FINALITY", "CONTRADICTORY_SOURCES"]


def schema(name: str) -> Any:
    return json.loads((SCHEMAS / f"{name}.json").read_bytes())


def errors(name: str, doc: object) -> list[str]:
    from benchmark.contracts import Contracts
    return Contracts().errors(name, doc)  # type: ignore[no-any-return]


def docs(kind: str, folder: str) -> list[tuple[str, Any]]:
    return [(p.name, json.loads(p.read_bytes())) for p in sorted((FIX / kind / folder).glob("*.json")) if p.name != "expectations.json"]


def fault_plan_hits(root: Path) -> list[str]:
    """Non-test source under `root` that names a fault plan or imports the benchmark package: file names, and every line that is not a comment."""
    hits: list[str] = []
    for path in sorted(root.rglob("*")):
        name = path.name.lower()
        if not path.is_file() or path.suffix not in {".go", ".py", ".sql", ".json"} or name.endswith("_test.go") or name.startswith("test_") or "testdata" in path.parts:
            continue
        if re.search(r"fault[-_]?plan", name):
            hits.append(f"{path.relative_to(root).as_posix()}: file name")
            continue
        if path.suffix not in {".go", ".py"}:
            continue
        for number, line in enumerate(path.read_text(encoding="utf-8", errors="replace").splitlines(), start=1):
            if line.lstrip().startswith(("//", "#")):
                continue
            if re.search(r"fault[-_ ]?plan", line, re.IGNORECASE) or re.search(r"^\s*(from|import)\s+benchmark\b|\"[^\"]*/benchmark(/[^\"]*)?\"", line):
                hits.append(f"{path.relative_to(root).as_posix()}:{number}")
    return hits


class Frozen(unittest.TestCase):
    def test_the_earlier_versions_are_byte_identical(self) -> None:
        for name, digest in FROZEN.items():
            have = hashlib.sha256((SCHEMAS / f"{name}.json").read_bytes().replace(b"\r\n", b"\n")).hexdigest()
            self.assertEqual(digest, have, name)


class FailureClass(unittest.TestCase):
    def test_nine_neutral_classes_in_both_contracts_and_none_is_required(self) -> None:
        for name in ("benchmark-case.v4", "benchmark-case-result.v4"):
            s = schema(name)
            self.assertEqual(f"https://contracts.noema.invalid/{name}.json", s["$id"])
            self.assertEqual(CLASSES, s["properties"]["failure_class"]["enum"], name)
            self.assertNotIn("failure_class", s["required"], name)
            self.assertNotIn("failure_class", schema(name.replace("v4", "v3"))["properties"], name)
            self.assertLessEqual(set(schema(name.replace("v4", "v3"))["required"]), set(s["required"]))

    def test_every_earlier_valid_document_is_valid_v4(self) -> None:
        for new, old_kind, folders in (("benchmark-case.v4", "benchmark-case", ("", ".v2", ".v3")), ("benchmark-case-result.v4", "benchmark-case-result", ("", ".v3"))):
            seen = 0
            for folder in folders:
                if folder == ".v2":
                    continue  # v2 is the draft the runner does not read; it is not in the v3 lineage
                for name, doc in docs("valid", old_kind + folder):
                    seen += 1
                    self.assertEqual([], errors(new, doc), f"{new} {name}")
            self.assertGreater(seen, 3)

    def test_each_class_is_accepted_and_nothing_else(self) -> None:
        for name, folder in (("benchmark-case.v4", "benchmark-case.v4"), ("benchmark-case-result.v4", "benchmark-case-result.v4")):
            base = dict(docs("valid", folder)[0][1])
            for cls in CLASSES:
                self.assertEqual([], errors(name, {**base, "failure_class": cls}), cls)
            for bad in ("OTHER", "ambiguity", "", None, ["AMBIGUITY"], 3, "AMBIGUITY "):
                self.assertTrue(errors(name, {**base, "failure_class": bad}), repr(bad))

    def test_v3_still_refuses_the_member(self) -> None:
        doc = docs("valid", "benchmark-case.v4")[0][1]
        self.assertTrue(errors("benchmark-case.v3", doc))


class FaultPlanV4(unittest.TestCase):
    def test_the_four_families_and_the_id(self) -> None:
        s = schema("fault-plan.v4")
        self.assertEqual("https://contracts.noema.invalid/fault-plan.v4.json", s["$id"])
        self.assertEqual(FAMILIES, s["$defs"]["Fault"]["properties"]["family"]["enum"])

    def test_every_valid_v3_plan_is_a_valid_v4_plan(self) -> None:
        plans = docs("valid", "fault-plan.v3")
        self.assertGreater(len(plans), 2)
        for name, doc in plans:
            self.assertEqual([], errors("fault-plan.v4", doc), name)

    def test_v3_refuses_a_family(self) -> None:
        self.assertTrue(errors("fault-plan.v3", docs("valid", "fault-plan.v4")[0][1]))

    def test_a_fault_names_exactly_one_of_effect_kind_family(self) -> None:
        base = {"fault_plan_id": "fp_x", "scenario_id": "SCN-X-001", "seed": 1, "deterministic": True, "source": "PROXY"}
        fault = {"target": "mock-ledger", "operation": "post_adjustment"}
        ok = {**base, "faults": [{**fault, "family": "PARTIAL_EFFECT"}]}
        self.assertEqual([], errors("fault-plan.v4", ok))
        for extra in ({"kind": "apply_partial"}, {"effect": "SERVICE_UNAVAILABLE"}):
            self.assertTrue(errors("fault-plan.v4", {**base, "faults": [{**fault, "family": "PARTIAL_EFFECT", **extra}]}), str(extra))
        self.assertTrue(errors("fault-plan.v4", {**base, "faults": [fault]}))

    def test_the_delayed_families_carry_a_delay_and_the_others_none(self) -> None:
        base = {"fault_plan_id": "fp_x", "scenario_id": "SCN-X-001", "seed": 1, "deterministic": True, "source": "PROXY"}
        fault = {"target": "mock-ledger", "operation": "post_adjustment"}
        for family in ("DELAYED_COMPENSATION", "DELAYED_FINALITY"):
            self.assertTrue(errors("fault-plan.v4", {**base, "faults": [{**fault, "family": family}]}), family)
            self.assertEqual([], errors("fault-plan.v4", {**base, "faults": [{**fault, "family": family, "params": {"delay_ms": 600000}}]}), family)
            self.assertTrue(errors("fault-plan.v4", {**base, "faults": [{**fault, "family": family, "params": {"delay_ms": 600001}}]}), family)
        for family in ("PARTIAL_EFFECT", "CONTRADICTORY_SOURCES"):
            self.assertTrue(errors("fault-plan.v4", {**base, "faults": [{**fault, "family": family, "params": {"delay_ms": 1}}]}), family)

    def test_a_family_is_never_a_mock_case_fault(self) -> None:
        plan = {"fault_plan_id": "fp_x", "scenario_id": "SCN-X-001", "seed": 1, "deterministic": True, "source": "MOCK_CASE", "faults": [{"target": "mock-case", "operation": "create_case", "family": "PARTIAL_EFFECT"}]}
        self.assertTrue(errors("fault-plan.v4", plan))

    def test_the_mapping_names_every_v1_to_v3_kind_and_the_four_families(self) -> None:
        text = (ROOT / "benchmark" / "fault_plans" / "FAMILIES.md").read_text(encoding="utf-8")
        for fam in FAMILIES:
            self.assertIn(f"`{fam}`", text)
        mapped = re.findall(r"^\| `([A-Za-z_0-9]+)` \| `([A-Z_]+)` \|", text, re.MULTILINE)
        self.assertEqual({"apply_partial": "PARTIAL_EFFECT", "DEBIT_WITHOUT_CREDIT": "PARTIAL_EFFECT", "contradictory_settlement": "CONTRADICTORY_SOURCES", "SPLIT_STATE": "CONTRADICTORY_SOURCES",
                          "DELAYED_REVERSAL": "DELAYED_COMPENSATION", "status_lag": "DELAYED_FINALITY", "DELAYED_SETTLEMENT": "DELAYED_FINALITY", "late_original_success": "DELAYED_FINALITY"}, dict(mapped))
        known = set(schema("fault-plan.v3")["$defs"]["Fault"]["properties"]["kind"]["enum"]) | set(schema("fault-plan.v2")["$defs"]["Fault"]["properties"]["effect"]["enum"])
        for source, family in mapped:
            self.assertIn(source, known, source)
            self.assertIn(family, FAMILIES)


class CoreNeverImportsAFaultPlan(unittest.TestCase):
    def test_no_non_test_source_of_the_core_or_the_model_service_names_one(self) -> None:
        for service in ("core", "model"):
            self.assertEqual([], fault_plan_hits(ROOT / "services" / service), service)

    def test_the_scan_sees_a_planted_reference(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "a").mkdir()
            (root / "a" / "fault-plan.v4.json").write_text("{}", encoding="utf-8")
            (root / "a" / "x.go").write_text('package a\nimport "example.invalid/noema/benchmark/runner"\n', encoding="utf-8")
            (root / "a" / "y.go").write_text('package a\nvar p = "contracts/schemas/fault-plan.v4.json"\n', encoding="utf-8")
            (root / "a" / "z.py").write_text("from benchmark.runner import run\n", encoding="utf-8")
            (root / "a" / "c.go").write_text("package a\n// a fault plan is never read here\n", encoding="utf-8")
            (root / "a" / "t_test.go").write_text('package a\nvar p = "fault-plan"\n', encoding="utf-8")
            self.assertEqual(["a/fault-plan.v4.json: file name", "a/x.go:2", "a/y.go:2", "a/z.py:1"], fault_plan_hits(root))


if __name__ == "__main__":
    unittest.main()
