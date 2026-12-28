"""EXE-18 (A2117; REQ-TRU-017, REQ-AUD-001; INV-12): the G1 and GW1 stacks set capability modes only through `modeinit`, from a file that names each capability and its mode, for SYNTHETIC tenants only, and the
CONFIG_CHANGED event of each is read back from the Record before a case runs. SYNTHETIC. CI runs it through tools/ci/test_stack_check_services.py."""
import copy
import json
import os
import pathlib
import re
import subprocess
import sys
import unittest
from typing import Any

import yaml

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import bench_modes  # noqa: E402

ROOT = pathlib.Path(__file__).resolve().parents[2]
SEEDS = ROOT / "synthetic" / "modes" / "bench_modes.synthetic.json"
FILES = {frozenset({"fin@1"}): SEEDS.name, frozenset({"fin@1", "acct@1"}): "bench_modes.gw1.synthetic.json"}  # one file for each set of packs a stack's tenants are bound to
WORKFLOWS = {"bench-g1-stack.yml": ("g1-stack",), "bench-gw1-stack.yml": ("gw1-stack", "gw1-stack-b"), "bench-stack-suite.yml": ("stack-suite",), "bench-evil-modes.yml": ("mode",), "bench-smoke-pr.yml": ("smoke",)}
Json = dict[str, Any]


def lines(tenants: tuple[str, ...] = ("ten_aa", "ten_bb")) -> list[Json]:
    """What bench_modes.sql prints of a stack that modeinit set up."""
    out: list[Json] = [{"kind": "tenant", "tenant_id": t, "class": "SYNTHETIC"} for t in tenants]
    for t in tenants:
        for s in json.loads(SEEDS.read_text()):
            after = {"read_enabled": s["read_enabled"], "write_mode": s["write_mode"], "config_version": 1}
            out.append({"kind": "event", "tenant_id": t, "actor": "operator:op_synthetic_bench", "written_by": "admin", "payload": {"capability_id": s["capability_id"], "segment": "", "changed_by": "operator:op_synthetic_bench", "after": after, "effective_mode": s["write_mode"]}})
            out.append({"kind": "setting", "tenant_id": t, "capability_id": s["capability_id"], "changed_by": "operator:op_synthetic_bench", **after})
    return out


class TheRecordOfTheModes(unittest.TestCase):
    def problems(self, rows: list[Json], tenants: tuple[str, ...] = ("ten_aa", "ten_bb"), seeds: Any = None) -> list[str]:
        return bench_modes.problems(json.loads(SEEDS.read_text()) if seeds is None else seeds, list(tenants), rows)

    def changed(self, kind: str, *path: str, to: Any) -> list[Json]:
        rows = copy.deepcopy(lines())
        at = next(r for r in rows if r["kind"] == kind)
        for p in path[:-1]:
            at = at[p]
        at[path[-1]] = to
        return rows

    def test_a_stack_that_modeinit_set_up_passes(self) -> None:
        self.assertEqual(self.problems(lines()), [])

    def test_every_way_the_record_can_differ_from_the_file_fails(self) -> None:
        for name, rows in {
            "a tenant that is not synthetic": self.changed("tenant", "class", to="REAL"),
            "another mode": self.changed("event", "payload", "after", "write_mode", to="SHADOW"),
            "read off": self.changed("event", "payload", "after", "read_enabled", to=False),
            "a second version": self.changed("event", "payload", "after", "config_version", to=2),
            "a change of an earlier setting": self.changed("event", "payload", "before", to={"read_enabled": True, "write_mode": "OFF", "config_version": 1}),
            "a capability the file does not name": self.changed("event", "payload", "capability_id", to="zz.cap.other"),
            "another person": self.changed("event", "actor", to="operator:someone"),
            "another writer": self.changed("event", "written_by", to="core-trust"),
            "a setting the Record does not show": self.changed("setting", "write_mode", to="SHADOW"),
            "an event missing": [r for i, r in enumerate(lines()) if i != 2],
            "a setting missing": [r for i, r in enumerate(lines()) if i != 3],
            "an event twice": [*lines(), lines()[2]],
            "nothing on the Record": lines()[:2],
            "no answer": [],
        }.items():
            with self.subTest(name):
                self.assertNotEqual(self.problems(rows), [])
        self.assertNotEqual(self.problems(lines(("ten_aa",))), [], "a tenant with no modes")
        self.assertNotEqual(self.problems(lines(("ten_aa", "ten_bb", "ten_cc"))), [], "a tenant nobody named")
        self.assertNotEqual(self.problems(lines(), seeds=[]), [], "a file that names nothing")
        self.assertNotEqual(self.problems(lines()[:0], tenants=()), [], "no tenant, so nothing to compare")
        self.assertNotEqual(self.problems([r for r in lines() if r["kind"] == "tenant"], seeds=[]), [], "an empty file and an empty Record agree, and set no mode")

    def test_the_command_reads_the_answer_and_says_which_modes_were_set(self) -> None:
        def run(text: str) -> Any:
            return subprocess.run([sys.executable, "-I", str(ROOT / "tools/ci/bench_modes.py"), "--seeds", str(SEEDS), "--tenants", "ten_aa ten_bb"], input=text, capture_output=True, text=True, timeout=20)
        good = run("\n".join(map(json.dumps, lines())) + "\n")
        self.assertEqual((good.returncode, good.stderr), (0, ""))
        self.assertEqual(good.stdout.count("fin.cap.refund_unmatched_charge GOVERNED"), 2)
        self.assertEqual((run("").returncode, run("not json\n").returncode, run("[]\n").returncode), (1, 1, 1))


