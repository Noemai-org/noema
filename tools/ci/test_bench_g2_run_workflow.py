"""The evidence run of gate G2 (A2267; BEN-12): dispatched by hand, on main's own commit with a clean tree, free, and never a pass when it did not run, did not finish or was not scanned. The steps' own scripts are run here with doubles
in place of git, date and the G2 script. Usage: python3 -m unittest tools.ci.test_bench_g2_run_workflow (needs PyYAML)"""
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import yamlload  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
WORKFLOWS = ROOT / ".github" / "workflows"
SHA = "a" * 40


class TheWorkflow(unittest.TestCase):
    def setUp(self) -> None:
        self.text = (WORKFLOWS / "bench-g2-run.yml").read_text(encoding="utf-8")
        self.doc = yamlload.load(self.text, "bench-g2-run.yml")
        self.job = self.doc["jobs"]["g2"]
        self.dir = Path(tempfile.mkdtemp())
        self.addCleanup(subprocess.run, ["rm", "-rf", str(self.dir)], check=True)
        (self.dir / "bin").mkdir()

    def step(self, starts: str) -> str:
        return next(str(s["run"]) for s in self.job["steps"] if str(s.get("name", "")).startswith(starts))

    def do(self, script: str, doubles: dict[str, str], **env: str) -> tuple[int, str]:
        for name, body in doubles.items():
            (self.dir / "bin" / name).write_text(f"#!/bin/sh\n{body}\n", encoding="utf-8")
            (self.dir / "bin" / name).chmod(0o755)
        summary = self.dir / "summary"
        summary.touch()
        done = subprocess.run(["bash", "-e", "-c", script], cwd=self.dir, capture_output=True, text=True, timeout=30, check=False,
                              env={"PATH": f"{self.dir}/bin:/usr/bin:/bin", "GITHUB_SHA": SHA, "GITHUB_OUTPUT": str(self.dir / "output"), "GITHUB_STEP_SUMMARY": str(summary), "RUNNER_TEMP": str(self.dir), **env})
        return done.returncode, done.stdout + done.stderr

    def test_it_is_by_hand_only_with_no_input_no_secret_and_a_read_only_token(self) -> None:
        self.assertEqual(self.doc.get("on", self.doc.get(True)), {"workflow_dispatch": None})
        self.assertEqual(self.doc["permissions"], {"contents": "read"})
        for word in ("secrets.", "environment:", "API_KEY", "heldout"):
            self.assertNotIn(word, self.text)

    def test_only_mains_commit_with_a_clean_tree_in_the_morning_starts(self) -> None:
        script = self.step("Refuse any commit but main's")
        at = [i for i, s in enumerate(self.job["steps"]) if str(s.get("name", "")).startswith("Refuse any commit")]
        self.assertEqual(at, [1], "before anything is built")
        def ends(ref: str = "refs/heads/main", head: str = SHA, dirty: str = "", now: str = "0800") -> int:
            code, said = self.do(script, {"git": f'case "$1" in rev-parse) echo {head} ;; status) printf "%s" "{dirty}" ;; esac', "date": f"echo {now}"}, GITHUB_REF=ref)
            self.assertEqual("NOT RUN" in said, code != 0, said)
            return code
        self.assertEqual([ends(), ends(now="0630"), ends(now="0930")], [0, 0, 0])
        self.assertEqual([ends(ref="refs/heads/release/G2-bench"), ends(ref="refs/tags/main"), ends(head="b" * 40), ends(dirty=" M packs/x.json"), ends(now="0629"), ends(now="0931"), ends(now="1500")], [3] * 7)

    def test_it_runs_the_recorded_side_whole_and_scores_against_the_whole_suite(self) -> None:
        self.assertIn("sh benchmark/g2_run.sh recorded > ", self.step("Run the recorded G2 cases"))
        self.assertNotRegex(self.text, r"g2_run\.sh (rehearsal|recorded +--)")
        self.assertIn("--whole-suite /bench-out/g2-suite/manifest.json", (ROOT / "benchmark" / "g2_run.sh").read_text(encoding="utf-8"))

    def test_the_scripts_exit_code_and_run_id_reach_the_result(self) -> None:
        (self.dir / "benchmark").mkdir()
        (self.dir / "benchmark" / "g2_run.sh").write_text("mkdir -p benchmark/out/g2-20270101T080000Z-passes benchmark/out/g2-suite; echo said; exit 7\n", encoding="utf-8")
        code, said = self.do(self.step("Run the recorded G2 cases"), {"date": "echo 0900"})
        self.assertEqual((code, said), (0, ""), "nothing is shown before the leak scan")
        self.assertEqual((self.dir / "output").read_text().split(), ["code=7", "id=g2-20270101T080000Z", "ended=0900"])

    def test_what_is_uploaded_is_what_was_scanned(self) -> None:
        for part in ("g2-1/results", "g2-1-passes/1", "g2-1-score", "joblog", "idp"):
            (self.dir / "benchmark" / "out" / part).mkdir(parents=True)
        (self.dir / "benchmark" / "out" / "g2-1.txt").touch()
        code, _ = self.do(self.step("Leak scan"), {"python3": f'echo "$@" > {self.dir}/scanned; exit 0'}, ID="g2-1")
        self.assertEqual((code, (self.dir / "output").read_text()), (0, "scan=0\n"))
        self.assertEqual(sorted(p.name for p in (self.dir / "benchmark" / "out" / "evidence").iterdir()), ["g2-1", "g2-1-passes", "g2-1-score", "g2-1.txt", "joblog"], "the sign-in material stays behind")
        upload = next(s for s in self.job["steps"] if "upload-artifact" in str(s.get("uses", "")))
        self.assertEqual((self.dir / "scanned").read_text().split()[-1] + "/", upload["with"]["path"])
        self.assertEqual(upload["if"], "always() && steps.scan.outputs.scan == '0'")

    def test_only_a_finished_handled_clean_scanned_run_inside_the_morning_passes(self) -> None:
        script = self.step("Summary and result")
        (self.dir / "benchmark" / "out" / "evidence" / "joblog").mkdir(parents=True)
        (self.dir / "benchmark" / "out" / "evidence" / "joblog" / "g2_run.log").write_text("the log\n", encoding="utf-8")
        good = {"CODE": "0", "ID": "g2-1", "ENDED": "0945", "CLEAN": "1", "SCAN": "0"}
        self.assertEqual(self.do(script, {}, **good)[0], 0)
        for change in ({"CODE": "1"}, {"CODE": "3"}, {"CODE": ""}, {"ENDED": "1101"}, {"ENDED": ""}, {"CLEAN": "0"}, {"CLEAN": ""}, {"SCAN": "1"}, {"SCAN": ""}):
            with self.subTest(change):
                code, said = self.do(script, {}, **{**good, **change})
                self.assertEqual((code, "the log" in said), (1, change.get("SCAN", "0") == "0"), said)
        self.assertNotIn("G2 passed", (self.dir / "summary").read_text())

    def test_the_operators_values_are_the_governed_stacks(self) -> None:  # A2233: one approved set, and no other
        governed = yamlload.load((WORKFLOWS / "bench-gw1-stack.yml").read_text(encoding="utf-8"), "bench-gw1-stack.yml")["jobs"]["gw1-stack"]["env"]
        names = [n for n in governed if n.startswith("NOEMA_OPS_OPERATOR_")]
        self.assertEqual((len(names), {n: governed[n] for n in names}), (5, {n: v for n, v in self.job["env"].items() if n.startswith("NOEMA_OPS_OPERATOR_")}))


if __name__ == "__main__":
    unittest.main()
