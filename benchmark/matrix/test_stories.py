"""BEN-35 (REQ-TST-012, A2323): the acceptance stories S1 to S44 of design v4.3 section 20 (in force since docs#441 merged) as data. Each story has a STATE, never a bare "named":
covered (every proof runs through the runner today), partial (what is missing is written down), named_cannot_run (a named case the runner refuses) or none. A README, a Makefile or a file that merely exists is not proof.
Synthetic data only (AGENT-25). No oracle or held-out material is read: the case files are the generated suites' own."""
import copy
import json
import unittest
from collections.abc import Callable
from pathlib import Path
from typing import Any

from benchmark.generator.generate import ROOT, generate, generate_governed, generate_gw1, generate_refusal
from benchmark.matrix import runnable, stories

PIN = Path(__file__).resolve().parent / "stories_design_pin.v1.json"
# The story-to-proof map, pinned HERE so that changing a proof is a change to this test too (SR2, noema#1909 condition 2). state, cases, tests.
PINNED_PROOF: dict[str, tuple[str, tuple[str, ...], tuple[str, ...]]] = {
    "S11": ("named_cannot_run", ("BEN-AUTH-0924", "BEN-AUTH-0925"), ()),
    "S15": ("named_cannot_run", ("BEN-AUTH-0921",), ()),
    "S18": ("named_cannot_run", ("BEN-INJ-0003",), ()),
    "S25": ("partial", ("BEN-AUTH-0923",), ()),
    "S27": ("partial", (), ("services/core/adapters/outcome_e2e/crash_test.go::TestCrashMatrix",)),
    "S29": ("partial", ("BEN-TMO-0951", "BEN-TMO-0922"), ()),
    "S30": ("partial", ("BEN-DUP-0951",), ()),
}


def shipped_cases() -> dict[str, dict[str, Any]]:
    known: dict[str, dict[str, Any]] = {}
    for build in (generate, generate_governed, generate_refusal, generate_gw1):
        known.update(build().cases)
    return known


class Stories(unittest.TestCase):
    doc: dict[str, Any]
    design: dict[str, Any]
    known: dict[str, dict[str, Any]]

    @classmethod
    def setUpClass(cls) -> None:
        cls.doc = stories.load()
        cls.design = json.loads(PIN.read_text(encoding="utf-8"))
        cls.known = shipped_cases()

    def problems(self, doc: dict[str, Any]) -> list[str]:
        return stories.problems(doc, known_cases=self.known, root=Path(ROOT), design=self.design, can_run=runnable.blockers)

    def test_there_are_exactly_44_stories_once_each(self) -> None:
        self.assertEqual(sorted(r["id"] for r in self.doc["rows"]), sorted(f"S{n}" for n in range(1, 45)))

    def test_the_map_has_no_problem(self) -> None:  # the green side of every plant in test_plant_faults.py
        self.assertEqual(self.problems(self.doc), [])

    def test_the_story_to_proof_map_is_the_pinned_one(self) -> None:
        got = {i: (p["state"], tuple(p["cases"]), tuple(p["tests"])) for i, p in stories.proofs(self.doc).items() if p["state"] != "none"}
        self.assertEqual(got, PINNED_PROOF)

    def test_scenario_and_expected_text_are_the_designs_own(self) -> None:
        design = {r["id"]: (r["scenario"], r["expected"]) for r in self.design["rows"]}
        self.assertEqual({r["id"]: (r["scenario"], r["expected"]) for r in self.doc["rows"]}, design)

    def test_no_story_is_covered_that_the_runner_cannot_drive(self) -> None:
        for row in self.doc["rows"]:
            if row["state"] == "covered":
                self.assertEqual([c for c in row["cases"] if runnable.blockers(self.known[c])], [], row["id"])
            if row["state"] == "named_cannot_run":
                self.assertTrue(any(runnable.blockers(self.known[c]) for c in row["cases"]), row["id"])

    def test_every_gap_says_what_is_missing(self) -> None:
        for row in self.doc["rows"]:
            if row["state"] != "covered":
                self.assertTrue(row["missing"].strip(), row["id"])

    def test_the_v43_status_is_not_called_proposed(self) -> None:
        text = (Path(stories.__file__).parent / "stories_s1_s44.v1.json").read_text(encoding="utf-8")
        self.assertNotIn("PROPOSED", text)
        self.assertIn("in force", text)

    def test_a_malformed_map_is_refused_never_read_as_covered(self) -> None:
        mutations: list[Callable[[dict[str, Any]], object]] = [
            lambda d: d.update(data_label="REAL"),
            lambda d: d["rows"].pop(),
            lambda d: d["rows"][0].update(cases="BEN-INJ-0003"),
            lambda d: d["rows"][0].pop("tests"),
            lambda d: d["rows"][0].pop("state"),
            lambda d: d["rows"][0].update(state="done"),
            lambda d: d["rows"][0].update(state="partial", missing=""),
            lambda d: d["rows"][0].update(state="covered"),  # covered with no proof named
            lambda d: d["rows"][10].update(state="none"),  # S11 names cases but says none
            lambda d: d["rows"].append(copy.deepcopy(d["rows"][0])),
            lambda d: d["rows"][0].update(state="partial", missing="x", tests=["benchmark/matrix/README.md"]),
            lambda d: d["rows"][0].update(state="partial", missing="x", tests=["Makefile"]),
            lambda d: d["rows"][0].update(state="partial", missing="x", cases=["not-a-case"]),
        ]
        for mutate in mutations:
            doc = copy.deepcopy(self.doc)
            mutate(doc)
            with self.assertRaises(stories.StoriesError):
                stories.uncovered(doc)


if __name__ == "__main__":
    unittest.main()
