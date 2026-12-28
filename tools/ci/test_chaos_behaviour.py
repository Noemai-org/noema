"""TST-06 (REQ-TST-009; A2323; SR2 on noema#1913): the chaos workflow's scripts are RUN, not read, and each must fail when it should.

The steps of `.github/workflows/chaos.yml` are executed in a shell with a stand-in `go` that prints canned output and exits with a chosen status, in a throwaway git repository for the change detection,
and over a copy of Trust's decision file for the planted fault. `problems(text)` returns what a workflow text does wrong; the real workflow has none, and each hand mutant (an aggregator that starts with
`exit 0`, a status check replaced by `true`, a comment over the TEN-06 grep, the point count removed, a path pattern that matches nothing, an unchecked fault, a nightly count of zero) has at least one.
SYNTHETIC. No network, no secret.
"""
import os
import pathlib
import re
import subprocess
import tempfile
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
PATH = ROOT / ".github" / "workflows" / "chaos.yml"
DECISION = ROOT / "services" / "core" / "trust" / "decide" / "decision.go"
POINTS = ("controller_boundary:_before_the_spend_call", "after_the_spend_commits_and_before_dispatch", "after_dispatch,_before_the_response_is_classified", "the_target_commits_and_the_response_is_lost")
ALL_POINTS = POINTS + ("while_the_request_is_in_flight", "after_the_receipt_is_built,_before_its_transaction_starts", "inside_the_receipt_transaction,_after_its_writes_and_before_commit", "after_the_receipt_commits")
TRUST_TESTS = ("TestTEN02ReplayedScenariosGiveIdenticalTrustDecisions", "TestAnEarlyRejectIsRecordedWithTheBasisNullAndNoGrant", "TestAnEarlyEscalateIsRecordedWithTheBasisNullAndNoGrant", "TestAGrantTheRealWriterIssuedIsLoadedVerifiedAndExecutedByExecution")
IN_SCOPE = ("services/core/trust/decide/x.go", "services/core/execution/x.go", "services/core/outcome/x.go", "services/core/evidence/x.go", "services/core/adapters/x.go", "services/core/record/x.go",
            "services/core/migrations/0001_x.sql", "services/core/workflows/x.go", "services/core/platform/x.go", "services/core/internal/x.go", "services/core/go.mod", "services/core/go.sum", "packs/x.json",
            "contracts/x.json", "deploy/spike/pgsodium/Dockerfile", "benchmark/hostility_proxy/x.go", ".plant/chaos-allow", ".github/workflows/chaos.yml")
OUT_OF_SCOPE = ("docs/x.md", "README.md", "ui/x.ts", "benchmark/matrix/x.py")


def step(doc: dict, job: str, prefix: str) -> dict:
    for st in doc["jobs"][job]["steps"]:
        if st.get("name", "").startswith(prefix) or st.get("id") == prefix:
            return st
    raise KeyError(f"{job}: no step {prefix}")


def script(st: dict) -> str:
    return re.sub(r"\$\{\{.*?\}\}", "X", st["run"])


def sh(code: str, env: dict, cwd: pathlib.Path, shim: pathlib.Path | None = None) -> subprocess.CompletedProcess:
    full = {"PATH": os.environ["PATH"], "HOME": str(cwd), **env}
    if shim is not None:
        full["PATH"] = f"{shim}:{full['PATH']}"
    return subprocess.run(["bash", "-e", "-c", code], cwd=cwd, env=full, capture_output=True, text=True, timeout=60)


def make_shim(tmp: pathlib.Path, output: str, status: int) -> pathlib.Path:
    bin_dir = tmp / "bin"
    bin_dir.mkdir()
    (tmp / "go.out").write_text(output)
    go = bin_dir / "go"
    go.write_text(f'#!/bin/sh\ncat "{tmp}/go.out"\nexit {status}\n')
    go.chmod(0o755)
    return bin_dir


def run_go_step(st: dict, output: str, status: int, extra_env: dict | None = None) -> int:
    with tempfile.TemporaryDirectory() as d:
        tmp = pathlib.Path(d)
        (tmp / "work").mkdir()
        return sh(script(st), {"RUNNER_TEMP": str(tmp), "GITHUB_OUTPUT": str(tmp / "o"), **(extra_env or {})}, tmp / "work", make_shim(tmp, output, status)).returncode


