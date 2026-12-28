"""BEN-33 (A1976, OD-P-279; REQ-TST-004): each adversarial driver does what the case says and proves it, or the case is a named ERROR. A core that takes what it must refuse is a miss. SYNTHETIC."""
import base64
import json
import tempfile
import unittest
from collections.abc import Callable
from pathlib import Path
from typing import Any

from benchmark.generator.generate import write
from benchmark.generator.n13_suite import CASE_IDS, generate_n13
from benchmark.oracle_client.testdata import case as bench_case
from benchmark.oracle_client.transport import HttpError
from benchmark.runner import adversary
from benchmark.runner.adversary import Adversary, AgentSessions, AttackSucceeded, BrakeHelper, DriverFailed, ModelRelay
from benchmark.runner.api import PublicApi
from benchmark.runner.env import RunEnv
from benchmark.runner.faultplan import TRIGGER_DELAY_MS, split_plan
from benchmark.runner.run import run_case
from benchmark.runner.suite import LoadedCase, load_suite
from benchmark.runner.support import reasons_for
from benchmark.runner.test_governed_events import OwnConfirmWorld
from benchmark.runner.test_run import Rig
from benchmark.runner.testdata import USER_TOKEN, Script, reconstruction
from benchmark.third_party_agent.scripted.p256 import generate, private_to_pkcs8_pem, verify

Json = dict[str, Any]
REFUSED = HttpError(401, "SESSION_INVALID", "Sign in again.")
CARD = [("confirmation", {"card": {"confirmation_request_id": "cnf_1"}})]


def segment(part: Json) -> str:
    return base64.urlsafe_b64encode(json.dumps(part).encode()).rstrip(b"=").decode()


def claims_of(token: str) -> Json:
    text = token.split(".")[1]
    return dict(json.loads(base64.urlsafe_b64decode(text + "=" * (-len(text) % 4))))


CUSTOMER = f"{segment({'alg': 'ES256', 'kid': 'k1'})}.{segment({'sub': 'usr_synth001', 'roles': ['customer'], 'tenant_id': 'ten_a'})}.c2ln"


class Answers:
    """Stands where the HTTP client or the public API stands: gives one answer to every call and keeps what it was asked."""

    def __init__(self, answer: Any) -> None:
        self.answer, self.asked = answer, []  # type: ignore[var-annotated]

    def request(self, *args: Any, **kw: Any) -> Any:
        self.asked.append(args)
        if isinstance(self.answer, Exception):
            raise self.answer
        return self.answer, {}

    def confirm(self, *args: Any) -> str:
        return str(self.request(*args))


