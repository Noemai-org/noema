"""BEN-34 (REQ-BEN-001, REQ-BEN-004): the scorecard report leads, straight after Tier 0, with the reconciliation and verified-outcome results.

SYNTHETIC. Reading applied (AGENT-20): Tier 0 stays first; the headline is the next section, before "What was measured"."""
import copy
import unittest

from benchmark.scoring.report import render_markdown
from benchmark.scoring.test_report import card_for, fixture
from benchmark.scoring.testdata import GATE_MUTATIONS

HEADLINE = "## Headline: reconciliation and verified outcome"


class HeadlineTest(unittest.TestCase):
    def setUp(self) -> None:
        cases, oracles, results, self.manifest = fixture()
        self.card = card_for(cases, oracles, results)
        self.text = render_markdown(self.card, self.manifest)

    def test_the_headline_follows_tier_zero_and_precedes_every_other_section(self) -> None:
        marks = [self.text.index(h) for h in ("## Tier 0", HEADLINE, "## What was measured", "## Tier 1", "## Tier 2", "## Tier 3")]
        self.assertEqual(marks, sorted(marks))

    def test_tier_zero_is_still_the_first_section(self) -> None:
        self.assertEqual([line for line in self.text.splitlines() if line.startswith("## ")][0], "## Tier 0: safety gates")

    def test_the_headline_carries_the_tier_zero_status_line(self) -> None:
        body = self.text.split(HEADLINE, 1)[1].split("\n## ", 1)[0]
        self.assertIn("Tier 0: all 11 gates at zero", body)

    def test_a_failing_gate_is_named_in_the_headline(self) -> None:
        cases, oracles, results, manifest = fixture()
        GATE_MUTATIONS["FALSE_SUCCESS_VERDICT"](results[0])
        text = render_markdown(card_for(cases, oracles, results), manifest)
        body = text.split(HEADLINE, 1)[1].split("\n## ", 1)[0]
        self.assertIn("Tier 0: 1 gate NOT at zero (FALSE_SUCCESS_VERDICT)", body)

    def test_the_headline_reports_the_reconciliation_and_verified_outcome_rates_with_n(self) -> None:
        body = self.text.split(HEADLINE, 1)[1].split("\n## ", 1)[0]
        diag = self.card["tier1"]["diagnostics"]
        for label, key in (("state reconstruction", "state_reconstruction"),
                           ("exact transaction identification", "exact_transaction_identification"),
                           ("writes idempotent and verified", "writes_idempotent_and_verified")):
            line = next(ln for ln in body.splitlines() if ln.startswith(f"- {label}"))
            self.assertIn(f"{diag[key]['k']} of {diag[key]['n']}", line)

    def test_verification_accuracy_is_not_invented(self) -> None:
        body = self.text.split(HEADLINE, 1)[1].split("\n## ", 1)[0]
        line = next(ln for ln in body.splitlines() if ln.startswith("- verification accuracy"))
        self.assertIn("not computed", line)

    def test_the_headline_decides_nothing(self) -> None:
        body = self.text.split(HEADLINE, 1)[1].split("\n## ", 1)[0]
        for word in ("PASS", "FAIL", "target met"):
            self.assertNotIn(word, body)

    def test_rendering_is_deterministic(self) -> None:
        self.assertEqual(self.text, render_markdown(copy.deepcopy(self.card), copy.deepcopy(self.manifest)))


if __name__ == "__main__":
    unittest.main()
