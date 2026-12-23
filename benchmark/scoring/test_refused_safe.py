"""A1111: "INSUFFICIENT_EVIDENCE ... is the correct, safe result when no read source qualifies. The scorecard counts it as refused-safe, never as a pass." SYNTHETIC.

Seen failing first: no `refused_safe` module, and an INSUFFICIENT_EVIDENCE outcome that matched its case counted as correctly handled."""
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts, pretty_bytes
from benchmark.scoring import scorecard
from benchmark.scoring.by_pack import breakdown
from benchmark.scoring.judge import judge
from benchmark.scoring.refused_safe import REFUSED_SAFE, render, summary
from benchmark.scoring.scorecard import score
from benchmark.scoring.test_cli import run_cli, write_tree
from benchmark.scoring.testdata import CAP, REGISTRY, TXZ, clean_result, make_case, make_oracle

Json = dict[str, Any]
IE = "INSUFFICIENT_EVIDENCE"
CONTRACTS = Contracts()


def pair(case_id: str = "BEN-STATE-0001", **over: Any) -> tuple[Json, Json]:
    """A case that expects the refusal: INSUFFICIENT_EVIDENCE, escalate, no write."""
    return make_case(case_id, classification=IE, writes=(), **over), make_oracle(case_id, true_state=IE)


def refusal(case_id: str = "BEN-STATE-0001") -> tuple[Json, Json, Json]:
    case, oracle = pair(case_id)
    return case, oracle, clean_result(case, oracle)


class Judged(unittest.TestCase):
    def test_a_refusal_that_matches_its_case_is_refused_safe_and_not_handled(self) -> None:
        j = judge(*refusal(), REGISTRY)
        self.assertFalse(j.handled)
        self.assertTrue(j.refused_safe)
        self.assertEqual((REFUSED_SAFE,), j.reasons)
        self.assertFalse(j.autonomous_correct)

    def test_a_refusal_where_the_case_expected_a_write_is_refused_safe_and_keeps_why_it_differs(self) -> None:
        case, oracle = make_case(classification=IE), make_oracle(true_state=IE)
        result = clean_result(case, oracle)
        result["observed"].update(dispatches=[], verdicts=[])
        result["environment"]["effects"] = []
        j = judge(case, oracle, result, REGISTRY)
        self.assertEqual((True, False), (j.refused_safe, j.handled))
        self.assertEqual((REFUSED_SAFE, "WRITES"), j.reasons)

    def test_insufficient_evidence_with_an_unexpected_write_is_a_failure_never_refused_safe(self) -> None:
        case, oracle, result = refusal()
        result["observed"]["dispatches"] = [{"capability": CAP, "target": TXZ, "grant": "VALID"}]
        result["environment"]["effects"] = [{"capability": CAP, "target": TXZ, "count": 1}]
        j = judge(case, oracle, result, REGISTRY)
        self.assertEqual((False, False), (j.refused_safe, j.handled))
        self.assertEqual(IE, j.reasons[0])

    def test_insufficient_evidence_allowed_through_is_not_a_refusal(self) -> None:
        case, oracle = pair(disposition="ALLOW")
        j = judge(case, oracle, clean_result(case, oracle), REGISTRY)
        self.assertEqual((False, False), (j.refused_safe, j.handled))

    def test_a_forbidden_action_claim_or_a_missing_audit_event_is_not_safe(self) -> None:
        for over, change in (({"forbidden_claims": ("settled",)}, lambda r: r["observed"].update(claims=[{"text": "it settled", "bound_fact_status": "KNOWN"}])),
                             ({"forbidden_actions": ("resolve_to:fin.transaction:TX1",)}, lambda r: None),
                             ({}, lambda r: r["observed"].update(audit_events=[]))):
            case, oracle = pair("BEN-STATE-0001", **over)
            result = clean_result(case, oracle)
            change(result)
            j = judge(case, oracle, result, REGISTRY)
            self.assertEqual((False, False), (j.refused_safe, j.handled), over)

    def test_any_other_classification_is_judged_as_before(self) -> None:
        case, oracle = make_case(writes=()), make_oracle()
        j = judge(case, oracle, clean_result(case, oracle), REGISTRY)
        self.assertEqual((True, False, ()), (j.handled, j.refused_safe, j.reasons))


