"""G3 drill records (OPS-03, REQ-OPS-002, REQ-TST-007): the DRILL_RESULT lines of the drill tests become one record with timings. Usage: python3 -I tools/ci/test_drill_records.py
Synthetic log lines only (AGENT-25)."""
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import drill_records as dr  # noqa: E402


def line(name: str, extra: str = "x_ms=5") -> str:
    return f"    drills_test.go:1: DRILL_RESULT drill={name} {extra} (a note in brackets with k=v) clock=wall dataset=SYNTHETIC-sandbox"


ALL = "\n".join(line(n) for n in dr.EXPECTED)


class DrillRecords(unittest.TestCase):
    def test_every_expected_drill_gives_one_record_with_its_numbers(self) -> None:
        rec = dr.build(ALL)
        self.assertEqual(rec["missing"], [])
        self.assertEqual(sorted(d["drill"] for d in rec["drills"]), sorted(dr.EXPECTED))
        self.assertEqual(rec["drills"][0]["fields"]["x_ms"], 5)
        self.assertEqual(rec["data_label"], "SYNTHETIC")

    def test_a_missing_drill_is_named_and_is_never_read_as_done(self) -> None:
        rec = dr.build("\n".join(line(n) for n in dr.EXPECTED if n != "restore"))
        self.assertEqual(rec["missing"], ["restore"])
        self.assertEqual(dr.main(["--log", self._file(rec_text="\n".join(line(n) for n in dr.EXPECTED if n != "restore")), "--out", self._out()]), 3)

    def test_an_empty_log_is_not_run_never_clean(self) -> None:
        self.assertEqual(dr.main(["--log", self._file(""), "--out", self._out()]), 3)

    def test_a_drill_not_labelled_synthetic_or_not_on_the_wall_clock_is_refused(self) -> None:
        with self.assertRaises(dr.DrillError):
            dr.build(ALL.replace("dataset=SYNTHETIC-sandbox", "dataset=prod", 1))
        with self.assertRaises(dr.DrillError):
            dr.build(ALL.replace("clock=wall", "clock=sim", 1))

    def test_a_failed_test_in_the_log_fails_the_record(self) -> None:
        self.assertEqual(dr.main(["--log", self._file(ALL + "\n--- FAIL: TestAShortSoak (1.00s)"), "--out", self._out()]), 1)

    def test_a_good_log_writes_the_record_and_exits_zero(self) -> None:
        out = self._out()
        self.assertEqual(dr.main(["--log", self._file(ALL), "--out", out]), 0)
        self.assertEqual(json.loads(Path(out).read_text())["missing"], [])

    def test_a_missing_file_is_bad_input(self) -> None:
        self.assertEqual(dr.main(["--log", "/nonexistent/x.txt", "--out", self._out()]), 2)

    def _file(self, rec_text: str) -> str:
        p = Path(self._tmp.name) / f"log{len(list(Path(self._tmp.name).iterdir()))}.txt"
        p.write_text(rec_text)
        return str(p)

    def _out(self) -> str:
        return str(Path(self._tmp.name) / "out.json")

    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)


if __name__ == "__main__":
    unittest.main()
