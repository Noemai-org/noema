"""G3 Record proof (REC-07, REC-08; REQ-AUD-006, REQ-AUD-007): a run of the named tests becomes one record; a skipped, failed or absent test is never proof.
Usage: python3 -I tools/ci/test_record_proof.py. Synthetic go test lines only (AGENT-25)."""
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import record_proof as rp  # noqa: E402

ALL = "\n".join(f"--- PASS: {t} (0.01s)" for t in rp.REQUIRED)


class RecordProof(unittest.TestCase):
    def test_every_required_test_passing_is_a_proof_that_names_the_unknown_store(self) -> None:
        rec = rp.build(ALL)
        self.assertEqual(rec["missing"], [])
        self.assertEqual(rec["real_store_anchor"], "UNKNOWN (SEC-16): not a pass")
        self.assertEqual(rec["data_label"], "SYNTHETIC")
        self.assertEqual({r["req"] for r in rec["tests"]}, {"REC-07", "REC-08"})

    def test_a_missing_test_is_named_never_read_as_proof(self) -> None:
        rec = rp.build("\n".join(ALL.splitlines()[1:]))
        self.assertEqual(rec["missing"], [rp.REQUIRED[0]])

    def test_a_skipped_test_is_not_a_pass(self) -> None:
        rec = rp.build(ALL.replace(f"--- PASS: {rp.REQUIRED[0]}", f"--- SKIP: {rp.REQUIRED[0]}"))
        self.assertEqual(rec["missing"], [rp.REQUIRED[0]])
        self.assertEqual(rec["skipped"], [rp.REQUIRED[0]])

    def test_exit_codes(self) -> None:
        t = tempfile.TemporaryDirectory()
        self.addCleanup(t.cleanup)
        d = Path(t.name)
        for name, text, code in (("ok", ALL, 0), ("empty", "", 3), ("fail", ALL + f"\n--- FAIL: {rp.REQUIRED[1]} (1s)", 1), ("skip", ALL.replace("--- PASS", "--- SKIP", 1), 3)):
            (d / name).write_text(text)
            self.assertEqual(rp.main(["--log", str(d / name), "--out", str(d / (name + ".json"))]), code, name)
        self.assertEqual(json.loads((d / "ok.json").read_text())["missing"], [])
        self.assertEqual(rp.main(["--log", str(d / "none"), "--out", str(d / "x.json")]), 2)


if __name__ == "__main__":
    unittest.main()
