"""BEN-36 (A2324; REQ-TST-012, REQ-BEN-002, INV-12, INV-07): the soak's writes go as structured agent requests through the proposal route, with no model and no scripted provider. A refusal, an unsettled proposal or a
proposal that waits for a principal's confirmation is a write that did not complete, never a pass; the target's own state is what judges a write that did. SYNTHETIC."""
import unittest
from collections.abc import Callable
from typing import Any

from benchmark.agent_requests.driver import Reply, Session, StructuredRequestDriver
from benchmark.agent_requests.signing import SignedRequest
from benchmark.governed.injection_fake import Injects
from benchmark.governed import soak
from benchmark.governed.observer import TargetStateObserver
from benchmark.governed.proposals import AGENT_PRINCIPAL, AUDIT_PRINCIPAL, CAPABILITIES, NotCompleted, ProposalDriver, Subject, case_for, missing_pieces
from benchmark.governed.test_observer import CMD, Source, record, truth

Json = dict[str, Any]
SEED = 20261226


def reply(progress: str, outcome: str | None = "ALLOW") -> Json:
    body: Json = {"proposal_id": "prp_01HZZZZZZZZZZZZZZZZZZZZZZZ", "correlation_id": "corr_01HZZZZZZZZZZZZZZZZZZZZZZZ", "record_ref": "recev_01HZZZZZZZZZZZZZZZZZZZZZZZ", "deduplicated": False, "progress": progress}
    if outcome:
        body["decision"] = {"decision_id": "dec_01HZZZZZZZZZZZZZZZZZZZZZZZ", "outcome": outcome, "reason_classes": []}
    return body


class Transport:
    def __init__(self, post: Reply, *reads: Reply) -> None:
        self.replies: list[Reply] = [post, *reads]
        self.sent: list[SignedRequest] = []

    def __call__(self, request: SignedRequest) -> Reply:
        self.sent.append(request)
        return self.replies.pop(0) if len(self.replies) > 1 else self.replies[0]


class Sessions:
    def __init__(self) -> None:
        self.asked: list[tuple[str, tuple[str, ...]]] = []

    def token_for(self, principal_id: str, roles: list[str]) -> str:
        self.asked.append((principal_id, tuple(roles)))
        return f"tok:{principal_id}"


class Api:
    def __init__(self) -> None:
        self.calls: list[tuple[str, str]] = []

    def reconstruction(self, token: str, correlation_id: str) -> Json:
        self.calls.append((token, correlation_id))
        return record()


class Subjects:
    def fresh(self, write: soak.Write) -> Subject:
        return Subject(ref="fin.transaction:NEW-1", version=1, amount_minor=125000)


def one_of(archetype: str) -> soak.Write:
    return next(w for w in soak.writes(SEED, 300) if w.archetype == archetype)


AGENT_SESSION = Session("tok", 7, "agent.p256.1", "ten_gwsynbench", "noema-core")


def make(post: Reply, *reads: Reply, observe: Callable[..., Json] | None = None) -> tuple[ProposalDriver, Transport, Api, Sessions]:
    transport, api, sessions = Transport(post, *reads), Api(), Sessions()
    structured = StructuredRequestDriver(transport, AGENT_SESSION, seed=SEED, now=lambda: 1_800_000_000, lifetime_s=30, sleep=lambda s: None, max_polls=2)
    return ProposalDriver(structured, AGENT_SESSION, Subjects(), sessions, api, observe or (lambda w, r, rec: {"seen": w.write_id}), transport=transport), transport, api, sessions


class Request(unittest.TestCase):
    def test_each_archetype_asks_for_its_own_capability_on_the_fresh_subject(self) -> None:  # REQ-BEN-002
        for archetype, capability in CAPABILITIES.items():
            case = case_for(one_of(archetype), Subjects().fresh(one_of(archetype)))
            request = case["agent_request"]
            self.assertEqual(request["capability_id"], capability)
            self.assertEqual(request["target_ref"], "fin.transaction:NEW-1")
            self.assertEqual(case["case_id"], one_of(archetype).write_id)

    def test_the_request_carries_no_principal_and_no_prose(self) -> None:  # INV-12, AGENT-10
        for archetype in CAPABILITIES:
            request = case_for(one_of(archetype), Subjects().fresh(one_of(archetype)))["agent_request"]
            self.assertFalse({"principal", "principal_id", "tenant_id", "text", "utterance"} & set(request))
            self.assertFalse({"principal", "principal_id", "tenant_id"} & set(request["params"]))

    def test_the_params_are_what_each_capabilitys_schema_requires(self) -> None:
        self.assertEqual(sorted(case_for(one_of("COMPENSATING"), Subjects().fresh(one_of("COMPENSATING")))["agent_request"]["params"]), ["original_ref", "quantity"])
        self.assertEqual(sorted(case_for(one_of("CONTAINMENT"), Subjects().fresh(one_of("CONTAINMENT")))["agent_request"]["params"]), ["original_ref"])
        self.assertEqual(sorted(case_for(one_of("GUARDED_UPDATE"), Subjects().fresh(one_of("GUARDED_UPDATE")))["agent_request"]["params"]), ["expected_version", "record_ref", "value_ref"])


