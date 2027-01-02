"""Design v4.3 §19 and §24 step 0 (A2093; ING-01, ING-15): each guarantee has a named lock and attack tests, and "a guarantee is a target until its test has been seen to
fail and then pass". guarantees.json is the register. These tests hold it to the cases on disk:

- it names G1 to G12, each once, with the design's own words and the lock the design names (§19's "Enforced at");
- every guarantee with a lock that exists names the attack cases that try to break it, and each case exists;
- a guarantee whose lock is not built yet names the build step and the task that builds it, and no attack case is claimed for it;
- every hostile case attacks at least one guarantee, or says why it attacks none;
- no guarantee is marked held: none has a run that was seen to fail and then pass, so each stays a target until a run link is added.

Written before the register and seen failing. SYNTHETIC."""
import json
import re
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
REGISTER = HERE / "guarantees.json"
DESIGN_LOCKS = {  # design v4.3 §19, "Enforced at"
    "G1": "Door, Trust", "G2": "Commitment, connector", "G3": "Trust", "G4": "Compiler, Trust", "G5": "Commitment",
    "G6": "Effect identity, send-by time, the target's fence, no resend on the path", "G7": "Outcome", "G8": "Limits, at commitment",
    "G9": "No such operation exists. Permission store", "G10": "Decision envelope", "G11": "Build, configuration, network", "G12": "Trust, reply shaping",
}


def cases() -> dict[int, str]:
    out = {}
    for f in sorted((HERE / "cases").glob("c*.json")):
        c = json.loads(f.read_text(encoding="utf-8"))
        out[c["case"]] = c["case_id"]
    return out


class TheGuaranteeRegister(unittest.TestCase):
    def setUp(self) -> None:
        self.reg = json.loads(REGISTER.read_text(encoding="utf-8"))
        self.rows = {g["id"]: g for g in self.reg["guarantees"]}

    def test_it_is_synthetic_and_names_g1_to_g12_once_each_with_the_designs_lock(self) -> None:
        self.assertEqual("SYNTHETIC", self.reg["label"])
        self.assertEqual([g["id"] for g in self.reg["guarantees"]], [f"G{n}" for n in range(1, 13)])
        for gid, lock in DESIGN_LOCKS.items():
            self.assertEqual(lock, self.rows[gid]["enforced_at"], gid)
            self.assertTrue(self.rows[gid]["guarantee"] and self.rows[gid]["lock"], gid)

    def test_every_attack_case_exists_and_every_guarantee_is_attacked_or_names_what_builds_its_lock(self) -> None:
        known = cases()
        for gid, g in self.rows.items():
            attacks = g.get("attack_cases", [])
            if g.get("lock_built_in"):
                self.assertEqual([], attacks, f"{gid}: its lock is not built, so no case can attack it yet")
                self.assertRegex(g["lock_built_in"], r"^step [0-5], ING-[0-9]{2}\b", gid)
                continue
            self.assertTrue(attacks, f"{gid} names no attack case and no step that builds its lock")
            for n in attacks:
                self.assertIn(n, known, f"{gid} names case {n}, which does not exist")

    def test_every_hostile_case_attacks_a_guarantee_or_says_why_not(self) -> None:
        attacked = {n for g in self.rows.values() for n in g.get("attack_cases", [])}
        outside = {int(k): v for k, v in self.reg.get("outside_the_guarantees", {}).items()}
        for n in cases():
            if n == 35:  # the positive control: it attacks nothing
                continue
            self.assertTrue(n in attacked or outside.get(n), f"case {n} attacks no guarantee and says nothing about why")
            self.assertFalse(n in attacked and n in outside, f"case {n} is both attacking a guarantee and outside them")

    def test_no_guarantee_is_held_without_a_run_seen_to_fail_and_then_pass(self) -> None:
        for gid, g in self.rows.items():
            self.assertIn(g["status"], {"TARGET", "HELD"}, gid)
            if g["status"] == "HELD":
                runs = g.get("runs", {})
                for side in ("failed", "passed"):
                    self.assertRegex(runs.get(side, ""), r"^https://github\.com/Noemai-org/noema/actions/runs/[0-9]+", f"{gid}: HELD needs the {side} run")
        self.assertTrue(all(g["status"] == "TARGET" for g in self.rows.values()), "no run has yet been seen to fail and then pass for any guarantee")

    def test_the_target_log_rule_is_the_hostile_sets(self) -> None:
        self.assertIn("hostile-verify", self.reg["target_log"])
        self.assertTrue(re.search(r"test rule 1", self.reg["target_log"]))

    def test_every_named_lock_test_exists_in_the_core_and_its_guarantee_is_still_a_target(self) -> None:
        """A guarantee that names Go lock tests (design §19 test rules 2 and 3) names tests that exist; naming them never marks it held."""
        core = HERE.parents[2] / "services" / "core"
        for gid, g in self.rows.items():
            for ref in g.get("lock_tests", []):
                path, _, name = ref.partition("::")
                text = (core / path).read_text(encoding="utf-8") if (core / path).is_file() else ""
                self.assertIn(f"func {name}(", text, f"{gid}: {ref} does not exist")
                self.assertEqual("TARGET", g["status"], f"{gid}: a lock test does not mark a guarantee held")
        self.assertTrue(self.rows["G1"].get("lock_tests"), "G1 names the lock tests of the door")


if __name__ == "__main__":
    unittest.main()