def pass_lines(points: tuple[str, ...], each: int = 1) -> str:
    return "".join(f"--- PASS: TestCrashMatrix/{p} (0.10s)\n" for p in points for _ in range(each))


def git(cwd: pathlib.Path, *args: str) -> str:
    return subprocess.run(["git", "-c", "user.email=t@t", "-c", "user.name=t", *args], cwd=cwd, check=True, capture_output=True, text=True).stdout.strip()


def changed_outcome(st: dict, event: str, files: tuple[str, ...], bad_base: bool = False) -> tuple[int, str]:
    with tempfile.TemporaryDirectory() as d:
        repo = pathlib.Path(d)
        git(repo, "init", "-q")
        (repo / "seed.txt").write_text("seed")
        git(repo, "add", "-A")
        git(repo, "commit", "-q", "-m", "base")
        base = git(repo, "rev-parse", "HEAD")
        for f in files:
            (repo / f).parent.mkdir(parents=True, exist_ok=True)
            (repo / f).write_text("changed")
        git(repo, "add", "-A")
        git(repo, "commit", "-q", "--allow-empty", "-m", "head")
        out = repo.parent / (repo.name + ".out")
        out.write_text("")
        res = sh(script(st), {"EVENT": event, "BASE": "0" * 40 if bad_base else base, "GITHUB_OUTPUT": str(out)}, repo)
        return res.returncode, out.read_text().strip()


