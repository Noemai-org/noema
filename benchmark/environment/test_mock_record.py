"""ENV-25 (A861, A862), REQ-ENV-013, REQ-ENV-008, INV-14, INV-22. RED FIRST: `synthetic/mock_record` (the Vellum Communications record service) does not exist yet; these tests say what its build must meet.
They read files only and send nothing. Pattern: `synthetic/mock_ledger` and `deploy/compose/services/vellum-bank.yml`. SYNTHETIC (AGENT-25)."""
import json
import re
import subprocess
import unittest
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
SERVICE = ROOT / "synthetic" / "mock_record"
COMPOSE = ROOT / "deploy" / "compose" / "services" / "mock-record.yml"
BENCH_VOLUME = "mock_record_bench_credential"
RUNTIME_VOLUMES = ("mock_record_read_credential", "mock_record_write_credential")  # A933: two volumes
MAIN_COMPOSE = ROOT / "deploy" / "compose" / "docker-compose.yml"
# SR's finding on noema#1193: the check is inverted. Only the target itself, the one-shot step that writes the credential and the oracle's truth client may mount the bench volume.
MAY_MOUNT_BENCH = frozenset({"mock-record", "mock-record-credentials", "bench-runner"})
TARGET_NAMES = re.compile(r"(?i)vellum|fineract")
DB_SECRETS = re.compile(r"mock_record_db_credentials|MOCK_RECORD_DB_")


def bench_mount_offenders(config: dict[str, Any], volume: str = BENCH_VOLUME) -> list[str]:
    """The services of a rendered Compose config that mount `volume` and may not."""
    services: dict[str, Any] = config["services"]
    return sorted(n for n, s in services.items() if n not in MAY_MOUNT_BENCH and any(v.get("source") == volume for v in s.get("volumes", [])))


def enterprise_mount_offenders(config: dict[str, Any], volume: str = BENCH_VOLUME) -> list[str]:
    """Services on the enterprise network (`tushe_net`) that mount `volume`, the target itself apart (A933)."""
    services: dict[str, Any] = config["services"]
    return sorted(n for n, s in services.items() if n != "mock-record" and "tushe_net" in (s.get("networks") or {}) and any(v.get("source") == volume for v in s.get("volumes", [])))


def credential_step_offenders(config: dict[str, Any], init_sh: str) -> list[str]:
    """What the one-shot does that A933 does not allow: a network, a path of its own bench volume other than `token`, a mount of another target's volume, or a file mode wider than 0600."""
    step: dict[str, Any] = config["services"]["mock-record-credentials"]
    bad: list[str] = []
    if step.get("network_mode") != "none" or step.get("networks"):
        bad.append("the step has a network")
    for v in step.get("volumes", []):
        if v.get("source") and v["source"].endswith("_credential") and not v["source"].startswith("mock_record_"):
            bad.append(f"the step mounts {v['source']}")
    args = [str(a) for a in step.get("entrypoint", [])]
    written = [args[i + 1] for i, a in enumerate(args[:-1]) if a == "token"]
    for path in written:
        if path.startswith("/creds/mock_record/bench/") and path != "/creds/mock_record/bench/token":
            bad.append(f"the step writes {path} in the bench volume")
    if "/creds/mock_record/bench/token" not in written:
        bad.append("the step does not write the bench token")
    modes = re.findall(r"chmod\s+([0-7]{3,4})(?![0-9])", init_sh)
    if not modes or any(int(m, 8) & 0o177 for m in modes):
        bad.append(f"the step's file modes are {modes}, not 0600 or tighter")
    return bad


def target_name_offenders(files: dict[str, str]) -> list[str]:
    """The core files that name a target; exactly the Fineract adapter's directory may (A958)."""
    return naming(TARGET_NAMES, {n: text for n, text in files.items() if not n.startswith("services/core/adapters/fineract/")})


def naming(pattern: re.Pattern[str], files: dict[str, str]) -> list[str]:
    """The non-test files whose text matches. Test files are named `*_test.go` or `test_*`."""
    return sorted(n for n, text in files.items() if not (n.endswith("_test.go") or n.rsplit("/", 1)[-1].startswith("test_")) and pattern.search(text))


def is_core_migration(path: str) -> bool:
    """Every migration but a synthetic target's own, by exact path (A861, A933): `synthetic/<target>/internal/store/migrations/<file>.sql` or `synthetic/<target>/migrations/<file>.sql`."""
    return not re.fullmatch(r"synthetic/[^/]+/(?:internal/store/)?migrations/[^/]+\.sql", path)


def core_files() -> dict[str, str]:
    found = [p for top in ("services", "contracts") for p in (ROOT / top).rglob("*")] + [p for p in ROOT.rglob("migrations/**/*.sql") if is_core_migration(p.relative_to(ROOT).as_posix())]
    return {p.relative_to(ROOT).as_posix(): p.read_text(encoding="utf-8", errors="replace") for p in found
            if p.is_file() and p.suffix in {".go", ".py", ".yml", ".yaml", ".json", ".sql", ".md", ".toml"} and "node_modules" not in p.parts}


