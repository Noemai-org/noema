"""EXE-16 (A2307 to A2310; REQ-CAP-003, REQ-ENV-002, REQ-TST-004; INV-22, INV-29): the G1, stack-suite and evil-modes stacks write to the ledger target. One tenant: deploy/compose/bench-ledger.yml gives the core the
governed binding, tools/ci/ledger_stack.sh gives the runner its arguments and has the kit qualify the writes. SYNTHETIC. CI runs it through tools/ci/test_stack_check_services.py."""
import copy
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from typing import Any

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
COMPOSE = ROOT / "deploy" / "compose"
OVERLAY = COMPOSE / "bench-ledger.yml"
TARGETS = COMPOSE / "gw1" / "targets-one-tenant.json"
SCRIPT = ROOT / "tools" / "ci" / "ledger_stack.sh"
STACKS = {"bench-g1-stack.yml": "g1-stack", "bench-stack-suite.yml": "stack-suite", "bench-evil-modes.yml": "mode"}
CORE_MOUNTS = {"/run/gw1/ledger/read": "mock_ledger_read_credential", "/run/gw1/ledger/write": "mock_ledger_write_credential",
               "/run/gw1/customer/read": "mock_customer_read_credential", "/run/gw1/customer/write": "mock_customer_write_credential"}
OPERATOR = {"NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS": "71", "NOEMA_OPS_OPERATOR_SKEW_SECONDS": "7", "NOEMA_OPS_OPERATOR_STEPUP_MAX_AGE_SECONDS": "72", "NOEMA_OPS_OPERATOR_STEPUP_ALLOWED_AMR": "x-factor", "NOEMA_OPS_OPERATOR_STEPUP_POSSESSION_AMR": "x-factor"}  # the test's own
Json = dict[str, Any]


def services(name: str) -> Json:
    got: Json = yaml.safe_load((COMPOSE / name).read_text())["services"]
    return got


def job(name: str) -> Json:
    got: Json = yaml.safe_load((ROOT / ".github/workflows" / name).read_text())["jobs"][STACKS[name]]
    return got


class TheOverlay(unittest.TestCase):
    def test_the_targets_are_the_ledger_and_the_customer_of_the_gw1_file_and_no_other_tenants(self) -> None:
        gw1 = json.loads((COMPOSE / "gw1" / "targets.json").read_text())
        self.assertEqual({k: gw1[k] for k in ("ledger", "customer")}, json.loads(TARGETS.read_text()))

    def test_the_core_gets_the_gw1_stacks_binding_and_exactly_the_four_credentials(self) -> None:
        core, gw1 = services(OVERLAY.name)["core"], services("bench-gw1.yml")["core"]
        for key in ("NOEMA_GOVERNED_BINDING_FILE", "NOEMA_GOVERNED_TARGETS_FILE", "NOEMA_GOVERNED_TENANT_ID"):
            self.assertEqual(gw1["environment"][key], core["environment"][key], key)
        self.assertEqual({"NOEMA_GOVERNED_BINDING_FILE", "NOEMA_GOVERNED_TARGETS_FILE", "NOEMA_GOVERNED_TENANT_ID"}, set(core["environment"]))
        self.assertEqual({"../../services/core/adapters/vellum/binding.json:/run/gw1/binding.json:ro", "./gw1/targets-one-tenant.json:/run/gw1/targets.json:ro", *(f"{v}:{t}:ro" for t, v in CORE_MOUNTS.items())}, set(core["volumes"]))

    def test_the_runner_holds_its_own_copies_of_the_bench_tokens(self) -> None:
        svc = services(OVERLAY.name)
        one, runner = svc["ledger-runner-credentials"], svc["bench-runner"]
        self.assertEqual(("none", "0:0", ["ALL"]), (one["network_mode"], one["user"], one["cap_drop"]))
        self.assertEqual(["mock_ledger_bench_credential:/src/mock-ledger:ro", "mock_customer_bench_credential:/src/mock-customer:ro", "gw1_runner_credentials:/out"], one["volumes"])
        self.assertEqual("service_completed_successfully", runner["depends_on"]["ledger-runner-credentials"]["condition"])
        self.assertEqual(["gw1_runner_credentials:/creds/gw1:ro"], runner["volumes"])

    def test_it_leaves_the_model_alone(self) -> None:
        self.assertNotIn("model", services(OVERLAY.name), "G1 keeps its own replay recordings")


