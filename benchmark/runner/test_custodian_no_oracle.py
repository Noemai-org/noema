"""BEN-29 (A2300, INV-22, A2328; Founder order of 28 Dec 2026): a reviewer who opens no oracle-named path can run the custodian loader and its console. `custodian` and `suite` are imported in a fresh interpreter in which
`benchmark.oracle_client` is a blocked name (a stub, never the real package); the loader then runs over a synthetic empty folder and refuses it as a loader error, and the console formats a synthetic summary. What is not covered
here: `benchmark.runner.__main__` itself, which main imports the oracle client in at module level for every run; the tests that go through `main` need that package present. SYNTHETIC."""
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from benchmark.generator.generate import ROOT

PROBE = """
import sys
sys.modules['benchmark.oracle_client'] = None
from benchmark.runner import custodian
from benchmark.runner.suite import SuiteError
try:
    custodian.load(__import__('pathlib').Path(sys.argv[1]))
except SuiteError as error:
    print('LOADER_REFUSED')
lines = custodian.console_lines({'status': 'COMPLETE', 'counts': {'completed': 1, 'total': 2, 'error': 1, 'invalid': 0}}, [('SYN-1', 'E_SYNTH: a synthetic message')])
print('\\n'.join(lines))
"""


class TheCustodianLoaderNeedsNoOraclePackage(unittest.TestCase):
    def test_the_loader_and_the_console_run_with_the_oracle_package_blocked(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            done = subprocess.run([sys.executable, "-c", PROBE, tmp], cwd=ROOT, capture_output=True, text=True, timeout=60)
        self.assertEqual(done.returncode, 0, done.stderr.strip().splitlines()[-1:])
        self.assertIn("LOADER_REFUSED", done.stdout)
        self.assertIn("SYN-1: E_SYNTH", done.stdout)
        self.assertNotIn("a synthetic message", done.stdout)

    def test_the_probe_does_fail_when_the_blocked_package_is_imported(self) -> None:  # the check can fail
        done = subprocess.run([sys.executable, "-c", "import sys; sys.modules['benchmark.oracle_client'] = None; import benchmark.runner.api"], cwd=ROOT, capture_output=True, text=True, timeout=60)
        self.assertNotEqual(done.returncode, 0)


if __name__ == "__main__":
    unittest.main()
