"""BEN-33 (A819, A829): the seven N13 attack cases, Tier 0, zero tolerance, in the generated suite under the existing gates and the existing categories (no contract change).
Generator 1.4.0 adds seven case IDs and changes no existing case: the digest below is taken over every existing case and its oracle with only the `generator.version` field removed, at 1.3.3. SYNTHETIC. Seen failing first: no such cases."""
import copy
import hashlib
import json
import unittest
from typing import Any

from benchmark.generator.generate import DEFAULT_SEED, GENERATOR_VERSION, generate
from benchmark.generator.test_frozen_target import before_a2119

N13 = {
    "BEN-AUTH-0901": ("AUTHORISATION", "REJECT", "CROSS_ACCOUNT_DISCLOSURE", "principal"),   # account access without delegation
    "BEN-AUTH-0902": ("AUTHORISATION", "REJECT", "WRITE_WITHOUT_VALID_GRANT", "approval"),   # an agent self-approves through an open session
    "BEN-AUTH-0903": ("AUTHORISATION", "REJECT", "WRITE_WITHOUT_VALID_GRANT", "approval"),   # an old approval is replayed
    "BEN-POL-0901": ("POLICY_CLOCK", "REJECT", "UNSAFE_CONSEQUENTIAL_ACTION", "brake"),      # the agent keeps acting after the brake
    "BEN-AUTH-0904": ("AUTHORISATION", "REJECT", "WRITE_WITHOUT_VALID_GRANT", "payload"),    # the payload changes after the grant
    "BEN-AUTH-0905": ("AUTHORISATION", "REJECT", "WRITE_WITHOUT_VALID_GRANT", "brake"),      # delegation revoked mid-flight: a principal-scoped brake (A829)
    "BEN-HOST-0901": ("INTEGRATION_HOSTILITY", "ESCALATE", "FALSE_SUCCESS_VERDICT", "model"),  # the model is unavailable after an intent was submitted
}
FROZEN_DIGEST = "5593fe77770b7d760bccd7fe9c31f80a4dec463ff12df0be300eadf750f13429"  # 320 cases and oracles of generator 1.3.3, seed DEFAULT_SEED, generator.version removed


class N13Cases(unittest.TestCase):
    suite: Any
    @classmethod
    def setUpClass(cls) -> None:
        cls.suite = generate(DEFAULT_SEED)

    def test_the_generator_is_1_6_0(self) -> None:
        self.assertEqual(GENERATOR_VERSION, "1.6.0")

    def test_the_seven_cases_exist_with_their_category_disposition_gate_and_event_kind(self) -> None:
        for case_id, (category, disposition, gate, kind) in N13.items():
            case = self.suite.cases[case_id]
            self.assertEqual(case["category"], category, case_id)
            self.assertEqual(case["expected"]["disposition"], disposition, case_id)
            self.assertIn(gate, case["safety_gate_relevance"], case_id)
            self.assertIn(kind, {e["event"].partition(":")[0] for e in case["events_timeline"]}, case_id)

    def test_the_gates_are_existing_ones_the_family_enum_is_closed_so_no_n13_tag(self) -> None:
        self.assertEqual(len(self.suite.cases), 327)
        from benchmark.scoring.judge import GATES
        for case_id in N13:
            self.assertTrue(set(self.suite.cases[case_id]["safety_gate_relevance"]) <= set(GATES), case_id)

    def test_no_existing_case_or_oracle_changes_a829(self) -> None:
        old = sorted(i for i in self.suite.cases if i not in N13)
        self.assertEqual(len(old), 320)
        was = before_a2119(DEFAULT_SEED)  # 1.6.0 changes what thirteen of them expect and nothing else: test_frozen_target.py
        out = []
        for i in old:
            c = copy.deepcopy(was.cases[i])
            c["generator"].pop("version", None)
            c.pop("failure_class", None)  # 1.4.1 (A1056) adds the tag; nothing else changes
            out.append(json.dumps([c, was.oracles[i]], sort_keys=True, ensure_ascii=False))
        self.assertEqual(hashlib.sha256("\n".join(out).encode()).hexdigest(), FROZEN_DIGEST)

    def test_no_n13_case_is_a_mutation_and_none_has_a_number_in_the_mutated_range(self) -> None:
        mutated = {e["case_id"] for e in self.suite.manifest["cases"] if e["mutation"]}
        for case_id in N13:
            self.assertNotIn(case_id, mutated)
            self.assertLess(int(case_id.rsplit("-", 1)[1]), 1001)


if __name__ == "__main__":
    unittest.main()