CORE_ONLY = {
    "the model reads the ledger's write token": lambda c: c["services"]["model"].setdefault("volumes", []).append({"source": "mock_ledger_write_credential", "target": "/x", "read_only": True}),
    "the core reads the ledger's truth token": lambda c: c["services"]["core"]["volumes"].append({"source": "mock_ledger_bench_credential", "target": "/x", "read_only": True}),
    "the core holds the write token writable": lambda c: [v.update({"read_only": False}) for v in c["services"]["core"]["volumes"] if v.get("source") == "mock_ledger_write_credential"],
    "the core reads the runner's copies": lambda c: c["services"]["core"]["volumes"].append({"source": "gw1_runner_credentials", "target": "/x", "read_only": True}),
    "the runner reads the ledger's write token": lambda c: c["services"]["bench-runner"]["volumes"].append({"source": "mock_ledger_write_credential", "target": "/x", "read_only": True}),
    "the core reads the switch's token": lambda c: c["services"]["core"]["volumes"].append({"source": "mock_switch_read_credential", "target": "/x", "read_only": True}),
    "the core joins the oracle side": lambda c: c["services"]["core"]["networks"].update({"bench_net": None}),
    "the runner holds its copies writable": lambda c: [v.update({"read_only": False}) for v in c["services"]["bench-runner"]["volumes"] if v.get("source") == "gw1_runner_credentials"],
}


@unittest.skipUnless(shutil.which("docker"), "docker compose is not installed here; CI has it")
class Resolved(unittest.TestCase):
    def config(self, *overlays: str, profiles_: tuple[str, ...] = ("bench", "vellum"), **env: str) -> Json:
        sys.path.insert(0, str(COMPOSE / "netcheck"))
        import profiles
        names = ["docker-compose.yml", *profiles.BENCH_OVERLAYS, *overlays]
        done = subprocess.run(["docker", "compose", *(a for n in names for a in ("-f", str(COMPOSE / n))), *(a for p in profiles_ for a in ("--profile", p)), "config", "--format", "json"], capture_output=True, text=True, timeout=60,
                              env={**os.environ, **profiles.BENCH_ENV, **OPERATOR, **env})
        self.assertEqual(0, done.returncode, done.stderr[:400])
        got: Json = json.loads(done.stdout)
        return got

    def test_only_the_core_holds_the_write_tokens_and_only_the_runner_the_truth_tokens(self) -> None:
        import vellum
        cfg = self.config("bench-ops.yml", OVERLAY.name, "bench-gw1-ops.yml")
        self.assertEqual([], vellum.problems(cfg, governed=True))
        self.assertNotEqual([], vellum.problems(cfg), "without the overlay's own rule, the core may hold none of them")
        for name, mutate in CORE_ONLY.items():
            broken = copy.deepcopy(cfg)
            mutate(broken)
            self.assertNotEqual([], vellum.problems(broken, governed=True), f"no finding for: {name}")

    def test_the_stack_is_the_bench_stack_with_the_binding_and_nothing_of_gw1(self) -> None:
        base, cfg = self.config("bench-ops.yml"), self.config("bench-ops.yml", OVERLAY.name)
        self.assertEqual({"ledger-runner-credentials", "gw1-envelope-seed"}, set(cfg["services"]) - set(base["services"]))
        changed = [n for n in base["services"] if base["services"][n] != cfg["services"][n]]
        self.assertEqual(["bench-runner", "core"], sorted(changed))
        self.assertEqual("ten_alpha", cfg["services"]["core"]["environment"]["NOEMA_GOVERNED_TENANT_ID"])
        self.assertEqual("ten_alpha", cfg["services"]["gw1-envelope-seed"]["environment"]["NOEMA_ENVELOPE_TENANTS"])
        self.assertTrue({"gw1-envelope-seed", "mock-ledger", "mock-customer"} <= set(cfg["services"]["core"]["depends_on"]))
        self.assertEqual("service_completed_successfully", cfg["services"]["core"]["depends_on"]["gw1-envelope-seed"]["condition"], "no core before its exposure envelope")
        self.assertTrue({"ledger-runner-credentials", "mock-ledger", "mock-customer"} <= set(cfg["services"]["bench-runner"]["depends_on"]))

    def test_it_composes_with_the_evil_modes(self) -> None:
        self.config("bench-ops.yml", OVERLAY.name, "bench-gw1-ops.yml", "bench-provider-mode.yml", profiles_=("bench", "vellum", "evil-reassurance"), BENCH_MODE_FILE="reassurance.json")