class OnlyThroughModeinit(unittest.TestCase):
    def test_the_file_names_each_capability_once_with_its_mode_and_no_tenant(self) -> None:
        files = [json.loads((SEEDS.parent / name).read_text()) for name in FILES.values()]
        for seeds in files:
            self.assertEqual(len({s["capability_id"] for s in seeds}), len(seeds))
        for s in (s for seeds in files for s in seeds):
            self.assertEqual((s["segment"], s["expected_version"], s["read_enabled"]), ("", 0, True), s["capability_id"])
            self.assertIn(s["write_mode"], ("OFF", "SHADOW", "GOVERNED"), "ASSISTED is not open (A2126)")
            self.assertNotIn("tenant_id", s)

    def test_each_file_names_exactly_the_writes_of_its_packs(self) -> None:
        """A write of a pack that the file leaves out has no mode, so the core grants it none; a write of another pack is refused at provisioning. Here and not in Go: a pack change may not touch the core (A1053)."""
        for refs, name in FILES.items():
            graphs = [p for ref in refs for p in (ROOT / "packs" / {"fin@1": "fintech", "acct@1": "acct"}[ref] / "graph").glob("*.json")]
            self.assertGreaterEqual(len(graphs), len(refs), name)
            writes = {node["capability_id"] for p in graphs for node in json.loads(p.read_text())["nodes"] if node["kind"] == "WRITE"}
            seeds = json.loads((SEEDS.parent / name).read_text())
            self.assertEqual({(c, "GOVERNED") for c in writes}, {(s["capability_id"], s["write_mode"]) for s in seeds}, name)

    def test_every_stack_job_sets_its_modes_whatever_the_dispatch_asks(self) -> None:
        for name, jobs in WORKFLOWS.items():
            doc = yaml.safe_load((ROOT / ".github/workflows" / name).read_text())
            for job in jobs:
                env = doc["jobs"][job]["env"]
                self.assertEqual(("1", "1"), (env.get("NOEMA_BENCH_MODES"), env.get("NOEMA_BENCH_OPS")), f"{name} {job}")
                self.assertRegex("\n".join(st.get("run") or "" for st in doc["jobs"][job]["steps"]), r"(?m)^\s*make bench-up( |$)|reset_and_up", "bench-up seeds the modes and reads them back")

    def test_every_stack_job_gives_the_operators_token_its_five_settings(self) -> None:
        """OD-P-321, A2209: `modeinit` verifies a token for each setting, and bench-modes.yml has no default for them, so a job that leaves one out cannot start its stack. SYNTHETIC values, for these stacks alone."""
        want = {"MAX_LIFETIME_SECONDS": "300", "SKEW_SECONDS": "60", "STEPUP_MAX_AGE_SECONDS": "300", "STEPUP_ALLOWED_AMR": "synthetic", "STEPUP_POSSESSION_AMR": "synthetic"}
        for name, jobs in WORKFLOWS.items():
            text = (ROOT / ".github/workflows" / name).read_text()
            for job in jobs:
                env = yaml.safe_load(text)["jobs"][job]["env"]
                self.assertEqual(want, {k: env.get(f"NOEMA_OPS_OPERATOR_{k}") for k in want}, f"{name} {job}")
        self.assertRegex((ROOT / "services/core/cmd/synthetic-operator-idp/main.go").read_text(), r"\bfactor +(?:string +)?= operatorkeys\.SyntheticFactor\b", "the only factor the bench's operator can name")
        self.assertIn('const SyntheticFactor = "synthetic"', (ROOT / "services/core/cmd/internal/operatorkeys/profile.go").read_text(), "the factor that a deployment refuses is that one (A2236)")

    def test_every_stack_job_sets_the_modes_of_all_the_packs_its_tenants_hold(self) -> None:
        """The first GW1 run with modes (26 Dec 2026): its tenants hold two packs and it set the modes of one, so the core rightly granted no write of the other, and two cases got no decision."""
        for name, jobs in WORKFLOWS.items():
            doc = yaml.safe_load((ROOT / ".github/workflows" / name).read_text())
            for job in jobs:
                overlay = yaml.safe_load((ROOT / "deploy/compose/bench-gw1.yml").read_text()) if "deploy/compose/bench-gw1.yml" in doc["jobs"][job]["env"]["BENCH_OVERLAY"] else {"services": {}}
                given = [svc["environment"]["NOEMA_TENANT_PACKS"] for svc in overlay["services"].values() if "NOEMA_TENANT_PACKS" in (svc.get("environment") or {})]
                given = given or re.findall(r'NOEMA_TENANT_PACKS="([^"]*)"', self.bench_up())  # an overlay wins over what `make bench-up` gives (A1469)
                bound = {b.partition("=")[2] for tenants in given for b in tenants.split()}
                self.assertEqual(len(bound), 1, f"{name} {job}: every tenant of the stack holds the same packs")
                env = {k: v for k, v in doc["jobs"][job]["env"].items() if k in ("NOEMA_BENCH_MODES", "NOEMA_BENCH_OPS", "NOEMA_BENCH_MODES_FILE")}
                said, file = self.bench_up(**env), FILES[frozenset(bound.pop().split(","))]
                self.assertEqual(set(re.findall(r"synthetic/modes/(\S+)", said)), {file}, f"{name} {job}: the tokens and the check")
                self.assertEqual(set(re.findall(r'NOEMA_BENCH_MODES_FILE="([^"]*)"', said)), {file}, f"{name} {job}: the provisioning command")

    def bench_up(self, **env: str) -> str:
        """What `make bench-up` would run, in order; nothing runs."""
        done = subprocess.run(["make", "-n", "--no-print-directory", "bench-up", "BENCH_MAX_BODY_BYTES=65536"], cwd=ROOT, env={"PATH": os.environ["PATH"], "HOME": "/nonexistent", **env}, capture_output=True, text=True, timeout=60)
        self.assertEqual(done.returncode, 0, done.stderr)
        return done.stdout

    def test_bench_up_seeds_every_tenant_with_modeinit_and_then_reads_the_record(self) -> None:
        said = self.bench_up(NOEMA_BENCH_MODES="1", NOEMA_BENCH_OPS="1", NOEMA_TENANTS="ten_alpha ten_beta")
        up, seed, check = (said.rindex(s) for s in ("up -d --build --wait", "run --rm -T mode-init", "tools/ci/bench_modes.py"))
        self.assertTrue(up < seed < check, "the stack, then the modes, then the Record")
        signed = said.rindex("idp/operator-token -action=mode.change -tenant=$tenant -modes-file=synthetic/modes/" + SEEDS.name + " | ")
        self.assertTrue(up < signed < seed, "the tokens of the stack's synthetic operator go to modeinit on its standard input (A2209)")
        self.assertIn("for tenant in ten_alpha ten_beta;", said)
        self.assertIn('--tenants "ten_alpha ten_beta"', said)
        self.assertIn('NOEMA_TENANT_CLASSES="ten_alpha=SYNTHETIC ten_beta=SYNTHETIC"', said)
        self.assertNotIn("mode-init", self.bench_up())

    def test_nothing_else_writes_a_mode_or_a_tenants_class(self) -> None:
        """No workflow, Compose file, script or bench program changes a mode or says a tenant is synthetic: provision-tenants.sh writes the class and modeinit the mode."""
        writes = re.compile(r"capability_mode_apply|(?i:insert\s+into\s+(?:public\.)?capability_mode_config)|tenant_class_[s]et\(")  # [s]: this file searches for a call and is not one, so test_provision_env.sh, which finds every file that names the function, does not count it
        classes = re.compile(r"BENCH_TENANT_CLASSES|NOEMA_TENANT_CLASSES")
        for top in (".github", "deploy", "benchmark", "synthetic", "tools", "Makefile"):
            files = [ROOT / top] if (ROOT / top).is_file() else [p for p in (ROOT / top).rglob("*") if p.suffix in {".yml", ".yaml", ".sh", ".py", ".sql", ".json"} and "node_modules" not in p.parts]
            for p in files:
                rel, text = str(p.relative_to(ROOT)), p.read_text(encoding="utf-8", errors="replace")
                if rel not in ("deploy/compose/postgres/provision-tenants.sh", "tools/ci/test_bench_modes.py"):
                    self.assertIsNone(writes.search(text), rel)
                if rel.startswith(".github"):
                    self.assertIsNone(classes.search(text), rel)

    def test_the_seeding_step_has_no_default_mode_and_only_the_bench_file(self) -> None:
        cmd = yaml.safe_load((ROOT / "deploy/compose/bench-modes.yml").read_text())["services"]["mode-init"]["command"]
        self.assertRegex(cmd[cmd.index("--modes-file") + 1], r"\A/run/modes/\$\{NOEMA_BENCH_MODES_FILE:\?[^}]*\}\Z")
        self.assertNotIn("--operator", cmd, "a name nobody verified is no operator (INV-12, A2209)")
        self.assertIn(f'subject = "{bench_modes.OPERATOR}"', (ROOT / "services/core/cmd/synthetic-operator-idp/main.go").read_text())


if __name__ == "__main__":
    unittest.main()
