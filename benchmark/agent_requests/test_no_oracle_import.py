"""ING-driver (INV-22, A2328; Founder order of 28 Dec 2026): a reviewer who opens no oracle-named path can still run this package. Each module is imported in a fresh interpreter in which `benchmark.oracle_client` is a blocked
name (a synthetic stub, never the real package), so an import of it, direct or through another module, fails here and not in a reviewer's run. SYNTHETIC."""
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
MODULES = ("benchmark.agent_requests.build", "benchmark.agent_requests.driver", "benchmark.agent_requests.signing", "benchmark.agent_requests.http_transport", "benchmark.agent_requests.run")
PROBE = "import importlib, sys; sys.modules['benchmark.oracle_client'] = None; importlib.import_module(sys.argv[1])"


class NoOraclePackageIsNeeded(unittest.TestCase):
    def test_each_module_imports_with_the_oracle_package_blocked(self) -> None:
        for module in MODULES:
            done = subprocess.run([sys.executable, "-c", PROBE, module], cwd=ROOT, capture_output=True, text=True, timeout=60)
            self.assertEqual(done.returncode, 0, f"{module}: {done.stderr.strip().splitlines()[-1:]}")

    def test_the_probe_does_fail_when_a_module_does_import_it(self) -> None:  # the check can fail: a module that imports the blocked name is refused
        done = subprocess.run([sys.executable, "-c", "import sys; sys.modules['benchmark.oracle_client'] = None; import benchmark.oracle_client.transport"], cwd=ROOT, capture_output=True, text=True, timeout=60)
        self.assertNotEqual(done.returncode, 0)


if __name__ == "__main__":
    unittest.main()
