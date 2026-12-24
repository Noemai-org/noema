"""GW1 (A1668, noema#1516): each case's world starts at a fixed instant of the suite, the same in both legs, and the host is moved forward to it before the case. SYNTHETIC.

gw1-run-96: BEN-STATE-0952's claim rendered the transaction's time as one minute in leg A and the next in leg B, because the loader read the host clock to date the case's world
(benchmark/fixtures/loader.py, `derive(fixture, self._start())` with the host's time) and each leg reached the case a few seconds apart."""

import json
import os
import tempfile
import threading
import unittest
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Any

from benchmark.fixtures import standin
from benchmark.fixtures.loader import StandInFixtureLoader
from benchmark.fixtures.test_standin import fixture
from benchmark.runner import run as run_module
from benchmark.runner.caseclock import CASE_LEAD_S, CASE_SLOT_S, CaseClockError, HostCaseClock, instant
from benchmark.runner.faultplan import CLOCK_START
from benchmark.runner.run import run_case
from benchmark.runner.test_run import Rig, plain_case
from benchmark.runner.testdata import Script, reconstruction

Json = dict[str, Any]

FIXTURE: Json = fixture(age_minutes=37)  # SYNTHETIC: one transaction 37 minutes before the case starts


def frozen_at(moment: datetime) -> Any:
    """A `datetime` whose `now` is this host instant; everything else is the real class."""
    class Frozen(datetime):
        @classmethod
        def now(cls, tz: Any = None) -> Any:
            return moment if tz is None else moment.astimezone(tz)
    return Frozen


class Host:
    """The host side of the handshake (tools/ci/gw1_lease_keeper.sh): answers each request with the given verdict."""

    def __init__(self, directory: Path, verdict: str = "MOVED") -> None:
        self.dir, self.verdict, self.seen = directory, verdict, []  # type: ignore[var-annotated]
        self._stop = threading.Event()
        self._thread = threading.Thread(target=self._serve, daemon=True)

    def __enter__(self) -> "Host":
        self._thread.start()
        return self

    def __exit__(self, *exc: Any) -> None:
        self._stop.set()
        self._thread.join(5)

    def _serve(self) -> None:
        last = ""
        while not self._stop.is_set():
            try:
                asked = (self.dir / "request").read_text().strip()
            except FileNotFoundError:
                asked = ""
            if asked and asked != last:
                last = asked
                self.seen.append(asked)
                (self.dir / "ack.tmp").write_text(f"{asked} {self.verdict}\n")
                os.replace(self.dir / "ack.tmp", self.dir / "ack")
            self._stop.wait(0.01)


class Instants(unittest.TestCase):
    def test_each_case_has_a_fixed_mid_minute_instant_a_slot_after_the_one_before(self) -> None:
        first = datetime.fromisoformat(instant(0))
        self.assertEqual(first, datetime.fromisoformat(CLOCK_START) + timedelta(seconds=CASE_LEAD_S), "derived from the suite's own fixed start, never from the host")
        for k in range(12):
            at = datetime.fromisoformat(instant(k))
            self.assertEqual(30, at.second, "thirty seconds past a minute: a few milliseconds of drift between the move and the load never reach another minute")
            self.assertEqual(at - first, timedelta(seconds=k * CASE_SLOT_S))
            self.assertEqual(datetime.fromisoformat(CLOCK_START).utcoffset(), at.utcoffset())
        self.assertEqual(instant(3), instant(3), "the same in every leg")

    def test_a_negative_ordinal_is_refused(self) -> None:
        with self.assertRaises(ValueError):
            instant(-1)


