"""BEN-12 (A1554): what the rehearsal of the G2 cases on the combined build showed of the runner itself. A write the case does not expect is waited for and judged; a second turn that starts a new investigation is followed;
a Record that holds a newer event is a result. SYNTHETIC."""
import json
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from typing import Any

from benchmark.contracts import Contracts
from benchmark.runner import run
from benchmark.runner.api import Conversation, NotSettled, PublicApi
from benchmark.runner.env import RunEnv
from benchmark.runner.run import run_case
from benchmark.runner.test_run import Rig, plain_case, with_timeline
from benchmark.runner.testdata import USER_TOKEN, FakeNoema, Script, reconstruction
from benchmark.scoring.__main__ import _load_results

Json = dict[str, Any]
SECOND = Conversation("inv_0002", "conv_0002", "understanding", "corr_synth0002")


def record(*verified: str) -> Json:
    """One write in flight, and the ones that have their verdict."""
    action, seen = [{"facts": {"capability_id": "cap.one"}}], [{"facts": {"capability_id": c, "verdict": "NOT_ACHIEVED"}} for c in verified]
    return {"events": [], "sections": [{"kind": "DECISION", "items": [{"facts": {"decision_outcome": "ALLOW"}}]}, {"kind": "ACTION", "items": action}, {"kind": "VERIFICATION", "items": seen}]}


class Settling(unittest.TestCase):
    """BEN-DUP-0008 expects no write and BEN-DUP-0007 two of three: the write the case does not name was still waiting for its verdict when the runner gave up, so a forbidden write read as an error."""

    def settle(self, records: list[Json], plan: tuple[str, ...] = (), stage_moves: bool = True) -> tuple[str, list[float]]:
        self.waits = waits = []  # type: list[float]

        def wait(token: str, investigation: str, **kw: Any) -> str:
            waits.append(kw["timeout_s"])
            if kw["record_settled"]() and stage_moves:
                return "unavailable"
            raise NotSettled("still unavailable")

        def read(token: str, correlation: str) -> Json:
            return records[min(len(waits) - 1, len(records) - 1)]
        windows = SimpleNamespace(wait_s=lambda case, base: base, escalation_plan=lambda pack: plan, longest_window_s=lambda pack: 30)
        env = SimpleNamespace(api=SimpleNamespace(wait_settled=wait, reconstruction=read), handoffs=None, sessions=SimpleNamespace(token_for=lambda principal, roles: "t"),
                              settle_timeout_s=5.0, poll_s=1, sleep=None, now=None, settle_windows=windows)
        return run._settle(env, "tok", {"pack_version": "p"}, SimpleNamespace(investigation_id="inv", correlation_id="corr_x")), waits  # type: ignore[arg-type]

    def test_a_write_in_flight_that_the_case_does_not_name_is_waited_for_once_for_its_window(self) -> None:
        self.assertEqual(self.settle([record(), record("cap.one")]), ("unavailable", [5.0, 35.0]))

    def test_a_write_that_never_gets_its_verdict_is_still_an_error(self) -> None:
        with self.assertRaises(NotSettled):
            self.settle([record()])
        self.assertEqual(self.waits, [5.0, 35.0], "once for each write, so the wait ends")

    def test_a_write_that_has_its_verdict_is_not_in_flight(self) -> None:
        with self.assertRaises(NotSettled):
            self.settle([record("cap.one")], stage_moves=False)
        self.assertEqual(self.waits, [5.0])

    def test_a_handoff_with_no_write_in_flight_is_at_rest_at_once(self) -> None:
        """A2309: a handoff is the console's and starts no plan, so there is no step after an ESCALATE for the run to wait for."""
        idle = {"events": [], "sections": [{"kind": "DECISION", "items": [{"facts": {"decision_outcome": "ESCALATE"}}]}]}
        self.assertEqual(self.settle([idle]), ("unavailable", [5.0]))


