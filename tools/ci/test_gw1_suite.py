"""BEN-42 (A1885, A2043; REQ-BEN-009, REQ-REL-001; INV-22): the `suite` input of the GW1 workflow (.github/workflows/bench-gw1-stack.yml). SYNTHETIC.

The steps that call the generator, the runner and the scorer are run here with a `docker` that only writes down how it was called. With gw1-v1, the default, every call must be the one the workflow made
before the input existed, word for word (testdata/gw1_workflow_calls.json, written from the workflow of 579232841). With gw1-v2 the runner also opens handoffs through the operator route and the scorer uses
rule 2, in both legs and in the score after the watch window. Run through tools/ci/test_stack_check_services.py, the module CI names."""
import copy
import json
import os
import pathlib
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import unittest
from typing import Any

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
COMPOSE = ROOT / "deploy" / "compose"
WORKFLOW = ROOT / ".github" / "workflows" / "bench-gw1-stack.yml"
BEFORE = pathlib.Path(__file__).resolve().parent / "testdata" / "gw1_workflow_calls.json"
OVERLAY = COMPOSE / "bench-gw1-handoffs.yml"
TODAY = {"run_id": "r1", "mode": "full", "max_body_bytes": "65536", "runner_bound_seconds": "1560"}
V2 = {"suite": "gw1-v2"}
# SYNTHETIC, for the bench alone. Every stack job sets its modes with an operator's token (A2209), so both suites give the five settings of that token; only gw1-v2 opens a handoff, so it alone gives the timeout.
TOKEN = {"NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS": "300", "NOEMA_OPS_OPERATOR_SKEW_SECONDS": "60",  # A2149, A2186
         "NOEMA_OPS_OPERATOR_STEPUP_MAX_AGE_SECONDS": "300", "NOEMA_OPS_OPERATOR_STEPUP_ALLOWED_AMR": "synthetic", "NOEMA_OPS_OPERATOR_STEPUP_POSSESSION_AMR": "synthetic"}  # OD-P-321, 26 Dec 2026
APPROVED = {**TOKEN, "OPERATOR_TIMEOUT_S": "10"}
STEPS = {"gw1-stack": ("run", "reconcile"), "gw1-stack-b": ("legbrun", "legbscore", "legbreconcile")}
CONTEXT = {"github.run_id": "1", "github.sha": "c0", "steps.run.outputs.run_id": "r1-a", "needs.gw1-stack.outputs.base_run_id": "r1"}
OPEN = ["--open-handoffs", "--ops-url", "https://ops:8443", "--ops-ca", "/tls/operator-ca.crt", "--operator-cert", "/tls/operator-client.crt", "--operator-key", "/tls/operator-client.key",
        "--operator-token-program", "/bench-out/idp/operator-token", "--operator-timeout-s", "10"]
TLS = {"/tls/operator-ca.crt", "/tls/operator-client.crt", "/tls/operator-client.key"}  # what the A1346 post presents, and nothing else of its directory
DOCKER = """#!/usr/bin/env python3
import json, os, sys
open(os.environ["CALLS"], "a").write(json.dumps(sys.argv[1:]) + "\\n")
if "closes-at" in sys.argv: print("none")
if sys.argv[-3:] == ["ps", "-q", "bench-runner"]: print("c1")  # the runner is running and not paused (A2141)
if sys.argv[1] == "inspect": print("true false")
if "-f" in sys.argv[sys.argv.index("logs"):] if "logs" in sys.argv else False: os.execv("/bin/sleep", ["sleep", "20"])
"""


def workflow() -> Any:
    return yaml.safe_load(WORKFLOW.read_text())


def given(doc: Any, inputs: dict[str, str]) -> dict[str, str]:
    """The inputs of a dispatch: what the person gave, and the default of the rest."""
    declared = doc[True]["workflow_dispatch"]["inputs"]  # YAML reads the key `on` as true
    return {name: inputs.get(name, str(spec.get("default", ""))) for name, spec in declared.items()}


