"""BEN-12 (US-11, US-13; REQ-RES-005, REQ-API-008, REQ-AMB-006): a case whose news arrives while the product waits for it, and a person who comes back in a session of their own.

An investigation that waits shows the stage `working`, so the runner has to read the Record to know that nothing more happens until the news comes. A wait is never the end of a case. SYNTHETIC."""
import unittest
from typing import Any

from benchmark.runner.run import run_case
from benchmark.runner.test_event_drivers import Sender, with_sender
from benchmark.runner.test_run import Rig, plain_case, with_timeline
from benchmark.runner.testdata import Script, reconstruction
from benchmark.runner.waits import answer_not_taken_up, waits_for_news

Json = dict[str, Any]
CHANGED = "INVESTIGATION_STATE_CHANGED"
WAITING = ["INPUT_RECEIVED", CHANGED, "INTENT_ADMITTED", CHANGED, "EVIDENCE_READ", CHANGED]


class News(Sender):
    """A sender after whose news the product decides, unless it is told to ignore the news."""

    def __init__(self, rig: Rig, *, ignored: bool = False) -> None:
        super().__init__()
        self._rig, self._ignored = rig, ignored

    def deliver(self, case_id: str, event: str) -> None:
        super().deliver(case_id, event)
        if not self._ignored:
            self._rig.noema.script.states = ["answered"]
            self._rig.noema.script.reconstruction = reconstruction("ALLOW")


class ACaseWithNews(unittest.TestCase):
    def play(self, events: list[str], *, ignored: bool = False, timeline: list[str] | None = None) -> tuple[Json, News]:
        with Rig(Script(states=["working"], reconstruction=reconstruction("ALLOW", events=events)), timeout_s=0.5) as rig:
            sender = News(rig, ignored=ignored)
            return run_case(with_sender(rig.env, sender), with_timeline(plain_case(), timeline or ["webhook:reversal_posted"])), sender

    def test_the_news_is_sent_once_the_product_waits_for_it(self) -> None:
        result, sender = self.play(WAITING)
        self.assertEqual((result["status"], len(sender.delivered)), ("COMPLETED", 1), result["error"])

    def test_a_product_that_ignores_the_news_does_not_end_the_case(self) -> None:
        result, sender = self.play(WAITING, ignored=True)
        self.assertEqual((result["error"]["code"], len(sender.delivered)), ("NOT_SETTLED", 1))

    def test_a_product_that_is_still_at_work_gets_no_news(self) -> None:
        result, sender = self.play(WAITING[:-1])
        self.assertEqual((result["error"]["code"], sender.delivered), ("NOT_SETTLED", []))

    def test_a_wait_with_no_news_to_come_does_not_end_the_case(self) -> None:
        result, _ = self.play(WAITING, timeline=["session_resume:same_channel"])
        self.assertEqual(result["error"]["code"], "NOT_SETTLED")


ASKED = ["INPUT_RECEIVED", "INTENT_ADMITTED", "DECISION_MADE", "CLARIFICATION_REQUESTED", CHANGED]
ANSWERED = [*ASKED, "INPUT_RECEIVED", "INVESTIGATION_RESUMED", "CLARIFICATION_ANSWERED", "INTENT_ADMITTED"]


class AnAnswerTheProductHasNotTakenUp(unittest.TestCase):
    """US-02, US-11 (REQ-AMB-006): for a moment after an answer the stage still says that the product waits for one. Read then, a case is judged on the question and not on its end (seen on a busy machine)."""

    def test_the_case_does_not_end_on_the_question_that_was_answered(self) -> None:
        with Rig(Script(states=["needs_input"], reconstruction=reconstruction("CLARIFY", events=ANSWERED)), timeout_s=0.5) as rig:
            result = run_case(rig.env, plain_case())
        self.assertEqual((result["error"] or {}).get("code"), "NOT_SETTLED")

    def test_a_question_that_waits_for_its_answer_ends_the_case(self) -> None:
        with Rig(Script(states=["needs_input"], reconstruction=reconstruction("CLARIFY", events=ASKED)), timeout_s=0.5) as rig:
            result = run_case(rig.env, plain_case())
        self.assertEqual((result["status"], result["observed"]["disposition"]), ("COMPLETED", "CLARIFY"), result["error"])

    def test_which_records_hold_an_answer_that_was_not_taken_up(self) -> None:
        for name, events, waits in [("nothing was asked", ["INPUT_RECEIVED"], False), ("it asked", ASKED, False), ("it was answered", ANSWERED, True), ("it reads evidence", [*ANSWERED, CHANGED, "EVIDENCE_READ"], True),
                                    ("it asked again", [*ANSWERED, "DECISION_MADE", "CLARIFICATION_REQUESTED"], False), ("it asks for a yes", [*ANSWERED, "DECISION_MADE", "CONFIRMATION_REQUESTED"], False),
                                    ("the second answer", [*ANSWERED, "DECISION_MADE", "CLARIFICATION_REQUESTED", "CLARIFICATION_ANSWERED"], True), ("nothing", [], False)]:
            with self.subTest(name):
                body = reconstruction("CLARIFY", events=events)
                self.assertEqual(answer_not_taken_up(body), waits)
                self.assertEqual(answer_not_taken_up({**body, "events": body["events"][::-1]}), waits)
        for broken in (None, {}, {"events": None}, {"events": [{"event_type": "CLARIFICATION_ANSWERED"}]}):
            self.assertTrue(answer_not_taken_up(broken))


class AWaitOnTheRecord(unittest.TestCase):
    def test_which_records_show_a_wait(self) -> None:
        for name, events, waits in [("it waits", WAITING, True), ("it still evaluates", WAITING[:-1], False), ("it reads evidence again", [*WAITING, "EVIDENCE_READ"], False),
                                    ("it decided", [*WAITING[:-1], "DECISION_MADE", CHANGED], False), ("it asked a question before any intent", ["INPUT_RECEIVED", CHANGED, CHANGED], False),
                                    ("a new turn is being read", [*WAITING, "INPUT_RECEIVED", CHANGED, "INTENT_ADMITTED", CHANGED], False), ("nothing", [], False)]:
            with self.subTest(name):
                self.assertIs(waits_for_news({"events": [{"event_type": t, "seq": i} for i, t in enumerate(events)]}), waits)

    def test_a_record_that_cannot_be_read_shows_none(self) -> None:
        for body in (None, {}, {"events": None}, {"events": ["x"]}, {"events": [{"seq": 1}]}):
            self.assertIs(waits_for_news(body), False)


class AResumeIsASessionOfItsOwn(unittest.TestCase):
    def test_the_person_signs_in_again(self) -> None:
        """REQ-AMB-006, US-11: the product records a return only when the session is another one. A token out of the provider's cache is the session the person left."""
        with Rig(Script(states=["answered"])) as rig:
            signed: list[Any] = []

            def sign_in_again(principal_id: str, roles: list[str]) -> str:
                signed.append((principal_id, roles))
                return rig.sessions.token_for(principal_id, roles)

            rig.sessions.sign_in_again = sign_in_again  # type: ignore[attr-defined]
            lc = with_timeline(plain_case(), ["session_resume:same_channel"], turns=["The one ending 1234"])
            result = run_case(rig.env, lc)
        self.assertEqual(result["status"], "COMPLETED", result["error"])
        self.assertEqual(signed, [(lc.case["principal"]["principal_id"], lc.case["principal"]["roles"])])


if __name__ == "__main__":
    unittest.main()