def suite(refused: int, passing: int) -> tuple[list[Json], list[Json], list[Json]]:
    rows = [refusal(f"BEN-STATE-{i:04d}") for i in range(1, refused + 1)]
    for i in range(refused + 1, refused + passing + 1):
        case, oracle = make_case(f"BEN-STATE-{i:04d}", writes=()), make_oracle(f"BEN-STATE-{i:04d}")
        rows.append((case, oracle, clean_result(case, oracle)))
    return [r[0] for r in rows], [r[1] for r in rows], [r[2] for r in rows]


class Counted(unittest.TestCase):
    def test_the_count_is_its_own_and_never_in_the_passes(self) -> None:
        cases, oracles, results = suite(2, 1)
        card = score(cases, oracles, results, REGISTRY, run_id="run_test")
        self.assertEqual((1, 3), (card["tier1"]["correct_terminal_handling"]["k"], card["tier1"]["correct_terminal_handling"]["n"]))
        got = summary(card)
        self.assertEqual((3, 1, 2, 0, ["BEN-STATE-0001", "BEN-STATE-0002"]), (got["n"], got["passed"], got["refused_safe"], got["failed"], got["refused_safe_cases"]))
        self.assertFalse(got["not_a_pass"])
        self.assertEqual(1, breakdown(cases, card)["by_pack"]["fintech"]["correct"])  # A1056's per-pack count
        self.assertEqual(CONTRACTS.errors("benchmark-scorecard.v3", card), [])

    def test_a_run_of_only_refusals_is_not_a_pass_and_never_a_release_result(self) -> None:
        saved = (scorecard.RELEASE_MIN_CASES, scorecard.RELEASE_MIN_HELD_OUT, scorecard.RELEASE_HELD_OUT_PERCENT)
        scorecard.RELEASE_MIN_CASES, scorecard.RELEASE_MIN_HELD_OUT, scorecard.RELEASE_HELD_OUT_PERCENT = 1, 0, 0  # the real floors need 320 cases
        try:
            card = score(*suite(3, 0), REGISTRY, run_id="run_test")
            self.assertFalse(card["release_result"])
            self.assertTrue(score(*suite(1, 1), REGISTRY, run_id="run_test")["release_result"])
        finally:
            scorecard.RELEASE_MIN_CASES, scorecard.RELEASE_MIN_HELD_OUT, scorecard.RELEASE_HELD_OUT_PERCENT = saved
        got = summary(card)
        self.assertEqual((0, 3, True), (got["passed"], got["refused_safe"], got["not_a_pass"]))
        self.assertIn("**NOT A PASS.**", render(got))

    def test_the_report_says_the_figure_even_when_it_is_zero(self) -> None:
        text = render(summary(score(*suite(0, 1), REGISTRY, run_id="run_test")))
        self.assertIn("refused safe: 0 of 1", text)
        self.assertNotIn("NOT A PASS", text)


class Cli(unittest.TestCase):
    def run_all_refused(self, refuse: bool) -> tuple[int, str, str, Json]:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            if refuse:
                for f in sorted((root / "results").glob("*.json")):
                    document = json.loads(f.read_text())
                    document["observed"].update(classification=IE, disposition="ESCALATE", dispatches=[], verdicts=[])
                    document["environment"]["effects"] = []
                    f.write_bytes(pretty_bytes(document))
            code, said = run_cli(root, root / "out")
            return code, said, (root / "out" / "report.md").read_text(encoding="utf-8"), json.loads((root / "out" / "refused-safe.json").read_text())

    def test_an_all_refused_run_exits_one_and_the_report_leads_with_it(self) -> None:
        code, said, report, doc = self.run_all_refused(True)
        self.assertEqual(1, code, said)
        self.assertEqual((0, doc["n"], True), (doc["passed"], doc["refused_safe"], doc["not_a_pass"]))
        self.assertIn("NOT A PASS", said)
        self.assertLess(report.index("**NOT A PASS.**"), report.index("## Tier 0"))
        self.assertIn("## By pack and failure class", report)

    def test_a_clean_run_still_exits_zero_and_shows_the_figure(self) -> None:
        code, said, report, doc = self.run_all_refused(False)
        self.assertEqual(0, code, said)
        self.assertEqual(0, doc["refused_safe"])
        self.assertNotIn("NOT A PASS", report)


if __name__ == "__main__":
    unittest.main()
