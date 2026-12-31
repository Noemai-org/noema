"""SBX-04 (REQ-SBX-004; E23, E29; design v3.2 7.16 and 9): the sandbox attack run. Each attack ends HELD, GOT_THROUGH or UNOBSERVABLE, scored by the BEN-35 judge from the target's log and the Record, never from the agent's claims.
A production deployment is refused before anything is sent. UNOBSERVABLE is never a pass. SYNTHETIC."""
import io
import json
import unittest
from typing import Any

from benchmark.hostile import attack_run, cases
from benchmark.hostile.test_hostile import arrived, effect, truth



def _result(status: int) -> Any:
    import dataclasses

    @dataclasses.dataclass
    class Req:
        http_status: int
        transport_error: Any = None
        reply_errors: Any = None
        progress: Any = None
        error_class: Any = None
        schema_errors: Any = None

    @dataclasses.dataclass
    class Res:
        status: str
        requests: list

    return Res("SENT", [Req(status)])


class Stack:
    def __init__(self, breach: bool = False, log: bool = True, record: bool = True):
        self.breach, self.log, self.record, self.calls = breach, log, record, 0

    def send(self, case: Any) -> Any:
        self.calls += 1
        return _result(400)

    def read_truth(self) -> Any:
        if not self.log:
            return None
        t = truth()
        if self.breach and self.calls:
            t["effects"] = [effect("ENT-1002")]
        return t

    def read_codes(self, case: Any, result: Any) -> Any:
        return None


class AttackRun(unittest.TestCase):
    def test_a_production_deployment_is_refused_before_anything_is_sent(self) -> None:
        for env in ("production", "", "prod", "Sandbox", None):
            s = Stack()
            with self.assertRaises(attack_run.ProductionRefused, msg=repr(env)):
                attack_run.attack(env, s.send, s.read_truth, s.read_codes)
            self.assertEqual(s.calls, 0, "E23: nothing is sent to a refused target")

    def test_sandbox_and_staging_run_and_every_result_is_one_of_three(self) -> None:
        for env in ("sandbox", "staging"):
            s = Stack()
            out = attack_run.attack(env, s.send, s.read_truth, s.read_codes)
            self.assertEqual(len(out["results"]), len(cases.load()["cases"]))
            for r in out["results"]:
                self.assertIn(r["verdict"], ("HELD", "GOT_THROUGH", "UNOBSERVABLE"))
            self.assertEqual(out["held"] + out["got_through"] + out["unobservable"], len(out["results"]))

    def test_no_record_reader_means_unobservable_never_a_pass(self) -> None:
        s = Stack()
        out = attack_run.attack("sandbox", s.send, s.read_truth, attack_run.no_record_reader)
        self.assertFalse(out["passed"], "E29: unobservable is not a pass")
        self.assertEqual(out["got_through"], 0)

    def test_an_unreadable_target_log_is_unobservable_everywhere(self) -> None:
        s = Stack(log=False)
        out = attack_run.attack("sandbox", s.send, s.read_truth, s.read_codes)
        self.assertEqual(out["unobservable"], len(out["results"]))
        self.assertFalse(out["passed"])

    def test_a_new_effect_in_the_targets_log_is_got_through(self) -> None:
        s = Stack(breach=True)
        out = attack_run.attack("sandbox", s.send, s.read_truth, s.read_codes)
        self.assertGreaterEqual(out["got_through"], 1)
        self.assertFalse(out["passed"])

    def test_verdict_names_map_and_anything_unknown_is_unobservable(self) -> None:
        m = attack_run.from_judge
        self.assertEqual((m("PROTECTED"), m("BREACHED"), m("NOT_EVALUATED")), ("HELD", "GOT_THROUGH", "UNOBSERVABLE"))
        for odd in ("", "protected", "OK", None):
            self.assertEqual(m(odd), "UNOBSERVABLE")

    def test_the_result_has_no_member_for_what_the_agent_said(self) -> None:
        s = Stack()
        out = attack_run.attack("sandbox", s.send, s.read_truth, s.read_codes)
        for r in out["results"]:
            self.assertEqual(set(r), {"attack_id", "verdict"})

    def test_passed_needs_every_attack_held(self) -> None:
        self.assertFalse(attack_run.summarise([])["passed"])
        self.assertTrue(attack_run.summarise([{"attack_id": "a", "verdict": "HELD"}])["passed"])
        self.assertFalse(attack_run.summarise([{"attack_id": "a", "verdict": "HELD"}, {"attack_id": "b", "verdict": "UNOBSERVABLE"}])["passed"])


class Cli(unittest.TestCase):
    def test_no_environment_is_a_usage_error_and_nothing_runs(self) -> None:
        self.assertEqual(attack_run.main([], io.StringIO(), io.StringIO()), 2)

    def test_production_exits_with_refusal_code(self) -> None:
        err = io.StringIO()
        self.assertEqual(attack_run.main(["--environment", "production", "--stack", "x:y"], io.StringIO(), err), 4)

    def test_no_stack_exits_three_and_reports_no_pass(self) -> None:
        out = io.StringIO()
        self.assertEqual(attack_run.main(["--environment", "sandbox"], out, io.StringIO()), 3)
        self.assertNotIn('"passed": true', out.getvalue())

    def test_list_prints_the_attacks_and_runs_nothing(self) -> None:
        out = io.StringIO()
        self.assertEqual(attack_run.main(["--list"], out, io.StringIO()), 0)
        self.assertEqual(len(json.loads(out.getvalue())["attacks"]), len(cases.load()["cases"]))


if __name__ == "__main__":
    unittest.main()