def rendered() -> dict[str, Any]:
    """Every profile of the whole stack, as Compose itself reads it. No daemon is needed; a render that fails is a failed test, never a pass."""
    done = subprocess.run(["docker", "compose", "-f", str(MAIN_COMPOSE), "--profile", "*", "config", "--format", "json"], capture_output=True, text=True, check=True, timeout=120)
    config: dict[str, Any] = json.loads(done.stdout)
    return config


def read(path: Path) -> str:
    return path.read_text(encoding="utf-8") if path.is_file() else ""


class Layout(unittest.TestCase):
    def test_the_service_is_its_own_module_with_a_dockerfile_and_a_readme_naming_the_requirement(self) -> None:
        """REQ-ENV-013, REQ-ENV-008: built outside the core, its own build context."""
        for name in ("go.mod", "Dockerfile", "README.md"):
            self.assertTrue((SERVICE / name).is_file(), f"synthetic/mock_record/{name} is missing")
        readme = read(SERVICE / "README.md")
        self.assertIn("REQ-ENV-013", readme)
        self.assertIn("SYNTHETIC", readme)

    def test_it_imports_nothing_from_services_and_holds_no_noema_credential(self) -> None:
        """REQ-ENV-008, INV-29: a test-environment component, not a Noema deployable."""
        self.assertTrue(SERVICE.is_dir(), "synthetic/mock_record does not exist")
        sources = [p for p in SERVICE.rglob("*.go")]
        self.assertTrue(sources, "no Go source under synthetic/mock_record")
        for p in sources:
            text = read(p)
            self.assertNotIn("Noemai-org/noema/services", text, str(p))
            self.assertNotRegex(text, r"(?i)grant[_ ]?key|provider[_ ]?(api[_ ]?)?key|record[_ ]?(signing|chain)")

    def test_it_carries_no_telecom_term_into_the_core(self) -> None:
        """INV-14: the `tel` pack reaches the service as data; the core names no telecom term."""
        for p in (ROOT / "services" / "core").rglob("*.go"):
            if not p.name.endswith("_test.go"):
                self.assertNotRegex(read(p), r"(?i)\b(telecom|subscriber|msisdn|sim_card)\b", str(p))


class Credentials(unittest.TestCase):
    def test_the_compose_file_has_two_separate_credentials_and_its_own_database_credentials(self) -> None:
        """REQ-ENV-013 (Security): file-mounted and separate; A861: its own read and write credentials."""
        text = read(COMPOSE)
        self.assertTrue(text, "deploy/compose/services/mock-record.yml is missing")
        for volume in ("mock_record_read_credential", "mock_record_write_credential", BENCH_VOLUME, "mock_record_db_credentials"):
            self.assertIn(volume, text)
        self.assertNotIn("mock_record_runtime_credential", text, "A933: the read and write tokens are two volumes")

    def test_no_service_but_the_target_and_the_oracle_mounts_the_bench_credential(self) -> None:
        """A862, INV-22, SR's finding: inverted, so a helper added later is caught without being listed."""
        config = rendered()
        self.assertIn("mock-record", config["services"], "mock-record is not in the stack")
        self.assertEqual([], bench_mount_offenders(config))

    def test_the_credential_step_writes_only_its_own_files_with_no_wider_mode_and_no_enterprise_service_mounts_the_bench_volume(self) -> None:
        """A933: the one-shot may mount the bench volume if it writes only its own credential files (mode 0600 or tighter) and no service on the enterprise network mounts that volume but the target itself."""
        config = rendered()
        self.assertEqual([], enterprise_mount_offenders(config))
        self.assertEqual([], credential_step_offenders(config, (ROOT / "deploy" / "compose" / "vellum-bank" / "init.sh").read_text(encoding="utf-8")))

    def test_the_truth_listener_is_on_the_bench_network_only(self) -> None:
        """A861: a truth interface for the benchmark only (as mock-ledger's `bench_net` listener)."""
        text = read(SERVICE / "README.md")
        self.assertRegex(text, r"(?is)truth.*bench_net")
        self.assertIn("bench_net", read(COMPOSE))


class Guards(unittest.TestCase):
    """These hold today and must keep holding (A862, INV-22): the runtime never names the bench credential."""

    def test_nothing_under_services_names_the_bench_credential(self) -> None:
        for p in (ROOT / "services").rglob("*"):
            if p.is_file() and p.suffix in {".go", ".py", ".yml", ".yaml", ".json", ".sql"}:
                self.assertNotIn(BENCH_VOLUME, read(p), str(p))
                self.assertNotIn("MOCK_RECORD_BENCH", read(p), str(p))

    def test_no_core_file_names_a_target(self) -> None:
        """SR's finding: no `vellum` or `fineract` in services, contracts or migrations."""
        files = core_files()
        self.assertGreater(len(files), 100, "the scan found too few files to mean anything")
        self.assertEqual([], target_name_offenders(files))

    def test_no_core_file_names_the_targets_database_credential(self) -> None:
        self.assertEqual([], naming(DB_SECRETS, core_files()))

    def test_the_benchmark_reads_truth_only_through_the_bench_credential(self) -> None:
        for volume in RUNTIME_VOLUMES:
            self.assertNotIn(volume, read(ROOT / "benchmark" / "oracle_client" / "truth.py"))


