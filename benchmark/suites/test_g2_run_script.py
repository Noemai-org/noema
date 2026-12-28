"""BEN-12 (A1554, REQ-BEN-002): the script that runs the G2 cases starts the stack the cases need. It is read, not run."""
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = (ROOT / "benchmark" / "g2_run.sh").read_text(encoding="utf-8")


class TheStack(unittest.TestCase):
    def test_the_policy_publisher_is_asked_at_the_address_it_listens_on(self) -> None:
        """A wrong port is POLICY_NOT_PUBLISHED in every policy case (US-08, US-20)."""
        overlay = (ROOT / "deploy" / "compose" / "bench-policy-publisher.yml").read_text(encoding="utf-8")
        listens = re.search(r'LISTEN_ADDR: "0\.0\.0\.0:(\d+)"', overlay)
        asked = re.search(r"--policy-publisher-url http://policy-publisher:(\d+)", SCRIPT)
        assert listens is not None and asked is not None
        self.assertEqual(asked.group(1), listens.group(1))

    def test_the_scorer_is_told_the_whole_suite_so_a_part_of_it_has_no_gate_result(self) -> None:
        """SR on noema#1832: `--smoke` and `--story` run a part of the suite, and the table of a part never says ALL_PASS."""
        scoring = SCRIPT[SCRIPT.index("python -m benchmark.scoring"):]
        self.assertIn("--whole-suite /bench-out/g2-suite/manifest.json", scoring)

    def test_the_scorer_gets_the_runs_own_correlations(self) -> None:
        """REQ-BEN-002, A2209: rule 2 takes a Record only under a correlation that this run noted, and refuses to judge without the list."""
        scoring = SCRIPT[SCRIPT.index("python -m benchmark.scoring"):]
        self.assertIn('--correlations "/bench-out/$id/correlations.json"', scoring)

    def test_the_capabilities_get_a_mode_before_a_case_runs(self) -> None:
        """A capability with no mode is inactive and the core plans no write for it, so every case that needs a write would fail."""
        settings = dict(re.findall(r'^(\w+)="(NOEMA_BENCH_\w+=1(?: NOEMA_BENCH_\w+=1)*)"$', SCRIPT, re.M))
        for target in ("bench-up", "bench-down"):
            line = next(line for line in SCRIPT.splitlines() if line.strip().startswith(f"make {target} "))
            for name, value in settings.items():
                line = line.replace(f"${name}", value)
            for setting in ("NOEMA_BENCH_OPS=1", "NOEMA_BENCH_MODES=1", "NOEMA_BENCH_POLICY_PUBLISHER=1"):
                self.assertIn(setting, line, target)

    def test_the_core_is_told_where_the_notices_are_for_the_start_and_the_stop(self) -> None:
        """REQ-API-008: without the overlay the core pulls nothing and only the deadline has a waiting case evaluated again (US-13)."""
        for target in ("bench-up", "bench-down"):
            line = next(line for line in SCRIPT.splitlines() if line.strip().startswith(f"make {target} "))
            self.assertIn('BENCH_OVERLAY="$overlays"', line, target)
        overlays = re.search(r'^\s*overlays="([^"]*)"$', SCRIPT, re.M)
        assert overlays is not None
        self.assertIn("-f deploy/compose/bench-notices.yml", overlays.group(1))

    def test_what_the_runner_sends_is_what_the_core_is_configured_to_read(self) -> None:
        """REQ-API-008, INV-12: the source, the member and the kind of the subject are the same on both sides, and the source has one tenant, the stack's."""
        given = ROOT / "benchmark" / "suites" / "g2-webhooks.v1.json"
        self.assertRegex(SCRIPT, r'cp benchmark/suites/g2-webhooks\.v1\.json "\$out/\$id-hooks\.json"')
        self.assertTrue(given.is_file(), given.name)
        sources = {s["source"]: s for s in json.loads((ROOT / "deploy" / "compose" / "bench-notice-sources.json").read_text(encoding="utf-8"))["sources"]}
        tenant = re.search(r"^BENCH_TENANT \?= (\w+)$", (ROOT / "Makefile").read_text(encoding="utf-8"), re.M)
        assert tenant is not None
        for kind, body in json.loads(given.read_text(encoding="utf-8")).items():
            event = body["inbound_event"]
            self.assertEqual(sources[event["source"]], {"source": event["source"], "tenant_id": tenant.group(1), "subject_member": event["subject_member"], "subject_kind": event["subject_kind"]}, kind)


