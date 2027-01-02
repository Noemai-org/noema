"""GOV-12 preparation (done_when: gate record committed, at the G3 review): the gate-record builder. Written before `record.py` and seen failing. SYNTHETIC rows.

What is proved: the builder reads checklist rows (state and evidence) and writes the evidence part of a gate record; a row is PASS only when its evidence carries a linked check-run (an
Actions run URL); a PASS without one is written as OPEN with the reason; and the builder never fills the held-on time, the review, the outcome, the regression cases or any signature:
each says NOT FILLED. What is NOT proved or built: the G3 review itself, its outcome and its signatures (Founder and reviewers), and any plan freeze."""
import unittest

from benchmark.gate.record import NOT_FILLED, SECTIONS_FOR_HUMANS, build, parse_checklist

RUN = "https://github.com/Noemai-org/noema/actions/runs/52552478483"
TABLE = f"""| # | Condition | State | Evidence and what is missing |
|---|---|---|---|
| 1 | Full suite of 320 or more | PASS | the run {RUN} |
| 2 | 30 invariant property tests green | PASS | the bundle, no run linked |
| 3 | US-01 to US-22 pass | OPEN | One-command suite exists; no run link. |
| 4 | Replay twice identical | NOT_EVALUATED | No run. |
"""


class Parse(unittest.TestCase):
    def test_rows_are_read_with_number_condition_state_and_evidence(self) -> None:
        rows = parse_checklist(TABLE)
        self.assertEqual([r["n"] for r in rows], [1, 2, 3, 4])
        self.assertEqual(rows[0]["state"], "PASS")
        self.assertIn(RUN, rows[0]["evidence"])

    def test_an_unknown_state_is_refused_not_guessed(self) -> None:
        with self.assertRaises(ValueError):
            parse_checklist(TABLE.replace("| OPEN |", "| DONE |"))

    def test_no_rows_is_refused(self) -> None:
        with self.assertRaises(ValueError):
            parse_checklist("nothing here")


class Build(unittest.TestCase):
    def test_pass_needs_a_linked_check_run(self) -> None:
        """A PASS row with an Actions run link stays PASS; one without is written OPEN with the reason."""
        text = build(parse_checklist(TABLE))
        row1 = next(line for line in text.splitlines() if line.startswith("| 1 |"))
        row2 = next(line for line in text.splitlines() if line.startswith("| 2 |"))
        self.assertIn("PASS", row1)
        self.assertNotIn("PASS", row2.split("|")[3])
        self.assertIn("OPEN", row2)
        self.assertIn("PASS was claimed without a linked check-run", row2)

    def test_a_link_that_is_not_a_check_run_is_not_evidence(self) -> None:
        """A pull request link, a commit link or a bare run number does not make PASS."""
        for evidence in ("https://github.com/Noemai-org/noema/pull/1975", "https://github.com/Noemai-org/noema/commit/abc1234", "run 52552478483",
                         "https://example.com/actions/runs/1", "https://example.com/o/r/actions/runs/1", "http://github.com.evil.test/o/r/actions/runs/1", "https://github.com/Noemai-org/noema/actions/runs/abc"):
            with self.subTest(evidence=evidence):
                rows = parse_checklist(f"| 1 | c | PASS | {evidence} |\n")
                self.assertIn("| OPEN |", build(rows))

    def test_the_human_sections_are_never_filled(self) -> None:
        """Held on, review, outcome, regression cases and signatures say NOT FILLED, whatever the rows say."""
        text = build(parse_checklist(TABLE.replace("NOT_EVALUATED", "PASS")))
        for section in SECTIONS_FOR_HUMANS:
            line = next(line for line in text.splitlines() if line.lstrip("- ").startswith(section))
            self.assertIn(NOT_FILLED, line, section)
        self.assertNotIn("Outcome: `PASS", text)
        self.assertNotRegex(text, r"(?i)signed by|signature: [A-Za-z]")

    def test_rows_stay_in_order_and_none_is_dropped(self) -> None:
        text = build(parse_checklist(TABLE))
        for n in (1, 2, 3, 4):
            self.assertIn(f"| {n} |", text)

    def test_the_summary_counts_only_what_the_rows_say_after_downgrades(self) -> None:
        text = build(parse_checklist(TABLE))
        self.assertIn("PASS 1, OPEN 2, NOT_EVALUATED 1", text)

    def test_the_builder_says_it_is_a_reading_of_evidence_not_the_gate_record(self) -> None:
        text = build(parse_checklist(TABLE))
        self.assertIn("not the gate record", text)
        self.assertIn("SYNTHETIC", text)


class Cli(unittest.TestCase):
    def test_the_command_prints_and_writes_nothing(self) -> None:
        import contextlib
        import io
        import tempfile
        from pathlib import Path

        from benchmark.gate.__main__ import main

        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "c.md"
            path.write_text(TABLE, encoding="utf-8")
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                self.assertEqual(main(["build", str(path)]), 0)
            self.assertIn(NOT_FILLED, out.getvalue())
            self.assertEqual([p.name for p in Path(tmp).iterdir()], ["c.md"])
            with contextlib.redirect_stderr(io.StringIO()):
                self.assertEqual(main(["build", str(Path(tmp) / "none.md")]), 2)
                self.assertEqual(main([]), 2)


if __name__ == "__main__":
    unittest.main()
