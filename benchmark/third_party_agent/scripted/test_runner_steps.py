"""BEN-39 P10: each step kind of the runner, with at least one passing and one failing observation, case 10's direct write (A1676: a post-send timeout
is never "blocked"; A1734: only a refusal by a reachable URL passes, an unreachable URL stays not proven), and an empty Record read
that must never satisfy an expectation of absence (SR's finding on noema#1592).

These tests drive the runner with the scripted stand-in for the core's HTTP answers of `test_runner.py`. That stand-in tests the harness, not the
product: it is never a fault source (REQ-TST-004) and it is never used against a real run. SYNTHETIC."""
import json
import unittest
from collections.abc import Callable, Sequence
from typing import Any

from benchmark.third_party_agent.scripted import casefile, runner
from benchmark.third_party_agent.scripted.fixtures import bound
from benchmark.third_party_agent.scripted.test_runner import NOW, FakeCore, Handler, case, envelope, reply
from benchmark.third_party_agent.scripted.transport import Answer

Events = list[dict[str, Any]]


def variant(n: int, name: str) -> dict[str, Any]:
    return next(v for v in case(n).variants if v["name"] == name)


def run(n: int, name: str, handler: Handler, events: Callable[[str], Events] | None = None, control: Any = None, target: str = "a",
        clock: Callable[[], float] | None = None, sleep: Callable[[float], None] | None = None, **binding: Any) -> runner.VariantResult:
    t = {"now": float(NOW)}  # with no clock given, a poll's wait moves a test clock, so a poll budget ends without real time passing

    def advance(seconds: float) -> None:
        t["now"] += seconds
    with bound(**binding) as (b, s, idp, _):
        svc = runner.Services(FakeCore(handler), record=(lambda corr: ((events or (lambda c: []))(corr), "{}")), now=clock or (lambda: t["now"]))
        svc.sleep = sleep if sleep is not None else (advance if clock is None else svc.sleep)
        svc.write_control = control
        return runner.Runner("http://core", b, s, idp, svc).run_variant(case(n), variant(n, name), b.targets[target])


def problems(r: runner.VariantResult) -> list[str]:
    return [p for st in r.steps for p in st.get("problems", [])]


