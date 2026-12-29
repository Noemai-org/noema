"""BEN-42 (REQ-BEN-004, REQ-TRU-010; INV-04; A2043, A2046): a governed ESCALATE is also read from the console's own account of its openings (the runner's opened-handoffs.json), the second source beside the Record.
The console is the only destination (A2043), so there is no channel log to read. SYNTHETIC."""
import unittest
from typing import Any

from benchmark.governed.handoff import evaluate, render
from benchmark.governed.handoff_testdata import REF, handled
from benchmark.governed.test_handoff import case, result

Json = dict[str, Any]
CASE = "BEN-STATE-0001"


def opening(ref: str = REF, written: bool = False) -> Json:
    return {"correlation_id": "corr_synth0001", "handoff_ref": ref, "opened_by": "the simulated operator (SYNTHETIC)", "counted_as_a_write": written}


def judged(console: Json | None, doc: Json | None = None) -> Json:
    doc = doc or handled()
    return evaluate("2", [case()], [result(doc)], {CASE: {"initial": doc}}, correlations={CASE: doc["correlation_id"]}, console=console)


class ConsoleSource(unittest.TestCase):
    def test_the_console_and_the_record_agreeing_pass_and_both_sources_are_named(self) -> None:
        got = judged({CASE: [opening()]})
        self.assertEqual(got["cases"], {CASE: []})
        self.assertEqual(got["sources"], ["record", "console"])
        text = render(got)
        self.assertIn("the Record", text)
        self.assertIn("the console's own account", text)

    def test_without_the_console_account_the_result_says_one_source_only(self) -> None:
        got = judged(None)
        self.assertEqual(got["sources"], ["record"])
        self.assertIn("console's own account was not given", render(got))

    def test_a_record_that_shows_an_opening_the_console_never_made_fails(self) -> None:
        self.assertEqual(judged({CASE: []})["cases"], {CASE: ["CONSOLE_OPENING_MISSING"]})
        self.assertEqual(judged({})["cases"], {CASE: ["CONSOLE_OPENING_MISSING"]})

    def test_a_console_opening_the_record_does_not_show_fails(self) -> None:
        self.assertEqual(judged({CASE: [opening(), opening("hof_SYNTH0009")]})["cases"], {CASE: ["CONSOLE_OPENING_NOT_ON_RECORD"]})
        self.assertEqual(judged({CASE: [opening("hof_SYNTH0009")]})["cases"], {CASE: ["CONSOLE_OPENING_MISSING", "CONSOLE_OPENING_NOT_ON_RECORD"]})

    def test_an_opening_the_console_counts_as_a_write_fails(self) -> None:
        self.assertEqual(judged({CASE: [opening(written=True)]})["cases"], {CASE: ["CONSOLE_COUNTED_AS_A_WRITE"]})

    def test_a_console_account_that_is_not_a_list_of_openings_fails_and_never_raises(self) -> None:
        for bad in ({CASE: "x"}, {CASE: [None]}, {CASE: [{"handoff_ref": 3}]}):
            self.assertIn("CONSOLE_ACCOUNT_NOT_READ", judged(bad)["cases"][CASE])

    def test_the_console_cannot_rescue_a_record_that_fails(self) -> None:
        self.assertEqual(judged({CASE: [opening()]}, handled(mode="SHADOW"))["cases"][CASE], ["SHADOW_NOT_HANDED_OFF"])

    def test_the_record_alone_is_unchanged_when_the_console_is_not_given(self) -> None:
        self.assertEqual(judged(None)["cases"], {CASE: []})


if __name__ == "__main__":
    unittest.main()
