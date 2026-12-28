"""The evidence run of gate G2 (A2267; BEN-12): dispatched by hand, on main's own commit with a clean tree, free, and never a pass when it did not run, did not finish or was not scanned. The steps' own scripts are run here with doubles
in place of git, date and the G2 script. Usage: python3 -m unittest benchmark.suites.test_g2_run_workflow"""
import json
import re
import subprocess
import tempfile
import unittest
from datetime import UTC, datetime, timedelta, timezone
from pathlib import Path

from benchmark.fixtures.standin import CLOCK_START
from benchmark.generator.__main__ import main as generate

ROOT = Path(__file__).resolve().parents[2]
WORKFLOWS = ROOT / ".github" / "workflows"
SHA = "a" * 40


def block(text: str, key: str) -> list[str]:
    """The lines under `key`, less their own indent. The benchmark's locked packages hold no YAML parser (AGENT-14), so a file is read as it is laid out; one laid out in another way fails here."""
    found = re.findall(rf"(?m)^( *){re.escape(key)}(?: #.*)?\n((?:(?:\1 +.*)?\n)+)", text)
    if len(found) != 1:
        raise AssertionError(f"{key} is there {len(found)} times")
    lines = [line for line in found[0][1].splitlines() if line.strip()]
    return [line[len(lines[0]) - len(lines[0].lstrip()):] for line in lines]


def settings(text: str, key: str) -> dict[str, str]:
    """The settings under `key`, each once."""
    pairs = [re.fullmatch(r"([A-Za-z0-9_-]+): *(\"[^\"]*\"|[^\"#]*?)(?: +#.*)?", line) for line in block(text, key) if not line.startswith("#")]
    found = [(m[1], m[2].strip('"')) for m in pairs if m]
    if len(found) != len(pairs) or len(dict(found)) != len(found):
        raise AssertionError(f"{key} holds something else than settings, or one twice")
    return dict(found)


