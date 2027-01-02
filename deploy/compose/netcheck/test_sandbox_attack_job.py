"""The netcheck rule of the sandbox profile's attack job (SBX-04; INV-22, INV-29, E23, AGENT-14, AGENT-16). It reads the committed Compose file and sends nothing; no Docker is needed.
Usage: python3 -I deploy/compose/netcheck/test_sandbox_attack_job.py"""
import copy
import importlib
import re
import sys
import unittest
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
COMPOSE = HERE.parent
OVERLAY = "sandbox-attack-job.yml"


class Overlay(unittest.TestCase):
    def setUp(self) -> None:
        for path in (COMPOSE / OVERLAY, HERE / "sandbox_attack_job.py"):
            self.assertTrue(path.is_file(), f"{path.name} is not there")
        self.rule: Any = importlib.import_module("sandbox_attack_job")
        self.config = self.rule.load(COMPOSE)

    def test_the_committed_overlay_passes(self) -> None:
        self.assertEqual(self.rule.problems(self.config), [])

    def test_it_is_in_the_sandbox_profile_only_and_no_other_file_starts_it(self) -> None:
        for name, s in self.config["services"].items():
            if name != "core":  # the core is in no sandbox profile of its own: the overlay only adds the folder and the six settings to it
                self.assertEqual(s["profiles"], ["sandbox"])
        for path in sorted(COMPOSE.rglob("*.yml")):
            if path.name != OVERLAY:
                self.assertNotRegex(path.read_text(encoding="utf-8"), r"attack-job|attack_jobs", path.name)
        self.assertNotRegex((COMPOSE.parents[1] / "Makefile").read_text(encoding="utf-8"), re.escape(OVERLAY))

    def test_it_runs_the_program_in_the_repository_with_the_flags_it_reads(self) -> None:
        job = (COMPOSE.parents[1] / "benchmark" / "hostile" / "attack_job.py").read_text(encoding="utf-8")
        cmd = self.config["services"]["attack-job"]["command"]
        for flag in [c for c in cmd if str(c).startswith("--")]:
            self.assertIn(f'"{flag}"', job, f"the job does not read {flag}")

    def test_every_number_is_a_deployment_value_with_no_default(self) -> None:
        text = (COMPOSE / OVERLAY).read_text(encoding="utf-8")
        for var in re.findall(r"\$\{(NOEMA_SANDBOX_[A-Z_]+)[^}]*\}", text):
            self.assertRegex(text, rf"\$\{{{var}:\?")

    def test_the_core_gets_the_folder_and_the_seven_settings_and_nothing_else(self) -> None:
        core = self.config["services"]["core"]
        self.assertEqual(set(core), {"environment", "volumes", "depends_on"})
        self.assertEqual(core["volumes"], ["attack_jobs:/run/attack"])
        self.assertEqual(sorted(core["environment"]), sorted(["NOEMA_SANDBOX_OPEN_SIGNUP", "NOEMA_SANDBOX_READINESS_TTL", "NOEMA_SANDBOX_MAX_BODY_BYTES", "NOEMA_SANDBOX_ATTACK_DIR", "NOEMA_SANDBOX_ATTACK_TIMEOUT", "NOEMA_SANDBOX_ATTACK_POLL", "NOEMA_SANDBOX_READINESS_PARTS"]))
        self.assertEqual(core["depends_on"], {"attack-jobs-init": {"condition": "service_completed_successfully"}})

    def test_the_init_step_sets_the_mode_before_it_gives_the_folder_away(self) -> None:
        """Seen in a real container (1 Jan 2027): with only CAP_CHOWN, root cannot chmod a folder after it has chowned it to 65532 (EPERM). The mode is set first."""
        cmd = self.config["services"]["attack-jobs-init"]["command"][2]
        self.assertLess(cmd.index("os.chmod('/run/attack'"), cmd.index("os.chown('/run/attack', 65532"), "chmod must come before the chown of the folder itself")

    def test_the_job_gets_every_value_the_stack_factory_requires_and_no_default(self) -> None:
        hostile = COMPOSE.parents[1] / "benchmark" / "hostile"
        required = set()
        for name in ("sandbox_stack.py", "workspace_stack.py"):
            factory = (hostile / name).read_text(encoding="utf-8")
            required |= set(re.findall(r'"(NOEMA_SANDBOX_STACK_[A-Z_]+)"', factory.split("REQUIRED = (")[0])) - {"NOEMA_SANDBOX_STACK_FOREIGN_KEY_HEX"}
        env = self.config["services"]["attack-job"]["environment"]
        self.assertEqual(required, {k for k in env if k.startswith("NOEMA_SANDBOX_STACK_")}, "the overlay and the factory disagree on the values")
        text = (COMPOSE / OVERLAY).read_text(encoding="utf-8")
        for var in required - self.rule.FIXED:
            self.assertRegex(text, rf"\$\{{{var}:\?")
        for host_path in ("NOEMA_SANDBOX_SESSIONS_FILE", self.rule.CREDENTIAL_VAR, self.rule.READ_VAR, self.rule.WRITE_VAR, self.rule.SCENARIOS_VAR):
            self.assertRegex(text, rf"\$\{{{host_path}:\?")

    def test_the_mounted_benchmark_files_are_the_imports_of_the_job_and_nothing_of_the_oracle(self) -> None:
        """INV-22 (SR on noema#2094): the job mounts the benchmark files it imports, not the folder. Every benchmark module the four entry points reach (read from the source, not run) must be inside a mounted path, and no mounted path may hold the oracle client."""
        import ast

        root = COMPOSE.parents[1]
        mounted = [Path(a.replace("../../", "")) for a, _ in self.rule.BENCH_FILES]
        for m in mounted:
            self.assertNotIn("oracle", str(m).lower())
            self.assertNotIn("heldout", str(m).lower())
            self.assertFalse(any("oracle" in p.name.lower() for p in (root / m).rglob("*") if p.is_file() and p.suffix == ".py" and not p.name.startswith("test_")), f"{m} holds oracle code")
        seen: set[str] = set()
        todo = ["benchmark.hostile.attack_job", "benchmark.hostile.sandbox_stack", "benchmark.hostile.workspace_stack", "benchmark.hostile.break_my_agent"]
        while todo:
            name = todo.pop()
            if name in seen or not name.startswith("benchmark"):
                continue
            seen.add(name)
            path = root / (name.replace(".", "/") + ".py")
            if not path.is_file():
                path = root / name.replace(".", "/") / "__init__.py"
            self.assertTrue(path.is_file(), f"{name} is not a file")
            self.assertTrue(any(path.relative_to(root) == m or m in path.relative_to(root).parents for m in mounted), f"{name} is imported by the job but not mounted")
            for node in ast.walk(ast.parse(path.read_text(encoding="utf-8"))):
                if isinstance(node, ast.ImportFrom) and node.module and node.level == 0:
                    todo.append(node.module)
                    todo.extend(f"{node.module}.{a.name}" for a in node.names if (root / (f"{node.module}.{a.name}".replace(".", "/") + ".py")).is_file())
                elif isinstance(node, ast.Import):
                    todo.extend(a.name for a in node.names)
        self.assertNotIn("benchmark.oracle_client", " ".join(seen))

    def test_ci_runs_this_test(self) -> None:
        text = (COMPOSE.parents[1] / ".github" / "workflows" / "compose.yml").read_text(encoding="utf-8")
        self.assertIn("python3 -I deploy/compose/netcheck/test_sandbox_attack_job.py", text)

    def test_each_way_it_can_be_wrong_is_found(self) -> None:
        self.assertGreaterEqual(len(self.rule.MUTANTS), 20)
        for label, mutate in self.rule.MUTANTS.items():
            other = copy.deepcopy(self.config)
            mutate(other)
            self.assertNotEqual(self.rule.problems(other), [], label)


if __name__ == "__main__":
    unittest.main()