class Handshake(unittest.TestCase):
    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = Path(tmp.name) / "case-clock"

    def test_the_host_is_asked_to_move_forward_to_the_case_s_instant_and_the_case_starts_there(self) -> None:
        clock = HostCaseClock(self.dir)
        self.dir.mkdir()
        with Host(self.dir) as host:
            self.assertEqual(instant(0), clock.move_to())
            self.assertEqual(instant(0), clock.current())
            self.assertEqual(instant(1), clock.move_to())
            self.assertEqual(instant(1), clock.current())
        self.assertEqual([f"0 {instant(0)}", f"1 {instant(1)}"], host.seen, "each world the run loads (a case, a variant, a fill) has the next instant, in the same order in every leg")

    def test_an_instant_the_host_has_already_passed_is_an_error_of_the_case_never_a_move_back(self) -> None:
        clock = HostCaseClock(self.dir)
        self.dir.mkdir()
        with Host(self.dir, "PASSED") as host:
            with self.assertRaises(CaseClockError) as raised:
                clock.move_to()
            host.verdict = "MOVED"
            self.assertEqual(instant(1), clock.move_to(), "a refused move still uses its ordinal, so the next world keeps its own instant")
        self.assertEqual("CASE_CLOCK_PASSED", raised.exception.code)
        clock2 = HostCaseClock(self.dir / "other")
        with self.assertRaises(CaseClockError) as none:
            clock2.current()
        self.assertEqual("CASE_CLOCK_NOT_MOVED", none.exception.code, "no world is dated before its instant is reached")

    def test_a_host_outside_the_synthetic_span_is_an_error_of_the_case(self) -> None:
        clock = HostCaseClock(self.dir)
        self.dir.mkdir()
        with Host(self.dir, "NOT_IN_SPAN"):
            with self.assertRaises(CaseClockError) as raised:
                clock.move_to()
        self.assertEqual("CASE_CLOCK_NOT_IN_SPAN", raised.exception.code)

    def test_an_unanswered_request_is_an_error_of_the_case_after_a_bounded_wait(self) -> None:
        ticks = iter(range(1000))
        clock = HostCaseClock(self.dir, wait_s=5, sleep=lambda s: None, monotonic=lambda: float(next(ticks)))
        with self.assertRaises(CaseClockError) as raised:
            clock.move_to()
        self.assertEqual("CASE_CLOCK_UNANSWERED", raised.exception.code)

    def test_an_answer_to_another_request_is_not_taken_for_this_one(self) -> None:
        ticks = iter(range(1000))
        clock = HostCaseClock(self.dir, wait_s=5, sleep=lambda s: None, monotonic=lambda: float(next(ticks)))
        self.dir.mkdir()
        (self.dir / "ack").write_text(f"1 {instant(1)} MOVED\n")
        with self.assertRaises(CaseClockError) as raised:
            clock.move_to()
        self.assertEqual("CASE_CLOCK_UNANSWERED", raised.exception.code)


class TheCaseWorld(unittest.TestCase):
    """A1668's red test: the same case loaded at two host instants a minute apart gets the same transaction time."""

    def _payload(self, host: datetime, directory: Path) -> Json:
        cred = directory / "cred"
        cred.write_text("synthetic-credential\n")
        clock = HostCaseClock(directory / "case-clock")
        (directory / "case-clock").mkdir(exist_ok=True)
        loader = StandInFixtureLoader("http://127.0.0.1:9", cred, start=clock.current)
        sent: list[Json] = []

        class Client:
            def request(self, method: str, route: str, body: Json) -> None:
                sent.append(json.loads(json.dumps(body)))

        loader._client = Client()  # type: ignore[assignment]
        real = getattr(standin, "datetime")
        setattr(standin, "datetime", frozen_at(host))  # the host's clock at this instant, for everything in the stand-in that reads it
        try:
            with Host(directory / "case-clock"):
                clock.move_to()
                loader.load(FIXTURE)
        finally:
            setattr(standin, "datetime", real)
        return sent[0]

    def test_a_case_loaded_at_two_host_instants_a_minute_apart_has_the_same_transaction_time(self) -> None:
        host = datetime(2026, 10, 1, 8, 51, 59, 700000, tzinfo=timezone.utc)  # 400 ms before a minute: the instant of gw1-run-96's leg A, give or take
        with tempfile.TemporaryDirectory() as a, tempfile.TemporaryDirectory() as b:
            first = self._payload(host, Path(a))
            second = self._payload(host + timedelta(minutes=1), Path(b))
        self.assertEqual(first, second, "the case's world is the same whenever the host reaches it")
        occurred = first["candidates"]["usr_aa"][0]["occurred_at"]  # the transaction's time, the one the claim renders
        self.assertEqual(datetime.fromisoformat(instant(0)) - timedelta(minutes=37), datetime.fromisoformat(occurred.replace("Z", "+00:00")))