class TheScript(unittest.TestCase):
    def run_script(self, *words: str, **env: str) -> "subprocess.CompletedProcess[str]":
        return subprocess.run(["bash", str(SCRIPT), *words], cwd=ROOT, env={"PATH": os.environ["PATH"], **env}, capture_output=True, text=True, timeout=20)

    def test_the_runner_is_given_the_ledger_as_the_gw1_stack_gives_it(self) -> None:
        done = self.run_script("runner", "/bench-out/ledger.log")
        self.assertEqual(0, done.returncode, done.stderr)
        words = done.stdout.split()
        at = {f: words[words.index(f) + 1] for f in ("--bench-url", "--governed-ledger-url", "--bench-credential-file", "--governed-ledger-credential-file", "--target-log", "--approver-principal")}
        self.assertEqual((at["--bench-url"], at["--bench-credential-file"]), (at["--governed-ledger-url"], at["--governed-ledger-credential-file"]), "one ledger: a scenario is prepared where its write lands")
        self.assertEqual("/bench-out/ledger.log", at["--target-log"])
        gw1 = (ROOT / ".github/workflows/bench-gw1-stack.yml").read_text()
        call = re.sub(r"\\\n\s*", " ", gw1[gw1.index("python -m benchmark.runner \\"):])
        pairs = [" ".join(words[i:i + 2]) if i + 1 < len(words) and not words[i + 1].startswith("--") else words[i] for i in range(len(words)) if words[i].startswith("--")]
        for pair in pairs:
            if not pair.startswith(("--bench-", "--target-log")):  # GW1's own move of these is a workflow edit
                self.assertIn(pair, call, pair)
        self.assertNotIn("--variant-tenant", words, "one tenant plays no variant of another")
        for flag in ("--governed-writes", "--governed-limits-file", "--governed-lattice-file", "--governed-customer-url", "--governed-customer-credential-file"):
            self.assertIn(flag, words, "without it the run is not a governed one, or a write is not checked")
        self.assertEqual(2, words.count("--target-state"), "the ledger and the customer record")

    def test_no_word_or_a_wrong_one_gives_no_arguments(self) -> None:
        for words in ((), ("runner",), ("other", "x"), ("qualify",), ("qualify", "x.log")):
            done = self.run_script(*words)
            self.assertEqual((2, ""), (done.returncode, done.stdout), words)

    def qualify(self, kit: int, post: int) -> tuple[int, str]:
        with tempfile.TemporaryDirectory() as d:
            tmp = pathlib.Path(d)
            (tmp / "python").write_text(f'#!/bin/sh\necho "kit $*" >> "{d}/calls"\nexit {kit}\n')
            (tmp / "compose").write_text(f'#!/bin/sh\necho "compose $*" >> "{d}/calls"\nexit {post}\n')
            for f in ("python", "compose"):
                (tmp / f).chmod(0o755)
            done = self.run_script("qualify", f"{d}/q.log", f"{d}/compose", "-f", "x.yml", LEDGER_STACK_PYTHON=f"{d}/python", NOEMA_BENCH_OUT=d)
            return done.returncode, (tmp / "calls").read_text().replace(d, "OUT")

    def test_the_kit_measures_the_fin_pack_and_only_its_records_are_posted(self) -> None:
        measured = "kit -m benchmark.connector_kit.qualify_gw1 --pack packs/fintech_v1.json --out OUT/qualification/qualification.json\n"
        self.assertEqual((0, measured + "compose -f x.yml run --rm --no-deps gw1-qualification-post\n"), self.qualify(0, 0))
        self.assertEqual((3, measured), self.qualify(3, 0), "a tier below the minimum posts nothing")
        self.assertEqual((1, measured), self.qualify(1, 0))
        self.assertEqual(3, self.qualify(0, 1)[0], "records that were not all provisioned")