def value(text: str, inputs: dict[str, str]) -> str:
    """An `env` value as GitHub fills it in, for the two forms this workflow uses: a name, and `inputs.x == 'a' && 'b' || 'c'`."""
    def one(m: re.Match[str]) -> str:
        choice = re.fullmatch(r"inputs\.(\w+) == '([^']*)' && '([^']*)' \|\| '([^']*)'", m[1])
        if choice:
            return choice[3] if inputs[choice[1]] == choice[2] else choice[4]
        return inputs[m[1][len("inputs."):]] if m[1].startswith("inputs.") else CONTEXT[m[1]]
    return re.sub(r"\$\{\{ (.*?) \}\}", one, text)


def step(job: Any, name: str) -> Any:
    return next(st for st in job["steps"] if name in (st.get("id"), st.get("name")))


def environment(doc: Any, job: str, st: Any, inputs: dict[str, str]) -> dict[str, str]:
    return {k: value(str(v), given(doc, inputs)) for k, v in {**doc["jobs"][job]["env"], **st.get("env", {})}.items()}


def calls(inputs: dict[str, str]) -> list[Any]:
    """[step, argv] of every `docker compose exec` the two legs make."""
    doc, out = workflow(), []
    with tempfile.TemporaryDirectory() as d:
        tmp = pathlib.Path(d)
        (tmp / "bin").mkdir()
        (tmp / "benchmark/out/idp").mkdir(parents=True)
        for name in ("tools", "deploy"):
            (tmp / name).symlink_to(ROOT / name)
        (tmp / "benchmark/out/idp/runner-args").write_text(f"--idp-key {tmp}/benchmark/out/idp/key/private.pem --tenant-id ten_alpha\n")
        for name, text in (("docker", DOCKER), ("sleep", '#!/bin/sh\n[ "$1" = 2 ] || exec /bin/sleep 20 > /dev/null\n')):
            (tmp / "bin" / name).write_text(text)
            (tmp / "bin" / name).chmod(0o755)
        for job, ids in STEPS.items():
            for name in ids:
                st, log = step(doc["jobs"][job], name), tmp / f"{name}.calls"
                env = {"PATH": f"{tmp}/bin:{os.environ['PATH']}", "HOME": d, "CALLS": str(log), "GITHUB_OUTPUT": f"{tmp}/{name}.output", "RUNNER_TEMP": d, **environment(doc, job, st, inputs)}
                shell = subprocess.Popen(["bash", "-c", st["run"]], cwd=tmp, env=env, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
                try:
                    shell.wait(timeout=60)
                finally:
                    os.killpg(shell.pid, signal.SIGKILL)  # the step's watchdogs sleep on after it
                out += [[name, argv] for argv in map(json.loads, log.read_text().splitlines()) if "exec" in argv]
    return out


def module(argv: list[str], name: str) -> bool:
    return name in argv


class Gw1Suite(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.before = json.loads(BEFORE.read_text())
        cls.v1, cls.v2 = calls(TODAY), calls({**TODAY, **V2})

    def test_todays_inputs_make_todays_calls_word_for_word(self) -> None:
        self.assertEqual(self.before, self.v1)
        self.assertEqual(self.before, calls({**TODAY, "suite": "gw1-v1"}))
        self.assertEqual((2, 2, 4), tuple(sum(module(a, f"benchmark.{m}") for _, a in self.v1) for m in ("generator", "runner", "scoring")))

    def test_the_suite_is_a_choice_and_gw1_v1_is_the_default(self) -> None:
        asked = workflow()[True]["workflow_dispatch"]["inputs"]
        self.assertEqual(("choice", ["gw1-v1", "gw1-v2"], "gw1-v1"), (asked["suite"]["type"], asked["suite"]["options"], asked["suite"]["default"]))
        self.assertEqual([], [name for name in asked if name.startswith("operator_")], "the operator's values are the approved ones, and nobody gives others at a dispatch")

    def test_the_operators_values_are_the_approved_ones_and_gw1_v1_has_no_timeout(self) -> None:  # A2149, A2186, OD-P-321
        doc = workflow()
        for job in STEPS:
            for inputs, want in ((TODAY, {**TOKEN, "OPERATOR_TIMEOUT_S": ""}), ({**TODAY, **V2}, APPROVED)):
                got = environment(doc, job, {}, inputs)
                self.assertEqual(want, {name: got[name] for name in APPROVED}, job)
        lines = WORKFLOW.read_text().splitlines()
        first = [i for i, line in enumerate(lines) if any(line.strip().startswith(f"{name}:") for name in APPROVED)][::len(APPROVED)]
        self.assertEqual([True, True, True], [all(word in lines[i - 1] for word in ("SYNTHETIC", "A2186", "OD-P-321")) for i in first], "each job says that they are SYNTHETIC and who approved them")

    def test_the_agent_positive_job_has_the_approved_operator_values_too(self) -> None:  # A2149, A2186, OD-P-321; SR2's finding on noema#1592: the loop above covers only the two stack jobs
        doc = workflow()
        job = doc["jobs"]["agent-positive"]
        got = environment(doc, "agent-positive", {}, {**TODAY, "mode": "agent-positive"})
        self.assertEqual(TOKEN, {name: got[name] for name in TOKEN}, "the agent-positive job gives the five settings of the operator's token, and they are the approved ones")
        self.assertNotIn("OPERATOR_TIMEOUT_S", job["env"], "only gw1-v2 opens a handoff, so the agent-positive job gives no timeout")

    def test_no_other_file_gives_an_operator_a_value(self) -> None:
        """A2186: a real tenant has no default and does not start without them (loadModeSettings, services/core/cmd/ops), so the values stand in the bench workflows (A2233, A2267) and nowhere else."""
        given = re.compile(r"NOEMA_OPS_OPERATOR_(?:(?:MAX_LIFETIME|SKEW|STEPUP_MAX_AGE)_SECONDS\"?(?:\s*[:=]\s*[\"']?\d|:?[-=]\d)|STEPUP_(?:ALLOWED|POSSESSION)_AMR\"?(?:\s*[:=]\s*[\"']?\w|:?[-=]\w))")
        tests = re.compile(r"(^|/)test_[^/]*$|_test\.go$")
        files = subprocess.run(["git", "ls-files", "-z"], cwd=ROOT, capture_output=True, text=True, check=True).stdout.split("\0")
        found = [f for f in files if f and not tests.search(f) and (ROOT / f).is_file() and given.search((ROOT / f).read_text(errors="replace"))]
        self.assertEqual([f".github/workflows/bench-{n}.yml" for n in ("evil-modes", "g1-stack", "g2-run", "gw1-stack", "smoke-pr", "stack-suite")], sorted(found))  # EXE-16: the stacks that write, and the two of main that still carry them
        for text in ('NOEMA_OPS_OPERATOR_SKEW_SECONDS: "60"', "NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS=300", "${NOEMA_OPS_OPERATOR_SKEW_SECONDS:-60}", "NOEMA_OPS_OPERATOR_STEPUP_MAX_AGE_SECONDS=300", 'NOEMA_OPS_OPERATOR_STEPUP_ALLOWED_AMR: "synthetic"', "${NOEMA_OPS_OPERATOR_STEPUP_POSSESSION_AMR:-synthetic}"):
            self.assertRegex(text, given)

    def test_gw1_v2_opens_handoffs_and_scores_by_rule_2_in_both_legs_and_changes_nothing_else(self) -> None:
        overlay = ["-f", "deploy/compose/bench-gw1-handoffs.yml"]
        want = []
        for name, argv in self.before:
            at = argv.index("deploy/compose/bench-gw1-ops.yml") + 1
            argv = argv[:at] + overlay + argv[at:]
            run = "run-b" if name.startswith("legb") else "run"
            if module(argv, "benchmark.runner"):
                argv += OPEN
            if module(argv, "benchmark.scoring"):
                argv += ["--escalate-rule", "2", "--reconstructions", f"/bench-out/{run}/reconstructions.json", "--correlations", f"/bench-out/{run}/correlations.json"]
            want.append([name, argv])
        self.assertEqual(want, self.v2)

    def test_each_job_sets_up_the_modes_and_the_console_for_both_suites_and_never_with_sql(self) -> None:
        """A2117: a suite with no mode set can write nothing, so its result says nothing of the writes; both suites have their modes from the one file."""
        doc = workflow()
        for job in STEPS:
            for inputs in (TODAY, {**TODAY, "suite": "gw1-v1"}, {**TODAY, **V2}):
                self.assertEqual("1", environment(doc, job, {}, inputs)["NOEMA_BENCH_MODES"], "make bench-up then runs the provisioning command for each tenant (bench-modes-seed)")
        for text in (WORKFLOW.read_text(), OVERLAY.read_text(), (ROOT / "tools/ci/gw1_suite.sh").read_text()):
            self.assertNotRegex(text, r"(?i)psql|insert into|handoff_setting")

    def check(self, inputs: dict[str, str], modes_overlay: bool = True, **setting: str) -> tuple[int, str]:
        """The workflow's own first step, in a checkout that has the modes overlay or not, with a setting of the job's changed or not."""
        doc, codes = workflow(), []
        with tempfile.TemporaryDirectory() as d:
            tmp = pathlib.Path(d)
            (tmp / "deploy/compose").mkdir(parents=True)
            (tmp / "tools").symlink_to(ROOT / "tools")
            if modes_overlay:
                (tmp / "deploy/compose/bench-modes.yml").write_text("services: {}\n")
            for job in STEPS:
                st = step(doc["jobs"][job], "Validate the inputs")
                done = subprocess.run(["bash", "-c", st["run"]], cwd=tmp, env={"PATH": os.environ["PATH"], **environment(doc, job, st, inputs), **setting}, capture_output=True, text=True, timeout=20)
                codes.append((done.returncode, done.stdout + done.stderr))
        self.assertEqual(codes[0], codes[1], "both jobs check the same")
        return codes[0]

    def test_a_dispatch_that_cannot_be_what_it_says_stops_before_anything_is_built(self) -> None:
        v2 = {**TODAY, **V2}
        self.assertEqual((0, ""), self.check(TODAY))
        self.assertEqual((0, ""), self.check(v2))
        self.assertEqual(3, self.check(TODAY, modes_overlay=False)[0], "NOT RUN: a tenant with no mode set can write nothing")
        self.assertEqual(2, self.check({**TODAY, "suite": "gw1-v3"})[0])
        self.assertEqual(3, self.check(v2, modes_overlay=False)[0], "NOT RUN: a tenant with no console handoff setting hands nothing off")
        seconds = ("", "0", "1.5", "12345")
        for name, says, bad in (("OPERATOR_TIMEOUT_S", "operator_timeout_seconds", ("", "0", "-1", "1.5", "5s", "010", "1 --x", "12345")), ("NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS", "operator_token_max_lifetime_seconds", seconds),
                                ("NOEMA_OPS_OPERATOR_SKEW_SECONDS", "operator_token_skew_seconds", ("", "-1", "00", "x", "1.5", "12345")), ("NOEMA_OPS_OPERATOR_STEPUP_MAX_AGE_SECONDS", "operator_stepup_max_age_seconds", seconds),
                                ("NOEMA_OPS_OPERATOR_STEPUP_ALLOWED_AMR", "operator_stepup_allowed_amr", ("", "a b", "a\nb", "a;b")), ("NOEMA_OPS_OPERATOR_STEPUP_POSSESSION_AMR", "operator_stepup_possession_amr", ("", "a b", "$(a)"))):
            for text in bad:
                for inputs in (v2,) if name == "OPERATOR_TIMEOUT_S" else (v2, TODAY):  # both suites set their modes with an operator's token
                    code, said = self.check(inputs, **{name: text})
                    self.assertEqual((2, True), (code, says in said), (name, text, said))
        self.assertEqual(2, self.check(TODAY, OPERATOR_TIMEOUT_S="5")[0], "a timeout without gw1-v2 is a mistake, as it is for the runner")

    def test_a_suite_the_script_does_not_know_gives_no_arguments(self) -> None:
        for words in (["runner"], ["scorer", "run"]):
            done = subprocess.run(["bash", str(ROOT / "tools/ci/gw1_suite.sh"), *words], env={"PATH": os.environ["PATH"], "SUITE": "gw1-v3"}, capture_output=True, text=True, timeout=20)
            self.assertEqual((2, ""), (done.returncode, done.stdout))


def findings(cfg: Any) -> list[str]:
    """What the gw1-v2 overlay may not do, read from the resolved Compose configuration: the runner reaches the operator route and no database, and holds the ops post's own three files."""
    bad, svc = [], cfg["services"]
    runner, ops = svc["bench-runner"], svc["ops"]
    if set(runner["networks"]) != {"bench_net", "edge_net", "ops_net"}:
        bad.append("the runner joins ops_net and no other new network: data_net holds the database")
    if set(ops["networks"]) != {"data_net", "ops_net"}:
        bad.append("ops is on data_net and ops_net")
    if not cfg["networks"]["ops_net"].get("internal"):
        bad.append("ops_net is internal")
    if [n for n, s in svc.items() if "ops_net" in (s.get("networks") or {})] != ["bench-runner", "ops"]:
        bad.append("only the runner and ops are on ops_net")
    if ops.get("ports") or runner.get("ports"):
        bad.append("nothing is published")
    tls = {v["target"]: v for v in runner["volumes"] if v["target"].startswith("/tls") or "secrets" in str(v.get("source"))}
    if set(tls) != TLS or any(not v.get("read_only") or not v["source"].endswith("/secrets" + v["target"]) for v in tls.values()):
        bad.append("the runner holds the operator CA, certificate and key, read-only, and nothing else of the secrets")
    keys = next((v for v in ops["volumes"] if v["target"] == "/run/operator-keys"), {})
    if not keys.get("read_only") or not str(keys.get("source")).endswith("/idp/operator-keys"):
        bad.append("ops reads the operator's public keys, read-only")
    if any(v["target"] == "/run/operator-keys" for n, s in svc.items() if n != "ops" for v in s.get("volumes") or []):
        bad.append("only ops reads the operator's public keys")
    return bad


SERVICE_MUTANTS = {
    "the runner joins the database's network": lambda c: c["services"]["bench-runner"]["networks"].update({"data_net": None}),
    "the runner leaves ops_net": lambda c: c["services"]["bench-runner"]["networks"].pop("ops_net"),
    "ops joins the edge": lambda c: c["services"]["ops"]["networks"].update({"edge_net": None}),
    "ops_net has a way out": lambda c: c["networks"]["ops_net"].pop("internal"),
    "another service joins ops_net": lambda c: c["services"]["model"]["networks"].update({"ops_net": None}),
    "ops is published": lambda c: c["services"]["ops"].update({"ports": [{"target": 8443}]}),
    "the runner holds the whole directory": lambda c: c["services"]["bench-runner"]["volumes"].append({"source": "/x/secrets/tls", "target": "/tls", "read_only": True}),
    "the runner holds another secret": lambda c: c["services"]["bench-runner"]["volumes"].append({"source": "/x/secrets/other", "target": "/other", "read_only": True}),
    "the runner's key is writable": lambda c: [v.update({"read_only": False}) for v in c["services"]["bench-runner"]["volumes"] if v["target"] == "/tls/operator-client.key"],
    "the runner's certificate is another's": lambda c: [v.update({"source": "/x/secrets/tls/core-client.crt"}) for v in c["services"]["bench-runner"]["volumes"] if v["target"] == "/tls/operator-client.crt"],
    "the operator keys are writable": lambda c: [v.update({"read_only": False}) for v in c["services"]["ops"]["volumes"] if v["target"] == "/run/operator-keys"],
    "the core reads the operator's keys": lambda c: c["services"]["core"]["volumes"].append({"source": "/x/idp/operator-keys", "target": "/run/operator-keys", "read_only": True}),
}


@unittest.skipUnless(shutil.which("docker"), "docker compose is not installed here; CI has it")
class Gw1HandoffsOverlay(unittest.TestCase):
    def config(self, *overlays: str, **env: str) -> "subprocess.CompletedProcess[str]":
        sys.path.insert(0, str(COMPOSE / "netcheck"))
        import profiles
        names = ["docker-compose.yml", *profiles.BENCH_OVERLAYS, profiles.OPS_OVERLAY, "bench-gw1.yml", "bench-gw1-ops.yml", *overlays]
        return subprocess.run(["docker", "compose", *(a for n in names for a in ("-f", str(COMPOSE / n))), "--profile", "bench", "--profile", "vellum", "config", "--format", "json"], capture_output=True, text=True, timeout=60,
                              env={**os.environ, **profiles.BENCH_ENV, **env})

    def test_the_runner_reaches_the_operator_route_and_nothing_more(self) -> None:
        values = {"NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS": "8", "NOEMA_OPS_OPERATOR_SKEW_SECONDS": "0"}
        done = self.config(OVERLAY.name, **values)
        self.assertEqual(0, done.returncode, done.stderr[:400])
        cfg = json.loads(done.stdout)
        self.assertEqual([], findings(cfg))
        env = cfg["services"]["ops"]["environment"]
        self.assertEqual({**values, "NOEMA_OPS_OPERATOR_KEY_DIR": "/run/operator-keys", "NOEMA_OPS_MODE_EVIDENCE_DIR": "/run/mode-evidence", "NOEMA_PACK_DIR": "/run/packs"},
                         {k: env[k] for k in (*values, "NOEMA_OPS_OPERATOR_KEY_DIR", "NOEMA_OPS_MODE_EVIDENCE_DIR", "NOEMA_PACK_DIR")})
        self.assertEqual("bench", env.get("NOEMA_PROFILE"))  # A2236: with any other profile, or none, the core refuses the synthetic login and these stacks' values
        # A2116: a GW1 tenant is bound to two packs, so the operator's route reads both, as the core and the provisioning command do. With one, it refuses GOVERNED for a capability of the other.
        sets = {k: env.get(k) for k in ("NOEMA_PACK_SET_ROOT", "NOEMA_PACK_SET_MANIFESTS")}
        self.assertEqual({"NOEMA_PACK_SET_ROOT": "/run/pack-set", "NOEMA_PACK_SET_MANIFESTS": "fin@1=fintech/manifest.v3.json acct@1=acct/manifest.v3.json"}, sets)
        self.assertEqual(["/run/pack-set/acct@1", "/run/pack-set/fin@1"], sorted(v["target"] for v in cfg["services"]["ops"]["volumes"] if v["target"].startswith("/run/pack-set") and v.get("read_only") and v["source"].endswith("/packs")))
        for name, mutate in SERVICE_MUTANTS.items():
            broken = copy.deepcopy(cfg)
            mutate(broken)
            self.assertTrue(findings(broken), f"no finding for: {name}")
        for name in values:
            self.assertNotEqual(0, self.config(OVERLAY.name, **{**values, name: ""}).returncode, f"{name} has no default")

    def test_no_deployable_profile_carries_the_synthetic_login(self) -> None:
        """A2236 (INV-12): dev, ci and demo hold no operator setting, no synthetic factor and no profile that would let the core take one, even with the bench's values in the environment."""
        values = {**TOKEN, "NOEMA_PROFILE": "bench"}
        for profile in ("dev", "ci", "demo"):
            with self.subTest(profile):
                done = subprocess.run(["docker", "compose", "-f", str(COMPOSE / "docker-compose.yml"), "--profile", profile, "config", "--format", "json"], capture_output=True, text=True, timeout=60, env={**os.environ, **values})
                self.assertEqual(0, done.returncode, done.stderr[:400])
                services = json.loads(done.stdout)["services"]
                self.assertTrue(services)
                for name, svc in services.items():
                    env, command = svc.get("environment") or {}, [str(c) for c in (svc.get("command") or [])]
                    self.assertNotIn(env.get("NOEMA_PROFILE"), ("bench", "test"), name)
                    self.assertEqual([], [k for k, v in env.items() if k in TOKEN or v == "synthetic"], name)
                    self.assertEqual([], [c for c in command if c == "synthetic" or c.startswith(("--profile", "--operator-"))], name)

    def test_the_stack_does_not_start_without_the_operators_keys(self) -> None:  # read from the file: Compose versions print this setting differently
        keys = next(v for v in yaml.safe_load(OVERLAY.read_text())["services"]["ops"]["volumes"] if isinstance(v, dict))
        self.assertEqual({"create_host_path": False}, keys["bind"], "Compose must not make an empty key directory")

    def test_without_it_the_runner_is_where_it_was(self) -> None:
        cfg = json.loads(self.config().stdout)
        self.assertEqual({"bench_net", "edge_net"}, set(cfg["services"]["bench-runner"]["networks"]))
        self.assertNotIn("ops_net", cfg["networks"])


if __name__ == "__main__":
    unittest.main()
