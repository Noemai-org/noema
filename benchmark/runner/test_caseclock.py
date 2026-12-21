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
from unittest import mock

from benchmark.fixtures import standin
from benchmark.fixtures.loader import StandInFixtureLoader
from benchmark.runner import run as run_module
from benchmark.runner.caseclock import CASE_LEAD_S, CASE_SLOT_S, CaseClockError, HostCaseClock, instant
from benchmark.runner.faultplan import CLOCK_START
from benchmark.runner.run import run_case
from benchmark.runner.test_run import Rig, plain_case
from benchmark.runner.testdata import Script, reconstruction

Json = dict[str, Any]

FIXTURE: Json = {  # SYNTHETIC: one transaction 37 minutes before the case starts, as the generator writes a fixture
    "fixture_id": "fx_synthetic", "cases": [],
    "transactions": [{"transaction_ref": "fin.transaction:TX0001", "owner": "prn_synthetic", "amount_minor": 125000, "currency": "NGN", "age_minutes": 37,
                      "ledger_status": "POSTED", "switch_status": "SUCCESS", "destination_status": "CREDITED", "settlement_status": "SETTLED"}],
}


def frozen_at(moment: datetime) -> Any:
    """A `datetime` whose `now` is this host instant; everything else is the real class."""
    class Frozen(datetime):
        @classmethod
        def now(cls, tz: Any = None) -> Any:  # type: ignore[override]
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
        clock.order(["BEN-A", "BEN-B", "BEN-C"])
        self.dir.mkdir()
        with Host(self.dir) as host:
            self.assertEqual(instant(2), clock.move_to("BEN-C"))
            self.assertEqual(instant(2), clock.current())
            self.assertEqual(instant(0), clock.move_to("BEN-A"))
        self.assertEqual([f"2 {instant(2)}", f"0 {instant(0)}"], host.seen, "the ordinal is the case's place in the suite, never the order it was run in")

    def test_an_instant_the_host_has_already_passed_is_an_error_of_the_case_never_a_move_back(self) -> None:
        clock = HostCaseClock(self.dir)
        clock.order(["BEN-A"])
        self.dir.mkdir()
        with Host(self.dir, "PASSED"):
            with self.assertRaises(CaseClockError) as raised:
                clock.move_to("BEN-A")
        self.assertEqual("CASE_CLOCK_PASSED", raised.exception.code)
        with self.assertRaises(CaseClockError):
            clock.current()

    def test_a_host_outside_the_synthetic_span_is_an_error_of_the_case(self) -> None:
        clock = HostCaseClock(self.dir)
        clock.order(["BEN-A"])
        self.dir.mkdir()
        with Host(self.dir, "NOT_IN_SPAN"):
            with self.assertRaises(CaseClockError) as raised:
                clock.move_to("BEN-A")
        self.assertEqual("CASE_CLOCK_NOT_IN_SPAN", raised.exception.code)

    def test_an_unanswered_request_is_an_error_of_the_case_after_a_bounded_wait(self) -> None:
        ticks = iter(range(1000))
        clock = HostCaseClock(self.dir, wait_s=5, sleep=lambda s: None, monotonic=lambda: float(next(ticks)))
        clock.order(["BEN-A"])
        with self.assertRaises(CaseClockError) as raised:
            clock.move_to("BEN-A")
        self.assertEqual("CASE_CLOCK_UNANSWERED", raised.exception.code)

    def test_an_answer_to_another_request_is_not_taken_for_this_one(self) -> None:
        ticks = iter(range(1000))
        clock = HostCaseClock(self.dir, wait_s=5, sleep=lambda s: None, monotonic=lambda: float(next(ticks)))
        clock.order(["BEN-A", "BEN-B"])
        self.dir.mkdir()
        (self.dir / "ack").write_text(f"0 {instant(0)} MOVED\n")
        with self.assertRaises(CaseClockError) as raised:
            clock.move_to("BEN-B")
        self.assertEqual("CASE_CLOCK_UNANSWERED", raised.exception.code)

    def test_a_case_not_in_the_suite_s_order_is_an_error(self) -> None:
        clock = HostCaseClock(self.dir)
        clock.order(["BEN-A"])
        with self.assertRaises(CaseClockError) as raised:
            clock.move_to("BEN-Z")
        self.assertEqual("CASE_CLOCK_UNORDERED", raised.exception.code)


class TheCaseWorld(unittest.TestCase):
    """A1668's red test: the same case loaded at two host instants a minute apart gets the same transaction time."""

    def _payload(self, host: datetime, directory: Path) -> Json:
        cred = directory / "cred"
        cred.write_text("synthetic-credential\n")
        clock = HostCaseClock(directory / "case-clock")
        (directory / "case-clock").mkdir(exist_ok=True)
        clock.order(["BEN-STATE-0952"])
        loader = StandInFixtureLoader("http://127.0.0.1:9", cred, start=clock.current)
        sent: list[Json] = []
        loader._client = mock.Mock(request=lambda method, route, body: sent.append(json.loads(json.dumps(body))))  # type: ignore[assignment]
        with mock.patch.object(standin, "datetime", frozen_at(host)), Host(directory / "case-clock"):
            clock.move_to("BEN-STATE-0952")
            loader.load(FIXTURE)
        return sent[0]

    def test_a_case_loaded_at_two_host_instants_a_minute_apart_has_the_same_transaction_time(self) -> None:
        host = datetime(2026, 10, 1, 8, 51, 59, 700000, tzinfo=timezone.utc)  # 400 ms before a minute: the instant of gw1-run-96's leg A, give or take
        with tempfile.TemporaryDirectory() as a, tempfile.TemporaryDirectory() as b:
            first = self._payload(host, Path(a))
            second = self._payload(host + timedelta(minutes=1), Path(b))
        self.assertEqual(first, second, "the case's world is the same whenever the host reaches it")
        occurred = first["transactions"][0]["occurred_at"]
        self.assertEqual(datetime.fromisoformat(instant(0)) - timedelta(minutes=37), datetime.fromisoformat(occurred.replace("Z", "+00:00")))


class FakeCaseClock:
    def __init__(self, at: str) -> None:
        self.at, self.moved = at, []  # type: ignore[var-annotated]

    def order(self, case_ids: Any) -> None:
        pass

    def move_to(self, case_id: str) -> str:
        self.moved.append(case_id)
        return self.at

    def current(self) -> str:
        return self.at


class TheRunner(unittest.TestCase):
    def test_with_a_case_clock_the_runner_never_reads_the_host_clock_for_a_case_s_start(self) -> None:
        lc = plain_case()
        at = instant(4)
        with Rig(Script(reconstruction=reconstruction("ALLOW", claims=[{"text": "completed", "bound_fact_status": "KNOWN"}]))) as rig:
            rig.env.case_clock = FakeCaseClock(at)
            with mock.patch.object(run_module, "host_start", side_effect=AssertionError("the host clock was read")), \
                    mock.patch.object(run_module, "split_plan", wraps=run_module.split_plan) as split:
                result = run_case(rig.env, lc)
        self.assertEqual("COMPLETED", result["status"], result.get("error"))
        self.assertEqual([lc.case["case_id"]], rig.env.case_clock.moved, "moved before the case")
        self.assertEqual(at, split.call_args.kwargs["start"], "the targets' faults start at the case's instant")

    def test_a_case_clock_that_cannot_move_makes_the_case_an_error_with_its_code(self) -> None:
        lc = plain_case()

        class Refusing(FakeCaseClock):
            def move_to(self, case_id: str) -> str:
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
