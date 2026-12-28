"""BEN-39 P8 (A1557; OD-P-232 open; REQ-TRU-009, INV-25, AGENT-16): the pack check of a rule that requires STEP_UP by actor kind.

A rule's params may carry `required_assurance` and `actor_kind` (contracts/schemas/assurance-requirement.v1.json). Such a rule must have the effect CONFIRM, must carry both, and
`required_assurance` is STEP_UP only. No real pack sets one (A1557: no default until the Founders choose); the faults are built in the tests from the real pack, and the whole check (checks.run) refuses one.
"""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent.parent
FINTECH = ROOT / "packs" / "fixtures" / "workitems" / "fintech_v1.json"  # a pack with a CONFIRM rule and writes that are not governed (A2309: the shipped pack has neither)
SCHEMAS = ROOT / "contracts" / "schemas"


def pack():
    return json.loads(FINTECH.read_text())


class RequiredAssurance(unittest.TestCase):
    def test_no_real_pack_sets_a_requirement(self):
        """A1557: no default is set by any pack meanwhile."""
        for path in sorted((ROOT / "packs").glob("**/*.json")):
            text = path.read_text()
            if "fixtures" in path.parts:
                continue
            with self.subTest(str(path.relative_to(ROOT))):
                self.assertNotIn('"required_assurance"', text)

    def test_a_confirm_rule_that_requires_step_up_for_agents_passes(self):
        p = pack()
        p["policy"]["rules"][3]["params"].update({"required_assurance": "STEP_UP", "actor_kind": "AGENT"})
        self.assertEqual(checks.check_required_assurance(p), [])
        self.assertEqual(checks.run(FINTECH, pack=p), [])

    def test_the_whole_check_refuses_a_fault(self):
        """The rule is registered: checks.run, not only check_required_assurance, refuses a STEP_UP on a PERMIT rule."""
        p = pack()
        p["policy"]["rules"][2]["params"] = {**(p["policy"]["rules"][2].get("params") or {}), "required_assurance": "STEP_UP", "actor_kind": "AGENT"}
        problems = checks.run(FINTECH, pack=p)
        self.assertIn("assurance", [kind for kind, _ in problems], problems)

    def test_every_fault_is_named(self):
        cases = {
            "a PERMIT rule": (2, {"required_assurance": "STEP_UP", "actor_kind": "AGENT"}, "only a CONFIRM rule"),
            "a REJECT rule": (0, {"required_assurance": "STEP_UP", "actor_kind": "AGENT"}, "only a CONFIRM rule"),
            "no actor kind": (3, {"required_assurance": "STEP_UP"}, "names no actor_kind"),
            "an actor kind alone": (3, {"actor_kind": "AGENT"}, "actor_kind without required_assurance"),
            "an unknown actor kind": (3, {"required_assurance": "STEP_UP", "actor_kind": "ROBOT"}, "'ROBOT'"),
            "a lower-case actor kind": (3, {"required_assurance": "STEP_UP", "actor_kind": "agent"}, "'agent'"),
            "SESSION": (3, {"required_assurance": "SESSION", "actor_kind": "AGENT"}, "'SESSION'"),
            "UNSPECIFIED": (3, {"required_assurance": "UNSPECIFIED", "actor_kind": "AGENT"}, "'UNSPECIFIED'"),
            "a number": (3, {"required_assurance": 1, "actor_kind": "AGENT"}, "1"),
        }
        for name, (i, params, fragment) in cases.items():
            with self.subTest(name):
                p = pack()
                rule = p["policy"]["rules"][i]
                rule["params"] = {**(rule.get("params") or {}), **params}
                problems = checks.check_required_assurance(p)
                self.assertEqual(len(problems), 1, problems)
                self.assertEqual(problems[0][0], "assurance")
                self.assertIn(fragment, problems[0][1])
                self.assertIn(rule["rule_id"], problems[0][1])

    def test_an_actor_kind_that_is_not_a_string_is_a_problem_not_a_crash(self):
        """SR condition 1 on #1583 (A1557; fail closed): a list or an object as actor_kind is reported as a check failure; the check never raises."""
        for name, kind in {"a list": ["AGENT"], "an object": {"kind": "AGENT"}, "an empty list": []}.items():
            with self.subTest(name):
                p = pack()
                rule = p["policy"]["rules"][3]
                rule["params"] = {**(rule.get("params") or {}), "required_assurance": "STEP_UP", "actor_kind": kind}
                try:
                    problems = checks.check_required_assurance(p)
                except Exception as e:  # noqa: BLE001 - the test names the crash the check must not have
                    self.fail(f"check_required_assurance raised {type(e).__name__} on {name} as actor_kind")
                self.assertEqual(len(problems), 1, problems)
                self.assertEqual(problems[0][0], "assurance")
                self.assertIn("is not a string", problems[0][1])
                self.assertIn(rule["rule_id"], problems[0][1])

    def test_the_actor_kinds_are_the_contracts(self):
        enums = json.loads((SCHEMAS / "enums.v4.json").read_text())
        self.assertEqual(checks.ACTOR_KINDS, frozenset(enums["$defs"]["ActorKind"]["enum"]))
        req = json.loads((SCHEMAS / "assurance-requirement.v1.json").read_text())
        self.assertEqual(req["properties"]["required_assurance"]["const"], checks.STEP_UP)
        self.assertEqual(sorted(req["required"]), ["actor_kind", "required_assurance"])

    def test_two_rules_for_two_kinds_are_both_read(self):
        p = pack()
        twin = copy.deepcopy(p["policy"]["rules"][3])
        twin["rule_id"] += ".twin"
        p["policy"]["rules"][3]["params"].update({"required_assurance": "STEP_UP", "actor_kind": "AGENT"})
        twin["params"].update({"required_assurance": "STEP_UP", "actor_kind": "ROBOT"})
        p["policy"]["rules"].append(twin)
        problems = checks.check_required_assurance(p)
        self.assertEqual([m for _, m in problems], [f"{twin['rule_id']}: actor_kind 'ROBOT' is not one of {sorted(checks.ACTOR_KINDS)}"])


if __name__ == "__main__":
    unittest.main()