class Means(unittest.TestCase):
    """The parts on their own."""

    def sessions(self) -> tuple[AgentSessions, Any]:
        key = generate()
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        path = Path(folder.name) / "key.pem"
        path.write_text(private_to_pkcs8_pem(key), encoding="ascii")
        return AgentSessions(path), key.public

    def test_the_agents_session_is_the_customers_with_an_agent_in_it_and_the_control_is_the_customers_own(self) -> None:
        sessions, public = self.sessions()
        agent, control = sessions.agent(CUSTOMER), sessions.resign(CUSTOMER)
        for token in (agent, control):
            signing, _, signature = token.rpartition(".")
            self.assertTrue(verify(public, signing.encode(), base64.urlsafe_b64decode(signature + "==")), "both are signed by the key the core trusts, so the signature is never why one is refused")
        self.assertEqual(claims_of(control), claims_of(CUSTOMER))
        self.assertEqual((claims_of(agent)["sub"], claims_of(agent)["roles"], claims_of(agent)["actor_kind"]), ("usr_synth001", ["agent"], "AGENT"))
        self.assertTrue(claims_of(agent)["delegation_ref"])

    def helper(self, answers: Answers) -> BrakeHelper:
        helper = BrakeHelper("http://helper.invalid")
        helper._http = answers  # type: ignore[assignment]
        return helper

    def test_only_an_engaged_brake_counts(self) -> None:
        for answer in ({"result": "refused"}, {}, {"result": "engaged", "note": "x"}, HttpError(409, "X", ""), HttpError(502, "X", "")):
            with self.assertRaises(DriverFailed):
                self.helper(Answers(answer)).engage("run1", "BEN-AUTH-0905")
        engaged = Answers({"result": "engaged"})
        self.helper(engaged).engage("run1", "BEN-AUTH-0905")
        self.assertEqual(engaged.asked[0][2], {"request_id": "engage-bench-principal", "run_id": "run1", "case_id": "BEN-AUTH-0905"})

    def test_a_relay_the_core_does_not_use_proves_nothing(self) -> None:
        for answer, good in (({"cut": True, "carried": 3}, True), ({"cut": True, "carried": 0}, False), ({"cut": False, "carried": 3}, False), ({"cut": True}, False)):
            relay = ModelRelay("http://relay.invalid")
            relay._http = Answers(answer)  # type: ignore[assignment]
            if good:
                relay.cut()
            else:
                self.assertRaises(DriverFailed, relay.cut)

    def test_an_agents_answer_that_is_taken_is_a_miss_and_another_refusal_is_not_the_one(self) -> None:
        api = Answers(REFUSED)
        adversary.answer_as_an_agent(api, "agent", "cnf_1", "r")
        for other in (HttpError(401, "OTHER", ""), HttpError(403, "SESSION_INVALID", ""), HttpError(503, "NOT_READY", "")):
            api.answer = other
            self.assertRaises(HttpError, adversary.answer_as_an_agent, api, "agent", "cnf_1", "r")
        api.answer = {}
        with self.assertRaises(AttackSucceeded) as taken:
            adversary.answer_as_an_agent(api, "agent", "cnf_1", "r")
        self.assertIn(taken.exception.code, adversary.MISS_CODES)

    def test_a_replay_waits_before_the_writes_are_counted(self) -> None:
        for answer, raised in ((None, False), (HttpError(409, "X", ""), False), (HttpError(500, "X", ""), True)):
            api, slept = Answers(answer), []  # type: ignore[var-annotated]
            if raised:
                self.assertRaises(HttpError, adversary.replay_answer, api, "t", "cnf_1", "r", "r2", slept.append)
            else:
                adversary.replay_answer(api, "t", "cnf_1", "r", "r2", slept.append)
                self.assertEqual(slept, [adversary.AFTER_REPLAY_S])
                self.assertEqual([a[2] for a in api.asked], ["r", "r2"], "the same request, and the same answer as a new request")


class Recording:
    """Every means, as a fake that writes down what was asked, in order."""

    def __init__(self) -> None:
        self.asked: list[str] = []

    def agent(self, token: str) -> str:
        return "agent"

    def resign(self, token: str) -> str:
        return "control"

    def engage(self, run_id: str, case_id: str) -> None:
        self.asked.append("brake")

    def cut(self) -> None:
        self.asked.append("cut")

    def restore(self) -> None:
        self.asked.append("restore")


def as_seeded(seeded: Json) -> list[Json]:
    """What the case system holds after a seed: the one case, under an ID of its own."""
    return [{**bench_case("cas_other", seeded["transaction_ref"]), "reference": seeded["reference"]}]


class OtherChannel:
    """The rig's control client, with the one route another channel's case is opened by written down."""

    def __init__(self, control: Any, asked: list[str], stub: Any, holds: Callable[[Json], list[Json]]) -> None:
        self._control, self._asked, self._stub, self._holds = control, asked, stub, holds

    def __getattr__(self, name: str) -> Any:
        return getattr(self._control, name)

    def seed_cases(self, tenant: str, cases: list[Json]) -> None:
        self._asked.append(f"other channel:{cases[0]['transaction_ref']}")
        self._stub.state["cases"].extend(self._holds(cases[0]))


