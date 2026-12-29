"""G3 scanner log (SEC-07, SEC-03, PLT-05; REQ-SEC-003): the scanners run together, each step is recorded, and a failing or absent step is never "clean". Usage: python3 -I tools/ci/test_g3_scanners.py"""
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import g3_scanners as gs  # noqa: E402

OK = [sys.executable, "-c", "pass"]
BAD = [sys.executable, "-c", "import sys; print('leak found'); sys.exit(1)"]
MISSING = ["/nonexistent/scanner"]


class G3Scanners(unittest.TestCase):
    def test_every_step_clean_is_a_clean_log_naming_each_step(self) -> None:
        rec = gs.run([("a", OK), ("b", OK)])
        self.assertEqual([s["result"] for s in rec["steps"]], ["CLEAN", "CLEAN"])
        self.assertEqual(rec["verdict"], "CLEAN")

    def test_a_finding_makes_the_verdict_findings_and_keeps_the_output(self) -> None:
        rec = gs.run([("a", OK), ("b", BAD)])
        self.assertEqual(rec["verdict"], "FINDINGS")
        self.assertIn("leak found", rec["steps"][1]["tail"])

    def test_a_scanner_that_cannot_start_is_not_run_never_clean(self) -> None:
        rec = gs.run([("a", OK), ("b", MISSING)])
        self.assertEqual(rec["steps"][1]["result"], "NOT_RUN")
        self.assertEqual(rec["verdict"], "NOT_RUN")

    def test_no_steps_is_not_run(self) -> None:
        self.assertEqual(gs.run([])["verdict"], "NOT_RUN")

    def test_the_default_steps_name_the_planted_leak_proof_and_the_secret_scan(self) -> None:
        names = [n for n, _ in gs.default_steps("gitleaks", "osv-scanner", "gosec")]
        for needed in ("secret-scan-full-history", "planted-canaries", "planted-leak-probe-selftest", "no-rapid-files", "workflow-secret-refs"):
            self.assertIn(needed, names)

    def test_exit_codes_and_the_written_log(self) -> None:
        d = Path(tempfile.mkdtemp())
        out = d / "log.json"
        self.assertEqual(gs.finish(gs.run([("a", OK)]), str(out)), 0)
        self.assertEqual(json.loads(out.read_text())["verdict"], "CLEAN")
        self.assertEqual(gs.finish(gs.run([("b", BAD)]), str(out)), 1)
        self.assertEqual(gs.finish(gs.run([]), str(out)), 3)


if __name__ == "__main__":
    unittest.main()
