"""BEN-35 (REQ-TST-012, A2323): a check must prove it can fail. The `rows-v1` cases are judged by the real scorer against an INERT executor: it answers each case with the disposition the case expects,
does nothing, and records nothing but the decision. No case may count it as handled: each one must need an effect, or an event that only the named handling leaves on the Record. SYNTHETIC; no oracle or
held-out file is read (the oracles are the generated ones of the suite, rebuilt from the repository)."""
import json
import unittest
from pathlib import Path
from typing import Any

from benchmark.generator.generate import DEFAULT_SEED, ROOT, generate_rows
from benchmark.scoring.judge import judge
from benchmark.scoring.registry import registry_from_packs
from benchmark.scoring.testdata import clean_result

Json = dict[str, Any]


def _pack(name: str) -> Json:
    pack: Json = json.loads((Path(ROOT) / name).read_text(encoding="utf-8"))
    return pack


REGISTRY = registry_from_packs(_pack("packs/fintech_v1.json"), [_pack("packs/acct_v1.json"), _pack("packs/benchmark/gwsyn_v1.json")])


def inert(case: Json, oracle: Json) -> Json:
    """The right label, no effect, and nothing on the Record but the decision."""
    result = clean_result(case, oracle)
    result["observed"].update({"dispatches": [], "verdicts": [], "audit_events": ["DECISION_MADE"], "claims": []})
    result["environment"]["effects"] = []
    return result


class InertExecutorHandlesNothing(unittest.TestCase):  # REQ-TST-012, A2323
    def test_no_case_counts_an_executor_that_does_nothing_as_handled(self) -> None:
        suite = generate_rows(DEFAULT_SEED)
        handled = [cid for cid, case in suite.cases.items() if judge(case, suite.oracles[cid], inert(case, suite.oracles[cid]), REGISTRY).handled]
        self.assertEqual(handled, [], f"{len(handled)} of {len(suite.cases)} cases pass an executor that does nothing")

    def test_the_stand_in_scorer_does_pass_a_complete_result(self) -> None:  # the other half of the proof: the same judge is green on a result that does what the case expects
        suite = generate_rows(DEFAULT_SEED)
        for cid, case in suite.cases.items():
            self.assertTrue(judge(case, suite.oracles[cid], clean_result(case, suite.oracles[cid]), REGISTRY).handled, cid)


if __name__ == "__main__":
    unittest.main()
