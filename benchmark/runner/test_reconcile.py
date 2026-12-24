"""UND-GW1, A1663: the exposure read after the watch window has passed and the sweeper has run. SYNTHETIC; no stack, no oracle or held-out material."""
import json
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from typing import Any

from benchmark.runner import reconcile

Json = dict[str, Any]


def watch_body(*closes: str, tenant: str = "ten_alpha") -> Json:
    return {"tenant_id": tenant, "payloads": [{"record_event_id": f"recev_{n}", "event_type": "POST_REMEDY_WATCH_OPENED", "payload": {"closes_at": c, "decision_id": "dec_1"}}
                                              for n, c in enumerate(closes)]}


def run_dir(cases: dict[str, Json], stamped: bool = False) -> Path:
    d = Path(tempfile.mkdtemp())
    doc: Json = {c: {"initial": b} for c, b in cases.items()}
    (d / "reconstructions.json").write_text(json.dumps({"cases": doc, "stamp": {"run_id": "r"}} if stamped else doc))
    (d / "correlations.json").write_text(json.dumps({c: f"cor_{c}" for c in cases}))
    return d


def exposure_events(released: bool) -> list[Json]:
    reserved = {"event_id": "e1", "event_type": "EXPOSURE_RESERVED", "payload": {"decision_id": "dec_1", "unit": "U", "magnitude": 5, "used_magnitude": 5, "limit_magnitude": 9}}
    freed = {"event_id": "e2", "event_type": "EXPOSURE_RELEASED", "payload": {"decision_id": "dec_1", "unit": "U", "magnitude": 5, "reason": "WATCH_CLOSED", "used_magnitude": 0, "limit_magnitude": 9}}
    return [reserved, freed] if released else [reserved]


