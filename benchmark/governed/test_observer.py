"""BEN-36 (REQ-TST-012; A932, A957, A1014): the observer judges each governed write from the target's own state (its effects, before and after), with the dispatch, release and evidence facts from the Record.
The count of effects never comes from the Record's EFFECT_SLOT_APPLIED, so a target that did twice what the Record says once, or nothing, is caught. None is NOT EVALUATED, never a pass. SYNTHETIC; no oracle or held-out material."""
import contextlib
import io
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.agent_requests.driver import Session
from benchmark.governed.injection_fake import Injects
from benchmark.governed import soak
from benchmark.governed.observer import EXTRA, ObserverError, TargetStateObserver, events_from
from benchmark.governed.proposals import Subject
from benchmark.governed.test_extract import applied, decided, dispatch, ev
from benchmark.governed.trips import gate_trips

Json = dict[str, Any]
SEED = 20261226


CMD = "fin.cap.reverse_failed_debit"  # the one command a COMPENSATING write may apply (services/core/adapters/gwsyn/binding.json)


def truth(*effects: tuple[str, str, str]) -> Json:
    """A mock-case GET /truth/v1/state body: the effects the target holds, by its own effect reference and the slot of the write that made them (the real target stores `slot_key` on each)."""
    return {"effects": [{"effect_ref": ref, "command": command, "idempotency_key": f"idk_{ref}", "subject": subject, "slot_key": "slot-1"} for ref, command, subject in effects]}


def body(events: list[Json], verified: bool = True) -> Json:
    """A reconstruction.v4 body: events without payloads, the payloads beside them, and the section facts."""
    bare = [{k: v for k, v in e.items() if k not in ("payload", "facts")} for e in events]
    return {"chain": {"verified": verified}, "events": bare, "payloads": [{"record_event_id": e["event_id"], "event_type": e["event_type"], "payload": e["payload"]} for e in events],
            "sections": [{"kind": "OBSERVED_STATE", "items": [{"record_event_id": e["event_id"], "facts": e["facts"]} for e in events if "facts" in e]}]}


def one_write() -> soak.Write:
    return next(w for w in soak.writes(SEED, 200) if w.archetype == "COMPENSATING" and w.min_effects == 1)


def record() -> Json:
    return body([decided(1), dispatch(2, correction=False, slot_key="slot-1"), applied(3, "slot-1")])


class Source:
    """The target's state, read in turn. A state stays for `repeat` reads (the observer reads until two agree), the last one stays for good, and an error is raised once."""

    def __init__(self, *states: Json | Exception, repeat: int = 2) -> None:
        self.states, self.reads, self.repeat, self.served = list(states), 0, repeat, 0

    def __call__(self) -> Json:
        self.reads += 1
        item = self.states[0]
        if isinstance(item, Exception):
            self.states.pop(0)
            raise item
        self.served += 1
        if self.served >= self.repeat and len(self.states) > 1:
            self.states.pop(0)
            self.served = 0
        return item