class FakeCaseClock:
    def __init__(self, at: str) -> None:
        self.at, self.moved = at, []  # type: ignore[var-annotated]

    def move_to(self) -> str:
        self.moved.append(self.at)
        return self.at

    def current(self) -> str:
        return self.at


class TheRunner(unittest.TestCase):
    def test_with_a_case_clock_the_runner_never_reads_the_host_clock_for_a_case_s_start(self) -> None:
        lc = plain_case()
        at = instant(4)
        with Rig(Script(reconstruction=reconstruction("ALLOW", claims=[{"text": "completed", "bound_fact_status": "KNOWN"}]))) as rig:
            rig.env.case_clock = FakeCaseClock(at)
            starts: list[str] = []
            real_split, real_host = getattr(run_module, "split_plan"), getattr(run_module, "host_start")

            def split(*args: Any, **kwargs: Any) -> Any:
                starts.append(kwargs["start"])
                return real_split(*args, **kwargs)

            def host(now: Any = None) -> str:
                raise AssertionError("the host clock was read")

            setattr(run_module, "split_plan", split)
            setattr(run_module, "host_start", host)
            try:
                result = run_case(rig.env, lc)
            finally:
                setattr(run_module, "split_plan", real_split)
                setattr(run_module, "host_start", real_host)
        self.assertEqual("COMPLETED", result["status"], result.get("error"))
        self.assertEqual([at], rig.env.case_clock.moved, "moved once, before the case")
        self.assertEqual([at], starts, "the targets' faults start at the case's instant")

    def test_a_case_clock_that_cannot_move_makes_the_case_an_error_with_its_code(self) -> None:
        lc = plain_case()

        class Refusing(FakeCaseClock):
            def move_to(self) -> str:
                raise CaseClockError("CASE_CLOCK_PASSED", "the host is already past the case's instant")

        with Rig() as rig:
            rig.env.case_clock = Refusing(instant(0))
            result = run_case(rig.env, lc)
        self.assertEqual("ERROR", result["status"])
        self.assertEqual("CASE_CLOCK_PASSED", result["error"]["code"])

    def test_without_a_case_clock_the_runner_is_unchanged(self) -> None:
        from benchmark.runner.env import RunEnv
        self.assertIsNone(RunEnv.__dataclass_fields__["case_clock"].default, "no case clock unless --case-clock is given: the start is the host's, as before")


if __name__ == "__main__":
    unittest.main()


class TheCommand(unittest.TestCase):
    def test_case_clock_makes_the_stand_in_date_each_world_from_the_case_s_instant(self) -> None:
        import io
        from contextlib import redirect_stdout

        from benchmark.runner.__main__ import main
        from benchmark.runner.test_suite import suite_dir
        seen: list[Any] = []
        with tempfile.TemporaryDirectory() as tmp:
            cred = Path(tmp) / "cred"
            cred.write_text("bench-credential\n")
            base = ["--suite", str(suite_dir()), "--out", str(Path(tmp) / "out"), "--bench-credential-file", str(cred), "--only", "BEN-CLEAN-0001", "--standin-url", "http://127.0.0.1:9"]
            with redirect_stdout(io.StringIO()):
                main([*base, "--case-clock", str(Path(tmp) / "case-clock")], runner=lambda env, *a, **k: seen.append(env))
                main(base, runner=lambda env, *a, **k: seen.append(env))
        with_clock, without = seen
        self.assertIsInstance(with_clock.case_clock, HostCaseClock)
        self.assertEqual(with_clock.case_clock.current, with_clock.fixtures._start, "the loader's start is the case's instant, never the host's time")
        self.assertIsNone(without.case_clock)
        self.assertIs(standin.host_start, without.fixtures._start, "without --case-clock nothing changes")