class Api:
    """Serves each read in turn: the n-th round of reads gets the n-th answer."""

    def __init__(self, rounds: list[bool], per_round: int) -> None:
        self.rounds, self.per_round, self.reads, self.recorder = rounds, per_round, 0, None

    def reconstruction(self, token: str, correlation_id: str) -> Json:
        released = self.rounds[min(self.reads // self.per_round, len(self.rounds) - 1)]
        self.reads += 1
        return {"events": exposure_events(released)}


class Sessions:
    tenant_id = "ten_alpha"

    def token_for(self, principal: str, roles: list[str]) -> str:
        return "synthetic-token-not-a-secret"


class Recorder:
    appended: list[Path] = []

    def begin(self, case: str) -> None:
        pass

    def end(self, case: str, correlation_id: str) -> None:
        pass

    def append(self, path: Path) -> None:
        Recorder.appended.append(path)


class ClosesAt(unittest.TestCase):
    def test_the_latest_closes_at_of_any_case_is_named_and_a_run_with_no_watch_names_none(self) -> None:
        run = run_dir({"A": watch_body("2026-10-04T08:42:46.418Z", "2026-10-04T08:50:00Z"), "B": watch_body("2026-10-04T08:46:22.9Z"), "C": watch_body()})
        self.assertEqual("2026-10-04T08:50:00Z", reconcile.latest_closes_at(run))
        self.assertEqual("2026-10-04T08:50:00Z", reconcile.latest_closes_at(run_dir({"A": watch_body("2026-10-04T08:50:00Z")}, stamped=True)))
        self.assertIsNone(reconcile.latest_closes_at(run_dir({"C": watch_body()})))

    def test_a_watch_without_a_contract_time_is_refused_never_skipped(self) -> None:
        for bad in ("yesterday", None):
            body = watch_body("2026-10-04T08:50:00Z")
            body["payloads"][0]["payload"]["closes_at"] = bad
            with self.assertRaises(ValueError):
                reconcile.latest_closes_at(run_dir({"A": body}))


class Exposure(unittest.TestCase):
    def setUp(self) -> None:
        saved = {name: getattr(reconcile, name) for name in ("parse", "RequestRecorder")}
        self.real_recorder = saved["RequestRecorder"]
        setattr(reconcile, "parse", lambda body: SimpleNamespace(with_payloads=body["events"]))  # the exposure events stand for a served Record
        setattr(reconcile, "RequestRecorder", Recorder)
        Recorder.appended = []
        for name, value in saved.items():
            self.addCleanup(setattr, reconcile, name, value)

    def drive(self, rounds: list[bool], budget_s: float) -> tuple[Json, int, list[float]]:
        run = run_dir({"A": watch_body("2026-10-04T08:50:00Z"), "B": watch_body()})
        slept: list[float] = []
        clock = [0.0]

        def sleep(s: float) -> None:
            slept.append(s)
            clock[0] += s

        entries, n = reconcile.reconciled_exposure(run, Api(rounds, 2), Sessions(), settle_s=15, poll_s=5, budget_s=budget_s, sleep=sleep, now=lambda: clock[0])  # type: ignore[arg-type]
        self.assertEqual([run / "reconcile-requests.jsonl"], Recorder.appended, "every read is recorded beside the run, never in the stamped requests.jsonl")
        return entries, n, slept

    def test_the_real_recorder_writes_its_own_file_beside_a_run_that_has_none_yet(self) -> None:
        # gw1-run-93 and gw1-run-94: every stack reconcile ended "failed: ValueError", since the record was appended to a file nobody had written; the fake recorder above hid it.
        setattr(reconcile, "RequestRecorder", self.real_recorder)
        run = run_dir({"A": watch_body("2026-10-04T08:50:00Z"), "B": watch_body()})
        api = Api([True], 2)
        original = api.reconstruction

        def recorded(token: str, correlation_id: str) -> Json:
            api.recorder.record("GET", "/v1/reconstructions/{correlation_id}", 200, correlation_id=correlation_id)  # type: ignore[attr-defined]
            return original(token, correlation_id)

        api.reconstruction = recorded  # type: ignore[method-assign]
        entries, n = reconcile.reconciled_exposure(run, api, Sessions(), settle_s=1, poll_s=1, budget_s=5, sleep=lambda s: None, now=lambda: 0.0)  # type: ignore[arg-type]
        self.assertEqual((1, {"RECONCILED"}), (n, {e["state"] for e in entries.values()}))
        lines = [json.loads(x) for x in (run / "reconcile-requests.jsonl").read_text().splitlines()]
        self.assertEqual([("A", "cor_A"), ("B", "cor_B")], [(x["case_id"], x["correlation_id"]) for x in lines])
        self.assertEqual({"reconstruction"}, {x["kind"] for x in lines})
        self.assertFalse((run / "requests.jsonl").exists(), "the reconcile's reads never go into the stamped requests.jsonl")

    def test_the_settle_wait_comes_before_the_first_read_and_a_reconciled_run_reads_once(self) -> None:
        entries, n, slept = self.drive([True], budget_s=60)
        self.assertEqual((1, [15]), (n, slept))
        self.assertEqual({"RECONCILED"}, {e["state"] for e in entries.values()})

    def test_an_open_case_is_read_again_until_it_closes(self) -> None:
        entries, n, slept = self.drive([False, False, True], budget_s=60)
        self.assertEqual((3, [15, 5, 5]), (n, slept))
        self.assertEqual({"RECONCILED"}, {e["state"] for e in entries.values()})

    def test_a_case_still_open_when_the_budget_is_spent_is_written_open_a_real_finding(self) -> None:
        entries, n, _ = self.drive([False], budget_s=12)
        self.assertEqual(4, n)
        self.assertEqual({"OPEN"}, {e["state"] for e in entries.values()})


class Cli(unittest.TestCase):
    def test_exposure_without_its_waits_or_session_is_refused_or_not_run(self) -> None:
        run = run_dir({"A": watch_body()})
        self.assertEqual(2, reconcile.main(["exposure", "--run", str(run), "--out", str(run / "x.json"), "--api-url", "http://core:8080"]))
        self.assertEqual(3, reconcile.main(["exposure", "--run", str(run), "--out", str(run / "x.json"), "--api-url", "http://core:8080", "--settle-s", "15", "--poll-s", "5", "--budget-s", "60"]))
        self.assertEqual(2, reconcile.main(["closes-at", "--run", str(run / "missing")]))
        self.assertEqual(0, reconcile.main(["closes-at", "--run", str(run)]))


if __name__ == "__main__":
    unittest.main()
