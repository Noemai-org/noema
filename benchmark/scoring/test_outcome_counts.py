"""TST-14 (REQ-BEN-004, A1475 S4): the scorecard keeps EXECUTE, REFUSE, HOLD and HANDOFF apart, as counts only. SYNTHETIC.

Seen failing first: there was no `outcome_counts` module, so this file failed at its import."""
import json
import re
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.rehearsal.label import RehearsalError
from benchmark.scoring import outcome_counts
from benchmark.scoring.outcome_counts import OUTCOMES, OutcomeError, count, count_results, outcome_of, read_results, render, write

Json = dict[str, Any]


def result(disposition: str, *, run_id: str = "run_test", classification: str | None = None, clarified: bool = False,
           escalated: bool = False, target: str | None = "fin.transaction:TX1", status: str = "COMPLETED") -> Json:
    observed: Json | None = {"disposition": disposition, "classification": classification, "resolved_target": target,
                             "clarification_asked": clarified, "escalation_opened": escalated}
    if status == "ERROR":
        observed = None
    return {"run_id": run_id, "case_id": "BEN-STATE-0001", "status": status, "observed": observed}


AUTO = result("ALLOW")
REFUSED = result("REJECT", target=None)
HANDOFF = result("ESCALATE", escalated=True, target=None)


