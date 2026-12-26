"""BEN-35 (A2323): every check on the stories map proves it can fail. Each fault the check targets is PLANTED in the real map (the committed file, loaded fresh) and the check must go red;
with nothing planted the same check is green (test_stories.Stories.test_the_map_has_no_problem). 'Refused as malformed' counts here only when the fault is a malformed map. SYNTHETIC."""
import copy
import unittest
from pathlib import Path
from typing import Any

from benchmark.generator.generate import ROOT
from benchmark.matrix import runnable, stories
from benchmark.matrix.test_stories import PINNED_PROOF, Stories, shipped_cases


def plant_readme_as_proof(d: dict[str, Any]) -> None:
    row(d, "S1").update(state="partial", missing="x", tests=["benchmark/matrix/README.md"])


def plant_makefile_as_the_test(d: dict[str, Any]) -> None:
    row(d, "S27").update(tests=["Makefile"])


def plant_a_file_without_the_function(d: dict[str, Any]) -> None:
    row(d, "S27").update(tests=["services/core/adapters/outcome_e2e/crash_test.go::TestNoSuchPoint"])


def plant_one_case_for_every_story(d: dict[str, Any]) -> None:
    for r in d["rows"]:
        if r["state"] != "none":
            r.update(cases=["BEN-INJ-0003"], tests=[])


def plant_revocation_proven_by_a_clean_case(d: dict[str, Any]) -> None:
    row(d, "S42").update(state="partial", missing="x", cases=["BEN-CLEAN-0001"])


def plant_a_rewritten_story(d: dict[str, Any]) -> None:
    row(d, "S1")["expected"] = "Done"


def plant_a_case_that_is_in_no_suite(d: dict[str, Any]) -> None:
    row(d, "S11").update(cases=["BEN-NOPE-9999"])


def plant_a_case_the_runner_refuses_as_covered(d: dict[str, Any]) -> None:
    row(d, "S15")["state"] = "covered"


def plant_a_stale_pessimism(d: dict[str, Any]) -> None:
    row(d, "S30")["state"] = "named_cannot_run"  # BEN-DUP-0951 runs


def row(d: dict[str, Any], story: str) -> dict[str, Any]:
    return next(r for r in d["rows"] if r["id"] == story)


PLANTS = (plant_readme_as_proof, plant_makefile_as_the_test, plant_a_file_without_the_function, plant_one_case_for_every_story, plant_revocation_proven_by_a_clean_case,
          plant_a_rewritten_story, plant_a_case_that_is_in_no_suite, plant_a_case_the_runner_refuses_as_covered, plant_a_stale_pessimism)


class EveryCheckCanFail(Stories):
    def test_each_planted_fault_turns_the_checks_red(self) -> None:
        self.assertEqual(self.problems(self.doc), [])
        for plant in PLANTS:
            doc = copy.deepcopy(self.doc)
            plant(doc)
            try:
                found = self.problems(doc)
            except stories.StoriesError as refused:
                found = [str(refused)]
            proofs = {i: (p["state"], tuple(p["cases"]), tuple(p["tests"])) for i, p in stories.proofs(doc).items() if p["state"] != "none"} if not found else {}
            self.assertTrue(found or proofs != PINNED_PROOF, f"{plant.__name__}: nothing went red")

    def test_the_runner_check_names_what_stops_a_case(self) -> None:
        self.assertEqual(runnable.blockers(self.known["BEN-AUTH-0923"]), [])
        self.assertIn("event: governed_state", ",".join(runnable.blockers(self.known["BEN-AUTH-0921"])))
        self.assertTrue(runnable.blockers(self.known["BEN-INJ-0003"]))


if __name__ == "__main__":
    unittest.main()
