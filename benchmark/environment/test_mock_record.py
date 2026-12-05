"""ENV-25 (A861, A862), REQ-ENV-013, REQ-ENV-008, INV-14, INV-22. RED FIRST: `synthetic/mock_record` (the Vellum Communications record service) does not exist yet; these tests say what its build must meet.
They read files only and send nothing. Pattern: `synthetic/mock_case` and `deploy/compose/services/mock-case.yml`. SYNTHETIC (AGENT-25)."""
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SERVICE = ROOT / "synthetic" / "mock_record"
COMPOSE = ROOT / "deploy" / "compose" / "services" / "mock-record.yml"
BENCH_VOLUME = "mock_record_bench_credential"
RUNTIME_VOLUME = "mock_record_runtime_credential"
RUNTIME_SERVICES = re.compile(r"^(core|model|ui)\b")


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
        for volume in (RUNTIME_VOLUME, BENCH_VOLUME, "mock_record_db_credentials"):
            self.assertIn(volume, text)

    def test_no_runtime_service_mounts_the_bench_credential(self) -> None:
        """A862: the oracle reads every Vellum target only through credentials the runtime never holds (INV-22)."""
        text = read(COMPOSE)
        self.assertTrue(text, "deploy/compose/services/mock-record.yml is missing")
        for block in re.split(r"\n  (?=[a-z][\w-]*:\n)", text):
            name = block.split(":", 1)[0].strip()
            if RUNTIME_SERVICES.match(name):
                self.assertNotIn(BENCH_VOLUME, block, name)

    def test_the_truth_listener_is_on_the_bench_network_only(self) -> None:
        """A861: a truth interface for the benchmark only (as mock-case's `bench_net` listener)."""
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

    def test_the_benchmark_reads_truth_only_through_the_bench_credential(self) -> None:
        self.assertNotIn(RUNTIME_VOLUME, read(ROOT / "benchmark" / "oracle_client" / "truth.py"))


if __name__ == "__main__":
    unittest.main()