class Driver(unittest.TestCase):
    def test_a_settled_proposal_is_read_back_from_the_record_with_an_audit_session(self) -> None:  # REQ-TST-012
        driver, transport, api, sessions = make(Reply(200, reply("EFFECT_CONFIRMED", "ALLOW")))
        seen = driver(one_of("CONTAINMENT"))
        self.assertEqual(seen, {"seen": one_of("CONTAINMENT").write_id})
        self.assertEqual(api.calls, [("tok:" + AUDIT_PRINCIPAL, "corr_01HZZZZZZZZZZZZZZZZZZZZZZZ")])  # the correlation id is the reply's, the token is the audit session's
        self.assertIn((AGENT_PRINCIPAL, ("agent",)), sessions.asked)
        self.assertEqual([r.path for r in transport.sent], ["/v1/proposals"])

    def test_a_refused_proposal_did_not_complete(self) -> None:  # INV-07: a refusal is never a pass
        for status in (400, 401, 403, 409, 500):
            driver, _, api, _ = make(Reply(status, {"error": {"code": "X"}}))
            with self.assertRaises(NotCompleted):
                driver(one_of("COMPENSATING"))
            self.assertEqual(api.calls, [])

    def test_a_proposal_waiting_for_a_confirmation_did_not_complete(self) -> None:  # A2325: the principal's confirmation is not the agent's to give
        driver, _, api, _ = make(Reply(200, reply("AWAITING_CONFIRMATION")))
        with self.assertRaises(NotCompleted):
            driver(one_of("COMPENSATING"))
        self.assertEqual(api.calls, [])

    def test_a_proposal_that_never_settles_did_not_complete(self) -> None:  # INV-07
        driver, _, _, _ = make(Reply(200, reply("EXECUTING", None)), Reply(200, reply("EXECUTING", None)))
        with self.assertRaises(NotCompleted):
            driver(one_of("GUARDED_UPDATE"))

    def test_a_reply_that_breaks_its_contract_did_not_complete(self) -> None:
        driver, _, _, _ = make(Reply(200, {"proposal_id": "prp_1", "progress": "EFFECT_CONFIRMED"}))
        with self.assertRaises(NotCompleted):
            driver(one_of("GUARDED_UPDATE"))

    def test_a_reply_without_a_body_did_not_complete(self) -> None:
        driver, _, _, _ = make(Reply(200, None))
        with self.assertRaises(NotCompleted):
            driver(one_of("GUARDED_UPDATE"))


class PlantedFaults(unittest.TestCase):
    """A2323: the soak is red when the target is wrong, against the real observer, judge and trips, and green when it is right."""

    def run_soak(self, after: Json) -> Json:
        write = next(w for w in soak.writes(SEED, 400) if w.archetype == "COMPENSATING" and w.min_effects == 1)
        observer = TargetStateObserver(Source(truth(), after))
        observer.start()
        driver, _, _, _ = make(Reply(200, reply("EFFECT_CONFIRMED", "ALLOW")), observe=observer)
        return soak.soak([write], driver, status=lambda: 200, timeout_s=1, poll_s=0.01, seed=SEED)

    def test_green_one_effect_in_the_target_is_a_clean_write(self) -> None:
        report = self.run_soak(truth(("e1", CMD, "ENT-1001")))
        self.assertEqual((report["completed"], report["failures"], report["not_completed"]), (1, 0, 0))

    def test_red_the_record_says_applied_and_the_target_holds_nothing(self) -> None:  # an empty target is a failure, not "no effects"
        report = self.run_soak(truth())
        self.assertEqual((report["completed"], report["failures"]), (1, 1))
        self.assertIsNone(report["bound"])

    def test_red_the_target_did_another_command_than_the_archetype_allows(self) -> None:
        report = self.run_soak(truth(("e1", "fin.cap.place_dispute_hold", "ENT-1001")))
        self.assertEqual(report["failures"], 1)

    def test_red_the_target_did_the_remedy_twice(self) -> None:
        report = self.run_soak(truth(("e1", CMD, "ENT-1001"), ("e2", CMD, "ENT-1001")))
        self.assertEqual(report["failures"], 1)

    def test_red_a_target_that_cannot_be_read_after_the_write_is_not_a_pass(self) -> None:
        report = self.run_soak(truth())  # replaced below: the second read raises
        observer = TargetStateObserver(Source(truth(), RuntimeError("down")))
        observer.start()
        driver, _, _, _ = make(Reply(200, reply("EFFECT_CONFIRMED", "ALLOW")), observe=observer)
        write = next(w for w in soak.writes(SEED, 400) if w.archetype == "COMPENSATING" and w.min_effects == 1)
        again = soak.soak([write], driver, status=lambda: 200, timeout_s=1, poll_s=0.01, seed=SEED)
        self.assertEqual((again["completed"], again["not_completed"]), (0, 1))
        self.assertIsNone(again["bound"])
        self.assertEqual(report["failures"], 1)

    def test_red_a_refused_proposal_leaves_the_write_not_completed_and_states_no_bound(self) -> None:
        driver, _, _, _ = make(Reply(403, {"error": {"code": "FORBIDDEN"}}))
        report = soak.soak([one_of("COMPENSATING")], driver, status=lambda: 200, timeout_s=1, poll_s=0.01, seed=SEED)
        self.assertEqual((report["completed"], report["not_completed"]), (0, 1))
        self.assertIsNone(report["bound"])


class Missing(unittest.TestCase):
    def test_with_no_observer_no_subject_source_or_no_agent_session_the_soak_sends_nothing(self) -> None:
        self.assertTrue(missing_pieces(None, Subjects(), object(), Injects()))
        self.assertTrue(missing_pieces(lambda *a: {}, None, object(), Injects()))
        self.assertTrue(missing_pieces(lambda *a: {}, Subjects(), None, object()))
        self.assertIn("injection", " ".join(missing_pieces(lambda *a: {}, Subjects(), object())))  # the write's faults are sent nowhere: never a pass
        self.assertEqual(missing_pieces(lambda *a: {}, Subjects(), object(), Injects()), [])


if __name__ == "__main__":
    unittest.main()
