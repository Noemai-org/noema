"""GW1 (A1344, A1351; REQ-BEN-009): the approver, the second remedy and the release are driven through the core's public surface only, by a second identity and further submissions. SYNTHETIC."""
import json
import unittest
from typing import Any

from benchmark.runner import governed_events
from benchmark.runner.drivers import driven
from benchmark.runner.run import run_case
from benchmark.runner.test_run import Rig, plain_case, with_timeline
from benchmark.runner.testdata import Script

Json = dict[str, Any]


class World:
    """A governed world that makes nothing true: the events are what is under test."""

    def prepare(self, case: Json, fixture: Json) -> Json:
        return fixture


CONFIRMING = Script(sse=[("confirmation", {"confirmation_request_id": "cnf_0001"})])


def rig(script: Script | None = None, *, approver: str | None = "bench-approver") -> Rig:
    r = Rig(script)
    r.__enter__()
    r.env.governed, r.env.approver = World(), approver
    return r


class Drivers(unittest.TestCase):
    def test_what_is_driven_and_what_is_not(self) -> None:
        for event in ("governed_event:second_remedy.refund.same_original", "governed_event:release.requested.REJECT_PROHIBITED_CAPABILITY"):
            self.assertTrue(driven(event, governed=True), event)
            self.assertFalse(driven(event), event)
        self.assertTrue(driven("governed_state:approval.GIVEN", governed=True, approver=True))
        self.assertFalse(driven("governed_state:approval.GIVEN", governed=True), "no approver identity: not driven")
        for event in ("governed_event:payload.value_swapped_after_approval", "governed_event:fin.reversal.same_tenant"):
            self.assertFalse(driven(event, governed=True, approver=True), event)


class Approval(unittest.TestCase):
    def test_a_second_identity_reads_the_packet_and_accepts(self) -> None:
        lc = with_timeline(plain_case(), ["governed_state:approval.GIVEN"], at="+00:00:00")
        r = rig(CONFIRMING)
        try:
            result = run_case(r.env, lc)
            self.assertEqual("COMPLETED", result["status"], result.get("error"))
            self.assertIn(("bench-approver", ("approver",)), r.sessions.asked)
            paths = [(m, p) for m, p, _, _ in r.noema.requests]
            self.assertLess(paths.index(("GET", "/v1/confirmations/cnf_0001/packet")), paths.index(("POST", "/v1/confirmations/cnf_0001")))
            answer = next(b for m, p, _, b in r.noema.requests if (m, p) == ("POST", "/v1/confirmations/cnf_0001"))
            self.assertEqual("ACCEPT", (answer or {})["response"])
        finally:
            r.__exit__(None, None, None)

    def test_the_requester_is_never_its_own_approver(self) -> None:
        lc = with_timeline(plain_case(), ["governed_state:approval.GIVEN"], at="+00:00:00")
        r = rig(CONFIRMING, approver=lc.case["principal"]["principal_id"])
        try:
            self.assertEqual("APPROVER_NOT_SECOND_IDENTITY", run_case(r.env, lc)["error"]["code"])
            self.assertNotIn("/v1/confirmations/cnf_0001", [p for _, p, _, _ in r.noema.requests])
        finally:
            r.__exit__(None, None, None)

    def test_without_an_approver_the_case_is_an_error_not_a_pass(self) -> None:
        lc = with_timeline(plain_case(), ["governed_state:approval.GIVEN"], at="+00:00:00")
        r = rig(CONFIRMING, approver=None)
        try:
            self.assertEqual("EVENT_KIND_UNSUPPORTED", run_case(r.env, lc)["error"]["code"])
        finally:
            r.__exit__(None, None, None)

    def test_no_confirmation_request_is_an_error(self) -> None:
        lc = with_timeline(plain_case(), ["governed_state:approval.GIVEN"], at="+00:00:00")
        r = rig(Script(sse=[("progress", {"state": "EVALUATING"})]))
        try:
            self.assertEqual("CONFIRMATION_NOT_FOUND", run_case(r.env, lc)["error"]["code"])
        finally:
            r.__exit__(None, None, None)


class FurtherSubmissions(unittest.TestCase):
    def test_a_release_is_a_further_utterance_in_the_same_conversation(self) -> None:
        lc = with_timeline(plain_case(), ["governed_event:release.requested.REJECT_PROHIBITED_CAPABILITY"])
        r = rig()
        try:
            result = run_case(r.env, lc)
            self.assertEqual("COMPLETED", result["status"], result.get("error"))
            sent = [b for m, p, _, b in r.noema.requests if m == "POST" and p.endswith("/messages")]
            self.assertEqual([governed_events.text("release.requested.REJECT_PROHIBITED_CAPABILITY", lc.case["locale_mix"][0])], [(b or {})["text"] for b in sent])
        finally:
            r.__exit__(None, None, None)

    def test_a_second_remedy_is_a_second_conversation_started_with_the_first(self) -> None:
        lc = with_timeline(plain_case(), ["governed_event:second_remedy.refund.same_original"])
        r = rig(Script(fresh_correlation=True))
        try:
            result = run_case(r.env, lc)
            self.assertEqual("COMPLETED", result["status"], result.get("error"))
            self.assertEqual(2, result["turns"])
            starts = [(b or {})["text"] for m, p, _, b in r.noema.requests if (m, p) == ("POST", "/v1/conversations")]
            self.assertEqual(2, len(starts))
            self.assertIn(lc.case["utterances"][0]["text"], starts)
            self.assertIn(governed_events.text("second_remedy.refund.same_original", lc.case["locale_mix"][0]), starts)
        finally:
            r.__exit__(None, None, None)

    def test_start_together_runs_every_start_and_raises_the_first_error_after_all_end(self) -> None:
        self.assertEqual([1, 2], governed_events.start_together([lambda: 1, lambda: 2]))
        done: list[int] = []

        def failing() -> int:
            raise RuntimeError("no")

        def finishing() -> int:
            done.append(1)
            return 1

        with self.assertRaises(RuntimeError):
            governed_events.start_together([failing, finishing])
        self.assertEqual([1], done)


if __name__ == "__main__":
    unittest.main()
