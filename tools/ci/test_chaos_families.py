"""TST-06 (REQ-TST-009, REQ-TST-008; A2295, A2323; Codex on noema#1913): every chaos fault family has its own explicit result, and a family that did not run is NOT_RUN, never a pass.

`tools/ci/chaos_families.py` reads the `go test -v` logs of the chaos subset (four crash points, four Trust tests, five hostility-proxy families) or of the nightly (seven crash points, the point after
the verdict is stored, five proxy families) and gives each family one of PASS, FAIL, SKIPPED, ERROR or NOT_RUN. It exits 0 only when every declared family is PASS. A missing or empty log, a family with no
result line, a skipped test, a build failure, a panic, a timeout and `no test files` are each a state of their own and each makes the run red.

What is proved here (nothing needs a network, a secret or PostgreSQL; the logs are canned `go test -v` output in the real format, SYNTHETIC):
(1) the declared families are the ones the workflow names, the Trust tests the workflow runs and the proxy's own list of five families (a renamed family cannot leave the ledger asking for nothing);
(2) all families passing gives exit 0 and one table row per family; every single family removed from its log gives NOT_RUN and exit 1;
(3) SKIP, FAIL, a failed build, a panic, a timeout, `no test files`, a missing log and an empty log are each reported as the state they are, never as PASS;
(4) the REAL workflow runs the ledger on every run of the subset and the nightly (`if: always()`, no `|| true`), and the marker `.plant/chaos-notrun` makes the REAL steps go red at the ledger and only there (A2323);
(5) hand mutants of the workflow text (no `if: always()`, `|| true`, no plant step, the ledger run over the wrong log) each have a problem, and the real text has none.
"""
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import unittest

import yaml

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(HERE))
import chaos_families  # noqa: E402  (the module under test; absent on the red commit)

PATH = ROOT / ".github" / "workflows" / "chaos.yml"
TEN06_GO = ROOT / "benchmark" / "hostility_proxy" / "internal" / "proxy" / "ten06_test.go"
CRASH = ("before_the_spend_commits", "after_the_spend_commits_and_before_dispatch", "after_dispatch,_before_the_response_is_classified", "the_target_commits_and_the_response_is_lost")
CRASH_ALL = CRASH + ("after_the_receipt_is_built,_before_its_transaction_starts", "inside_the_receipt_transaction,_after_its_writes_and_before_commit", "after_the_receipt_commits")
TRUST = ("TestTEN02ReplayedScenariosGiveIdenticalTrustDecisions", "TestAnEarlyRejectIsRecordedWithTheBasisNullAndNoGrant", "TestAnEarlyEscalateIsRecordedWithTheBasisNullAndNoGrant", "TestAGrantTheRealWriterIssuedIsLoadedVerifiedAndExecutedByExecution")
TEN = "TestTEN06EveryHostilityFaultCanBeProducedOnDemand"
FAMILIES = ("429", "pagination", "schema_drift", "near-timeout", "skew")
VOCABULARY = {"PASS", "FAIL", "SKIPPED", "ERROR", "NOT_RUN"}


def crash_log(points: tuple[str, ...], each: int = 1) -> str:
    return "".join(f"    --- PASS: TestCrashMatrix/{p}/seed_{i} (0.10s)\n" for p in points for i in range(each)) + "".join(f"--- PASS: TestCrashMatrix/{p} (0.10s)\n" for p in points)


def trust_log(tests: tuple[str, ...] = TRUST) -> str:
    return "".join(f"--- PASS: {t} (0.10s)\n" for t in tests)


def ten_log(families: tuple[str, ...] = FAMILIES) -> str:
    rows = "".join(f"    --- PASS: {TEN}/{f}:_a_fault (0.01s)\n" for f in families)
    return f"    ten06_test.go:31: TEN_RESULT id=TEN-06 seed=42 families={len(families)} pass=true\n--- PASS: {TEN} (1.00s)\n{rows}ok  \tbenchmark/hostility_proxy/internal/proxy\t1.2s\n"


def nightly_log() -> str:
    return crash_log(CRASH_ALL, 3) + "--- PASS: TestCrashAfterVerdictStored (1.00s)\n" + ten_log()


