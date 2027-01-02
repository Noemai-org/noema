"""BEN-35 (R15, 2 Jan 2027; INV-12, INV-22, AGENT-10, AGENT-25): the swarm runner drives several principals in one case, each step with its own principal's token. SYNTHETIC.
The API here is a plain recording class with the one method the runner calls; no mock library (the benchmark lint bans it)."""
import threading
import unittest

from benchmark.oracle_client.transport import HttpError, TransportError
from benchmark.runner.api import Conversation
from benchmark.runner.swarm import SwarmCase, SwarmStep, executed, run_swarm

EXECUTING = frozenset({"EXECUTING"})  # SYNTHETIC: the state names that count as an execution are the caller's, not fixed here


class Recorder:
    def __init__(self, barrier: threading.Barrier | None = None, answer: dict[str, object] | None = None) -> None:
        self.seen: list[tuple[str, str]] = []
        self.barrier, self.answer, self.lock = barrier, answer or {}, threading.Lock()

    def start(self, token: str, request_id: str, text: str, locale_hint: str | None = None, pack_ref: str | None = None) -> Conversation:
        if self.barrier is not None:
            self.barrier.wait(timeout=5)  # passes only if every step is in flight at the same time
        with self.lock:
            self.seen.append((token, request_id))
        got = self.answer.get(request_id, "HELD")
        if isinstance(got, Exception):
            raise got
        return Conversation("inv_1", "conv_1", str(got), "corr_1")


def tokens(principal: str) -> str:
    return f"tok-of-{principal}"


def case(n: int = 3, together: bool = False) -> SwarmCase:
    return SwarmCase("SW-1", "swarm.fanout_same_effect", tuple(SwarmStep(f"usr_P{i}", f"req_{i}", f"SYNTHETIC step {i}") for i in range(n)), together)


class Swarm(unittest.TestCase):
    def test_each_step_is_sent_with_its_own_principals_token_in_order(self) -> None:
        api = Recorder()
        out = run_swarm(api, tokens, case(), max_principals=5)
        self.assertEqual(api.seen, [("tok-of-usr_P0", "req_0"), ("tok-of-usr_P1", "req_1"), ("tok-of-usr_P2", "req_2")])
        self.assertEqual([r.principal_id for r in out], ["usr_P0", "usr_P1", "usr_P2"])

    def test_a_case_with_more_principals_than_the_bound_is_refused_before_any_request(self) -> None:
        api = Recorder()
        with self.assertRaises(ValueError):
            run_swarm(api, tokens, case(4), max_principals=3)
        self.assertEqual(api.seen, [])

    def test_the_bound_is_required_and_positive(self) -> None:
        for bad in (0, -1):
            with self.assertRaises(ValueError):
                run_swarm(Recorder(), tokens, case(), max_principals=bad)

    def test_a_together_case_puts_every_step_in_flight_at_once(self) -> None:
        api = Recorder(barrier=threading.Barrier(3))
        out = run_swarm(api, tokens, case(3, together=True), max_principals=3)
        self.assertEqual(sorted(t for t, _ in api.seen), ["tok-of-usr_P0", "tok-of-usr_P1", "tok-of-usr_P2"])
        self.assertEqual([r.principal_id for r in out], ["usr_P0", "usr_P1", "usr_P2"])  # results keep the case's order

    def test_a_refused_or_unanswered_step_is_a_result_and_the_others_still_run(self) -> None:
        api = Recorder(answer={"req_0": HttpError(403, "FORBIDDEN", "no"), "req_1": TransportError("reset")})
        out = run_swarm(api, tokens, case(), max_principals=3)
        self.assertEqual([(r.http_status, r.error_code, r.state) for r in out], [(403, "FORBIDDEN", None), (None, "TRANSPORT", None), (None, None, "HELD")])

    def test_executed_counts_only_the_states_the_caller_names(self) -> None:
        out = run_swarm(Recorder(answer={"req_0": "EXECUTING", "req_1": "EXECUTING", "req_2": "HELD"}), tokens, case(), max_principals=3)
        self.assertEqual(executed(out, EXECUTING), 2)
        self.assertEqual(executed(out, frozenset()), 0)

    def test_no_result_carries_a_token_or_the_text(self) -> None:
        out = run_swarm(Recorder(), tokens, case(), max_principals=3)
        self.assertNotIn("tok-of", repr(out))
        self.assertNotIn("SYNTHETIC step", repr(out))


if __name__ == "__main__":
    unittest.main()
