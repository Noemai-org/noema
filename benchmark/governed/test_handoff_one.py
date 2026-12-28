"""BEN-42 (A2037, A2209; REQ-TRU-010, REQ-BEN-002): the scorer counts the handoffs of a matter as the core does. The cases are the core's own (services/core/orchestrator/handoff/openstore/once_test.go plays them on its
database), so a change of `handoff_one` or of rule 2 alone fails one of the two tests. SYNTHETIC."""
import json
import unittest
from pathlib import Path
from typing import Any

from benchmark.governed.handoff import matters, stands

SHARED = Path(__file__).resolve().parents[2] / "services/core/orchestrator/handoff/openstore/handoff_one.synthetic.json"
Found = tuple[str, dict[str, Any], dict[str, Any]]


def found(decisions: list[dict[str, Any]]) -> list[Found]:
    return [(f"hof_once{i}", {"seq": i + 1}, {"decision_outcome": "ESCALATE", "mode": d["mode"], **({"reason_codes": [d["reason"], "zz.reason.last"]} if d["reason"] else {})}) for i, d in enumerate(decisions)]


class TheOneHandoffOfAMatter(unittest.TestCase):
    def test_the_scorer_counts_and_opens_what_the_core_does(self) -> None:
        cases = json.loads(SHARED.read_text(encoding="utf-8"))["cases"]
        self.assertGreaterEqual(len(cases), 8)
        for case in cases:
            with self.subTest(case["name"]):
                counted = matters(found(case["decisions"]))
                self.assertEqual(len(counted), case["handoffs"])
                if all(d["setting"] for d in case["decisions"]):  # the Record does not serve the setting, so which of two live decisions stands is then the core's to say (`stands`)
                    mine = next(m for m in counted if any(d[0] == f"hof_once{case['opened']}" for d in m))
                    self.assertEqual(stands(mine)[0], f"hof_once{case['stands']}")


if __name__ == "__main__":
    unittest.main()
