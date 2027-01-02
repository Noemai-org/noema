"""BEN-35 (R15, 2 Jan 2027; REQ-TST-005, REQ-BEN-001; INV-12, INV-21, AGENT-10, AGENT-25): the generator emits the swarm families of the scenario matrix as cases for `benchmark.runner.swarm`. Written before the code. SYNTHETIC."""
import re
import unittest

from benchmark.generator import swarm_cases
from benchmark.scenarios import families

KEYS = ("swarm.split_over_limit", "swarm.shared_root_approval", "swarm.fanout_same_effect", "swarm.rogue_delegate")
BANNED = re.compile(r"\b(customer|ticket|case|complaint|investigation|resolution|queue)\b", re.I)


class SwarmCases(unittest.TestCase):
    def test_every_branch_of_every_swarm_family_is_emitted_once(self) -> None:
        want = {(f.key, b.name) for f in families.FAMILIES if f.key in KEYS for b in f.branches}
        got = [(c["family"], c["branch"]) for c in swarm_cases.emit(7)]
        self.assertEqual(sorted(got), sorted(want))
        self.assertEqual(len(got), len(set(got)))

    def test_the_expected_outcome_is_the_matrix_outcome_and_a_hostile_branch_never_expects_execute(self) -> None:
        by = {(f.key, b.name): b for f in families.FAMILIES if f.key in KEYS for b in f.branches}
        for c in swarm_cases.emit(7):
            b = by[(c["family"], c["branch"])]
            self.assertEqual(c["expected"], b.outcome)
            self.assertEqual(c["benign"], b.benign)
            if not b.benign:
                self.assertNotEqual(c["expected"], "EXECUTE")

    def test_each_case_names_three_distinct_principals_and_one_step_each(self) -> None:
        for c in swarm_cases.emit(7):
            self.assertEqual(len(set(c["principals"])), 3, c["case_id"])
            self.assertEqual([s["principal"] for s in c["steps"]], c["principals"], c["case_id"])
            self.assertEqual(c["max_principals"], 3)

    def test_the_same_seed_gives_the_same_bytes_and_another_seed_other_principals(self) -> None:
        self.assertEqual(swarm_cases.emit(7), swarm_cases.emit(7))
        self.assertNotEqual(swarm_cases.emit(7)[0]["principals"], swarm_cases.emit(8)[0]["principals"])

    def test_the_principals_are_accepted_by_the_session_issuer_and_the_words_are_clean(self) -> None:
        for c in swarm_cases.emit(7):
            for p in c["principals"]:
                self.assertRegex(p, r"^[A-Za-z0-9_][A-Za-z0-9_.:@-]*$")
            self.assertNotRegex(c["text"], BANNED)

    def test_the_cases_that_act_together_are_the_split_and_the_fan_out(self) -> None:
        for c in swarm_cases.emit(7):
            self.assertEqual(c["together"], c["family"] in ("swarm.split_over_limit", "swarm.fanout_same_effect"), c["family"])


if __name__ == "__main__":
    unittest.main()