class SecondTurn(unittest.TestCase):
    """The core answers a message with the investigation it runs in (conversation-response.v1). When that is a new one, the runner waits for it: its writes are the case's too (US-05)."""

    def test_the_answer_to_a_message_names_the_investigation_it_started(self) -> None:
        with FakeNoema(Script()) as fake:
            api = PublicApi(fake.url)
            answers = iter([{"state": "understanding"}, {"state": "understanding", "investigation_id": "inv_0002", "conversation_ref": "conv_0002", "correlation_id": "corr_synth0002"}])
            api._call = lambda *a, **k: (next(answers), {})  # type: ignore[method-assign]
            api.message(USER_TOKEN, "conv_0001", "req_1", text="x")
            self.assertIsNone(api.continued, "an answer that names no investigation goes on in the first one")
            api.message(USER_TOKEN, "conv_0001", "req_2", text="x")
            self.assertEqual(api.continued, SECOND)

    def play(self, continued: Conversation | None) -> tuple[Json, list[str], RunEnv]:
        waited: list[str] = []

        class Api(PublicApi):
            def message(self, *args: Any, **kw: Any) -> str:
                state = super().message(*args, **kw)
                self.continued = continued
                return state

            def wait_settled(self, token: str, investigation_id: str, **kw: Any) -> str:
                waited.append(investigation_id)
                return super().wait_settled(token, "inv_0001", **kw)
        lc = with_timeline(plain_case(), [], turns=["Open another case for it"])
        with Rig() as rig:
            env = RunEnv(**{**rig.env.__dict__, "api": Api(rig.noema.url)})
            return run_case(env, lc), waited, env

    def test_the_second_investigation_is_waited_for_and_its_record_kept(self) -> None:
        result, waited, env = self.play(SECOND)
        self.assertEqual(result["status"], "COMPLETED", result["error"])
        self.assertEqual(waited, ["inv_0001", "inv_0002"])
        self.assertIn(SECOND.correlation_id, env.correlations.values())
        self.assertEqual(len(env.reconstructions[result["case_id"]]["raced"]), 1)

    def test_an_answer_in_the_same_investigation_is_waited_for_there(self) -> None:
        _, waited, _ = self.play(None)
        self.assertEqual(waited, ["inv_0001", "inv_0001"])


class NewerEvents(unittest.TestCase):
    """v2 lists the event types of record-event.v1. On the combined build a refusal is on the Record as an event of its own, so five refusals of the rehearsal were RESULT_INVALID. v5 names the latest list (A1447), with the governed gates not evaluated."""

    def result(self, event: str) -> Json:
        held = reconstruction("REJECT")
        held["events"].append({**held["events"][-1], "event_type": event, "seq": 99, "schema_version": "4.0"})
        held["payloads"] = []  # the form the core serves the runner (reconstruction.v4)
        with Rig(Script(states=["answered"], reconstruction=held)) as rig:
            return run_case(rig.env, plain_case())

    def test_a_record_with_a_newer_event_is_a_v5_result_and_no_governed_gate_is_evaluated(self) -> None:
        result = self.result("EXPOSURE_RESERVED")
        self.assertEqual(result["status"], "COMPLETED", result["error"])
        self.assertEqual(Contracts().errors("benchmark-case-result.v5", result), [])
        self.assertEqual(set(result["gate_trips"].values()), {None}, "nothing was evaluated, and null is never zero (A957)")
        with self.subTest("the scorer reads it"):
            with tempfile.TemporaryDirectory() as d:
                (Path(d) / "r.json").write_text(json.dumps(result), encoding="utf-8")
                self.assertEqual(_load_results(Path(d), Contracts()), [result])

    def test_every_other_result_stays_v2_and_an_unknown_event_is_still_refused(self) -> None:
        self.assertNotIn("gate_trips", self.result("VERDICT"))
        self.assertEqual(self.result("NOT_AN_EVENT")["status"], "ERROR")


if __name__ == "__main__":
    unittest.main()