def run_subset(crash: str | None, trust: str | None, ten: str | None) -> tuple[int, str]:
    with tempfile.TemporaryDirectory() as d:
        tmp = pathlib.Path(d)
        args = ["subset"]
        for key, text in (("crash", crash), ("trust", trust), ("ten06", ten)):
            target = tmp / f"{key}.txt"
            if text is not None:
                target.write_text(text)
            args += ["--log", f"{key}={target}"]
        return run(args)


def run_nightly(text: str | None) -> tuple[int, str]:
    with tempfile.TemporaryDirectory() as d:
        target = pathlib.Path(d) / "nightly.txt"
        if text is not None:
            target.write_text(text)
        return run(["nightly", "--log", f"nightly={target}"])


def run(args: list[str]) -> tuple[int, str]:
    res = subprocess.run([sys.executable, "-I", str(HERE / "chaos_families.py"), *args], capture_output=True, text=True, timeout=60)
    return res.returncode, res.stdout + res.stderr


def statuses(output: str) -> dict[str, str]:
    found = {}
    for line in output.splitlines():
        m = re.match(r"^\| (.+?) \| ([A-Z_]+) \|$", line)
        if m:
            found[m.group(1)] = m.group(2)
    return found


class Declared(unittest.TestCase):
    def test_the_declared_families_are_the_ones_the_workflow_names(self) -> None:  # REQ-TST-008
        self.assertEqual(tuple(chaos_families.SUBSET_POINTS), CRASH)
        self.assertEqual(tuple(chaos_families.ALL_POINTS), CRASH_ALL)
        self.assertEqual(tuple(chaos_families.TRUST_TESTS), TRUST)
        text = PATH.read_text(encoding="utf-8")
        for name in CRASH_ALL + TRUST:
            self.assertIn(name, text, name)

    def test_the_declared_proxy_families_are_the_proxys_own_five(self) -> None:  # REQ-TST-009
        listed = re.search(r'for _, f := range \[\]string\{([^}]*)\}', TEN06_GO.read_text(encoding="utf-8"))
        self.assertIsNotNone(listed, "the proxy test no longer lists its families")
        assert listed is not None
        names = tuple(n.strip().strip('"').replace(" ", "_") for n in listed.group(1).split(","))
        self.assertEqual(tuple(chaos_families.TEN06_FAMILIES), names)


