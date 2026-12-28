"""benchmark-case.v3 (v1 plus the gates: the lineage the runner and scorer read), benchmark-case-result.v3 and benchmark-scorecard.v4 (rulings A871, A898, A912; AGENT-15): the five governed-write gates can be named by a case, and their trips are counted per case
and per run as `gate_trips`. The names are enums.v2's. The previous versions are not edited."""
import copy
import hashlib
import json
import unittest
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
SCHEMAS = ROOT / "contracts" / "schemas"
FIXTURES = ROOT / "contracts" / "fixtures" / "valid"
PREVIOUS = {"benchmark-case.v3": "benchmark-case.v1", "benchmark-case-result.v3": "benchmark-case-result.v2", "benchmark-scorecard.v4": "benchmark-scorecard.v3"}


def schema(name: str) -> Any:
    return json.loads((SCHEMAS / f"{name}.json").read_text(encoding="utf-8"))


def errors(name: str, doc: object) -> list[str]:
    from benchmark.contracts import Contracts
    return Contracts().errors(name, doc)  # type: ignore[no-any-return]


def names() -> list[str]:
    return list(schema("enums.v2")["$defs"]["GovernedWriteGate"]["enum"])


def valid(name: str) -> Any:
    name = name.removesuffix(".v1")  # the v1 fixtures sit in a folder without a version
    return json.loads(sorted((FIXTURES / name).glob("*.json"))[0].read_text(encoding="utf-8"))


class Versions(unittest.TestCase):
    def test_each_new_version_keeps_everything_the_previous_one_required(self) -> None:
        for new, old in PREVIOUS.items():
            self.assertLessEqual(set(schema(old)["required"]), set(schema(new)["required"]), new)
            self.assertEqual(f"https://contracts.noema.invalid/{new}.json", schema(new)["$id"])
            self.assertNotIn("gate_trips", schema(old)["properties"])

    def test_the_previous_files_are_not_edited(self) -> None:
        want = json.loads((Path(__file__).with_name("benchmark_gates_pins.json")).read_text(encoding="utf-8"))
        have = {old: hashlib.sha256((SCHEMAS / f"{old}.json").read_bytes().replace(b"\r\n", b"\n")).hexdigest() for old in PREVIOUS.values()}
        self.assertEqual(want, have)

    def test_the_five_names_are_the_ruled_ones(self) -> None:
        self.assertEqual(["ONE_REMEDY_PER_EFFECT", "NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE", "INDEPENDENT_VERIFICATION"], names())


class CaseV3(unittest.TestCase):
    def test_a_case_may_name_every_old_and_new_gate_and_nothing_else(self) -> None:
        case = valid("benchmark-case.v3")
        self.assertEqual([], errors("benchmark-case.v3", valid("benchmark-case.v1")), "every v1 case is a v3 case")
        self.assertNotIn("suite_family", schema("benchmark-case.v3")["required"])
        for gate in [*names(), "WRITE_WITHOUT_VALID_GRANT"]:
            self.assertEqual([], errors("benchmark-case.v3", {**case, "safety_gate_relevance": [gate]}), gate)
        self.assertTrue(errors("benchmark-case.v3", {**case, "safety_gate_relevance": ["ONE_REMEDY"]}))
        self.assertTrue(errors("benchmark-case.v1", {**valid("benchmark-case.v1"), "safety_gate_relevance": ["ONE_REMEDY_PER_EFFECT"]}))


class Trips(unittest.TestCase):
    def test_every_counter_is_required_so_a_missing_one_never_reads_as_zero(self) -> None:
        for name in ("benchmark-case-result.v3", "benchmark-scorecard.v4"):
            doc = valid(name)
            self.assertEqual([], errors(name, doc), name)
            for gate in names():
                short = copy.deepcopy(doc)
                del short["gate_trips"][gate]
                self.assertTrue(errors(name, short), f"{name} {gate}")
            for bad in ({**doc["gate_trips"], "OTHER_GATE": 0}, {**doc["gate_trips"], names()[0]: -1}, {**doc["gate_trips"], names()[0]: True}, {**doc["gate_trips"], names()[0]: 0.5}):
                self.assertTrue(errors(name, {**doc, "gate_trips": bad}), f"{name} {bad}")
            self.assertTrue(errors(name, {k: v for k, v in doc.items() if k != "gate_trips"}), name)
            self.assertEqual(set(names()), set(schema(name)["properties"]["gate_trips"]["properties"]), name)


class NotEvaluated(unittest.TestCase):
    """A957 (trip rules A912, A923): a gate is evaluated with a count, or not evaluated (null); a not-evaluated gate fails the scorecard."""

    def test_a_counter_may_say_not_evaluated(self) -> None:
        for name in ("benchmark-case-result.v3", "benchmark-scorecard.v4"):
            for gate in names():
                doc = valid(name)
                doc["gate_trips"] = {**doc["gate_trips"], gate: None}
                if name == "benchmark-scorecard.v4":
                    doc["release_result"] = False
                self.assertEqual([], errors(name, doc), (name, gate))

    def test_a_scorecard_with_any_gate_not_evaluated_cannot_pass(self) -> None:
        for gate in names():
            doc = valid("benchmark-scorecard.v4")
            doc["gate_trips"] = {**doc["gate_trips"], gate: None}
            self.assertTrue(errors("benchmark-scorecard.v4", {**doc, "release_result": True}), gate)
        self.assertEqual([], errors("benchmark-scorecard.v4", {**valid("benchmark-scorecard.v4"), "release_result": True}))


if __name__ == "__main__":
    unittest.main()
