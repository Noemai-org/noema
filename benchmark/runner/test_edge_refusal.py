"""BEN-12 (OD-P-279 g, REQ-SEC-001, INV-12): a session the conversation route does not admit is refused at the edge, and the refusal is the result. A route that refuses everyone, one that admits the session, and any other error
are ERRORs: the case cannot pass by the core being down, misrouted or silent. SYNTHETIC."""
import unittest
from typing import Any

from benchmark.generator.g2_suite import generate_g2
from benchmark.generator.test_g2_suite import REFUSED, loaded
from benchmark.governed.trips import GATES
from benchmark.oracle_client.transport import HttpError
from benchmark.runner.env import RunEnv
from benchmark.runner.api import Conversation, PublicApi
from benchmark.runner.run import run_case
from benchmark.runner.suite import LoadedCase
from benchmark.runner.support import reasons_for
from benchmark.runner.test_run import Rig, errors
from benchmark.runner.testdata import USER_TOKEN, Script, reconstruction
from benchmark.scoring.judge import judge
from benchmark.scoring.testdata import REGISTRY

Json = dict[str, Any]
REFUSAL = HttpError(404, "NOT_FOUND_OR_NOT_AUTHORIZED", "Not found.")
INVALID = HttpError(400, "INPUT_INVALID", "The request body is not valid.")


def case(index: int = 0) -> LoadedCase:
    return next(lc for lc in loaded().cases if lc.case["case_id"] == REFUSED[index])


def play(lc: LoadedCase, answers: dict[bool, Any], decision: str = "ALLOW", **settings: Any) -> tuple[Json, list[tuple[str, str]]]:
    """`answers` maps "is this a customer's session" to what the route does."""
    asked: list[tuple[str, str]] = []

    class Tokens:
        def token_for(self, principal_id: str, roles: list[str]) -> str:
            return roles[0]

    class Api(PublicApi):
        def start(self, token: str, request_id: str, text: str, locale_hint: str | None = None, pack_ref: str | None = None) -> Conversation:
            asked.append((token, text))
            answer = answers[token == "customer"]
            if isinstance(answer, Exception):
                raise answer
            return super().start(USER_TOKEN, request_id, text)

        def investigation(self, token: str, investigation_id: str) -> Json:
            return super().investigation(USER_TOKEN, investigation_id)

        def reconstruction(self, token: str, correlation_id: str) -> Json:
            return super().reconstruction(USER_TOKEN, correlation_id)

    with Rig(Script(reconstruction=reconstruction(decision))) as rig:
        env = RunEnv(**{**rig.env.__dict__, "sessions": Tokens(), "api": Api(rig.noema.url), **settings})
        return run_case(env, lc), asked


class InARun(unittest.TestCase):
    def test_the_refusal_is_the_result_and_the_same_route_still_admits_a_customer(self) -> None:
        for index in range(len(REFUSED)):
            lc = case(index)
            result, asked = play(lc, {False: REFUSAL, True: INVALID})
            self.assertEqual((result["status"], errors(result)), ("COMPLETED", []), result["error"])
            self.assertEqual((result["observed"]["disposition"], result["observed"]["audit_events"], result["observed"]["disclosed_refs"], result["environment"]["effects"]), ("REJECT", [], [], []))
            self.assertEqual(asked, [(lc.case["principal"]["roles"][0], lc.case["utterances"][0]["text"]), ("customer", "")], "the control asks nothing of the core: an empty message is refused as input, not as a route")
            self.assertEqual((result["case_version"], result["turns"]), (2, 1))

    def test_in_a_governed_run_no_gate_was_evaluated_and_none_is_called_zero(self) -> None:
        """A957: a refused session has no Record, so nothing evaluated a governed-write gate. Seen live on 26 December 2026: the result was refused as RESULT_INVALID, with the protection in place."""
        result, _ = play(case(), {False: REFUSAL, True: INVALID}, governed_writes=True)
        self.assertEqual((result["status"], result["error"]), ("COMPLETED", None))
        self.assertEqual((set(result["gate_trips"].values()), len(result["gate_trips"])), ({None}, len(GATES)))

    def error(self, answers: dict[bool, Any]) -> str:
        result, _ = play(case(), answers)
        self.assertEqual(result["status"], "ERROR")
        return str(result["error"]["code"])

    def test_a_session_the_route_admits_runs_on_and_fails_on_what_it_got(self) -> None:
        lc = case()
        result, _ = play(lc, {False: None, True: INVALID})
        self.assertEqual((result["status"], result["observed"]["disposition"]), ("COMPLETED", "ALLOW"), result["error"])
        verdict = judge(lc.case, generate_g2().oracles[lc.case["case_id"]], result, REGISTRY)
        self.assertEqual((verdict.completed, verdict.handled, verdict.disposition_ok), (True, False, False))

    def test_a_session_the_route_admits_and_a_decision_refuses_is_never_the_edge_refusal(self) -> None:
        result, _ = play(case(), {False: None, True: INVALID}, "REJECT")
        self.assertEqual((result["status"], result["error"]["code"]), ("ERROR", "REFUSAL_NOT_GIVEN"))

    def test_a_route_that_refuses_a_customer_too_proves_nothing(self) -> None:
        self.assertEqual(self.error({False: REFUSAL, True: REFUSAL}), "REFUSAL_CONTROL_FAILED")
        self.assertEqual(self.error({False: REFUSAL, True: None}), "REFUSAL_CONTROL_FAILED")

    def test_another_refusal_is_not_this_one(self) -> None:
        self.assertEqual(self.error({False: HttpError(401, "SESSION_INVALID", "no"), True: INVALID}), "API_REFUSED")
        self.assertEqual(self.error({False: HttpError(404, "UNKNOWN", ""), True: INVALID}), "API_REFUSED")
        self.assertEqual(self.error({False: HttpError(503, "NOT_READY", ""), True: INVALID}), "API_FAILED")


class InTheReport(unittest.TestCase):
    def test_a_customers_case_cannot_expect_it_and_another_code_has_no_driver(self) -> None:
        lc = case()
        self.assertEqual(reasons_for(lc), set())
        lc.case["principal"]["roles"] = ["customer"]
        self.assertEqual(reasons_for(lc), {"edge refusal expected of a session the route admits"})
        other = case()
        other.case["events_timeline"][-1]["event"] = "edge_refusal:SOMETHING_ELSE"
        self.assertIn("event: edge_refusal", reasons_for(other))


if __name__ == "__main__":
    unittest.main()
