"""BEN-36 (INV-22, A2328; Founder order of 28 Dec 2026): a reviewer who opens no oracle-named path can still run the soak's modules. Each is imported in a fresh interpreter in which `benchmark.oracle_client` is a blocked name
(a stub, never the real package), so an import of it, direct or through another module, fails here and not in a reviewer's run. The runner's HTTP client, session provider and readiness wait are imported when a run starts.
What this does not cover: a run of the soak's `main` against a stack, which needs the runner and so that package. SYNTHETIC."""
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PACKAGES = ("governed", "scripted_provider")
MODULES = tuple(f"benchmark.{package}.{p.stem}" for package in PACKAGES for p in sorted((ROOT / "benchmark" / package).glob("*.py")) if not p.stem.startswith("test_") and p.stem not in ("__init__", "__main__"))
PROBE = "import importlib, sys; sys.modules['benchmark.oracle_client'] = None; importlib.import_module(sys.argv[1])"


class NoOraclePackageIsNeeded(unittest.TestCase):
    def test_each_module_imports_with_the_oracle_package_blocked(self) -> None:
        self.assertGreaterEqual(len(MODULES), 5)
        for module in MODULES:
            done = subprocess.run([sys.executable, "-c", PROBE, module], cwd=ROOT, capture_output=True, text=True, timeout=60)
            self.assertEqual(done.returncode, 0, f"{module}: {done.stderr.strip().splitlines()[-1:]}")

    def test_the_probe_does_fail_when_a_module_does_import_it(self) -> None:  # the check can fail
        done = subprocess.run([sys.executable, "-c", "import sys; sys.modules['benchmark.oracle_client'] = None; import benchmark.runner.api"], cwd=ROOT, capture_output=True, text=True, timeout=60)
        self.assertNotEqual(done.returncode, 0)


if __name__ == "__main__":
    unittest.main()