class Ledger(unittest.TestCase):
    def test_all_subset_families_passing_is_exit_0_with_one_row_each(self) -> None:
        code, out = run_subset(crash_log(CRASH), trust_log(), ten_log())
        self.assertEqual(code, 0, out)
        table = statuses(out)
        self.assertEqual(len(table), len(CRASH) + len(TRUST) + len(FAMILIES), out)
        self.assertEqual(set(table.values()), {"PASS"})

    def test_all_nightly_families_passing_is_exit_0(self) -> None:
        code, out = run_nightly(nightly_log())
        self.assertEqual(code, 0, out)
        self.assertEqual(len(statuses(out)), len(CRASH_ALL) + 1 + len(FAMILIES), out)

    def test_every_subset_family_removed_from_its_log_is_not_run_and_red(self) -> None:  # the NOT RUN rule: absent is never a pass
        for p in CRASH:
            code, out = run_subset(crash_log(tuple(x for x in CRASH if x != p)), trust_log(), ten_log())
            self.assertEqual((code, statuses(out).get(p)), (1, "NOT_RUN"), p)
        for t in TRUST:
            code, out = run_subset(crash_log(CRASH), trust_log(tuple(x for x in TRUST if x != t)), ten_log())
            self.assertEqual((code, statuses(out).get(t)), (1, "NOT_RUN"), t)
        for f in FAMILIES:
            code, out = run_subset(crash_log(CRASH), trust_log(), ten_log(tuple(x for x in FAMILIES if x != f)))
            self.assertEqual((code, statuses(out).get(f)), (1, "NOT_RUN"), f)

    def test_every_nightly_family_removed_is_not_run_and_red(self) -> None:
        base = nightly_log()
        for p in CRASH_ALL:
            code, out = run_nightly("".join(line for line in base.splitlines(keepends=True) if f"TestCrashMatrix/{p}" not in line))
            self.assertEqual((code, statuses(out).get(p)), (1, "NOT_RUN"), p)
        code, out = run_nightly(base.replace("--- PASS: TestCrashAfterVerdictStored (1.00s)\n", ""))
        self.assertEqual((code, statuses(out).get("TestCrashAfterVerdictStored")), (1, "NOT_RUN"))

    def test_a_skipped_a_failed_and_a_crashed_family_are_each_their_own_state(self) -> None:
        code, out = run_subset(crash_log(CRASH).replace("--- PASS: TestCrashMatrix/before_the_spend_commits ", "--- SKIP: TestCrashMatrix/before_the_spend_commits "), trust_log(), ten_log())
        self.assertEqual((code, statuses(out)["before_the_spend_commits"]), (1, "SKIPPED"), out)
        code, out = run_subset(crash_log(CRASH) + "    --- FAIL: TestCrashMatrix/before_the_spend_commits/seed_9 (0.00s)\n", trust_log(), ten_log())
        self.assertEqual((code, statuses(out)["before_the_spend_commits"]), (1, "FAIL"), out)
        code, out = run_subset(crash_log(CRASH), trust_log() + f"--- FAIL: {TRUST[0]} (0.00s)\n", ten_log())
        self.assertEqual((code, statuses(out)[TRUST[0]]), (1, "FAIL"), out)
        code, out = run_subset(crash_log(CRASH), trust_log(), ten_log().replace(f"--- PASS: {TEN}/skew:_a_fault", f"--- FAIL: {TEN}/skew:_a_fault"))
        self.assertEqual((code, statuses(out)["skew"]), (1, "FAIL"), out)

    def test_an_infrastructure_failure_is_error_not_a_pass_and_not_a_quiet_not_run(self) -> None:
        for broken in ("FAIL\tgithub.com/Noemai-org/noema/services/core/adapters/outcome_e2e [build failed]\n", "panic: test timed out after 12m0s\n", "?   \tgithub.com/x/y\t[no test files]\n",
                       "testing: warning: no tests to run\nPASS\n", "FAIL\tgithub.com/x/y [setup failed]\n"):
            code, out = run_subset(broken, trust_log(), ten_log())
            self.assertEqual(code, 1, broken)
            self.assertEqual({statuses(out)[p] for p in CRASH}, {"ERROR"}, f"{broken!r}: {out}")
            self.assertEqual({statuses(out)[t] for t in TRUST}, {"PASS"}, "a log without the failure keeps its passes")

    def test_a_crash_after_some_passes_keeps_those_passes_and_marks_the_rest_error(self) -> None:
        code, out = run_subset(crash_log(CRASH[:2]) + "panic: boom\n", trust_log(), ten_log())
        table = statuses(out)
        self.assertEqual(code, 1, out)
        self.assertEqual((table[CRASH[0]], table[CRASH[1]], table[CRASH[2]], table[CRASH[3]]), ("PASS", "PASS", "ERROR", "ERROR"), out)

    def test_a_missing_log_and_an_empty_log_are_not_run_for_every_family_of_that_log(self) -> None:
        for missing in (None, ""):
            code, out = run_subset(crash_log(CRASH), missing, ten_log())
            self.assertEqual(code, 1, out)
            self.assertEqual({statuses(out)[t] for t in TRUST}, {"NOT_RUN"}, out)
            code, out = run_nightly(missing)
            self.assertEqual(code, 1, out)
            self.assertEqual(set(statuses(out).values()), {"NOT_RUN"}, out)

    def test_only_the_five_words_are_ever_printed_and_no_state_prints_as_pass(self) -> None:
        for crash in (crash_log(CRASH), "", "panic: x\n", crash_log(CRASH[:1])):
            _, out = run_subset(crash, trust_log(), ten_log())
            self.assertTrue(set(statuses(out).values()) <= VOCABULARY, out)
        _, out = run_subset("", "", "")
        self.assertNotIn("PASS", set(statuses(out).values()), out)


def step_named(doc: dict, job: str, prefix: str) -> dict:
    for st in doc["jobs"][job]["steps"]:
        if st.get("name", "").startswith(prefix):
            return st
    raise KeyError(f"{job}: no step {prefix}")