class TheWorkflows(unittest.TestCase):
    def test_no_stack_workflow_names_the_retired_case_system(self) -> None:
        for name in (*STACKS, "bench-gw1-stack.yml"):
            self.assertNotRegex((ROOT / ".github/workflows" / name).read_text(), r"mock.case", name)

    def test_each_stack_starts_with_the_ledger_overlay_and_the_vellum_targets(self) -> None:
        for name in STACKS:
            env = job(name)["env"]
            self.assertIn("-f deploy/compose/bench-ledger.yml -f deploy/compose/bench-gw1-ops.yml", env["BENCH_OVERLAY"], name)
            self.assertEqual("--profile vellum", env["BENCH_PROFILES"], name)
            text = (ROOT / ".github/workflows" / name).read_text()
            composed = re.findall(r'compose="(docker compose [^"]*)"', text)
            self.assertTrue(composed, name)
            for c in composed:
                self.assertRegex(c, r"-f deploy/compose/bench-ops\.yml \$BENCH_OVERLAY .*--profile bench \$BENCH_PROFILES", name)

    def test_the_writes_are_qualified_after_the_stack_is_up_and_before_the_run(self) -> None:
        for name in STACKS:
            text = (ROOT / ".github/workflows" / name).read_text()
            up = re.search(r"make bench-up", re.sub(r"(?m)^\s*#.*$", lambda m: " " * len(m[0]), text))
            assert up
            at = text.index("tools/ci/ledger_stack.sh qualify")
            self.assertTrue(up.start() < at < text.index("ledger_stack.sh runner"), name)
            self.assertLess(text.index("pip install --require-hashes -r benchmark/requirements.lock"), up.start(), f"{name}: the kit's own environment")
            if "2026-10-01T09:40" in text:
                self.assertLess(text.index("go mod download"), text.index("Begin the synthetic" if "Begin the synthetic" in text else "Set the host clock"), f"{name}: no download after the synthetic date is set")
        self.assertEqual(2, (ROOT / ".github/workflows/bench-g1-stack.yml").read_text().count("ledger_stack.sh qualify"), "leg B has a new database, so its writes are qualified again")

    def test_the_ledgers_log_is_read_from_its_start(self) -> None:
        """The oracle-access counter refuses a log with no line of the bench listener's start, so `--since 0s` would leave it with no source."""
        for name in (*STACKS, "bench-gw1-stack.yml"):
            text = (ROOT / ".github/workflows" / name).read_text()
            collectors = re.findall(r"\$compose logs -f ([^>]*)>>", text)
            self.assertTrue(collectors, name)
            for c in collectors:
                self.assertIn("mock-ledger", c, name)
                self.assertNotIn("--since", c, name)

    def test_a_scored_run_is_scored_with_the_governed_gates(self) -> None:
        text = (ROOT / ".github/workflows/bench-g1-stack.yml").read_text()
        for run in ("run", "run-b"):
            self.assertIn(f"--governed-writes --exposure /bench-out/{run}/exposure.json", text)

    def test_the_g1_package_reads_the_writes_to_the_target(self) -> None:
        text = (ROOT / "tools/ci/g1_render_package.sh").read_text()
        self.assertIn('--target-writes "$work/main/run/target-writes.json"', text)
        self.assertNotRegex(text, r"mock.case")


class TheCaseSystemIsGone(unittest.TestCase):
    """A2307 to A2310: the POC has no case system. Nothing that runs may name it; published contracts, merged migrations and recorded history keep the word and are not looked at here."""

    def test_nothing_that_runs_names_the_retired_case_system(self) -> None:
        self.assertFalse((ROOT / "synthetic" / "mock_case").exists(), "synthetic/mock_case is retired")
        runs = [ROOT / "Makefile", ROOT / ".env.example", *(ROOT / ".github" / "workflows").glob("*.yml"),
                *(p for p in COMPOSE.rglob("*") if p.suffix in {".yml", ".py", ".sh", ".json"} and "secrets" not in p.parts)]
        self.assertGreater(len(runs), 40)
        self.assertEqual([], [str(p.relative_to(ROOT)) for p in runs if re.search(r"(?i)mock[-_]?case", p.read_text(encoding="utf-8"))])


if __name__ == "__main__":
    unittest.main()
