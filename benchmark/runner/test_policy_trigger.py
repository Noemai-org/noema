"""BEN-03, A796: the policy trigger. A case whose timeline says `policy_publish_after_grant:<document id>` needs the document published between the grant and the spend, inside the Execution Controller's own read of the ledger's
entry before the write. Nothing in this build delays that read (the target holds an apply, which is later), so the case is a named ERROR and the core is not called. The runner's own half stays: it polls the case's
reconstruction until the Record shows GRANT_ISSUED, and asks the helper to publish. The runner holds no credential (the port, A791). If the grant never appears, or the helper does not publish, the case is an ERROR,
never a pass. SYNTHETIC."""
import unittest
from pathlib import Path
from typing import Any

from benchmark.runner.drivers import driven
from benchmark.runner.env import RunEnv
from benchmark.runner.policy import Publication
from benchmark.runner.progress import Progress
from benchmark.runner.faultplan import split_plan
from benchmark.runner.run import CaseError, _publish_after_grant, run_case
from benchmark.runner.support import reasons_for
from benchmark.runner.test_run import Rig, plain_case, suite, with_timeline
from benchmark.runner.test_suite import suite_dir
from benchmark.runner.testdata import Script, reconstruction
from benchmark.runner.trigger import TriggerTimeout, await_event

EVENT = "policy_publish_after_grant:fin.pol.v3.2"
Json = dict[str, Any]


RECORD = "corr_0PUBLISHED"


class Publisher:
    def __init__(self, fail: Exception | None = None, answer: str = "published") -> None:
        self.published: list[tuple[str, str]] = []
        self.fail, self.answer = fail, answer

    def publish(self, case_id: str, document_id: str) -> Publication:
        if self.fail is not None:
            raise self.fail
        self.published.append((case_id, document_id))
        return Publication(self.answer, RECORD)


class Order(Progress):
    """The order in which a run starts its cases."""

    def __init__(self) -> None:
        self.started: list[str] = []

    def start(self, case_id: str) -> None:
        self.started.append(case_id)

    def end(self, case_id: str, status: str) -> None:
        return


def of_the_publication(**changes: Any) -> Json:
    """The Record of a publication, in a conversation of its own, as the audit route serves it. SYNTHETIC."""
    body = reconstruction(events=["POLICY_PUBLISHED"])
    body["events"][0].update({"object_ref": "pol_fin_pol_3_2", "correlation_id": RECORD, "written_by": "admin", **changes})
    return {**body, "correlation_id": RECORD, "sections": [{**s, "items": []} for s in body["sections"]]}


def with_policy(env: RunEnv, publisher: Publisher | None, record: Json | None = None) -> RunEnv:
    """`record` is what the audit route serves for the publication's own conversation."""
    of_the_case = env.api.reconstruction

    def read(token: str, correlation_id: str) -> Json:
        return (record or of_the_publication()) if correlation_id == RECORD else of_the_case(token, correlation_id)
    env.api.reconstruction = read  # type: ignore[method-assign]
    return RunEnv(**{**env.__dict__, "policy": publisher})


class Driven(unittest.TestCase):
    def test_it_is_driven_only_with_a_publisher_and_only_for_an_id(self) -> None:
        self.assertTrue(driven(EVENT, policy=True))
        self.assertFalse(driven(EVENT))
        for bad in ("policy_publish_after_grant:", "policy_publish_after_grant:../x", "policy_publish_after_grant:a b", "policy_publish_after_grant:" + "x" * 80):
            self.assertFalse(driven(bad, policy=True), bad)

    def test_the_plain_policy_publish_is_not_driven_because_nothing_places_it(self) -> None:
        self.assertFalse(driven("policy_publish:fin.pol.v3.2", policy=True))

    def test_the_support_report_frees_the_case_with_a_publisher(self) -> None:
        lc = with_timeline(plain_case(), [EVENT])
        self.assertIn("event: policy_publish_after_grant", reasons_for(lc))
        self.assertNotIn("event: policy_publish_after_grant", reasons_for(lc, policy=True))


class Plan(unittest.TestCase):
    def test_nothing_places_the_publication_so_the_case_is_unsupported_and_says_which_read(self) -> None:
        for proxy, ledger in ((False, False), (True, True)):
            split = split_plan(with_timeline(plain_case(), [EVENT]).case, None, proxy=proxy, ledger=ledger)
            self.assertEqual((split.proxy, split.ledger_faults, split.holds, len(split.unsupported)), (None, [], [], 1))
            self.assertIn("mock-ledger.read_state", split.unsupported[0])

    def test_the_faults_the_case_already_has_are_kept_and_a_case_without_the_event_needs_no_delay(self) -> None:
        plan = {"fault_plan_id": "fp_x", "scenario_id": "s", "seed": 1, "deterministic": True, "source": "PROXY",
                "faults": [{"target": "mock-ledger", "operation": "apply", "effect": "DROP_RESPONSE", "match": {"nth_call": 1, "transaction_ref": "fin.transaction:TX1"}, "params": {}}]}
        with_event, without = (split_plan(case, plan, ledger=True) for case in (with_timeline(plain_case(), [EVENT]).case, plain_case().case))
        self.assertEqual((len(with_event.ledger_faults), len(with_event.unsupported)), (1, 1))
        self.assertEqual((len(without.ledger_faults), without.unsupported), (1, []))


