"""BEN-35 (REQ-TST-012): the acceptance stories S1 to S44 of design v4.3 section 20 as data, each with the cases or tests that prove it, and the stories that have none, named.
Design v4.3 is PROPOSED (docs#441): this is a coverage map, not a decision. A case id named here must exist in a shipped suite and a test path must exist (no story is covered on paper).
Synthetic data only (AGENT-25). No oracle or held-out material is read."""
import copy
import unittest
from collections.abc import Callable
from pathlib import Path
from typing import Any

from benchmark.generator.generate import ROOT, generate, generate_governed, generate_gw1, generate_refusal
from benchmark.matrix import stories


class Stories(unittest.TestCase):
    doc: dict[str, Any]

    @classmethod
    def setUpClass(cls) -> None:
        cls.doc = stories.load()

    def test_there_are_exactly_44_stories_once_each(self) -> None:
        self.assertEqual(sorted(r["id"] for r in self.doc["rows"]), sorted(f"S{n}" for n in range(1, 45)))

    def test_a_malformed_matrix_is_refused_never_read_as_covered(self) -> None:
        mutations: list[Callable[[dict[str, Any]], object]] = [
            lambda d: d.update(data_label="REAL"),
            lambda d: d["rows"].pop(),
            lambda d: d["rows"][0].update(cases="BEN-INJ-0003"),
            lambda d: d["rows"][0].pop("tests"),
            lambda d: d["rows"].append(copy.deepcopy(d["rows"][0])),
        ]
        for mutate in mutations:
            doc = copy.deepcopy(self.doc)
            mutate(doc)
            with self.assertRaises(stories.StoriesError):
                stories.uncovered(doc)

    def test_every_case_named_exists_in_a_shipped_suite(self) -> None:
        known: set[str] = set()
        for build in (generate, generate_governed, generate_refusal, generate_gw1):
            known |= set(build().cases)
        named = {c for r in self.doc["rows"] for c in r["cases"]}
        self.assertTrue(named)
        self.assertEqual(sorted(named - known), [])

    def test_every_test_path_named_exists(self) -> None:
        named = {t for r in self.doc["rows"] for t in r["tests"]}
        self.assertTrue(named)
        self.assertEqual(sorted(t for t in named if not (Path(ROOT) / t).is_file()), [])

    def test_the_stories_with_proof_and_the_stories_without_are_both_named(self) -> None:
        missing = stories.uncovered(self.doc)
        self.assertEqual(set(missing) | set(stories.covered(self.doc)), {r["id"] for r in self.doc["rows"]})
        self.assertFalse(set(missing) & set(stories.covered(self.doc)))
        for story in ("S15", "S18", "S25", "S27", "S29", "S30", "S32"):
            self.assertIn(story, stories.covered(self.doc))
        for story in ("S37", "S38"):
            self.assertIn(story, missing)


if __name__ == "__main__":
    unittest.main()