def problems(text: str) -> list[str]:
    doc = yaml.safe_load(text)
    found: list[str] = []
    if "continue-on-error" in text:
        found.append("continue-on-error lets a failing step pass")
    # the aggregator: only a passed subset (or a passed nightly) is green
    agg = script(doc["jobs"]["chaos"]["steps"][0])
    cases = [
        ({"RUN": "true", "EVENT": "pull_request", "CHANGED": "success", "SUBSET": "success", "NIGHTLY": "skipped"}, 0),
        ({"RUN": "true", "EVENT": "pull_request", "CHANGED": "success", "SUBSET": "failure", "NIGHTLY": "skipped"}, 1),
        ({"RUN": "true", "EVENT": "pull_request", "CHANGED": "success", "SUBSET": "cancelled", "NIGHTLY": "skipped"}, 1),
        ({"RUN": "true", "EVENT": "pull_request", "CHANGED": "success", "SUBSET": "skipped", "NIGHTLY": "skipped"}, 1),
        ({"RUN": "false", "EVENT": "pull_request", "CHANGED": "success", "SUBSET": "skipped", "NIGHTLY": "skipped"}, 0),
        ({"RUN": "", "EVENT": "pull_request", "CHANGED": "failure", "SUBSET": "skipped", "NIGHTLY": "skipped"}, 1),
        ({"RUN": "true", "EVENT": "schedule", "CHANGED": "success", "SUBSET": "skipped", "NIGHTLY": "success"}, 0),
        ({"RUN": "true", "EVENT": "schedule", "CHANGED": "success", "SUBSET": "skipped", "NIGHTLY": "failure"}, 1),
    ]
    with tempfile.TemporaryDirectory() as d:
        for env, want in cases:
            if sh(agg, env, pathlib.Path(d)).returncode != want:
                found.append(f"the aggregator with {env} did not exit {want}")
    # the change detection
    ch = step(doc, "changed", "changed")
    for f in IN_SCOPE:
        if changed_outcome(ch, "pull_request", (f,)) != (0, "run=true"):
            found.append(f"a change to {f} does not run the chaos subset")
    for f in OUT_OF_SCOPE:
        if changed_outcome(ch, "pull_request", (f,)) != (0, "run=false"):
            found.append(f"a change to {f} runs the subset or fails")
    code, out = changed_outcome(ch, "pull_request", ("services/core/trust/x.go",), bad_base=True)
    if code == 0 or "run=" in out:
        found.append("an unresolvable base is a green skip")
    if changed_outcome(ch, "push", ()) != (0, "run=true"):
        found.append("a push does not run the subset")
    # the crash points of the subset
    crash = step(doc, "subset", "Four crash points")
    if run_go_step(crash, pass_lines(POINTS), 0) != 0:
        found.append("four passing crash points do not pass")
    if run_go_step(crash, pass_lines(POINTS, 3), 0) != 0:
        found.append("four crash points with seeded repeats do not pass")
    if run_go_step(crash, pass_lines(POINTS), 1) == 0:
        found.append("a failing go test with four PASS lines passes")
    if run_go_step(crash, pass_lines(POINTS[:3]), 0) == 0:
        found.append("a missing crash point passes")
    if run_go_step(crash, pass_lines(POINTS) + "--- SKIP: TestCrashMatrix/x (0.00s)\n", 0) == 0:
        found.append("a skipped crash point passes")
    if run_go_step(crash, pass_lines(POINTS) + "--- FAIL: TestCrashMatrix/x/seed_2 (0.00s)\n", 0) == 0:
        found.append("a failed seed passes")
    # Trust and the real writer
    trust = step(doc, "subset", "Trust refuses")
    ok = "".join(f"--- PASS: {t} (0.10s)\n" for t in TRUST_TESTS)
    if run_go_step(trust, ok, 0) != 0:
        found.append("four passing Trust tests do not pass")
    if run_go_step(trust, "".join(f"--- PASS: {t} (0.10s)\n" for t in TRUST_TESTS[:3]), 0) == 0:
        found.append("a missing Trust test passes")
    if run_go_step(trust, ok, 1) == 0:
        found.append("a failing Trust test passes")
    # TEN-06
    ten = step(doc, "subset", "One fault per hostility-proxy family")
    line = "TEN_RESULT id=TEN-06 seed=7 families=5 pass=true\n"
    if run_go_step(ten, line, 0) != 0:
        found.append("a passing TEN-06 line does not pass")
    if run_go_step(ten, "ok\n", 0) == 0:
        found.append("no TEN-06 result line passes")
    if run_go_step(ten, line.replace("pass=true", "pass=false"), 0) == 0:
        found.append("a failing TEN-06 line passes")
    if run_go_step(ten, line, 1) == 0:
        found.append("a failing go test with a TEN-06 pass line passes")
    # the planted fault
    plant = step(doc, "subset", "Plant the declared fault")
    original = DECISION.read_text()
    with tempfile.TemporaryDirectory() as d:
        tmp = pathlib.Path(d)
        target = tmp / "services/core/trust/decide/decision.go"
        target.parent.mkdir(parents=True)
        target.write_text(original)
        if sh(script(plant), {}, tmp).returncode != 0 or target.read_text() != original:
            found.append("without the marker the fault is planted or the step fails")
        (tmp / ".plant").mkdir()
        (tmp / ".plant/chaos-allow").write_text("")
        if sh(script(plant), {}, tmp).returncode != 0 or not re.search(r"(?m)^(func build\(o Outcome[^\n]*\{)\no = Allow$", target.read_text()):
            found.append("with the marker the fault is not planted in build()")
        target.write_text(original.replace("func build(", "func other("))
        if sh(script(plant), {}, tmp).returncode == 0:
            found.append("a planted fault that did not apply passes")
    # the nightly
    night = step(doc, "nightly", "The whole crash matrix")
    env = {"CHAOS_RUN_ID": "1-1", "NOEMA_CRASH_SEEDS": "20"}
    full = pass_lines(ALL_POINTS, 63) + "--- PASS: TestCrashAfterVerdictStored (1.00s)\n" * 3
    if run_go_step(night, full, 0, env) != 0:
        found.append("a complete nightly does not pass")
    if run_go_step(night, pass_lines(ALL_POINTS, 12) + "--- PASS: TestCrashAfterVerdictStored (1.00s)\n" * 3, 0, env) == 0:
        found.append("a nightly with most of its seeded runs gone passes")
    if run_go_step(night, pass_lines(ALL_POINTS, 63), 0, env) == 0:
        found.append("a nightly without the point after the verdict passes")
    if run_go_step(night, full, 1, env) == 0:
        found.append("a failing nightly go test passes")
    return found