def ledger_problems(text: str) -> list[str]:
    doc = yaml.safe_load(text)
    found: list[str] = []
    for job, logs in (("subset", ("crash.txt", "trust.txt", "ten06.txt")), ("nightly", ("chaos-nightly-",))):
        try:
            ledger = step_named(doc, job, "Family ledger")
        except KeyError:
            found.append(f"{job}: no family ledger step")
            continue
        run_text = ledger.get("run", "")
        if "chaos_families.py" not in run_text:
            found.append(f"{job}: the ledger step does not run chaos_families.py")
        if ledger.get("if") != "always()":
            found.append(f"{job}: the ledger does not run after a failed step")
        if re.search(r"\|\|\s*(true|:)|continue-on-error", run_text + str(ledger.get("continue-on-error", ""))):
            found.append(f"{job}: the ledger result is swallowed")
        for log in logs:
            if log not in run_text:
                found.append(f"{job}: the ledger is not run over {log}")
    try:
        plant = step_named(doc, "subset", "Plant a family that did not run")
        if ".plant/chaos-notrun" not in plant.get("run", ""):
            found.append("the plant step does not read its marker")
    except KeyError:
        found.append("subset: no plant step for a family that did not run")
    return found


class RealWorkflow(unittest.TestCase):
    def test_the_real_workflow_runs_the_ledger_on_every_run(self) -> None:
        self.assertEqual(ledger_problems(PATH.read_text(encoding="utf-8")), [])

    def test_hand_mutants_of_the_workflow_each_have_a_problem(self) -> None:
        real = PATH.read_text(encoding="utf-8")
        mutants = {
            "ledger only on success": re.sub(r"(- name: Family ledger[^\n]*\n\s+)if: always\(\)\n", r"\1", real),
            "ledger swallowed": real.replace("chaos_families.py subset", "chaos_families.py subset || true; : #", 1),
            "no plant step": re.sub(r"      - name: Plant a family that did not run.*?(?=      - name: Family ledger)", "", real, count=1, flags=re.S),
        }
        for name, text in mutants.items():
            self.assertNotEqual(text, real, f"the mutant '{name}' did not change the workflow")
            self.assertTrue(ledger_problems(text), name)

    def test_the_marker_makes_the_real_steps_red_at_the_ledger_and_only_there(self) -> None:  # A2323
        doc = yaml.safe_load(PATH.read_text(encoding="utf-8"))
        plant = re.sub(r"\$\{\{.*?\}\}", "X", step_named(doc, "subset", "Plant a family that did not run")["run"])
        ledger = re.sub(r"\$\{\{.*?\}\}", "X", step_named(doc, "subset", "Family ledger")["run"])
        for marker, want in ((False, 0), (True, 1)):
            with tempfile.TemporaryDirectory() as d:
                tmp = pathlib.Path(d)
                (tmp / "run").mkdir()
                (tmp / "run/crash.txt").write_text(crash_log(CRASH))
                (tmp / "run/trust.txt").write_text(trust_log())
                (tmp / "run/ten06.txt").write_text(ten_log())
                work = tmp / "work"
                (work / "tools/ci").mkdir(parents=True)
                (work / "tools/ci/chaos_families.py").write_text((HERE / "chaos_families.py").read_text())
                if marker:
                    (work / ".plant").mkdir()
                    (work / ".plant/chaos-notrun").write_text("")
                env = {"PATH": os.environ["PATH"], "HOME": str(tmp), "RUNNER_TEMP": str(tmp / "run")}
                planted = subprocess.run(["bash", "-e", "-c", plant], cwd=work, env=env, capture_output=True, text=True, timeout=60)
                self.assertEqual(planted.returncode, 0, planted.stderr)
                res = subprocess.run(["bash", "-e", "-c", ledger], cwd=work, env=env, capture_output=True, text=True, timeout=60)
                self.assertEqual(res.returncode, want, f"marker={marker}: {res.stdout}{res.stderr}")
                if marker:
                    self.assertIn("NOT_RUN", res.stdout)


if __name__ == "__main__":
    unittest.main()
