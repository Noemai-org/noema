"""BEN-12 (the G2 run, step 3): the G2 run is selected by story and does not start without a recorded answer for every request. SYNTHETIC. Written before the code and seen failing."""
import io
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path

from benchmark.generator.g2_families import G2_STORIES
from benchmark.generator.g2_suite import generate_g2
from benchmark.generator.generate import Suite, generate, write
from benchmark.scoring.judge import Judgement
from benchmark.scoring.story_table import of_the_whole_suite, story_table
from benchmark.suites import g2

ROOT = Path(__file__).resolve().parents[2]


class Selection(unittest.TestCase):
    tmp: Path
    suite: Suite

    @classmethod
    def setUpClass(cls) -> None:
        folder = tempfile.TemporaryDirectory()
        cls.addClassCleanup(folder.cleanup)
        cls.tmp = Path(folder.name)
        cls.suite = generate_g2()
        write(cls.suite, cls.tmp / "g2")
        write(generate(), cls.tmp / "v1")

    def pick(self, *extra: str, answered: dict[str, bool] | None = None, suite: str = "g2") -> tuple[int, list[str], str]:
        chosen, out, err = self.tmp / "chosen.txt", io.StringIO(), io.StringIO()
        chosen.unlink(missing_ok=True)
        with redirect_stdout(out), redirect_stderr(err):
            code = g2.main(["--suite", str(self.tmp / suite), "--out", str(chosen), *extra], covered=lambda _: answered or {})
        return code, chosen.read_text().split() if chosen.is_file() else [], out.getvalue() + err.getvalue()

    def test_the_run_counts_an_escalate_only_with_a_verified_handoff(self) -> None:
        """A2162: the scorer of the G2 run judges each ESCALATE by rule 2, from the Records of the same run."""
        script = (Path(__file__).resolve().parents[1] / "g2_run.sh").read_text(encoding="utf-8")
        scoring = script[script.index("-m benchmark.scoring"):].split("|| code=$?")[0]
        self.assertIn('--escalate-rule 2 --reconstructions "/bench-out/$id/reconstructions.json"', scoring)

    def test_every_story_is_named_with_its_cases(self) -> None:
        code, chosen, said = self.pick("--rehearsal")
        self.assertEqual((code, chosen), (0, sorted(self.suite.cases)))
        self.assertIn("SYNTHETIC REHEARSAL", said)
        for story in G2_STORIES:
            self.assertIn(f"{story}: BEN-", said)

    def test_the_smoke_has_a_case_of_every_story(self) -> None:
        _, chosen, _ = self.pick("--rehearsal", "--smoke")
        covers = {e["case_id"]: set(e["covers"]) for e in self.suite.manifest["cases"]}
        self.assertLessEqual(len(chosen), len(G2_STORIES))
        self.assertEqual(set(G2_STORIES) - set().union(*(covers[i] for i in chosen)), set())
        self.assertTrue(all("US-13" in covers[i] for i in self.pick("--rehearsal", "--story", "US-13")[1]))

    def test_a_run_of_a_part_of_the_suite_shows_no_pass_of_the_gate_a_story_or_a_family(self) -> None:
        """Noema#1811 (AGENT-21, REQ-BEN-002): every selected case is handled, and still nothing in the table of `--smoke` or `--story` reads as a pass. US-10 has cases that such a run leaves out."""
        entries = {e["case_id"]: e for e in self.suite.manifest["cases"]}
        for extra, part in (((), False), (("--smoke",), True), (("--story", "US-10"), True)):
            chosen = self.pick("--rehearsal", *extra)[1]
            handled = [Judgement(case_id=i, severity="S", completed=True, problem=None, handled=True, reasons=(), gates=()) for i in chosen]
            table = of_the_whole_suite(story_table(handled, {"cases": [entries[i] for i in chosen]}, {i: self.suite.cases[i]["families"] for i in chosen}), chosen, set(entries))
            passes = [name for rows in (table["stories"], table["families"]) for name, row in rows.items() if row["status"] == "PASS"]
            with self.subTest(extra):
                self.assertEqual((not part, not part), (table["g2"]["status"] == "ALL_PASS", bool(passes)), f"{table['g2']['status']}; {passes}")

    def test_one_case_without_a_recorded_answer_stops_the_run(self) -> None:
        everything = dict.fromkeys(self.suite.cases, True)
        code, chosen, _ = self.pick("--recordings", "x", answered=everything)
        self.assertEqual((code, len(chosen)), (0, len(self.suite.cases)))
        code, chosen, said = self.pick("--recordings", "x", answered={**everything, "BEN-AMB-0001": False})
        self.assertEqual((code, chosen), (1, []))
        self.assertIn("1 of 50 cases have a model request with no recorded answer: BEN-AMB-0001", said)
        code, chosen, said = self.pick("--recordings", "x")
        self.assertEqual((code, chosen), (1, []))
        self.assertNotIn("BEN-CLEAN-0013", said.split("error:")[1], "the edge refuses it before any text is read, so it needs no recording")

    def test_another_suite_and_neither_side_are_bad_input(self) -> None:
        self.assertEqual(self.pick("--rehearsal", suite="v1")[0], 2)
        with self.assertRaises(SystemExit), redirect_stderr(io.StringIO()):
            g2.main(["--suite", str(self.tmp / "g2"), "--out", str(self.tmp / "x")])


class TheStack(unittest.TestCase):
    def test_the_recordings_are_mounted_where_none_exist_yet_and_a_missing_folder_stops_the_start(self) -> None:
        overlay = (ROOT / "deploy" / "compose" / "bench-g2-model.yml").read_text(encoding="utf-8")
        for source, target in (("../../services/model/tests/fixtures/replay/g2-compile", "/run/replay"), ("./bench-g2-model-compile.json", "/run/compile/compile.json")):
            self.assertIn(f"source: {source}\n        target: {target}\n        read_only: true\n        bind:\n          create_host_path: false", overlay)
        self.assertNotIn("NOEMA_MODEL_PROVIDER_PROFILE", overlay, "the base file's replay profile stands: no provider is called")


if __name__ == "__main__":
    unittest.main()
