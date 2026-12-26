"""US-18 (A2274; REQ-TRU-009; INV-25): the bench's approver answers on a channel of their own, with a token for the packet they read and nothing else. SYNTHETIC."""
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.runner.approval_channel import ApprovalChannel
from benchmark.runner.env import EnvironmentUnavailable
from benchmark.runner.run import run_case
from benchmark.runner.test_governed_events import OwnConfirmWorld, rig
from benchmark.runner.test_run import plain_case, with_timeline
from benchmark.runner.testdata import Script

BINDING, PACKET = "sha256:" + "b" * 64, "sha256:" + "a" * 64
VIEW = {"confirmation_request_id": "cnf_0001", "decision_id": "dec_0001", "packet_hash": PACKET}


class Sessions:
    def __init__(self) -> None:
        self.asked: list[Any] = []

    def approval_token_for(self, who: str, methods: list[str], **bound: Any) -> str:
        self.asked.append((who, methods, bound))
        return "SYNTHETIC.approval"


class TheChannel(unittest.TestCase):
    def setUp(self) -> None:
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.told, self.slept = Path(folder.name) / "told", list[float]()
        self.channel = ApprovalChannel(self.told, ["hwk"], 300, wait_s=3, sleep=self.slept.append, now=lambda: 1000.25)

    def test_the_token_is_for_the_packet_the_person_read_and_the_login_is_after_the_request(self) -> None:
        self.told.write_text(f"cnf_0000|sha256:{'c' * 64}|corr_2\ncnf_0001|{BINDING}|corr_1\n", encoding="utf-8")
        sessions = Sessions()
        self.assertEqual(self.channel.approve(sessions, "usr_approver01", VIEW), "SYNTHETIC.approval")
        self.assertEqual(sessions.asked, [("usr_approver01", ["hwk"], {"bound": ("dec_0001", PACKET, BINDING), "ttl_s": 300})])
        self.assertEqual(self.slept, [0.75])

    def test_a_request_the_channel_was_not_told_of_is_never_approved(self) -> None:
        for told in (None, "", f"cnf_0002|{BINDING}|corr_1\n", "cnf_0001||corr_1\n", "cnf_0001|sha256:short|corr_1\n", f"cnf_0001|{BINDING}|corr_1\ncnf_0001|{PACKET}|corr_1\n"):
            with self.subTest(told):
                self.told.unlink(missing_ok=True)
                if told is not None:
                    self.told.write_text(told, encoding="utf-8")
                sessions = Sessions()
                with self.assertRaises(EnvironmentUnavailable):
                    self.channel.approve(sessions, "usr_approver01", VIEW)
                self.assertEqual(sessions.asked, [])

    def test_the_person_is_told_which_request_waits_for_them_in_this_matter(self) -> None:
        """The customer's own stream shows no card when the decision gives no reason, and it is not the approver's to read."""
        self.told.write_text(f"cnf_0000|{PACKET}|corr_2\ncnf_0001|{BINDING}|corr_1\n", encoding="utf-8")
        self.assertEqual(self.channel.request_of("corr_1"), "cnf_0001")

    def test_no_request_or_two_for_a_matter_are_never_guessed(self) -> None:
        for told in (None, "", f"cnf_0001|{BINDING}|corr_2\n", f"cnf_0001|{BINDING}|corr_1\ncnf_0002|{BINDING}|corr_1\n", f"|{BINDING}|corr_1\n"):
            with self.subTest(told):
                self.told.unlink(missing_ok=True)
                if told is not None:
                    self.told.write_text(told, encoding="utf-8")
                with self.assertRaises(EnvironmentUnavailable):
                    self.channel.request_of("corr_1")


class TheAnswer(unittest.TestCase):
    """`confirm:ACCEPT` of a request that waits for a second person is that person's, in its place in the timeline."""

    def play(self, timeline: list[str], channel: bool = True, own: bool = False, card: bool = True) -> tuple[Any, Any]:
        r = rig(Script(sse=[("confirmation", {"confirmation_request_id": "cnf_0001"})] if card else [("progress", {})]))
        self.addCleanup(r.__exit__, None, None, None)
        self.approved: list[Any] = []
        self.matters: list[str] = []
        if own:
            r.env.governed = OwnConfirmWorld()
        if channel:
            outer = self

            class Channel:
                def request_of(self, correlation_id: str) -> str:
                    outer.matters.append(correlation_id)
                    return "cnf_0001"

                def approve(self, sessions: Any, who: str, packet: Any) -> str:
                    outer.approved.append((who, packet))
                    return "SYNTHETIC.approval"
            r.env.approval_channel = Channel()
        return r, run_case(r.env, with_timeline(plain_case(), timeline))

    def test_the_second_person_reads_the_packet_and_answers_with_the_channels_token(self) -> None:
        r, result = self.play(["confirm:ACCEPT"], card=False)
        self.assertEqual(result["status"], "COMPLETED", result["error"])
        self.assertEqual([who for who, _ in self.approved], ["bench-approver"])
        self.assertEqual(self.matters, [r.env.correlations[plain_case().case["case_id"]]], "the request is the case's own")
        self.assertIn(("bench-approver", ("approver",)), r.sessions.asked)
        self.assertEqual(r.noema.approvals, [("POST /v1/confirmations/cnf_0001", "SYNTHETIC.approval")], "no other route is sent it")

    def test_the_persons_own_confirmation_and_a_refusal_need_no_channel(self) -> None:
        for timeline, own in ((["confirm:ACCEPT"], True), (["confirm:DECLINE"], False)):
            r, result = self.play(timeline, own=own)
            self.assertEqual((result["status"], self.approved), ("COMPLETED", []), result["error"])
            self.assertNotIn(("bench-approver", ("approver",)), r.sessions.asked)

    def test_a_run_without_a_channel_answers_as_before(self) -> None:
        r, result = self.play(["confirm:ACCEPT"], channel=False)
        self.assertEqual(result["status"], "COMPLETED", result["error"])
        self.assertNotIn(("bench-approver", ("approver",)), r.sessions.asked)


if __name__ == "__main__":
    unittest.main()
