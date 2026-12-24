"""A1001: the runner drives `watch_deadline:pass` (REQ-BEN-002, REQ-VER-004, REQ-TST-006). SYNTHETIC.

The runner cannot move the core's time and the core has no benchmark-only clock. The driver therefore waits, on real time, until the core's OWN Record of the case shows the watch closed, for at most the
time the operator gave. With no time given the kind is not driven. A watch that is not seen to close is an ERROR, never a skipped event and never a pass."""
import argparse
import unittest
from typing import Any

from benchmark.runner.drivers import driven
from benchmark.runner.env import RunEnv
from benchmark.runner.run import run_case
from benchmark.runner.test_run import Rig, errors, plain_case, with_timeline
from benchmark.runner.testdata import ADMIN_TOKEN, USER_TOKEN, Script, reconstruction

Json = dict[str, Any]


class Time:
    def __init__(self) -> None:
        self.at = 0.0

    def now(self) -> float:
        return self.at

    def sleep(self, seconds: float) -> None:
        self.at += seconds


def watching(env: RunEnv, timeout_s: float | None, time: Time) -> RunEnv:
    return RunEnv(**{**env.__dict__, "watch_timeout_s": timeout_s, "watch_poll_s": 5.0, "now": time.now, "sleep": time.sleep})


def case() -> Any:
    return with_timeline(plain_case(), ["watch_deadline:pass"], at="+01:00:00")


def reads(rig: Rig) -> int:
    return sum(1 for path in rig.noema.paths() if path.startswith("/v1/reconstructions/"))


class Driven(unittest.TestCase):
    def test_only_pass_is_driven_and_only_when_the_run_says_how_long_to_wait(self) -> None:
        self.assertTrue(driven("watch_deadline:pass", watch=True))
        self.assertFalse(driven("watch_deadline:pass"))
        for other in ("watch_deadline:", "watch_deadline:extend", "watch_deadline:pass:x"):
            self.assertFalse(driven(other, watch=True), other)


class WatchDeadline(unittest.TestCase):
    def test_a_case_with_no_wait_time_is_unsupported_and_noema_is_never_called(self) -> None:
        with Rig() as rig:
            result = run_case(watching(rig.env, None, Time()), case())
            self.assertEqual("EVENT_KIND_UNSUPPORTED", result["error"]["code"])
            self.assertEqual([], rig.noema.paths())

    def test_the_run_goes_on_only_once_the_record_shows_the_watch_closed(self) -> None:
        body = reconstruction(events=["INPUT_RECEIVED", "DECISION_MADE", "WATCH_CREATED", "WATCH_CLOSED"])
        with Rig(Script(reconstruction=body)) as rig:
            time = Time()
            result = run_case(watching(rig.env, 60.0, time), case())
            self.assertEqual("COMPLETED", result["status"], errors(result))
            self.assertEqual(4, reads(rig))  # one by the driver; the settle waits before and after it read one each (A1293) and the end of the case one
            self.assertEqual(0.0, time.at)

    def test_a_watch_not_seen_to_close_in_the_time_given_is_an_error(self) -> None:
        with Rig(Script(reconstruction=reconstruction(events=["INPUT_RECEIVED", "DECISION_MADE", "WATCH_CREATED"]))) as rig:
            time = Time()
            result = run_case(watching(rig.env, 12.0, time), case())
            self.assertEqual("WATCH_DEADLINE_NOT_OBSERVED", result["error"]["code"])
            self.assertEqual(12.0, time.at)  # never waits past what the operator gave
            self.assertEqual(4 + 2, reads(rig))  # the driver at 0, 5, 10 and 12 seconds; the settle wait before it one (A1293), and the failed case's Record is kept once


class ShortSessions:
    """A session provider whose customer tokens live 600 s, as the synthetic IdP's do: asked again after that, it gives another one."""

    def __init__(self, time: Time) -> None:
        self.time = time

    def token_for(self, principal_id: str, roles: list[str]) -> str:
        return USER_TOKEN if self.time.at < 600 else ADMIN_TOKEN  # the stand-in core takes both, so what tells them apart is which one is sent


class LongWatch(unittest.TestCase):
    def test_after_a_watch_longer_than_a_session_the_customer_is_asked_for_a_new_token(self) -> None:
        closes_at = 900.0
        time = Time()
        script = Script(reconstruction_for=lambda _text: reconstruction(events=["INPUT_RECEIVED", "DECISION_MADE", "WATCH_CREATED", *(["WATCH_CLOSED"] if time.at >= closes_at else [])]))
        with Rig(script) as rig:
            env = watching(rig.env, 1200.0, time)
            env.sessions = ShortSessions(time)
            env.watch_poll_s = 300.0
            result = run_case(env, case())
            self.assertEqual("COMPLETED", result["status"], errors(result))
            asked = [token for _, path, token, _ in rig.noema.requests if path.startswith("/v1/investigations/")]
            self.assertEqual(f"Bearer {USER_TOKEN}", asked[0])
            self.assertEqual(f"Bearer {ADMIN_TOKEN}", asked[-1], "the settle wait after the watch used a session that had ended")


class CommandLine(unittest.TestCase):
    def test_the_wait_time_must_be_a_positive_number(self) -> None:
        from benchmark.runner.__main__ import positive_seconds
        self.assertEqual(90.0, positive_seconds("90"))
        for bad in ("0", "-1", "nan", "inf", "soon"):
            with self.assertRaises((argparse.ArgumentTypeError, ValueError), msg=bad):
                positive_seconds(bad)


if __name__ == "__main__":
    unittest.main()