class Await(unittest.TestCase):
    def test_it_returns_when_the_event_appears_and_reads_until_then(self) -> None:
        seen: list[list[str]] = [[], ["CANDIDATES_RESOLVED"], ["CANDIDATES_RESOLVED", "GRANT_ISSUED"]]
        calls: list[int] = []

        def read() -> list[str]:
            calls.append(1)
            return seen[min(len(calls) - 1, 2)]

        await_event(read, "GRANT_ISSUED", timeout_s=5.0, poll_s=0.0, sleep=lambda s: None, now=lambda: 0.0)
        self.assertEqual(len(calls), 3)

    def test_it_times_out_when_the_event_never_appears_and_an_unreadable_record_is_not_yet(self) -> None:
        clock = [0.0]

        def read() -> list[str]:
            clock[0] += 1.0
            raise OSError("not yet")

        with self.assertRaises(TriggerTimeout):
            await_event(read, "GRANT_ISSUED", timeout_s=3.0, poll_s=0.0, sleep=lambda s: None, now=lambda: clock[0])


class Run(unittest.TestCase):
    """The runner's half on a real conversation of the stand-in core: what a producer of the delay will find in place."""

    def publish(self, events: list[str], publisher: Publisher) -> str | None:
        with Rig(Script(reconstruction=reconstruction(events=events)), timeout_s=0.3) as rig:
            token = rig.sessions.token_for("usr_synth001", ["customer"])
            conv = rig.env.api.start(token, "req_1", "synthetic", locale_hint="en", pack_ref="fin@1.0.0")
            try:
                _publish_after_grant(with_policy(rig.env, publisher), plain_case().case, conv, "fin.pol.v3.2")
            except CaseError as error:
                self.assertNotIn("secret-looking", str(error))
                return error.code
        return None

    def test_the_document_is_published_once_after_the_grant(self) -> None:
        publisher = Publisher()
        self.assertIsNone(self.publish(["GRANT_ISSUED", "GRANT_SPENT"], publisher))
        self.assertEqual(publisher.published, [(plain_case().case["case_id"], "fin.pol.v3.2")])

    def test_the_case_is_an_error_with_or_without_a_publisher_and_the_core_is_not_called(self) -> None:
        for publisher, code in ((None, "EVENT_KIND_UNSUPPORTED"), (Publisher(), "FAULT_UNSUPPORTED")):
            with Rig(prepared=True) as rig:
                result = run_case(with_policy(rig.env, publisher), with_timeline(plain_case(), [EVENT]))
                self.assertEqual(rig.noema.requests, [])
            self.assertEqual((result["status"], result["error"]["code"]), ("ERROR", code))
            self.assertEqual([], publisher.published if publisher else [])

    def test_a_grant_that_never_appears_is_an_error_and_nothing_is_published(self) -> None:
        publisher = Publisher()
        self.assertEqual("POLICY_TRIGGER_TIMEOUT", self.publish(["CANDIDATES_RESOLVED"], publisher))
        self.assertEqual(publisher.published, [])

    def test_a_helper_that_does_not_publish_is_an_error_naming_the_class_only(self) -> None:
        self.assertEqual("POLICY_NOT_PUBLISHED", self.publish(["GRANT_ISSUED"], Publisher(RuntimeError("secret-looking helper text"))))


class PollRole(unittest.TestCase):
    """The Architect's ruling for noema#1113 (5 Dec): the reconstruction route is audit-only, so the poll for GRANT_ISSUED uses an audit session of the runner's own, never the customer's token."""

    def test_the_poll_reads_with_an_audit_session_and_never_the_customers_token(self) -> None:
        from types import SimpleNamespace
        from typing import Any, cast

        asked: list[tuple[str, list[str]]] = []
        read_with: list[str] = []

        def token_for(principal: str, roles: list[str]) -> str:
            asked.append((principal, roles))
            return "audit-session"

        def reconstruction(token: str, correlation: str) -> dict[str, Any]:
            read_with.append(token)
            return {"events": [{"event_type": "GRANT_ISSUED"}]}

        env = SimpleNamespace(sessions=SimpleNamespace(token_for=token_for), api=SimpleNamespace(reconstruction=reconstruction), policy=Publisher(), settle_timeout_s=1, poll_s=0,
                              sleep=lambda s: None, now=iter([0.0, 0.0, 0.0, 0.0]).__next__)
        _publish_after_grant(cast(RunEnv, env), {"case_id": "BEN-POL-0001"}, SimpleNamespace(correlation_id="corr_x"), "doc_1")
        self.assertEqual(["audit-session"], read_with)
        self.assertEqual(1, len(asked))
        principal, roles = asked[0]
        self.assertEqual(["audit"], roles)
        self.assertRegex(principal, r"^usr_[a-z]{20}$")


if __name__ == "__main__":
    unittest.main()