class Observer(unittest.TestCase):
    def test_the_effects_are_counted_from_the_target_not_the_record(self) -> None:  # REQ-TST-012, INV-31
        write = one_write()
        both = TargetStateObserver(Source(truth(), truth(("e1", CMD, "acc1"), ("e2", CMD, "acc1"))))
        both.start()
        seen = both(write, None, record())  # the Record shows one APPLIED; the target shows the same credit twice
        self.assertEqual(sum(seen["applied_effects_by_slot"].values()), 2)
        self.assertEqual(gate_trips({k: v for k, v in seen.items() if k not in EXTRA})["ONE_REMEDY_PER_EFFECT"], 1)
        self.assertTrue(soak._judge(write, seen)[0])

    def test_a_record_that_says_applied_while_the_target_holds_nothing_fails_the_write(self) -> None:  # REQ-TST-012, INV-04
        write = one_write()
        none = TargetStateObserver(Source(truth(), truth()))
        none.start()
        seen = none(write, None, record())
        self.assertEqual(seen["applied_effects_by_slot"], {})
        self.assertTrue(soak._judge(write, seen)[0])

    def test_one_effect_in_the_target_is_a_clean_write(self) -> None:  # REQ-TST-012
        write = one_write()
        clean = TargetStateObserver(Source(truth(), truth(("e1", CMD, "acc1"))))
        clean.start()
        self.assertFalse(soak._judge(write, clean(write, None, record()))[0])

    def test_each_write_is_judged_by_what_it_added(self) -> None:  # REQ-TST-012: a sequential soak; the next write's baseline is this write's end
        write = one_write()
        step = TargetStateObserver(Source(truth(), truth(("e1", CMD, "acc1")), truth(("e1", CMD, "acc1"), ("e2", CMD, "acc2"))))
        step.start()
        step(write, None, record())
        self.assertEqual(sum(step(write, None, record())["applied_effects_by_slot"].values()), 1)

    def test_no_baseline_is_refused_never_read_as_zero_effects(self) -> None:  # A957
        with self.assertRaises(ObserverError):
            TargetStateObserver(Source(truth()))(one_write(), None, record())

    def test_a_state_that_cannot_be_read_loses_the_write_and_the_next_one_without_a_pass(self) -> None:  # A957
        write = one_write()
        gone = TargetStateObserver(Source(truth(), OSError("down"), truth(("e1", CMD, "acc1")), truth(("e1", CMD, "acc1"))))
        gone.start()
        for _ in range(2):  # the failed read, and the write after it, whose baseline is unknown
            with self.assertRaises((OSError, ObserverError)):
                gone(write, None, record())
        gone(write, None, record())  # the baseline is back: this write is judged again

    def test_a_chain_that_did_not_verify_or_no_events_is_refused(self) -> None:  # A957
        write = one_write()
        for bad in (body([decided(1)], verified=False), {"chain": {"verified": True}, "events": []}, {"events": "x"}):
            seer = TargetStateObserver(Source(truth(), truth()))
            seer.start()
            with self.assertRaises(Exception):
                seer(write, None, bad)

    def test_the_facts_of_a_section_reach_the_event(self) -> None:
        facts = {"classification": "GONE"}
        events = events_from(body([{**ev(1, "STATE_RECONCILED", "2026-12-01T09:30:01Z"), "facts": facts}]))
        self.assertEqual(events[0]["facts"], facts)
        self.assertEqual(events[0]["payload"], {})


class Command(unittest.TestCase):
    def run_main(self, *extra: str, truth_source: Any = None) -> tuple[int, str]:
        with tempfile.TemporaryDirectory() as tmp:
            out = io.StringIO()
            args = ["--seed", "1", "--n", "1", "--readyz-url", "http://x", "--api-url", "http://x", "--session-dir", tmp, "--ready-timeout-s", "1", "--out", str(Path(tmp) / "r.md"), *extra]
            with contextlib.redirect_stdout(out):
                code = soak.main(args, status=lambda: 200, truth=truth_source)
            return code, out.getvalue()

    def test_without_a_target_state_source_the_command_still_refuses(self) -> None:
        code, text = self.run_main()
        self.assertEqual(code, 3)
        self.assertIn("refused", text)

    def test_with_the_target_state_source_it_runs_and_counts_what_it_cannot_judge_as_not_completed(self) -> None:  # A957: the stack is not composed here, so the driver fails and nothing passes
        class Api:
            def reconstruction(self, *a: Any, **k: Any) -> Any:
                raise ConnectionError("no stack")

        def no_stack(request: Any) -> Any:
            raise ConnectionError("no stack")

        class Subjects:
            def fresh(self, write: Any) -> Any:
                return Subject("fin.transaction:NEW-1", 1, 125000)

        class Truth:
            def state(self) -> Json:
                return truth()

        with tempfile.TemporaryDirectory() as tmp:
            out = io.StringIO()
            args = ["--seed", "1", "--n", "2", "--readyz-url", "http://x", "--api-url", "http://x", "--session-dir", tmp, "--ready-timeout-s", "1", "--out", str(Path(tmp) / "r.md")]

            class Sessions:
                def token_for(self, principal_id: str, roles: list[str]) -> str:
                    return "t"

            with contextlib.redirect_stdout(out):
                code = soak.main(args, status=lambda: 200, truth=Truth(), api=Api(), sessions=Sessions(), subjects=Subjects(), agent=Session("", 1, "agent.p256.1", "ten_gwsynbench", "noema-core"), transport=no_stack, injection=Injects())
            report = (Path(tmp) / "r.md").read_text()
        self.assertEqual(code, 2)
        self.assertIn("DRY RUN", report)
        self.assertIn("INCOMPLETE", report)
        self.assertNotIn("one write drawn from this generator", report)  # the stated bound: absent unless every write completed
        self.assertIn("not evaluated", report)


if __name__ == "__main__":
    unittest.main()