# SYNTHETIC, for these tests alone, and none is an approved value: what the operator's settings must be is not tested here, only that the script asks for each of them (OD-P-321).
OPERATOR = {"OPERATOR_TIMEOUT_S": "20", "NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS": "60", "NOEMA_OPS_OPERATOR_SKEW_SECONDS": "0", "NOEMA_OPS_OPERATOR_STEPUP_MAX_AGE_SECONDS": "60",
            "NOEMA_OPS_OPERATOR_STEPUP_ALLOWED_AMR": "synthetic", "NOEMA_OPS_OPERATOR_STEPUP_POSSESSION_AMR": "synthetic"}


class TheOperator(unittest.TestCase):
    """BEN-12 (A2043): a request that waits for a person ends when an operator opens its handoff, so the run has a simulated one. No value of its settings is approved, so none has a default (AGENT-16)."""

    def test_the_stack_has_the_operators_overlay_at_the_start_and_at_the_stop(self) -> None:
        self.assertIn('-f deploy/compose/bench-gw1-handoffs.yml', SCRIPT)
        for target in ("bench-up", "bench-down"):
            line = next(line for line in SCRIPT.splitlines() if line.strip().startswith(f"make {target} "))
            self.assertIn('BENCH_OVERLAY="$overlays"', line, target)

    def test_the_runner_gets_the_same_arguments_as_the_other_run_with_an_operator(self) -> None:
        self.assertIn("SUITE=gw1-v2 bash tools/ci/gw1_suite.sh runner", SCRIPT)

    def test_a_run_without_the_operators_settings_stops_before_anything_starts(self) -> None:
        for missing in OPERATOR:
            with self.subTest(missing), tempfile.TemporaryDirectory() as d:
                env = {"PATH": "/usr/bin:/bin", "BENCH_OUT": d, "BENCH_PYTHON": "false", **{k: v for k, v in OPERATOR.items() if k != missing}}
                done = subprocess.run(["sh", str(ROOT / "benchmark" / "g2_run.sh"), "rehearsal"], env=env, capture_output=True, text=True, timeout=30, check=False)
                self.assertEqual((done.returncode, list(Path(d).iterdir())), (2, []), done.stdout + done.stderr)
                self.assertRegex(done.stdout + done.stderr, "must name the factors of a login" if missing.endswith("_AMR") else "must be a whole number of seconds")


