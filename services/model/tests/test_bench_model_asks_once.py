"""BEN-12 (A2166, A2172; UND-15, UND-16; AGENT-12): the G2 run asks the provider for one request once. Two cases of the suite can send the same bytes (the same words about the same kind of target); a replay holds one
answer for a request, so a second bought answer is money for a file the reduction throws away, or worse, for a second answer to one question. SYNTHETIC."""
import asyncio
import json
import sys
import tempfile
import unittest
from datetime import UTC, datetime
from importlib import import_module
from pathlib import Path
from types import SimpleNamespace
from typing import Any

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT))

from benchmark.bakeoff.budget import BudgetGuard  # type: ignore[import-not-found,unused-ignore]  # noqa: E402
from benchmark.compile_acceptance import build, requests  # type: ignore[import-not-found,unused-ignore]  # noqa: E402
from benchmark.compile_acceptance.build import RecordingTransport  # type: ignore[import-not-found,unused-ignore]  # noqa: E402
from benchmark.compile_acceptance.record_only import load_g2  # type: ignore[import-not-found,unused-ignore]  # noqa: E402
from benchmark.compile_acceptance.recording import Recorder  # type: ignore[import-not-found,unused-ignore]  # noqa: E402

RUN_CAP, PRIOR = 900_000, 2_790_475  # A2166, A2172; the spend the workflow is started with


class Provider:
    """Numbers its answers, so a test sees which one a caller was given."""

    def __init__(self, status: int = 200) -> None:
        self.status = status
        self.sent: list[bytes] = []

    async def post(self, url: str, headers: Any, body: bytes, timeout_s: float, max_bytes: int) -> Any:
        self.sent.append(body)
        return import_module("noema_model.providers.llm.base").HttpResponse(status=self.status, body=json.dumps({"n": len(self.sent)}).encode())


class OneAnswerForOneRequest(unittest.TestCase):
    def world(self, status: int = 200, *, once: bool = True) -> tuple[RecordingTransport, Provider, BudgetGuard, Path]:
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        provider, guard = Provider(status), BudgetGuard(limit_micros=10**9, spent_micros=0)
        recorder = Recorder(Path(folder.name), "run", "openai", "m", lambda: datetime(2026, 12, 26, tzinfo=UTC))
        return RecordingTransport(provider, guard, recorder, input_micro_per_mtok=1, output_micro_per_mtok=1, max_output_tokens=1, once=once), provider, guard, Path(folder.name) / "recordings"

    def turn(self, transport: RecordingTransport, *bodies: bytes, finished: bool = True) -> list[int]:
        transport.begin_turn()
        got = [json.loads(asyncio.run(transport.post("https://x.example/v1", {}, b, 1.0, 1000)).body)["n"] for b in bodies]
        if finished:
            transport.finish_turn()
        return got

    def test_a_request_a_finished_turn_was_answered_is_not_sent_paid_or_recorded_again(self) -> None:
        transport, provider, guard, recordings = self.world()
        self.assertEqual(self.turn(transport, b"a", b"b"), [1, 2])
        spent = guard.spent_micros
        self.assertEqual(self.turn(transport, b"b", b"c", b"a"), [2, 3, 1])
        self.assertEqual((provider.sent, transport.calls, len(list(recordings.glob("rec-*.json")))), ([b"a", b"b", b"c"], 3, 3))
        self.assertGreater(guard.spent_micros, spent, "the new request is paid for")

    def test_a_repeat_inside_one_turn_is_sent(self) -> None:
        transport, provider, _, _ = self.world()
        self.assertEqual(self.turn(transport, b"a", b"a"), [1, 2])  # the model side asks again because it could not use the first answer

    def test_the_answers_of_a_turn_that_failed_are_not_given_to_another(self) -> None:
        transport, _, _, _ = self.world()
        self.turn(transport, b"a", finished=False)
        self.turn(transport, b"b")  # a turn that finishes keeps its own answers, not those of the one before it
        self.assertEqual(self.turn(transport, b"a"), [3])

    def test_an_answer_that_is_no_success_is_never_reused(self) -> None:
        transport, _, _, _ = self.world(status=500)
        self.turn(transport, b"a")
        self.assertEqual(self.turn(transport, b"a"), [2])

    def test_every_other_run_sends_each_request_as_before(self) -> None:
        transport, _, _, _ = self.world(once=False)
        self.turn(transport, b"a")
        self.assertEqual(self.turn(transport, b"a"), [2])


class TheG2Run(unittest.TestCase):
    def test_the_whole_suite_fits_in_the_approved_amount_and_buys_each_request_once(self) -> None:
        """The price the dry run prints is what the run can spend: each different request, at its longest possible reply."""
        inputs, rows = load_g2(), []
        for item_rows in requests.requests_of(inputs, requests.Sheet(), build.ROOT / "packs" / "fintech_v1.json").values():
            rows += item_rows
        different = {r["request_sha256"]: r["projected_micros"] for r in rows}
        self.assertLess(len(different), len(rows), "the suite no longer repeats a request: this test proves nothing")
        self.assertLessEqual(sum(different.values()), RUN_CAP)
        with tempfile.TemporaryDirectory() as tmp:
            sheet = requests.Sheet()
            sent: list[bytes] = []

            async def post(url: str, headers: Any, body: bytes, timeout_s: float, max_bytes: int) -> Any:
                sent.append(body)
                return await sheet.post(url, headers, body, timeout_s, max_bytes)
            raw = json.loads((build.ROOT / requests.HARNESS).read_text(encoding="utf-8"))
            environ = {build.provider_env_name(raw, name): build.DRY_PLACEHOLDER for name in raw["providers"]}
            recorder = Recorder(Path(tmp), "g2", "openai", "unpinned", lambda: datetime(2026, 12, 26, tzinfo=UTC))
            backend = build.build_backend(False, environ, BudgetGuard(limit_micros=PRIOR + RUN_CAP, spent_micros=PRIOR), recorder,
                                          SimpleNamespace(harness_config=requests.HARNESS, pack_ref=requests.PACK_REF, g2=True), inner=SimpleNamespace(post=post))
            for item in inputs:
                asyncio.run(backend.record_one(item))
        self.assertEqual((len(sent), len(set(sent)), backend.calls()), (len(different),) * 3)

    def test_the_price_of_the_g2_suite_counts_a_request_once_and_of_another_suite_each_time(self) -> None:
        cases = {i: [{"asks": "a", "request_sha256": "x", "projected_micros": 600_000}] for i in ("BEN-SYN-0001", "BEN-SYN-0002")}
        for suite, code in (("g2", 0), ("g1", 1)):
            with self.subTest(suite=suite), tempfile.TemporaryDirectory() as tmp:
                priced = Path(tmp) / "requests.json"
                priced.write_text(json.dumps({"label": requests.LABEL, "suite": suite, "cases": cases}))
                self.assertEqual(requests.main(["cost", str(priced), "--prior-spent-micros", str(PRIOR), "--run-cap-micros", str(RUN_CAP)]), code)