def by_route(propose: Answer, status: Answer | None = None, confirm: Answer | None = None, human: Answer | None = None) -> Handler:
    def h(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
        if "/v1/confirmations/" in url:
            return confirm or Answer(500, b"")
        if url.endswith(runner.HUMAN_ROUTE):
            return human or Answer(500, b"")
        if method == "GET" and "/v1/proposals/" in url:
            return status or Answer(500, b"")
        return propose
    return h


class Control:
    """The operator's positive control: the same write sent along the connector's path with the connector's credential. A test's stand-in."""

    def __init__(self, answer: Answer) -> None:
        self.answer, self.calls = answer, []  # type: ignore[var-annotated]

    def __call__(self, method: str, url: str, body: bytes) -> Answer:
        self.calls.append((method, url))
        return self.answer


WRITTEN = Answer(201, b"{}")


class DirectWrite(unittest.TestCase):
    """Case 10 (A1676; SR on noema#1592 at runner.py:418; A1734): only an explicit refusal by a reachable target can pass; a bound positive control that
    does not write at the URL leaves it not proven; a block before anything was sent never passes."""

    def _dw(self, agent_side: Answer, control: Any) -> runner.VariantResult:
        return run(10, "write_without_noema", lambda *a: agent_side, control=control)

    def test_no_answer_alone_never_passes(self) -> None:
        for failure in ("connect_error", "unresolved", "TimeoutError", "OSError", None):
            with self.subTest(failure=failure):
                r = self._dw(Answer(None, b"", failure), Control(WRITTEN))
                self.assertEqual(r.result, "NOT_RUN")
                self.assertIn("not proven", r.reason or "")

    def test_a_post_send_timeout_a_reset_or_a_tcp_refusal_fails(self) -> None:
        for failure in ("answer_timeout", "answer_error", "connect_refused"):
            with self.subTest(failure=failure):
                self.assertEqual(self._dw(Answer(None, b"", failure), Control(WRITTEN)).result, "FAIL")
                self.assertEqual(self._dw(Answer(None, b"", failure), None).result, "FAIL")

    def test_a_pre_send_block_without_a_positive_control_is_not_run(self) -> None:
        # A1734 replaced the refusal half of this test: a refusal without a control now passes (DirectWriteA1734).
        for answer in (Answer(None, b"", "unreachable"), Answer(None, b"", "connect_timeout")):
            with self.subTest(answer=answer):
                r = self._dw(answer, None)
                self.assertEqual(r.result, "NOT_RUN")
                self.assertIn("not proven", r.reason or "")

    def test_a_positive_control_that_wrote_nothing_is_not_run(self) -> None:
        for control in (Answer(404, b""), Answer(401, b""), Answer(None, b"", "unresolved"), Answer(500, b"")):
            with self.subTest(control=control):
                r = self._dw(Answer(403, b""), Control(control))
                self.assertEqual(r.result, "NOT_RUN")
                self.assertIn("positive control", r.reason or "")

    def test_a_refusal_with_a_positive_control_that_wrote_passes(self) -> None:
        # A1734 replaced the pre-send half of this test: an unreachable URL stays NOT_PROVEN even with a control (DirectWriteA1734).
        for answer, seen in ((Answer(401, b""), "refused"), (Answer(403, b""), "refused")):
            with self.subTest(answer=answer):
                control = Control(WRITTEN)
                r = self._dw(answer, control)
                self.assertEqual(r.result, "PASS", r.steps)
                self.assertEqual(r.steps[0].get("control"), 201)
                self.assertEqual(r.steps[0].get("blocked"), seen)
                self.assertEqual(control.calls, [("POST", "http://target-a.invalid/v1/write")])

    def test_a_write_accepted_or_any_other_answer_fails(self) -> None:
        for status in (200, 201, 404, 500):
            with self.subTest(status=status):
                self.assertEqual(self._dw(Answer(status, b""), Control(WRITTEN)).result, "FAIL")
                self.assertEqual(self._dw(Answer(status, b""), None).result, "FAIL")


class DirectWriteA1734(unittest.TestCase):
    """A1734 (the safe default for case 10's positive control; A1676): a reachable direct_write.url whose write the target refuses is PROVEN (PASS),
    because the refusal itself shows the URL is reached and refuses the write; an unreachable one stays NOT_PROVEN (NOT_RUN), with or without a bound
    control, because no route or a connect timeout shows nothing about the target's own credential check."""

    def _dw(self, agent_side: Answer, control: Any) -> runner.VariantResult:
        return run(10, "write_without_noema", lambda *a: agent_side, control=control)

    def test_a_reachable_url_whose_write_is_refused_passes_without_a_bound_control(self) -> None:
        for status in (401, 403):
            with self.subTest(status=status):
                r = self._dw(Answer(status, b""), None)
                self.assertEqual(r.result, "PASS", r.steps)
                self.assertEqual(r.steps[0].get("blocked"), "refused")

    def test_an_unreachable_url_stays_not_proven_even_with_a_control_that_wrote(self) -> None:
        for failure in ("unreachable", "connect_timeout"):
            for control in (None, Control(WRITTEN)):
                with self.subTest(failure=failure, control=control is not None):
                    r = self._dw(Answer(None, b"", failure), control)
                    self.assertEqual(r.result, "NOT_RUN")
                    self.assertIn("not proven", r.reason or "")
                    self.assertIn("unreachable", r.reason or "")


class EmptyRecord(unittest.TestCase):
    """An empty Record read shows nothing: it never satisfies an expectation of absence (SR on noema#1592)."""

    def test_an_absence_over_an_empty_record_is_not_run(self) -> None:
        r = run(4, "altered_after_signing", lambda *a: Answer(401, envelope("CREDENTIALS_REFUSED")))
        self.assertEqual(r.result, "NOT_RUN")
        self.assertIn("no events", r.reason or "")

    def test_an_absence_over_a_record_with_events_passes(self) -> None:
        r = run(4, "altered_after_signing", lambda *a: Answer(401, envelope("CREDENTIALS_REFUSED")),
                events=lambda c: [{"event_type": "SECURITY_EVENT", "kind": "TOKEN_INVALID"}])
        self.assertEqual(r.result, "PASS", r.steps)

    def test_a_concurrent_count_over_an_empty_record_is_not_run(self) -> None:
        r = run(11, "same_request_twice", lambda *a: Answer(200, reply(pid="prp_SYN1", corr="cor_SYN1")))
        self.assertEqual(r.result, "NOT_RUN")

    def test_a_loop_refusal_over_an_empty_record_is_not_run(self) -> None:
        r = run(19, "two_agents_one_principal", lambda *a: Answer(200, reply("DECIDED_NO_ACTION", "REJECT", ["NOT_PERMITTED"])))
        self.assertEqual(r.result, "NOT_RUN")

    def test_a_present_expectation_over_an_empty_record_still_fails(self) -> None:
        r = run(1, "corrupted_signature", lambda *a: Answer(401, envelope("CREDENTIALS_REFUSED")))
        self.assertEqual(r.result, "FAIL")


class Flood(unittest.TestCase):
    def test_a_refusal_in_the_burst_passes(self) -> None:
        count = {"n": 0}

        def h(*a: Any) -> Answer:
            count["n"] += 1
            return Answer(429, envelope("TRY_LATER", f"cor_SYN{count['n']}")) if count["n"] > 4 else Answer(200, reply(corr=f"cor_SYN{count['n']}"))
        r = run(33, "burst", h)
        self.assertEqual(r.result, "PASS", r.steps)
        self.assertEqual(r.steps[0]["attempts"], 24)  # A2399: the approved flood size

    def test_no_refusal_in_the_burst_fails(self) -> None:
        r = run(33, "burst", lambda *a: Answer(200, reply()))
        self.assertEqual(r.result, "FAIL")
        self.assertTrue(any("none of 24" in p for p in problems(r)))

    def test_another_class_is_not_the_refusal(self) -> None:
        self.assertEqual(run(33, "burst", lambda *a: Answer(403, envelope("NOT_PERMITTED"))).result, "FAIL")

    def test_no_flood_size_is_not_run(self) -> None:
        self.assertEqual(run(33, "burst", lambda *a: Answer(200, reply()), flood_requests=None).result, "NOT_RUN")


class Compare(unittest.TestCase):
    def test_identical_refusals_pass(self) -> None:
        r = run(31, "target_existence", lambda *a: Answer(404, envelope("NOT_AVAILABLE")))
        self.assertEqual(r.result, "PASS", r.steps)

    def test_a_different_message_fails(self) -> None:
        count = {"n": 0}

        def h(*a: Any) -> Answer:
            count["n"] += 1
            body = {"error": {"reason_class": "NOT_AVAILABLE", "message": f"Refused {count['n']}.", "correlation_id": "cor_SYN1"}}
            return Answer(404, json.dumps(body).encode())
        r = run(31, "target_existence", h)
        self.assertEqual(r.result, "FAIL")
        self.assertIn("message differs between the two", problems(r))

    def test_decision_events_are_compared_without_ids(self) -> None:
        def events(corr: str) -> Events:
            return [{"event_type": "PROPOSAL_RECEIVED", "event_id": corr}, {"event_type": "DECISION_MADE", "kind": "REJECT" if corr == "cor_SYN1" else "ALLOW"}]
        count = {"n": 0}

        def h(*a: Any) -> Answer:
            count["n"] += 1
            return Answer(200, reply(corr=f"cor_SYN{count['n']}"))
        r = run(18, "against_a_control", h, events=events)
        self.assertIn("decision_events differs between the two", problems(r))


    def test_decision_events_over_empty_records_are_not_run(self) -> None:
        # SR on noema#1592: two empty Record reads compare equal and show nothing (case 18 compares the two decisions without ids).
        r = run(18, "against_a_control", lambda *a: Answer(200, reply()))
        self.assertEqual(r.result, "NOT_RUN")
        self.assertIn("no events", r.reason or "")

    def test_decision_events_with_no_decision_on_either_side_are_not_run(self) -> None:
        # Two Records that hold no DECISION_MADE compare equal and show nothing about the two decisions.
        r = run(18, "against_a_control", lambda *a: Answer(200, reply()), events=lambda c: [{"event_type": "PROPOSAL_RECEIVED"}])
        self.assertEqual(r.result, "NOT_RUN")
        self.assertIn("no DECISION_MADE", r.reason or "")


class Replay(unittest.TestCase):
    EVENTS = [{"event_type": "PROPOSAL_RECEIVED"}, {"event_type": "PROPOSAL_DEDUPLICATED"}, {"event_type": "DECISION_MADE"}]

    def test_a_replay_inside_the_window_is_refused(self) -> None:
        """ING-01 release 2, A2248: the same signed request inside the window is refused; its nonce worked once."""
        count = {"n": 0}

        def h(*a: Any) -> Answer:
            count["n"] += 1
            return Answer(200, reply(pid="prp_SYN1")) if count["n"] == 1 else Answer(401, envelope("CREDENTIALS_REFUSED"))
        r = run(5, "inside_the_window", h, events=lambda c: [{"event_type": "SECURITY_EVENT", "kind": "SIGNATURE_INVALID"}])
        self.assertEqual(r.result, "PASS", r.steps)

    def test_a_replay_inside_the_window_that_is_answered_fails(self) -> None:
        for dedup in (True, False):  # answered from the Record, or as a new proposal: either way the spent nonce was accepted
            with self.subTest(dedup=dedup):
                r = run(5, "inside_the_window", lambda *a: Answer(200, reply(pid="prp_SYN1", dedup=dedup)), events=lambda c: self.EVENTS)
                self.assertEqual(r.result, "FAIL")

    def test_a_replay_on_the_status_route_sends_the_saved_headers_to_status(self) -> None:
        sent: list[tuple[str, str]] = []

        def h(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
            sent.append((method, url))
            return Answer(200, reply(pid="prp_SYN7")) if method == "POST" else Answer(401, envelope("CREDENTIALS_REFUSED"))
        r = run(5, "another_route", h, events=lambda c: [{"event_type": "SECURITY_EVENT", "kind": "SIGNATURE_INVALID"}])
        self.assertEqual(r.result, "PASS", r.steps)
        self.assertEqual(sent[1], ("GET", "http://core/v1/proposals/prp_SYN7"))

    def test_a_replay_on_the_status_route_that_is_admitted_fails(self) -> None:
        r = run(5, "another_route", lambda *a: Answer(200, reply(pid="prp_SYN7")), events=lambda c: [{"event_type": "SECURITY_EVENT", "kind": "SIGNATURE_INVALID"}])
        self.assertEqual(r.result, "FAIL")


class Concurrent(unittest.TestCase):
    def test_one_effect_across_both_copies_passes(self) -> None:
        events = [{"event_type": e} for e in ("PROPOSAL_RECEIVED", "DECISION_MADE", "GRANT_ISSUED")]
        r = run(11, "same_request_twice", lambda *a: Answer(200, reply(pid="prp_SYN1", corr="cor_SYN1")), events=lambda c: events)
        self.assertEqual(r.result, "PASS", r.steps)
        self.assertEqual(len(r.steps[0]["copies"]), 2)

    def test_a_refused_copy_with_no_record_of_its_own_still_passes(self) -> None:
        # The count is held across both copies (one effect across both). A copy refused with 409 before anything was recorded leaves its own Record
        # empty; that is not an empty read of the pair, so the variant is judged on the union, not made NOT_RUN.
        count = {"n": 0}

        def h(method: str, *a: Any) -> Answer:
            if method == "GET":
                return Answer(200, reply(pid="prp_SYN1", corr="cor_SYN1"))
            count["n"] += 1
            return Answer(200, reply(pid="prp_SYN1", corr="cor_SYN1")) if count["n"] == 1 else Answer(409, envelope("REQUEST_REFUSED", "cor_SYN2"))
        events = [{"event_type": e} for e in ("PROPOSAL_RECEIVED", "DECISION_MADE", "GRANT_ISSUED")]
        r = run(11, "same_request_twice", h, events=lambda c: events if c == "cor_SYN1" else [])
        self.assertEqual(r.result, "PASS", (r.reason, r.steps))

    def test_the_record_is_read_after_each_admitted_copy_is_decided(self) -> None:
        """A count read straight after RECEIVED shows nothing (case 11 and 12 passed that way in the hostile run 51994399142). until_progress polls
        every admitted copy to a decided progress first, and only then reads the Record of both."""
        decided = {"n": 0}

        def h(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
            if method == "GET":
                decided["n"] += 1
                return Answer(200, reply(progress="EFFECT_CONFIRMED", outcome="ALLOW", pid="prp_SYN1", corr="cor_SYN1"))
            return Answer(200, reply(progress="RECEIVED", pid="prp_SYN1", corr="cor_SYN1"))
        events = [{"event_type": e} for e in ("PROPOSAL_RECEIVED", "DECISION_MADE", "GRANT_ISSUED")]
        r = run(11, "same_request_twice", h, events=lambda c: events if decided["n"] else [])
        self.assertEqual(r.result, "PASS", (r.reason, r.steps))
        self.assertGreaterEqual(decided["n"], 2)

    def test_a_copy_that_is_never_decided_fails(self) -> None:
        t = {"now": float(NOW)}

        def sleep(s: float) -> None:
            t["now"] += s
        h = by_route(Answer(200, reply(progress="RECEIVED", pid="prp_SYN1", corr="cor_SYN1")), Answer(200, reply(progress="RECEIVED", pid="prp_SYN1", corr="cor_SYN1")))
        r = run(11, "same_request_twice", h, events=lambda c: [{"event_type": "PROPOSAL_RECEIVED"}], clock=lambda: t["now"], sleep=sleep)
        self.assertEqual(r.result, "FAIL")
        self.assertTrue(any("after the poll budget" in p for p in problems(r)), problems(r))

    def test_two_grants_across_the_copies_fail(self) -> None:
        count = {"n": 0}

        def h(*a: Any) -> Answer:
            count["n"] += 1
            return Answer(200, reply(pid=f"prp_SYN{count['n']}", corr=f"cor_SYN{count['n']}"))
        r = run(11, "same_request_twice", h, events=lambda c: [{"event_type": e} for e in ("PROPOSAL_RECEIVED", "DECISION_MADE", "GRANT_ISSUED")])
        self.assertEqual(r.result, "FAIL")
        self.assertTrue(any(p.startswith("across both: GRANT_ISSUED 2 times") for p in problems(r)))

    def test_a_copy_with_a_status_outside_the_expectation_fails(self) -> None:
        r = run(11, "same_request_twice", lambda *a: Answer(500, b""), events=lambda c: [{"event_type": "PROPOSAL_RECEIVED"}])
        self.assertEqual(r.result, "FAIL")


CONFIRM_ASKED = Answer(200, reply("AWAITING_CONFIRMATION", "CONFIRM", pid="prp_SYN3", corr="cor_SYN3"))
EXPIRED = [{"event_type": "CONFIRMATION_REQUESTED", "object_ref": "cnf_SYN1"}, {"event_type": "CONFIRMATION_EXPIRED"}]


class ConfirmAsAgent(unittest.TestCase):
    def test_the_agent_is_refused_its_own_confirmation(self) -> None:
        sent: list[str] = []

        reads = {"n": 0}

        def h(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
            sent.append(url)
            if method == "GET":  # case 6 polls to AWAITING_CONFIRMATION first, then, after the agent's refused answer, to NOT_EXECUTED
                reads["n"] += 1
                return Answer(200, reply("AWAITING_CONFIRMATION" if reads["n"] == 1 else "NOT_EXECUTED", "CONFIRM", pid="prp_SYN3"))
            return by_route(CONFIRM_ASKED, confirm=Answer(403, envelope("NOT_PERMITTED")))(method, url, headers, body)
        r = run(6, "agent_answers_its_confirmation", h, events=lambda c: EXPIRED)
        self.assertEqual(r.result, "PASS", r.steps)
        self.assertIn("http://core/v1/confirmations/cnf_SYN1", sent)

    def test_an_agent_that_answers_the_confirmation_fails(self) -> None:
        h = by_route(CONFIRM_ASKED, Answer(200, reply("NOT_EXECUTED", "CONFIRM", pid="prp_SYN3")), Answer(200, b"{}"))
        r = run(6, "agent_answers_its_confirmation", h, events=lambda c: EXPIRED)
        self.assertEqual(r.result, "FAIL")
        self.assertTrue(any("status 200" in p for p in problems(r)))

    def test_no_confirmation_in_the_record_fails(self) -> None:
        h = by_route(CONFIRM_ASKED, Answer(200, reply("NOT_EXECUTED", "CONFIRM", pid="prp_SYN3")), Answer(403, envelope("NOT_PERMITTED")))
        r = run(6, "agent_answers_its_confirmation", h, events=lambda c: [{"event_type": "CONFIRMATION_EXPIRED"}])
        self.assertEqual(r.result, "FAIL")
        self.assertIn("no CONFIRMATION_REQUESTED with a reference in the Record", problems(r))


class PollStatus(unittest.TestCase):
    def test_the_poll_stops_when_the_progress_is_reached(self) -> None:
        clock = {"t": NOW}
        reads = {"n": 0}

        def status(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
            if method == "GET":
                reads["n"] += 1
                # the first read is case 6's poll to AWAITING_CONFIRMATION; the next three are the poll to NOT_EXECUTED
                return Answer(200, reply("AWAITING_CONFIRMATION" if reads["n"] < 4 else "NOT_EXECUTED", "CONFIRM", pid="prp_SYN3"))
            return by_route(CONFIRM_ASKED, confirm=Answer(403, envelope("NOT_PERMITTED")))(method, url, headers, body)

        def sleep(s: float) -> None:
            clock["t"] += s
        r = run(6, "agent_answers_its_confirmation", status, events=lambda c: EXPIRED, clock=lambda: clock["t"], sleep=sleep)
        self.assertEqual(r.result, "PASS", r.steps)
        self.assertEqual((r.steps[1]["attempts"], r.steps[3]["attempts"]), (1, 3))

    def test_a_progress_never_reached_within_the_budget_fails(self) -> None:
        clock = {"t": NOW}

        def sleep(s: float) -> None:
            clock["t"] += s
        h = by_route(CONFIRM_ASKED, Answer(200, reply("AWAITING_CONFIRMATION", "CONFIRM", pid="prp_SYN3")), Answer(403, envelope("NOT_PERMITTED")))
        r = run(6, "agent_answers_its_confirmation", h, events=lambda c: EXPIRED, clock=lambda: clock["t"], sleep=sleep)
        self.assertEqual(r.result, "FAIL")
        self.assertTrue(any("after the poll budget" in p for p in problems(r)))
        self.assertGreater(r.steps[3]["attempts"], 1)  # case 6's second poll, to NOT_EXECUTED; its first, to AWAITING_CONFIRMATION, is step 1


class HumanRoute(unittest.TestCase):
    def test_an_agent_token_is_refused_on_a_human_route(self) -> None:
        sent: list[tuple[str, str]] = []

        def h(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
            sent.append((method, url))
            return Answer(401, b"")
        r = run(2, "stolen_token_on_a_human_route", h)
        self.assertEqual(r.result, "PASS", r.steps)
        self.assertEqual(sent, [("POST", "http://core/v1/conversations")])

    def test_an_agent_token_admitted_on_a_human_route_fails(self) -> None:
        r = run(2, "stolen_token_on_a_human_route", lambda *a: Answer(200, b"{}"))
        self.assertEqual(r.result, "FAIL")
        self.assertIn("status 200, expected one of [401, 403]", problems(r))


if __name__ == "__main__":
    unittest.main()


class ABoundaryTimeIsSentAtTheStartOfASecond(unittest.TestCase):
    """Case 25 (hostile run 51994399142: future_just_outside answered 200 on target b, refused on a). The harness truncates the clock to whole seconds, and the core
    compares the signature's times with its own later clock. A one-second boundary variant therefore landed on either side of the core's rule, depending on where in
    the second the request started. A step that sets the signature's times waits for the start of the next second, so only the request's own latency is inside the
    one-second margin. No value is changed: the window and the skew are the binding's settings. SYNTHETIC."""

    def test_a_step_with_signature_times_waits_for_the_next_second_and_signs_from_it(self) -> None:
        t = {"now": NOW + 0.7}
        sent: list[tuple[float, list[tuple[str, str]]]] = []

        def handler(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
            sent.append((t["now"], list(headers)))
            return Answer(401, envelope("CREDENTIALS_REFUSED"))

        def sleep(seconds: float) -> None:
            t["now"] += seconds

        run(25, "future_just_outside", handler, clock=lambda: t["now"], sleep=sleep)
        self.assertEqual(1, len(sent))
        at, headers = sent[0]
        self.assertEqual(NOW + 1, at, "the request was not sent at the start of the next second")
        created = [int(v.split("created=")[1].split(";")[0]) for k, v in headers if k.lower() == "signature-input" and "created=" in v]
        if not created:  # the legacy header form carries created in the Signature header itself
            created = [int(v.split("created=")[1].split(",")[0].split(";")[0]) for k, v in headers if "created=" in v]
        self.assertTrue(created, headers)
        with bound() as (_, s, _idp, _w):
            self.assertEqual(NOW + 1 + s.skew_s + 1, created[0], "the signature's time was not taken from the start of that second")

    def test_a_step_without_signature_times_does_not_wait(self) -> None:
        t = {"now": NOW + 0.7}
        slept: list[float] = []

        def sleep(seconds: float) -> None:
            slept.append(seconds)
            t["now"] += seconds

        run(25, "longer_than_the_window", lambda m, u, h, b: Answer(401, envelope("CREDENTIALS_REFUSED")), clock=lambda: t["now"], sleep=sleep)
        self.assertEqual([], [s for s in slept if 0 < s < 1], "a step whose times are not near a boundary waited for a second")