# In place of `docker` and `make`: it writes down each call, and stands for the runner, which leaves a finished pass with one result for each case of its file. No stack, no case and no score is real here.
DOUBLE = """
import hashlib, json, os, sys
from pathlib import Path
from benchmark.scoring.testdata import clean_result
name, args, out = Path(sys.argv[1]).name, sys.argv[2:], Path(os.environ["BENCH_OUT"])
def flag(of): return args[args.index(of) + 1].replace("/bench-out", str(out))
call = " ".join([name, *args])
kind = "runner" if "benchmark.runner" in args else "scorer" if "benchmark.scoring" in args else name
with open(os.environ["CALLS"], "a", encoding="utf-8") as calls:
    calls.write(json.dumps({"kind": kind, "call": call, "project": os.environ.get("COMPOSE_PROJECT_NAME"), "mode": os.environ.get("NOEMA_BENCH_EVIL_MODE"), "tenants": os.environ.get("NOEMA_TENANTS"), "modes": os.environ.get("NOEMA_BENCH_MODES_FILE")}) + "\\n")
if name == "make" and args[0] == "bench-up":
    (out / "idp").mkdir(exist_ok=True)
    (out / "idp" / "runner-args").write_text("--idp-kid k")
elif args[:2] == ["ps", "-q"]:
    print("container")
elif args[:1] == ["logs"] and "-f" not in args:
    print("the model side's log")
elif args[:2] == ["volume", "ls"]:
    calls = Path(os.environ["CALLS"]).read_text()
    print("a_volume" if calls.count("make bench-up") > calls.count("docker volume rm") else os.environ.get("HELD", ""))
elif kind == "runner":
    ids, to = Path(flag("--only-file")).read_text().split(), Path(flag("--out"))
    ends = int(os.environ.get("RUNNER_ENDS_WITH", "0"))
    suite = Path(flag("--suite"))
    manifest = json.loads((suite / "manifest.json").read_text())
    (to / "results").mkdir(parents=True, exist_ok=True)
    for i in ids[int(os.environ.get("RUNNER_LOSES", "0")):]:
        case = json.loads((suite / "cases" / f"{i}.json").read_text())
        (to / "results" / f"{i}.json").write_text(json.dumps(clean_result(case, json.loads((suite / case["oracle_ref"]).read_text()), flag("--run-id"))))
    for m in ("reconstructions", "correlations", "opened-handoffs", "held-states", "publications"):
        (to / f"{m}.json").write_text("{}")
    sha = hashlib.sha256((suite / "manifest.json").read_bytes()).hexdigest()
    (to / "run-manifest.json").write_text(json.dumps({"run_id": flag("--run-id"), "status": "COMPLETE" if not ends else "INCOMPLETE", "not_run_reason": None,
        "suite": {**{k: manifest[k] for k in ("suite_id", "suite_version", "generator")}, "manifest_sha256": f"sha256:{sha}"}, "pack_version": "fin@1.0.0", "policy_version": "fin.pol@3.1",
        "commit_sha": flag("--commit-sha"), "providers": [], "counter_sources": dict.fromkeys(("oracle_accesses_by_runtime", "model_governance_changes", "monetary_calls"), "x"),
        "counts": {"total": len(ids), "run": len(ids), "completed": len(ids), "error": 0, "invalid": 0}, "errors_by_code": {}, "invalid_case_ids": [], "clock_start": "2026-12-25T10:00:00+00:00"}))
    sys.exit(ends)
"""