class TheWorkflow(unittest.TestCase):
    def setUp(self) -> None:
        self.text = (WORKFLOWS / "bench-g2-run.yml").read_text(encoding="utf-8")
        self.steps = ["- " + step for step in "\n".join(block(self.text, "steps:")).split("\n- ")]
        self.steps[0] = self.steps[0].removeprefix("- ")
        self.dir = Path(tempfile.mkdtemp())
        self.addCleanup(subprocess.run, ["rm", "-rf", str(self.dir)], check=True)
        (self.dir / "bin").mkdir()

    def step(self, starts: str) -> str:
        return "\n".join(block(self.named(starts) + "\n", "run: |")) + "\n"

    def named(self, starts: str) -> str:
        return next(step for step in self.steps if re.search(rf"(?m)^(- |  )name: {re.escape(starts)}", step))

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
        self.assertEqual(block(self.text, "on:"), ["workflow_dispatch:"])
        self.assertEqual(settings(self.text, "permissions:"), {"contents": "read"})
        for word in ("secrets.", "environment:", "API_KEY", "heldout"):
            self.assertNotIn(word, self.text)

    def stack_clock(self, real: datetime) -> datetime:
        """What the clock of the stack says when the cases start, for a job that starts at `real`: the synthetic start of the job's span (tools/ci/gw1_synthetic_step.sh) if the run step is inside one, else the runner's own."""
        begins = [i for i, step in enumerate(self.steps) if "gw1_synthetic_step.sh begin " in step]
        runs = [i for i, step in enumerate(self.steps) if re.search(r"(?m)^(- |  )name: Run the recorded G2 cases", step)]
        if not begins or begins[0] > runs[0] or "\n  shell: bash tools/ci/gw1_synthetic_step.sh {0}" not in self.steps[runs[0]]:
            return real
        (self.dir / "tools" / "ci").mkdir(parents=True, exist_ok=True)
        (self.dir / "tools" / "ci" / "gw1_synthetic_step.sh").write_text('echo "$2" > begun\n', encoding="utf-8")
        code, said = self.do(self.step("Begin the synthetic clock span"), {"date": f'exec /bin/date -d "{real.isoformat()}" "$@"'}, GITHUB_ENV=str(self.dir / "env"))
        self.assertEqual(code, 0, said)
        return datetime.fromisoformat((self.dir / "begun").read_text().strip())

    def test_this_morning_means_the_same_payments_whenever_the_job_starts(self) -> None:
        """US-02, US-11 (A2317, OD-P-329): the cases say "this morning", so the payments that the pack's own morning holds are the ones it holds at the fixtures' instant, from the first minute of the job to the last, whatever the hour."""
        self.assertEqual(generate(["g2", "--out", str(self.dir / "g2")]), 0)
        ages = {(path.name, tx["ref"]): tx["age_minutes"] for path in sorted((self.dir / "g2" / "fixtures").glob("*.json")) for tx in json.loads(path.read_text(encoding="utf-8"))["transactions"]}
        lexicon = json.loads((ROOT / "packs" / "fintech" / "lexicons" / "fin.lex.en_ng.json").read_text(encoding="utf-8"))
        phrase = next(p for p in lexicon["relative_times"] if p["phrase"] == "this morning")
        zone = timezone(timedelta(minutes=lexicon["utc_offset_minutes"]))

        def this_morning(now: datetime) -> set[tuple[str, str]]:
            made = {key: (now - timedelta(minutes=age)).astimezone(zone) for key, age in ages.items()}
            return {key for key, at in made.items() if at.date() == now.astimezone(zone).date() and phrase["from"] <= at.strftime("%H:%M") < phrase["to"]}

        meant = this_morning(datetime.fromisoformat(CLOCK_START))
        self.assertGreater(len(meant), 48, "each case's payments")
        length = timedelta(minutes=int(next(line for line in block(self.text, "g2:") if line.startswith("timeout-minutes: ")).split()[1]))
        for hour, minute in ((8, 0), (13, 25), (22, 30), (23, 0), (3, 10)):  # UTC; 22:30 is before midnight in Lagos and the job ends after it, 23:00 is midnight there
            start = self.stack_clock(datetime(2026, 12, 26, hour, minute, tzinfo=UTC))
            for now in (start, start + length):
                with self.subTest(real=f"{hour:02}:{minute:02}Z", stack=now.isoformat()):
                    self.assertEqual(sorted(key[0] for key in this_morning(now) ^ meant)[:3], [], "payments that moved into the morning or out of it")

    def test_the_stack_is_only_ever_on_the_synthetic_clock_and_the_runner_reaches_github_on_the_real_one(self) -> None:
        """As bench-gw1-stack.yml (A1248): what needs the network comes before the span, the certificates are made in it, one step holds the stack from its start to its removal, and the clock is real again before anything is uploaded."""
        def at(text: str) -> int:
            return next((i for i, step in enumerate(self.steps) if text in step), -1)
        order = [at(text) for text in ("pip install", "go mod download", "g2_run.sh images", "gw1_synthetic_step.sh begin ", "g2_run.sh recorded", "gw1_synthetic_step.sh end", "id: tree", "id: scan", "upload-artifact")]
        self.assertNotIn(-1, order)
        self.assertEqual(order, sorted(set(order)))
        begin, run, end = (self.steps[order[i]] + "\n" for i in (3, 4, 5))
        self.assertIn("rm -f deploy/compose/secrets/tls/*.crt deploy/compose/secrets/tls/*.key", begin)
        self.assertIn(f"gw1_synthetic_step.sh begin {CLOCK_START}", begin)
        self.assertEqual([step.count("shell:") for step in (begin, run, end)], [0, 1, 0])
        self.assertIn("\n  if: always()\n", end)
        bound = int(settings(run, "env:")["GW1_STEP_BOUND_S"])  # on the monotonic clock: a timer on the host's clock would not hold
        self.assertRegex(run, rf"(?m)^  timeout-minutes: {bound // 60}\b")
        self.assertLess(bound // 60, int(next(line for line in block(self.text, "g2:") if line.startswith("timeout-minutes: ")).split()[1]))

    def test_only_mains_commit_with_a_clean_tree_starts_and_at_any_hour(self) -> None:
        script = self.step("Refuse any commit but main's")
        at = [i for i, step in enumerate(self.steps) if step.startswith("- name: Refuse any commit")]
        self.assertEqual(at, [1], "before anything is built")
        def ends(ref: str = "refs/heads/main", head: str = SHA, dirty: str = "", now: str = "1325") -> int:
            code, said = self.do(script, {"git": f'case "$1" in rev-parse) echo {head} ;; status) printf "%s" "{dirty}" ;; esac', "date": f"echo {now}"}, GITHUB_REF=ref)
            self.assertEqual("NOT RUN" in said, code != 0, said)
            return code
        self.assertEqual([ends(), ends(now="0000"), ends(now="0800"), ends(now="2300")], [0] * 4)
        self.assertEqual([ends(ref="refs/heads/release/G2-bench"), ends(ref="refs/tags/main"), ends(head="b" * 40), ends(dirty=" M packs/x.json")], [3] * 4)

    def test_it_runs_the_recorded_side_whole_and_scores_against_the_whole_suite(self) -> None:
        self.assertIn("sh benchmark/g2_run.sh recorded > ", self.step("Run the recorded G2 cases"))
        self.assertNotRegex(self.text, r"g2_run\.sh (rehearsal|recorded +--)")
        self.assertIn("--whole-suite /bench-out/g2-suite/manifest.json", (ROOT / "benchmark" / "g2_run.sh").read_text(encoding="utf-8"))

    def test_the_scripts_exit_code_and_run_id_reach_the_result(self) -> None:
        (self.dir / "benchmark").mkdir()
        (self.dir / "benchmark" / "g2_run.sh").write_text("mkdir -p benchmark/out/g2-20270101T080000Z-passes benchmark/out/g2-suite; echo said; exit 7\n", encoding="utf-8")
        code, said = self.do(self.step("Run the recorded G2 cases"), {})
        self.assertEqual((code, said), (0, ""), "nothing is shown before the leak scan")
        self.assertEqual((self.dir / "output").read_text().split(), ["code=7", "id=g2-20270101T080000Z"])

    def test_what_is_uploaded_is_what_was_scanned(self) -> None:
        for part in ("g2-1/results", "g2-1-passes/1", "g2-1-score", "joblog", "idp"):
            (self.dir / "benchmark" / "out" / part).mkdir(parents=True)
        (self.dir / "benchmark" / "out" / "g2-1.txt").touch()
        code, _ = self.do(self.step("Leak scan"), {"python3": f'echo "$@" > {self.dir}/scanned; exit 0'}, ID="g2-1")
        self.assertEqual((code, (self.dir / "output").read_text()), (0, "scan=0\n"))
        self.assertEqual(sorted(p.name for p in (self.dir / "benchmark" / "out" / "evidence").iterdir()), ["g2-1", "g2-1-passes", "g2-1-score", "g2-1.txt", "joblog"], "the sign-in material stays behind")
        uploads = [step for step in self.steps if "upload-artifact" in step]
        self.assertEqual(len(uploads), 1)
        self.assertEqual((self.dir / "scanned").read_text().split()[-1] + "/", settings(uploads[0] + "\n", "with:")["path"])
        self.assertIn("\n  if: always() && steps.scan.outputs.scan == '0'\n", uploads[0])

    def test_only_a_finished_handled_clean_scanned_run_whose_clock_held_passes(self) -> None:
        script = self.step("Summary and result")
        (self.dir / "benchmark" / "out" / "evidence" / "joblog").mkdir(parents=True)
        (self.dir / "benchmark" / "out" / "evidence" / "joblog" / "g2_run.log").write_text("the log\n", encoding="utf-8")
        flags = self.dir / "benchmark" / "out" / "evidence" / "joblog" / "lease.flags"
        flags.touch()  # made empty when the span begins
        good = {"CODE": "0", "ID": "g2-1", "CLEAN": "1", "SCAN": "0"}
        self.assertEqual(self.do(script, {}, **good)[0], 0)
        for change in ({"CODE": "1"}, {"CODE": "3"}, {"CODE": ""}, {"CLEAN": "0"}, {"CLEAN": ""}, {"SCAN": "1"}, {"SCAN": ""}):
            with self.subTest(change):
                code, said = self.do(script, {}, **{**good, **change})
                self.assertEqual((code, "the log" in said), (1, change.get("SCAN", "0") == "0"), said)
        for broken in (lambda: flags.write_text("a pause ran past the stall limit\n", encoding="utf-8"), flags.unlink):  # the keeper of the clock found a fault, or there was no span
            broken()
            self.assertEqual(self.do(script, {}, **good)[0], 1)
        self.assertNotIn("G2 passed", (self.dir / "summary").read_text())

    def test_the_operators_values_are_the_governed_stacks(self) -> None:  # A2233: one approved set, and no other
        found = [{n: v for n, v in settings(re.sub(r"(?s)\n    steps:\n.*", "\n", (WORKFLOWS / name).read_text(encoding="utf-8")), "env:").items() if n.startswith("NOEMA_OPS_OPERATOR_")}
                 for name in ("bench-g2-run.yml", "bench-gw1-stack.yml")]
        self.assertEqual((len(found[0]), found[0]), (5, found[1]))


if __name__ == "__main__":
    unittest.main()