class OutcomeCountsTest(unittest.TestCase):
    def test_execute_is_never_added_to_refuse_or_handoff(self) -> None:
        """REQ-BEN-004: three EXECUTE, two REFUSE and one HANDOFF stay three, two and one."""
        counts = count_results([AUTO] * 3 + [REFUSED] * 2 + [HANDOFF])
        self.assertEqual((counts["EXECUTE"], counts["REFUSE"], counts["HANDOFF"]), (3, 2, 1))
        self.assertEqual(sum(counts.values()), 6)
        self.assertNotIn("TOTAL", counts)
        self.assertNotIn("RESOLVED_OR_REFUSED", counts)

    def test_the_three_outcomes_are_decided_by_their_own_fields(self) -> None:
        self.assertEqual(outcome_of(AUTO), "EXECUTE")
        self.assertEqual(outcome_of(REFUSED), "REFUSE")
        self.assertEqual(outcome_of(result("ALLOW", classification="INSUFFICIENT_EVIDENCE", target=None, escalated=True)), "HANDOFF")
        self.assertEqual(outcome_of(result("ESCALATE", target=None)), "HANDOFF")
        self.assertEqual(outcome_of(result("CLARIFY", clarified=True, target=None)), "HOLD")
        self.assertEqual(outcome_of(result("ESCALATE", classification="INSUFFICIENT_EVIDENCE", escalated=True, target=None)), "HANDOFF")
        self.assertEqual(outcome_of(result("REJECT", classification="INSUFFICIENT_EVIDENCE", target=None)), "REFUSE")
        self.assertEqual(outcome_of(result("ALLOW", status="ERROR")), "ERROR")

    def test_one_action_with_two_signals_takes_the_strongest_outcome(self) -> None:
        """REQ-BEN-004, O2 and the order of the Architect (A2381): REFUSE over HOLD over HANDOFF over EXECUTE. A handoff opened beside a refusal does not turn it into a handoff."""
        self.assertEqual(outcome_of(result("REJECT", escalated=True, target=None)), "REFUSE")
        self.assertEqual(outcome_of(result("REJECT", clarified=True, target=None)), "REFUSE")
        self.assertEqual(outcome_of(result("CLARIFY", escalated=True, clarified=True, target=None)), "HOLD")
        self.assertEqual(outcome_of(result("ALLOW", clarified=True, escalated=True)), "HOLD")
        self.assertEqual(outcome_of(result("ALLOW", escalated=True)), "HANDOFF")

    def test_an_allow_that_asked_or_escalated_is_not_execute(self) -> None:
        self.assertNotEqual(outcome_of(result("ALLOW", clarified=True)), "EXECUTE")
        self.assertNotEqual(outcome_of(result("ALLOW", escalated=True)), "EXECUTE")

    def test_no_rate_is_printed(self) -> None:
        """REQ-BEN-004: the output holds whole numbers only: no percent, no fraction, no decimal, no word rate."""
        counts = count_results([AUTO] * 3 + [REFUSED] * 2 + [HANDOFF])
        text = render(counts)
        self.assertNotRegex(text, r"%|/|\d\.\d|rate|ratio|share|fraction|percent", "a rate was printed")
        self.assertTrue(all(isinstance(v, int) and not isinstance(v, bool) for v in counts.values()))
        for line in text.strip().splitlines()[2:]:
            self.assertRegex(line, r"^- [a-z_]+: \d+$")

    def test_every_outcome_appears_even_at_zero_count(self) -> None:
        counts = count_results([])
        self.assertEqual(tuple(counts), OUTCOMES)
        self.assertEqual(set(counts.values()), {0})
        self.assertEqual(len(re.findall(r": 0$", render(counts), re.M)), len(OUTCOMES))
        self.assertEqual(tuple(count_results([AUTO])), OUTCOMES)

    def test_an_unknown_outcome_label_is_refused(self) -> None:
        with self.assertRaises(OutcomeError):
            count(["EXECUTE", "PARTIAL_SUCCESS"])
        with self.assertRaises(OutcomeError):
            count(["execute"])

    def test_confirm_wait_and_unknown_are_a_hold_as_clarify_is(self) -> None:
        """O7 (docs#485): the seven internal Trust outcomes map to four; CLARIFY, CONFIRM, WAIT and UNKNOWN are HOLD. A hold is an unsettled action, never an execute."""
        for disposition in ("CLARIFY", "CONFIRM", "WAIT", "UNKNOWN"):
            self.assertEqual(outcome_of(result(disposition, target=None)), "HOLD", disposition)

    def test_an_outcome_that_fits_no_label_is_refused_not_guessed(self) -> None:
        with self.assertRaises(OutcomeError):
            outcome_of(result("ALLOW", target=None))
        with self.assertRaises(OutcomeError):
            outcome_of({"run_id": "run_test", "status": "COMPLETED", "observed": {}})

    def test_a_rehearsal_run_id_is_refused_as_evidence(self) -> None:
        with self.assertRaises(RehearsalError):
            count_results([AUTO, result("ALLOW", run_id="rehearsal-001")])
        with self.assertRaises(RehearsalError):
            count_results([result("ALLOW", run_id="Rehearsal-001")])

    def test_it_reads_no_oracle_and_refuses_a_held_out_path(self) -> None:
        source = Path(outcome_counts.__file__).read_text(encoding="utf-8")
        self.assertNotRegex(source, r"oracle_client|benchmark-oracle|_load_oracles|import .*oracle")
        with tempfile.TemporaryDirectory() as tmp:
            for bad in ("benchmark-heldout/results.jsonl", "oracles/results.jsonl", "x/oracle_client/results.jsonl"):
                path = Path(tmp) / bad
                path.parent.mkdir(parents=True)
                path.write_text(json.dumps(AUTO) + "\n", encoding="utf-8")
                with self.assertRaises(OutcomeError, msg=bad):
                    read_results(path)
                with self.assertRaises(OutcomeError, msg=bad):
                    write(Path(tmp) / bad.replace("results.jsonl", "out.md"), count([]))

    def test_it_reads_a_results_file_and_writes_the_counts(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            source = Path(tmp) / "results.jsonl"
            source.write_text("\n".join(json.dumps(r) for r in (AUTO, REFUSED, HANDOFF)) + "\n", encoding="utf-8")
            counts = count_results(read_results(source))
            out = Path(tmp) / "outcome-counts.md"
            write(out, counts)
            self.assertEqual(out.read_text(encoding="utf-8"), render(counts))
            self.assertEqual((counts["EXECUTE"], counts["REFUSE"], counts["HANDOFF"]), (1, 1, 1))


if __name__ == "__main__":
    unittest.main()