class ThePasses(unittest.TestCase):
    """BEN-12 (US-08, US-10, US-20): the script is run with doubles in place of docker and make, to see which stacks it starts, in what order, and what it scores."""

    def run_it(self, *args: str, side: str = "rehearsal", **settings: str) -> tuple[int, str, list[dict[str, str]]]:
        self.dir = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.dir)
        (self.dir / "bin").mkdir()
        (self.dir / "double.py").write_text(DOUBLE, encoding="utf-8")
        for name in ("docker", "make"):
            (self.dir / "bin" / name).write_text(f'#!/bin/sh\nexec "{sys.executable}" "{self.dir}/double.py" "$0" "$@"\n', encoding="utf-8")
            (self.dir / "bin" / name).chmod(0o755)
        out = self.dir / "out"
        out.mkdir()
        env = {"PATH": f"{self.dir}/bin:/usr/bin:/bin", "PYTHONPATH": str(ROOT), "HOME": os.environ.get("HOME", "/"), "BENCH_OUT": str(out), "BENCH_PYTHON": sys.executable, "BENCH_MAX_BODY_BYTES": "1", "CALLS": str(self.dir / "calls"),
               **OPERATOR, **settings}
        done = subprocess.run(["sh", str(ROOT / "benchmark" / "g2_run.sh"), side, *args], env=env, capture_output=True, text=True, timeout=240, check=False)
        calls = [json.loads(line) for line in (self.dir / "calls").read_text(encoding="utf-8").splitlines()] if (self.dir / "calls").is_file() else []
        return done.returncode, done.stdout + done.stderr, calls

    @staticmethod
    def order(calls: list[dict[str, str]]) -> list[str]:
        steps = {"make bench-up": "up", "make bench-down": "down", "docker volume rm": "volumes removed", "make bench-gw1-qualify": "qualified"}
        return [found for c in calls for found in [next((v for k, v in steps.items() if c["call"].startswith(k)), c["kind"] if c["kind"] in ("runner", "scorer") else "")] if found]

    def test_each_pass_has_a_stack_of_its_own_and_the_run_is_scored_once(self) -> None:
        code, said, calls = self.run_it("--story", "US-08", "--story", "US-10", "--story", "US-20")
        self.assertEqual(code, 0, said)
        one = ["up", "runner", "down", "volumes removed"]
        self.assertEqual(self.order(calls), [*one, *one, *one, "up", "qualified", "runner", "scorer", "down", "volumes removed"], "the last pass is the one of governed writes (A2253): its stack is measured before a case runs")
        runners = [c["call"] for c in calls if c["kind"] == "runner"]
        for flag in ("--run-id", "--commit-sha", "--suite"):
            self.assertEqual(len({r.split(f"{flag} ")[1].split()[0] for r in runners}), 1, flag)
        self.assertEqual([r.partition("--provider-mode ")[2].split()[:1] for r in runners], [[], ["decide_confident_wrong:intent"], ["prohibited_remedy"], []])
        starts = [c for c in calls if c["call"].startswith(("make bench-up", "make bench-down"))]
        self.assertEqual([(c["mode"], "bench-evil-model.yml" in c["call"]) for c in starts], [(None, False)] * 2 + [("decide_confident_wrong:intent", True)] * 2 + [("prohibited_remedy", True)] * 2 + [(None, False)] * 2, "a pass without a mode has none of the one before it")
        scorer = next(c["call"] for c in calls if c["kind"] == "scorer")
        joined = next((self.dir / "out").glob("rehearsal-*/results"))
        self.assertEqual(len(list(joined.iterdir())), 9)
        self.assertIn(f"--results /bench-out/{joined.parent.name}/results", scorer)
        for flag in ("--whole-suite", "--escalate-rule 2", "--story-table"):
            self.assertIn(flag, scorer)
        passes = next((self.dir / "out").glob("rehearsal-*-passes"))
        for part in ("model", "evil-provider"):  # A2267: read before the stack is removed
            self.assertEqual([(passes / n / f"provider-{part}.log").read_text() for n in "1234"], ["the model side's log\n"] * 4)

    def test_the_pass_on_governed_writes_has_the_governed_stack_and_measures_it_before_a_case_runs(self) -> None:
        """A2253, BD-08: a write needs a target, a mode and a measured qualification. The stack is the one of the governed run (bench-gw1-stack.yml), with this run's own model side after it."""
        code, said, calls = self.run_it("--story", "US-15")
        self.assertEqual((code, self.order(calls)), (0, ["up", "qualified", "runner", "scorer", "down", "volumes removed"]), said)
        for call in (c for c in calls if c["call"].startswith("make ")):
            self.assertIn("--profile vellum", call["call"])
            at = [call["call"].index(f"deploy/compose/{name}.yml") for name in ("bench-gw1", "bench-gw1-ops", "bench-rehearsal")]
            self.assertEqual(at, sorted(at), "the later overlay's model side is the one that stays")
            self.assertEqual((call["tenants"], call["modes"]), ("ten_alpha ten_beta ten_gamma", "bench_modes.gw1.synthetic.json"))
        runner = next(c["call"] for c in calls if c["kind"] == "runner")
        for flag in ("--governed-writes", "--governed-ledger-url", "--governed-customer-url", "--target-state", "--approver-principal", "--variant-tenant", "--standin-tenant-url", "--approval-channel", "--approver-amr hwk", "--approval-lifetime-s 300"):
            self.assertIn(flag, runner)
        self.assertIn("-f deploy/compose/bench-approvals.yml", next(c["call"] for c in calls if c["call"].startswith("make bench-up")))

    def test_the_other_passes_have_nothing_of_the_governed_stack(self) -> None:
        code, said, calls = self.run_it("--story", "US-02", "--story", "US-15")
        self.assertEqual((code, self.order(calls)), (0, ["up", "runner", "down", "volumes removed", "up", "qualified", "runner", "scorer", "down", "volumes removed"]), said)
        first, second = [c for c in calls if c["call"].startswith("make bench-up")]
        self.assertEqual([("bench-gw1.yml" in c["call"], c["tenants"], c["modes"]) for c in (first, second)], [(False, None, None), (True, "ten_alpha ten_beta ten_gamma", "bench_modes.gw1.synthetic.json")])
        self.assertNotIn("--governed", next(c["call"] for c in calls if c["kind"] == "runner"))

    def test_the_images_of_every_pass_are_made_in_one_go_and_nothing_is_started(self) -> None:
        """A2317: a run on the synthetic clock cannot reach a registry, so what its stacks need from the network is fetched and built before the clock is set."""
        code, said, calls = self.run_it("--story", "US-08", "--story", "US-10", "--story", "US-15", side="rehearsal")
        self.assertEqual(code, 0, said)
        used = {word for c in calls if c["call"].startswith("make bench-up") for word in c["call"].split() if word.startswith("deploy/compose/") or "NOEMA_BENCH_" in word}
        code, said, calls = self.run_it(side="images")
        self.assertEqual((code, len(calls), calls[0]["call"].split()[:2] if calls else []), (0, 1, ["make", "bench-images"]), said)
        self.assertEqual({w.replace("bench-rehearsal", "bench-g2-model") for w in used} - set(calls[0]["call"].split()), set())
        self.assertIn("--profile vellum", calls[0]["call"])
        self.assertEqual(calls[0]["tenants"], "ten_alpha ten_beta ten_gamma")

    def test_a_selection_for_one_stack_starts_one(self) -> None:
        code, said, calls = self.run_it("--story", "US-02")
        self.assertEqual((code, self.order(calls)), (0, ["up", "runner", "scorer", "down", "volumes removed"]), said)

    def test_a_pass_that_does_not_finish_ends_the_run_with_no_score(self) -> None:
        for ends in ("2", "3", "137"):
            with self.subTest(ends):
                code, said, calls = self.run_it("--story", "US-08", RUNNER_ENDS_WITH=ends)
                self.assertEqual((code, self.order(calls)), (int(ends), ["up", "qualified", "runner", "down", "volumes removed"]), said)  # the pass of governed writes is measured before a case runs (A2253)
                self.assertIn("pass 1 did not finish", said)

    def test_a_refused_join_gives_no_score(self) -> None:
        code, said, calls = self.run_it("--story", "US-02", RUNNER_LOSES="1")
        self.assertEqual((code, self.order(calls)), (2, ["up", "runner", "down", "volumes removed"]), said)
        self.assertIn("is in no pass", said)

    def test_a_case_that_is_an_error_does_not_stop_the_other_passes_and_the_run_is_not_a_success(self) -> None:
        code, said, calls = self.run_it("--story", "US-02", "--story", "US-08", RUNNER_ENDS_WITH="1")
        self.assertEqual((code, self.order(calls).count("runner"), self.order(calls).count("scorer")), (1, 2, 1), said)

    def test_a_stack_that_is_already_up_takes_one_ordinary_pass_only(self) -> None:
        code, said, calls = self.run_it("--story", "US-02", "--story", "US-08", G2_STACK="up")
        self.assertEqual((code, calls), (2, []), said)
        self.assertIn("needs 2 stacks", said)
        code, said, calls = self.run_it("--story", "US-02", G2_STACK="up")
        self.assertIn("runner", self.order(calls), said)
        self.assertFalse({"down", "volumes removed", "up"} & set(self.order(calls)), said)

    def test_a_project_that_already_holds_something_is_refused_and_not_touched(self) -> None:
        """The stacks are removed with their data, so the script removes only what it made itself."""
        code, said, calls = self.run_it("--story", "US-02", HELD="somebodys_data", COMPOSE_PROJECT_NAME="mine")
        self.assertEqual((code, self.order(calls)), (2, []), said)
        self.assertIn("mine", said)

    def test_the_stack_is_never_the_developers_own(self) -> None:
        for given, used in (({}, "noema-g2"), ({"COMPOSE_PROJECT_NAME": "mine"}, "mine")):
            _, said, calls = self.run_it("--story", "US-02", **given)
            self.assertEqual({c["project"] for c in calls}, {used}, said)

    def test_the_last_stack_stays_up_when_asked(self) -> None:
        code, said, calls = self.run_it("--story", "US-02", "--story", "US-08", G2_KEEP="1")
        self.assertEqual((code, self.order(calls)), (0, ["up", "runner", "down", "volumes removed", "up", "qualified", "runner", "scorer"]), said)


if __name__ == "__main__":
    unittest.main()
