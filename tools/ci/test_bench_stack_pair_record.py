"""BEN-29 (REQ-BEN-004, INV-21; A2404): the record of a pair run through the bench stack is evidence only for a pair that ran, was reset twice and replayed identically. SYNTHETIC; no stack is started."""
import json
import pathlib
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "tools" / "ci" / "bench_stack_pair_record.py"


def run(out: pathlib.Path, code_a: str, code_b: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run([sys.executable, "-I", str(SCRIPT), str(out), "smoke", "pair-1", code_a, code_b], cwd=ROOT, capture_output=True, text=True, check=False)


class PairRecord(unittest.TestCase):
    def test_a_leg_that_did_not_run_is_not_run_and_never_evidence(self):
        with tempfile.TemporaryDirectory() as tmp:
            done = run(pathlib.Path(tmp), "2", "0")
            record = json.loads((pathlib.Path(tmp) / "replay-twice.json").read_text())
        self.assertEqual(done.returncode, 2)
        self.assertFalse(record["is_evidence"])
        self.assertTrue(record["headline"].startswith("NOT RUN"))
        self.assertEqual(record["run_ids"], ["pair-1-a", "pair-1-b"])

    def test_two_clean_legs_with_no_run_written_are_still_not_evidence(self):
        # The legs exited 0 but left no record and no replay: nothing was reset or compared, so the pair never passes on exit codes alone.
        with tempfile.TemporaryDirectory() as tmp:
            out = pathlib.Path(tmp)
            (out / "a" / "subset").mkdir(parents=True)
            (out / "a" / "subset" / "manifest.json").write_text(json.dumps({"cases": []}))
            done = run(out, "0", "0")
            record = json.loads((out / "replay-twice.json").read_text())
        self.assertNotEqual(done.returncode, 0)
        self.assertFalse(record["is_evidence"])
        self.assertFalse(record["reset_done"])

    def test_bad_input_is_refused_with_exit_2_and_writes_no_record(self):
        with tempfile.TemporaryDirectory() as tmp:
            done = run(pathlib.Path(tmp), "x", "0")
            self.assertEqual(done.returncode, 2)
            self.assertFalse((pathlib.Path(tmp) / "replay-twice.json").exists())


if __name__ == "__main__":
    unittest.main()
