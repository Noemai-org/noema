"""BEN-12 (the G2 run, step 3; REQ-BEN-004, INV-22): the inputs of the G2 recordings are the texts of the G2 suite and nothing else, and what the core sends for them is what is recorded. SYNTHETIC. Written before the code and seen failing."""
import json
import unittest
from pathlib import Path
from typing import Any

from benchmark.compile_acceptance.fixtures import g2_inputs as regenerated
from benchmark.compile_acceptance.record_only import MAX_CASES, RecordOnlyRefused, load_g2, load_inputs
from benchmark.generator.g2_suite import generate_g2
from benchmark.generator.generate import Suite
from benchmark.replay import g2_inputs
from benchmark.replay.gw1_inputs import canonical

HERE = Path(__file__).resolve().parent


class G2Inputs(unittest.TestCase):
    suite: Suite
    first: dict[str, Any]
    second: dict[str, Any]

    @classmethod
    def setUpClass(cls) -> None:
        cls.suite = generate_g2(g2_inputs.SEED)
        cls.first = json.loads(g2_inputs.PATH.read_text(encoding="utf-8"))
        cls.second = json.loads(g2_inputs.SECOND_PATH.read_text(encoding="utf-8"))

    def test_the_committed_files_equal_a_fresh_export(self) -> None:
        for path, turn in ((g2_inputs.PATH, 1), (g2_inputs.SECOND_PATH, 2)):
            self.assertEqual(path.read_bytes(), canonical(g2_inputs.build(self.suite, turn)) + b"\n", path.name)

    def test_every_case_whose_text_reaches_the_model_is_there_and_no_other(self) -> None:
        refused = {i for i, c in self.suite.cases.items() if any(e["event"].startswith(("edge_refusal:", "principal:non_human")) for e in c["events_timeline"])}
        self.assertEqual({c["case_id"] for c in self.first["cases"]}, set(self.suite.cases) - refused)
        self.assertEqual(refused, {"BEN-AUTH-0003", "BEN-AUTH-0019", "BEN-CLEAN-0013", "BEN-CLEAN-0026", "BEN-AUTH-0901"}, "the edge refuses these before any text is read")
        for case in self.first["cases"]:
            self.assertEqual(case["utterances"], [{"turn": 1, "text": self.suite.cases[case["case_id"]]["utterances"][0]["text"]}])

    def test_a_second_turn_that_says_something_new_is_recorded_and_a_repeat_is_not(self) -> None:
        self.assertEqual({c["case_id"]: c["utterances"] for c in self.second["cases"]},
                         {i: [{"turn": 2, "text": c["utterances"][1]["text"]}] for i, c in self.suite.cases.items() if len(c["utterances"]) == 2 and c["utterances"][1]["text"] != c["utterances"][0]["text"]})
        self.assertTrue(self.second["cases"])

    def test_no_expectation_and_no_oracle_reference(self) -> None:
        for path in (g2_inputs.PATH, g2_inputs.SECOND_PATH):
            text = path.read_text(encoding="utf-8")
            for word in ("expected", "oracle", "fault_plan", "forbidden", "events_timeline"):
                self.assertNotIn(f'"{word}', text)

    def test_the_loader_takes_both_files_with_what_the_core_sends(self) -> None:
        loaded = load_g2()
        self.assertEqual(len(loaded), len(self.first["cases"]) + len(self.second["cases"]))
        for item in loaded:
            self.assertEqual(item.canonical["text"], item.text)

    def test_the_other_runs_keep_their_limit(self) -> None:
        self.assertEqual(MAX_CASES, 20)
        with self.assertRaises(RecordOnlyRefused):
            load_inputs(g2_inputs.PATH)

    def test_the_recordings_are_reduced_against_both_turns(self) -> None:
        found = regenerated()
        self.assertEqual(found["BEN-SESS-0001"], [u["text"] for u in self.suite.cases["BEN-SESS-0001"]["utterances"]])
        self.assertEqual(set(found), {c["case_id"] for c in self.first["cases"]})


if __name__ == "__main__":
    unittest.main()