class RealWorkflow(unittest.TestCase):
    def test_every_script_of_the_real_workflow_does_what_it_should(self) -> None:  # REQ-TST-009
        self.assertEqual(problems(PATH.read_text(encoding="utf-8")), [])

    def test_the_nightly_points_are_every_row_of_the_crash_matrix(self) -> None:  # REQ-TST-009, A2323: the stand-in for the nightly names the matrix's rows, all of them (SR2 on noema#1919)
        text = (ROOT / "services" / "core" / "adapters" / "outcome_e2e" / "crash_test.go").read_text(encoding="utf-8")
        block = text.split("var killPoints = []killPoint{", 1)[1].split("\n}\n", 1)[0]
        rows = tuple(n.replace(" ", "_") for n in re.findall(r'\{name: "([^"]+)"', block))
        self.assertEqual(8, len(rows), rows)
        self.assertEqual(sorted(rows), sorted(ALL_POINTS))

    def test_no_fault_is_planted_in_a_merged_tree(self) -> None:  # A2323: the marker exists only on the commit that shows the check red
        self.assertFalse((ROOT / ".plant").exists(), ".plant/ is in the tree: a fault is planted")

    def test_the_planted_fault_is_the_one_the_trust_tests_name(self) -> None:
        self.assertIn("func build(o Outcome, version int, a Authority, reasons []ReasonCode) (Decision, error) {\n", DECISION.read_text(encoding="utf-8"))


class HandMutantsAreCaught(unittest.TestCase):
    """Each mutant is the real text with one change; `problems` must report it."""

    def mutate(self, old: str, new: str, count: int = 1) -> list[str]:
        text = PATH.read_text(encoding="utf-8")
        self.assertIn(old, text, "the mutant's anchor is gone: update this test with the workflow")
        return problems(text.replace(old, new, count))

    def test_an_aggregator_that_starts_with_exit_0(self) -> None:
        self.assertTrue(self.mutate('          if [ "$CHANGED" != "success" ]', '          exit 0\n          if [ "$CHANGED" != "success" ]'))

    def test_a_subset_status_check_replaced_by_true(self) -> None:
        self.assertTrue(self.mutate('          test "$status" -eq 0\n          # Each named point', '          true\n          # Each named point'))

    def test_continue_on_error_on_the_subset(self) -> None:
        self.assertTrue(self.mutate("    timeout-minutes: 15\n", "    timeout-minutes: 15\n    continue-on-error: true\n"))

    def test_the_ten06_grep_commented_out(self) -> None:
        self.assertTrue(self.mutate("          grep -Eq 'TEN_RESULT id=TEN-06 seed=[0-9]+ families=5 pass=true$' \"$RUNNER_TEMP/ten06.txt\"\n", "          # grep -Eq 'TEN_RESULT'\n"))

    def test_the_point_check_removed(self) -> None:
        self.assertTrue(self.mutate('            grep -Fq -- "--- PASS: TestCrashMatrix/$point" "$RUNNER_TEMP/crash.txt" || { echo "the crash point $point did not pass"; exit 1; }', "            true"))

    def test_a_path_pattern_that_matches_nothing(self) -> None:
        self.assertTrue(self.mutate("scope='^(services/core/(trust|", "scope='^(zzz/core/(trust|"))

    def test_a_planted_fault_that_is_not_checked(self) -> None:
        self.assertTrue(self.mutate("          grep -q '^o = Allow$' \"$f\" || { echo \"::error::the planted fault did not apply\"; exit 1; }\n", ""))

    def test_a_nightly_count_of_zero(self) -> None:
        self.assertTrue(self.mutate('test "$got" -ge "$want"', 'test "$got" -ge 0'))

    def test_the_trust_step_dropping_its_pass_check(self) -> None:
        self.assertTrue(self.mutate('            grep -Fq -- "--- PASS: $t " "$RUNNER_TEMP/trust.txt" || { echo "$t did not pass"; exit 1; }', "            true"))

    def test_a_failing_diff_that_becomes_a_green_skip(self) -> None:
        old = '          git cat-file -e "$BASE^{commit}" || { echo "::error::the base commit is not in the checkout, so the change detection cannot decide"; exit 1; }\n          files="$(git diff --no-renames --name-only "$BASE" HEAD)"'
        self.assertTrue(self.mutate(old, '          files="$(git diff --no-renames --name-only "$BASE" HEAD || true)"'))


if __name__ == "__main__":
    unittest.main()