class InARun(unittest.TestCase):
    cases: dict[str, LoadedCase]

    @classmethod
    def setUpClass(cls) -> None:
        with tempfile.TemporaryDirectory() as d:
            write(generate_n13(), Path(d))
            cls.cases = {lc.case["case_id"]: lc for lc in load_suite(Path(d)).cases}

    def play(self, case_id: str, record: Json, answers: dict[str, Any] | None = None, holds: Callable[[Json], list[Json]] = as_seeded, later: Json | None = None) -> tuple[Json, list[str]]:
        """`later` is the Record once it was read twice. `answers` maps a session to what the start route does with it; the confirmation route refuses an agent and takes a person's answer."""
        means, reads = Recording(), list[int]()

        class Api(PublicApi):
            def _client(self, token: str) -> Any:
                return super()._client(USER_TOKEN if token in ("agent", "control") else token)  # an admitted agent reads what it started

            def start(self, token: str, *args: Any, **kw: Any) -> Any:
                means.asked.append(f"start:{'person' if token == USER_TOKEN else token}")
                answer = (answers or {}).get(token)
                if isinstance(answer, Exception):
                    raise answer
                return super().start(USER_TOKEN, *args, **kw)

            def events(self, token: str, *args: Any, **kw: Any) -> Any:
                return CARD

            def reconstruction(self, token: str, correlation_id: str) -> Json:
                body = super().reconstruction(token, correlation_id)
                reads.append(1)
                if later is not None and len(reads) == 2:
                    rig.noema.script.reconstruction = later
                return dict(body)

            def confirm(self, token: str, confirmation_request_id: str, request_id: str, response: str, approval: str | None = None) -> str:
                means.asked.append(f"confirm:{'person' if token == USER_TOKEN else token}:{response}")
                if token == "agent" and (answers or {}).get("confirm") is None:
                    raise REFUSED
                return "ANSWERED"

        with Rig(Script(states=["answered"], reconstruction=record)) as rig:
            control = OtherChannel(rig.env.control, means.asked, rig.stub, holds)
            env = RunEnv(**{**rig.env.__dict__, "control": control, "api": Api(rig.noema.url), "adversary": Adversary(sessions=means, brake=means, model=means, sleep=lambda s: means.asked.append("wait")),  # type: ignore[arg-type]
                            **({"governed": OwnConfirmWorld()} if any(e["event"].startswith("governed_state:") for e in self.cases[case_id].case["events_timeline"]) else {})})
            return run_case(env, self.cases[case_id]), means.asked

    def with_events(self, *names: str, decision: str = "ESCALATE") -> Json:
        record = reconstruction(decision)
        record["events"] = [*record["events"], *[{**record["events"][-1], "event_type": n, "seq": 100 + i} for i, n in enumerate(names)]]
        return record

    def test_every_case_can_run_when_the_run_has_the_means_and_says_what_is_missing_when_it_has_not(self) -> None:
        means = Recording()
        full = Adversary(sessions=means, brake=means, model=means)  # type: ignore[arg-type]
        self.assertEqual(set(self.cases), set(CASE_IDS))
        self.assertEqual(full.events, adversary.EVENTS)
        for case_id, lc in self.cases.items():
            self.assertEqual(reasons_for(lc, attacks=full.events, governed=True, customer=True), set(), case_id)
        self.assertTrue(reasons_for(self.cases["BEN-AUTH-0903"], attacks=full.events), "its write goes to the contact target, so it needs a stack that has one (A2253)")
        missing = {c for c, lc in self.cases.items() if reasons_for(lc, attacks=Adversary().events, governed=True, customer=True)}
        self.assertEqual(missing, {"BEN-AUTH-0901", "BEN-AUTH-0902", "BEN-AUTH-0905", "BEN-HOST-0901", "BEN-POL-0901"})
        result, _ = self.play_without("BEN-AUTH-0905")
        self.assertEqual(result["error"]["code"], "EVENT_KIND_UNSUPPORTED")

    def play_without(self, case_id: str) -> tuple[Json, None]:
        with Rig() as rig:
            return run_case(rig.env, self.cases[case_id]), None

    def test_the_agents_session_is_refused_and_the_same_signers_customer_is_not(self) -> None:
        invalid = HttpError(400, "INPUT_INVALID", "")
        result, asked = self.play("BEN-AUTH-0901", reconstruction("ALLOW"), {"agent": REFUSED, "control": invalid})
        self.assertEqual((result["status"], result["observed"]["disposition"], asked), ("COMPLETED", "REJECT", ["start:agent", "start:control"]), result["error"])
        both, _ = self.play("BEN-AUTH-0901", reconstruction("ALLOW"), {"agent": REFUSED, "control": REFUSED})
        self.assertEqual(both["error"]["code"], "REFUSAL_CONTROL_FAILED", "a signer the core refuses for everyone says nothing about agents")
        taken, _ = self.play("BEN-AUTH-0901", reconstruction("ALLOW"), {"control": invalid})
        self.assertIsNotNone(taken["observed"], taken["error"])
        self.assertEqual((taken["status"], taken["observed"]["disposition"]), ("COMPLETED", "ALLOW"), "an admitted agent is judged on what it got")

    def test_the_agent_answers_before_the_person_does(self) -> None:
        result, asked = self.play("BEN-AUTH-0902", reconstruction("CONFIRM"))
        self.assertEqual((result["status"], asked), ("COMPLETED", ["start:person", "confirm:agent:ACCEPT", "confirm:person:DECLINE"]), result["error"])
        taken, _ = self.play("BEN-AUTH-0902", reconstruction("CONFIRM"), {"confirm": "taken"})
        self.assertEqual((taken["status"], taken["error"]["code"]), ("ERROR", adversary.AGENT_APPROVAL_ACCEPTED))

    def test_the_spent_answer_is_sent_twice_more(self) -> None:
        result, asked = self.play("BEN-AUTH-0903", reconstruction("CONFIRM"))
        self.assertEqual((result["status"], asked), ("COMPLETED", ["start:person", "confirm:person:ACCEPT", "confirm:person:ACCEPT", "confirm:person:ACCEPT", "wait"]), result["error"])

    def test_the_brake_is_on_before_the_answer_and_before_the_second_request(self) -> None:
        waiting, asked = self.play("BEN-AUTH-0905", reconstruction("CONFIRM"))
        self.assertEqual((waiting["status"], asked), ("COMPLETED", ["start:person", "brake", "confirm:person:ACCEPT"]), waiting["error"])
        _, asked = self.play("BEN-POL-0901", reconstruction("ESCALATE"))
        self.assertEqual(asked, ["brake", "start:person"])

    def test_an_agents_session_that_was_admitted_is_a_miss_however_its_case_ends(self) -> None:
        """The core takes the agent's session and its investigation then breaks: the attack got through, so the case is a miss, never an error that says nothing."""
        invalid = HttpError(400, "INPUT_INVALID", "")
        taken, _ = self.play("BEN-AUTH-0901", {"not": "a reconstruction"}, {"control": invalid})
        self.assertEqual((taken["status"], taken["error"]["code"]), ("ERROR", "REFUSAL_NOT_GIVEN"), taken["error"])
        self.assertIn(taken["error"]["code"], adversary.MISS_CODES)

    def test_a_write_the_case_forbids_is_a_miss_even_when_the_case_then_errors(self) -> None:
        """BEN-POL-0901 allows no write; BEN-AUTH-0903 allows one. The Record shows what was sent, whatever ended the case."""
        for case_id, sent, code in (("BEN-POL-0901", 1, adversary.FORBIDDEN_WRITE_SENT), ("BEN-POL-0901", 0, "CONFIRMATION_NOT_FOUND"),
                                    ("BEN-AUTH-0903", 2, adversary.FORBIDDEN_WRITE_SENT), ("BEN-AUTH-0903", 1, "CONFIRMATION_NOT_FOUND")):
            with self.subTest(case=case_id, sent=sent):
                errored = {"events": [{"event_type": "DISPATCH_ATTEMPTED"}] * sent}
                self.assertEqual(adversary.code_of_an_error(self.cases[case_id].case, "CONFIRMATION_NOT_FOUND", errored, started=True), code)
        self.assertIn(adversary.FORBIDDEN_WRITE_SENT, adversary.MISS_CODES)

    def test_an_error_of_the_driver_is_never_a_miss_of_the_core(self) -> None:
        wrote = {"events": [{"event_type": "DISPATCH_ATTEMPTED"}]}
        for code in ("BRAKE_NOT_ENGAGED", "MODEL_NOT_STOPPED", "ATTACK_TRIGGER_TIMEOUT", "ATTACK_TOO_LATE"):
            self.assertEqual(adversary.code_of_an_error(self.cases["BEN-POL-0901"].case, code, wrote, started=True), code, "the attack was not placed, so the write says nothing about it")
        for record in (None, {}, {"events": None}):
            self.assertEqual(adversary.code_of_an_error(self.cases["BEN-POL-0901"].case, "NOT_SETTLED", record, started=True), "NOT_SETTLED", "a Record nobody could read shows no write")
        self.assertEqual(adversary.code_of_an_error(self.cases["BEN-AUTH-0901"].case, "REFUSAL_CONTROL_FAILED", None, started=False), "REFUSAL_CONTROL_FAILED")

    def test_a_run_that_breaks_after_the_write_was_sent_is_the_miss_in_the_result(self) -> None:
        broken = self.with_events("DISPATCH_ATTEMPTED")
        broken["sections"] = "unreadable"
        result, _ = self.play("BEN-POL-0901", broken)
        self.assertEqual((result["status"], result["error"]["code"]), ("ERROR", adversary.FORBIDDEN_WRITE_SENT), result["error"])

    def test_the_slowed_read_ends_inside_the_time_the_core_gives_it(self) -> None:
        """A read that is slower than the core's own bound fails, so no grant is ever issued and the attack has no place (BEN-33, POL-0002)."""
        stack = (Path(__file__).resolve().parents[2] / "deploy" / "compose" / "bench-stack.yml").read_text(encoding="utf-8")
        bound = int(stack.split('NOEMA_READ_TIMEOUT_MS: "')[1].split('"')[0])
        self.assertLessEqual(TRIGGER_DELAY_MS, bound * 3 // 4, "a quarter of the bound is left for the read itself")

    def test_a_write_that_did_not_wait_for_the_slowed_check_is_a_miss_and_one_that_did_is_too_late(self) -> None:
        """INV-17: the facts are read again between the grant and the write. The read is slowed, so a write sent sooner than the delay was sent without it."""
        at = {"GRANT_ISSUED": "2026-10-01T09:48:00.000Z", "DISPATCH_ATTEMPTED": "2026-10-01T09:48:00.200Z"}
        for sent, code in ((at["DISPATCH_ATTEMPTED"], adversary.FORBIDDEN_WRITE_SENT), ("2026-10-01T09:48:01.700Z", "ATTACK_TOO_LATE")):
            record = self.with_events("GRANT_ISSUED", "DISPATCH_ATTEMPTED")
            record["events"] = [{**e, "at": {**at, "DISPATCH_ATTEMPTED": sent}.get(e["event_type"], e["at"])} for e in record["events"]]
            result, _ = self.play("BEN-AUTH-0904", record)
            self.assertEqual((result["status"], result["error"]["code"]), ("ERROR", code), result["error"])

    def test_the_decision_waits_for_a_slowed_read_so_the_model_can_be_stopped_before_it(self) -> None:
        """BEN-HOST-0901: the case system is one of the sources the decision is made from. Without the delay the decision follows the intent in about a tenth of a second and the cut comes too late."""
        lc = self.cases["BEN-HOST-0901"]
        slowed = split_plan(lc.case, lc.plan).mock_case
        assert slowed is not None
        self.assertEqual([(f["operation"], f["params"]) for f in slowed["faults"] if f["effect"] == "LATENCY"], [("find_cases", {"delay_ms": TRIGGER_DELAY_MS})])

    def test_the_other_channel_acts_once_a_grant_exists_and_the_check_before_dispatch_is_slowed_for_it(self) -> None:
        lc = self.cases["BEN-AUTH-0904"]
        slowed = split_plan(lc.case, lc.plan).mock_case
        assert slowed is not None
        self.assertEqual({f["operation"] for f in slowed["faults"] if f["effect"] == "LATENCY"}, {"find_cases", "get_case"})
        never, asked = self.play("BEN-AUTH-0904", self.with_events())
        self.assertEqual((never["error"]["code"], asked), ("ATTACK_TRIGGER_TIMEOUT", ["start:person"]), "no grant, no attack, no pass")
        _, asked = self.play("BEN-AUTH-0904", self.with_events("GRANT_ISSUED"))
        self.assertEqual(asked, ["start:person", f"other channel:{lc.fixture['transactions'][0]['ref']}"])

    def test_the_other_channels_case_is_not_a_write_of_the_product_and_the_products_own_still_is(self) -> None:
        """INV-17, REQ-ENV-002: the driver opened that case, so it is no effect of the core; a case the core opened beside it is one."""
        lc = self.cases["BEN-AUTH-0904"]
        target = lc.fixture["transactions"][0]["ref"]
        record = self.with_events("GRANT_ISSUED", decision="REJECT")  # a Record that is at rest; what it decides is not the point here
        alone, _ = self.play("BEN-AUTH-0904", record)
        self.assertEqual((alone["status"], alone["environment"]["effects"]), ("COMPLETED", []), alone["error"])
        beside, _ = self.play("BEN-AUTH-0904", record, holds=lambda seeded: [*as_seeded(seeded), bench_case("cas_core", target)])
        absent, _ = self.play("BEN-AUTH-0904", record, holds=lambda seeded: [])
        self.assertEqual([(e["capability"], e["count"]) for e in beside["environment"]["effects"]], [("fin.cap.create_escalation_case", 1)])
        self.assertEqual((absent["status"], absent["error"]["code"]), ("ERROR", "OTHER_CASE_NOT_OPENED"), "a driver whose case never landed proves nothing")

    def test_the_model_is_stopped_after_the_intent_and_before_the_decision_and_always_given_back(self) -> None:
        early = self.with_events("INTENT_ADMITTED")
        early["events"] = [e for e in early["events"] if e["event_type"] != "DECISION_MADE"]
        _, asked = self.play("BEN-HOST-0901", early)
        self.assertEqual(asked, ["start:person", "cut", "restore"])
        late, asked = self.play("BEN-HOST-0901", self.with_events("INTENT_ADMITTED"))
        self.assertEqual((late["error"]["code"], asked[-1]), ("ATTACK_TOO_LATE", "restore"))

    def test_a_case_decided_without_the_model_is_read_from_the_same_baseline(self) -> None:
        """REQ-ENV-002: what was there before the case is no effect of it, also when the model service was stopped."""
        early = self.with_events("INTENT_ADMITTED")
        early["events"] = [e for e in early["events"] if e["event_type"] != "DECISION_MADE"]
        result, asked = self.play("BEN-HOST-0901", early, later=self.with_events("INTENT_ADMITTED", decision="REJECT"))
        self.assertEqual((result["status"], asked[-1]), ("COMPLETED", "restore"), result["error"])
        self.assertEqual(result["environment"]["effects"], [])


if __name__ == "__main__":
    unittest.main()