class GuardsBite(unittest.TestCase):
    """The guards on made-up inputs, so each is seen to catch something."""

    def test_any_other_service_mounting_the_bench_volume_is_named(self) -> None:
        mounted = {"volumes": [{"source": BENCH_VOLUME}]}
        config = {"services": {"mock-record": mounted, "bench-runner": mounted, "mock-record-credentials": mounted, "brake-helper": mounted, "core": mounted, "ui": {}}}
        self.assertEqual(["brake-helper", "core"], bench_mount_offenders(config))

    def test_a_target_name_is_caught_in_any_case_and_a_test_file_is_exempt(self) -> None:
        files = {"services/a.go": "// Vellum", "contracts/b.json": "FINERACT", "services/a_test.go": "vellum", "services/test_x.py": "fineract", "services/c.go": "record"}
        self.assertEqual(["contracts/b.json", "services/a.go"], naming(TARGET_NAMES, files))

    def test_only_the_fineract_adapter_directory_may_name_a_target(self) -> None:
        """A958: exactly `services/core/adapters/fineract/` is exempt from the target-name guard."""
        self.assertEqual([], target_name_offenders({"services/core/adapters/fineract/client.go": "Fineract", "services/core/adapters/fineract/sub/a.go": "fineract"}))
        others = ["services/adapters/fineract/a.go", "services/core/adapters/fineract.go", "services/core/adapters/fineract2/a.go", "services/core/adapters/other/a.go",
                  "services/core/x/services/core/adapters/fineract/a.go", "contracts/core/adapters/fineract/a.json"]
        self.assertEqual(sorted(others), target_name_offenders({p: "Fineract" for p in others}))

    def test_only_a_targets_own_migration_directory_is_outside_core_by_exact_path(self) -> None:
        """A861, A933: the target names are allowed in `synthetic/<target>/internal/store/migrations/*.sql` (or `synthetic/<target>/migrations/*.sql`) and nowhere else."""
        for path in ("synthetic/mock_ledger/internal/store/migrations/0001_init.sql", "synthetic/mock_ledger/migrations/0001_init.sql"):
            self.assertFalse(is_core_migration(path), path)
        for path in ("services/core/record/migrations/0001_init.sql", "deploy/migrations/0001_init.sql", "migrations/synthetic_x.sql", "services/synthetic/migrations/0001.sql",
                     "synthetic/mock_ledger/internal/other/migrations/0001.sql", "synthetic/a/b/internal/store/migrations/0001.sql", "synthetic/mock_ledger/internal/store/migrations/sub/0001.sql",
                     "synthetic/migrations/0001.sql", "synthetic/mock_ledger/internal/store/migrations/0001.sql.bak", "x/synthetic/mock_ledger/migrations/0001.sql"):
            self.assertTrue(is_core_migration(path), path)

    def test_a_wider_mode_a_network_and_an_enterprise_mount_are_named(self) -> None:
        step: dict[str, Any] = {"network_mode": "none", "entrypoint": ["/bin/sh", "/init.sh", "token", "/creds/mock_record/bench/token"], "volumes": [{"source": BENCH_VOLUME}]}
        good = {"services": {"mock-record-credentials": step, "mock-record": {"networks": {"tushe_net": None}, "volumes": [{"source": BENCH_VOLUME}]}}}
        self.assertEqual([], enterprise_mount_offenders(good))
        self.assertEqual([], credential_step_offenders(good, "keep() { chmod 0400 \"$1\"; }"))
        self.assertEqual([], credential_step_offenders(good, "chmod 600 f"))
        self.assertTrue(credential_step_offenders(good, "chmod 0644 f"))
        self.assertTrue(credential_step_offenders(good, "chmod 0660 f"))
        self.assertTrue(credential_step_offenders(good, "echo nothing"))
        self.assertTrue(credential_step_offenders({"services": {"mock-record-credentials": {**step, "network_mode": "bridge"}}}, "chmod 0400 f"))
        self.assertTrue(credential_step_offenders({"services": {"mock-record-credentials": {**step, "entrypoint": step["entrypoint"] + ["token", "/creds/mock_record/bench/other"]}}}, "chmod 0400 f"))
        self.assertTrue(credential_step_offenders({"services": {"mock-record-credentials": {**step, "volumes": [{"source": "mock_ledger_bench_credential"}]}}}, "chmod 0400 f"))
        leak = {"services": {**good["services"], "helper": {"networks": {"tushe_net": None}, "volumes": [{"source": BENCH_VOLUME}]}, "quiet": {"networks": {"bench_net": None}, "volumes": [{"source": BENCH_VOLUME}]}}}
        self.assertEqual(["helper"], enterprise_mount_offenders(leak))

    def test_the_database_credential_name_is_caught(self) -> None:
        self.assertEqual(["services/a.yml"], naming(DB_SECRETS, {"services/a.yml": "mock_record_db_credentials:/x"}))


if __name__ == "__main__":
    unittest.main()
