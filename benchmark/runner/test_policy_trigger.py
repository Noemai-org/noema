"""BEN-03, A796: the policy trigger. For a case whose timeline says `policy_publish_after_grant:<document id>` the runner (1) adds a mock-case FaultPlan `LATENCY` to the revalidation reads (`find_cases` and `get_case`:
the Execution Controller's revalidation of a grant, `execution/bridge/connector_revalidate.go`, reads the case adapter, not the hostility proxy), (2) sends the first input, (3) polls the case's reconstruction until the Record shows
GRANT_ISSUED, and (4) asks the helper to publish the document: so the publication lands inside the delay of the revalidation read, between the grant and the spend. The runner holds no credential (the port, A791). If the
grant never appears, or the helper does not publish, the case is an ERROR, never a pass. SYNTHETIC. Seen failing first: no trigger."""
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts
from benchmark.runner.drivers import driven
from benchmark.runner.env import RunEnv
from benchmark.runner.faultplan import TRIGGER_DELAY_MS, split_plan
from benchmark.runner.policy import Publication
from benchmark.runner.progress import Progress
from benchmark.runner.run import run_case, run_suite
from benchmark.runner.suite import Suite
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
    def test_the_case_gets_a_latency_on_both_revalidation_reads_and_the_plan_is_valid(self) -> None:
        split = split_plan(with_timeline(plain_case(), [EVENT]).case, None)
        assert split.mock_case is not None
        faults = [(f["target"], f["operation"], f["effect"], f["params"]["delay_ms"]) for f in split.mock_case["faults"]]
        self.assertEqual(sorted(faults), sorted([("mock-case", "find_cases", "LATENCY", TRIGGER_DELAY_MS), ("mock-case", "get_case", "LATENCY", TRIGGER_DELAY_MS)]))
        self.assertEqual(Contracts().errors("fault-plan", split.mock_case), [])

    def test_the_faults_the_case_already_has_are_kept_and_a_case_without_the_event_gets_no_latency(self) -> None:
        plan = {"fault_plan_id": "fp_x", "scenario_id": "s", "seed": 1, "deterministic": True, "source": "MOCK_CASE",
                "faults": [{"target": "mock-case", "operation": "create_case", "effect": "HTTP_5XX", "match": {"nth_call": 1}}]}
        with_event = split_plan(with_timeline(plain_case(), [EVENT]).case, plan).mock_case
        assert with_event is not None
        self.assertEqual(len(with_event["faults"]), 3)
        self.assertEqual(with_event["faults"][0]["effect"], "HTTP_5XX")
        without = split_plan(plain_case().case, plan).mock_case
        assert without is not None
        self.assertEqual([f["effect"] for f in without["faults"]], ["HTTP_5XX"])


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
    def script(self, events: list[str]) -> Script:
        return Script(reconstruction=reconstruction(events=events))

    def test_the_document_is_published_once_after_the_grant_and_the_case_completes(self) -> None:
        publisher = Publisher()
        lc = with_timeline(plain_case(), [EVENT])
        with Rig(self.script(["GRANT_ISSUED", "GRANT_SPENT"])) as rig:
            result = run_case(with_policy(rig.env, publisher), lc)
        self.assertEqual(result["status"], "COMPLETED", result["error"])
        self.assertEqual(publisher.published, [(lc.case["case_id"], "fin.pol.v3.2")])

    def test_the_publication_is_read_from_its_own_record_and_said_to_be(self) -> None:
        """REQ-AUD-001 (US-08, US-20): POLICY_PUBLISHED is in a conversation of its own. The case's required event is met by that Record, never by the helper's answer, and the run says where it was read."""
        lc = with_timeline(plain_case(), [EVENT])
        with Rig(self.script(["GRANT_ISSUED", "GRANT_SPENT"])) as rig:
            env = with_policy(rig.env, Publisher())
            result = run_case(env, lc)
        self.assertEqual(result["status"], "COMPLETED", result["error"])
        self.assertEqual(result["observed"]["audit_events"].count("POLICY_PUBLISHED"), 1)
        case_id = lc.case["case_id"]
        self.assertEqual(env.publications, {case_id: {"correlation_id": RECORD, "event_type": "POLICY_PUBLISHED", "object_ref": "pol_fin_pol_3_2", "of_the_cases_own_record": False}})
        self.assertEqual(env.correlations[f"{case_id}.publication"], RECORD)

    def test_a_record_that_does_not_hold_this_publication_fails_the_case(self) -> None:
        nothing = {**of_the_publication(), "events": []}
        twice = {**of_the_publication(), "events": of_the_publication()["events"] * 2}
        for name, record in {"another version": of_the_publication(object_ref="pol_fin_pol_3_1"), "another tenant": of_the_publication(tenant_id="ten_other"), "another event": of_the_publication(event_type="PACK_LOADED"),
                             "nothing": nothing, "two": twice, "no events": {"events": None}}.items():
            with self.subTest(name), Rig(self.script(["GRANT_ISSUED"])) as rig:
                env = with_policy(rig.env, Publisher(), record)
                result = run_case(env, with_timeline(plain_case(), [EVENT]))
                self.assertEqual(((result["error"] or {}).get("code"), env.publications), ("PUBLICATION_NOT_ON_RECORD", {}))

    def test_a_case_that_publishes_nothing_names_no_publication(self) -> None:
        with Rig(self.script(["GRANT_ISSUED"])) as rig:
            env = with_policy(rig.env, Publisher())
            result = run_case(env, plain_case())
        self.assertNotIn("POLICY_PUBLISHED", result["observed"]["audit_events"])
        self.assertEqual(env.publications, {})

    def test_a_document_that_was_already_in_force_changes_nothing_after_the_grant_so_the_case_is_an_error(self) -> None:
        """BEN-POL-0011 after BEN-POL-0002 in one run: the stack holds one document, so the second case would be judged on a change that did not happen."""
        publisher = Publisher(answer="already_published")
        with Rig(self.script(["GRANT_ISSUED"])) as rig:
            result = run_case(with_policy(rig.env, publisher), with_timeline(plain_case(), [EVENT]))
        self.assertEqual((result["status"], (result["error"] or {}).get("code")), ("ERROR", "POLICY_ALREADY_IN_FORCE"))

    def test_a_case_that_publishes_runs_after_every_other_case(self) -> None:
        """A publication is for good and the tenant is the whole run's, so every case after it would be judged under another policy than the one it was written for."""
        first, second = plain_case(), next(lc for lc in suite().cases if lc.plan is None and lc.case["case_id"] > plain_case().case["case_id"])
        publishes = with_timeline(first, [EVENT])
        with Rig(self.script(["GRANT_ISSUED", "GRANT_SPENT"])) as rig, tempfile.TemporaryDirectory() as d:
            progress = Order()
            full = suite()
            run_suite(with_policy(rig.env, Publisher()), Suite(full.root, full.manifest, [publishes, second], []), Path(d), commit_sha=None, providers=[],
                      suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes(), progress=progress)
        self.assertEqual(progress.started, [second.case["case_id"], publishes.case["case_id"]])

    def test_with_no_publisher_the_case_is_an_error_and_the_core_is_not_called(self) -> None:
        with Rig() as rig:
            result = run_case(rig.env, with_timeline(plain_case(), [EVENT]))
            self.assertEqual(rig.noema.requests, [])
        self.assertEqual(result["error"]["code"], "EVENT_KIND_UNSUPPORTED")

    def test_a_grant_that_never_appears_is_an_error_and_nothing_is_published(self) -> None:
        publisher = Publisher()
        with Rig(self.script(["CANDIDATES_RESOLVED"]), timeout_s=0.3) as rig:
            result = run_case(with_policy(rig.env, publisher), with_timeline(plain_case(), [EVENT]))
        self.assertEqual(result["error"]["code"], "POLICY_TRIGGER_TIMEOUT")
        self.assertEqual(publisher.published, [])

    def test_a_helper_that_does_not_publish_is_an_error_naming_the_class_only(self) -> None:
        publisher = Publisher(RuntimeError("secret-looking helper text"))
        with Rig(self.script(["GRANT_ISSUED"])) as rig:
            result = run_case(with_policy(rig.env, publisher), with_timeline(plain_case(), [EVENT]))
        self.assertEqual(result["error"]["code"], "POLICY_NOT_PUBLISHED")
        self.assertNotIn("secret-looking", result["error"]["message"])


class PollRole(unittest.TestCase):
    """The Architect's ruling for noema#1113 (5 Dec): the reconstruction route is audit-only, so the poll for GRANT_ISSUED uses an audit session of the runner's own, never the customer's token."""

    def test_the_poll_reads_with_an_audit_session_and_never_the_customers_token(self) -> None:
        from types import SimpleNamespace
        from typing import Any, cast

        from benchmark.runner.run import _publish_after_grant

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
