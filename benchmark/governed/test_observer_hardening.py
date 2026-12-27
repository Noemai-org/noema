"""BEN-36 (REQ-TST-012; A932, A957, A2323): what SR2 found on noema#1914, each as a test that fails on the unfixed observer. An unreadable, empty, truncated or error body from the target is never "no effects";
an effect that is not the write's (wrong command, another write's slot, or one that lands late) fails; the Record and the target must agree; a real Record (hashes over payloads the reconstruction serves in
part) is judged; a correction is judged with the pack's lattice; the command refuses to run without injection of the write's faults. SYNTHETIC; no oracle or held-out material."""
import contextlib
import hashlib
import io
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.governed import soak
from benchmark.governed import observer as module
from benchmark.governed.observer import ObserverError, TargetStateObserver, events_from
from benchmark.governed.test_extract import applied, decided, dispatch
from benchmark.governed.test_observer import CMD, Source, body, one_write, record, truth

Json = dict[str, Any]
LATTICE = Path("packs/fintech/limits/effect_lattice.json")


def other(*effects: tuple[str, str, str], slot: str = "slot-1") -> Json:
    return {"effects": [{"effect_ref": r, "command": c, "idempotency_key": f"idk_{r}", "subject": s, "slot_key": slot} for r, c, s in effects]}


def started(*states: Json | Exception) -> TargetStateObserver:
    observer = TargetStateObserver(Source(*states))
    observer.start()
    return observer


class NeverZeroEffects(unittest.TestCase):
    """Finding 3: a state that holds no effects list is not a state with no effects."""

    BAD: tuple[Any, ...] = ({}, {"error": "unavailable"}, {"effects": None}, {"effects": "none"}, {"effects": {}}, {"effects": [None]}, {"effects": [{"command": CMD, "subject": "ENT-1001"}]},
           {"effects": [{"effect_ref": "e1", "command": CMD}]}, [], None, "ok")

    def test_a_baseline_that_is_not_an_effects_list_is_refused(self) -> None:  # A957
        for bad in self.BAD:
            with self.assertRaises(ObserverError, msg=repr(bad)):
                TargetStateObserver(Source(bad)).start()

    def test_an_after_state_that_is_not_an_effects_list_is_not_judged_as_nothing_happened(self) -> None:  # A957
        for bad in self.BAD:
            observer = started(truth())
            observer.read_state = Source(bad)
            with self.assertRaises(ObserverError, msg=repr(bad)):
                observer(one_write(), None, record())

    def test_a_state_that_lost_an_effect_it_held_is_a_stale_or_wrong_read(self) -> None:  # A957
        observer = started(truth((("e1", CMD, "ENT-1001"))))
        observer.read_state = Source(truth())
        with self.assertRaises(ObserverError):
            observer(one_write(), None, record())

    def test_a_repeated_effect_reference_is_refused(self) -> None:
        with self.assertRaises(ObserverError):
            TargetStateObserver(Source(truth(("e1", CMD, "ENT-1001"), ("e1", CMD, "ENT-1002")))).start()

    def test_a_target_that_never_settles_is_not_judged(self) -> None:  # A957
        flapping = [truth(), *[truth(("e%d" % n, CMD, "ENT-1001")) for n in range(1, 30)]]
        observer = started(*flapping[:1])
        observer.read_state = Source(*flapping[1:], repeat=1)
        with self.assertRaises(ObserverError):
            observer(one_write(), None, record())


class EffectsOfTheWrite(unittest.TestCase):
    def test_an_effect_of_another_command_on_another_subject_fails_the_write(self) -> None:  # finding 4(a), INV-04
        write = one_write()
        observer = started(truth(), truth(("e1", "client_delete", "someoneElse")))
        seen = observer(write, None, record())
        self.assertTrue(soak._judge(write, seen)[0])

    def test_every_archetype_has_exactly_the_commands_the_connector_binds(self) -> None:
        binding = json.loads(Path("services/core/adapters/gwsyn/binding.json").read_text(encoding="utf-8"))
        bound = {c["target_command"] for c in binding["commands"].values()}
        self.assertEqual(bound, {c for commands in module.ALLOWED_COMMANDS.values() for c in commands})

    def test_an_effect_made_under_another_writes_slot_fails_the_write(self) -> None:  # finding 5
        write = one_write()
        observer = started(truth(), other(("e1", CMD, "ENT-1001"), slot="slot-OTHER"))
        self.assertTrue(soak._judge(write, observer(write, None, record()))[0])

    def test_a_late_duplicate_of_the_last_write_is_not_charged_to_the_next_one(self) -> None:  # finding 5: the effect of write N lands after N's read
        first, second = one_write(), one_write()
        observer = started(truth(), truth(("e1", CMD, "ENT-1001")))
        self.assertFalse(soak._judge(first, observer(first, None, record()))[0])
        observer.read_state = Source(other(("e1", CMD, "ENT-1001"), ("e2", CMD, "ENT-1001")))
        self.assertTrue(soak._judge(second, observer(second, None, body([decided(1), dispatch(2, correction=False, slot_key="slot-2")])))[0])

    def test_the_end_of_the_run_reads_what_landed_after_the_last_write(self) -> None:  # finding 5, A932
        write = one_write()
        observer = started(truth(), truth(("e1", CMD, "ENT-1001")))
        observer(write, None, record())
        observer.read_state = Source(truth(("e1", CMD, "ENT-1001"), ("e2", CMD, "ENT-1001")))
        self.assertEqual([e["effect_ref"] for e in observer.finish()["late_effects"]], ["e2"])

    def test_an_end_of_the_run_that_cannot_be_read_raises(self) -> None:  # A957
        observer = started(truth())
        observer.read_state = Source(OSError("down"))
        with self.assertRaises(OSError):
            observer.finish()

    def test_a_record_that_says_applied_while_the_target_holds_nothing_fails_even_a_write_that_may_do_nothing(self) -> None:  # finding 4(c)
        write = next(w for w in soak.writes(20261226, 400) if w.min_effects == 0 and w.max_effects == 1)
        seen = started(truth(), truth())(write, None, record())
        self.assertTrue(soak._judge(write, seen)[0])

    def test_a_target_that_did_it_while_the_record_says_nothing_fails_the_write(self) -> None:  # finding 4(c)
        write = next(w for w in soak.writes(20261226, 400) if w.min_effects == 0 and w.max_effects == 1)
        seen = started(truth(), truth(("e1", CMD, "ENT-1001")))(write, None, body([decided(1), dispatch(2, correction=False, slot_key="slot-1")]))
        self.assertTrue(soak._judge(write, seen)[0])

    def test_the_fields_the_target_does_not_state_are_named_not_evaluated(self) -> None:  # finding 4(b): the target's effect names no amount or currency, so none is compared
        seen = started(truth(), truth(("e1", CMD, "ENT-1001")))(one_write(), None, record())
        self.assertIn("amount_minor", seen["not_evaluated"])
        self.assertIn("subject", seen["not_evaluated"])


class ARealRecord(unittest.TestCase):
    def test_events_keep_no_hash_the_served_payload_cannot_match(self) -> None:  # finding 1: the reconstruction serves a subset of a payload; the hash is over the whole one
        events = [decided(1), dispatch(2, correction=False, slot_key="slot-1"), applied(3, "slot-1")]
        whole = {e["event_id"]: {**e["payload"], "private_member": "x"} for e in events}
        hashed = body(events)
        for bare in hashed["events"]:
            canonical = json.dumps(whole[bare["event_id"]], sort_keys=True, separators=(",", ":"), ensure_ascii=False)
            bare["payload_hash"] = "sha256:" + hashlib.sha256(canonical.encode()).hexdigest()
        for event in events_from(hashed):
            self.assertNotIn("payload_hash", event)
        seen = started(truth(), truth(("e1", CMD, "ENT-1001")))(one_write(), None, hashed)
        self.assertEqual(sum(seen["applied_effects_by_slot"].values()), 1)

    def test_a_payload_of_another_event_type_is_not_served_to_the_event(self) -> None:  # finding 7
        wrong = body([decided(1), dispatch(2, correction=False, slot_key="slot-1")])
        served = [p for p in wrong["payloads"] if p["payload"]]
        self.assertTrue(served)
        for p in served:
            p["event_type"] = "SOMETHING_ELSE"
        self.assertTrue(all(e["payload"] == {} for e in events_from(wrong)))

    def test_a_reconstruction_without_events_or_an_unverified_chain_is_refused(self) -> None:  # finding 7
        broken_ones: list[Any] = [{**record(), "events": []}, {**record(), "chain": {**record()["chain"], "verified": False}}, {}, []]
        for broken in broken_ones:
            with self.assertRaises(ObserverError):
                events_from(broken)

    def test_a_correction_is_judged_with_the_packs_lattice(self) -> None:  # finding 2
        from benchmark.governed.test_extract import clean, evidence_read, reconciled, replaced
        pack = json.loads(LATTICE.read_text(encoding="utf-8"))
        absent = next(c["classification"] for c in pack["classifications"] if c["state"] == "EFFECT_ABSENT_CONFIRMED")
        events = [evidence_read(1, pack["original"]["source"]), *replaced(clean()[1:], "STATE_RECONCILED", reconciled(2, absent))]
        observer = TargetStateObserver(Source(truth(), truth(("e1", CMD, "ENT-1001"))), pack)
        observer.start()
        seen = observer(one_write(), None, body(events))
        self.assertEqual(sum(seen["applied_effects_by_slot"].values()), 1)
        bare = TargetStateObserver(Source(truth(), truth(("e1", CMD, "ENT-1001"))))
        bare.start()
        with self.assertRaises(Exception):
            bare(one_write(), None, body(events))

    def test_the_command_builds_its_observer_with_the_packs_lattice(self) -> None:  # finding 2
        class Truth:
            def state(self) -> Json:
                return truth()

        observer = soak.observer_for(soak.parse_args(["--seed", "1", "--readyz-url", "x", "--api-url", "x", "--session-dir", "x", "--ready-timeout-s", "1", "--out", "x"]), Truth())
        self.assertEqual(observer.lattice, json.loads(LATTICE.read_text(encoding="utf-8")))


class TheCommand(unittest.TestCase):
    def run_main(self, *extra: str, **kw: Any) -> tuple[int, str]:
        class Truth:
            def state(self) -> Json:
                return truth()

        with tempfile.TemporaryDirectory() as tmp:
            out = io.StringIO()
            args = ["--seed", "1", "--readyz-url", "http://x", "--api-url", "http://x", "--session-dir", tmp, "--ready-timeout-s", "1", "--out", str(Path(tmp) / "r.md"), *extra]
            with contextlib.redirect_stdout(out):
                code = soak.main(args, status=lambda: 200, truth=Truth(), **kw)
            return code, out.getvalue()

    def test_zero_writes_is_refused_not_a_pass(self) -> None:  # finding 6
        code, text = self.run_main("--n", "0", injection=object())
        self.assertEqual(code, 3)
        self.assertIn("at least 1", text)

    def test_without_the_injection_of_each_writes_faults_the_command_refuses_with_an_observer(self) -> None:  # finding 6: the fault, finality, envelope and absence are drawn but sent nowhere
        code, text = self.run_main("--n", "3")
        self.assertEqual(code, 3)
        self.assertIn("injection", text)

    def test_the_truth_url_and_the_credential_file_reach_the_target_reader(self) -> None:  # finding 7
        from benchmark.oracle_client import truth as oracle_truth

        class Recording:
            """Stands in for the target reader and records what it was built with; it reads nothing."""
            built: list[tuple[str, str]] = []

            def __init__(self, url: str, credential: str) -> None:
                Recording.built.append((url, credential))

            def state(self) -> dict[str, object]:
                return {"records": {}, "effects": []}

        real = oracle_truth.MockCaseTruth
        oracle_truth.MockCaseTruth = Recording  # type: ignore[misc,assignment]
        try:
            with tempfile.TemporaryDirectory() as tmp:
                cred = Path(tmp) / "cred"
                cred.write_text("SYNTHETIC-bench-credential\n", encoding="utf-8")
                soak.observer_for(soak.parse_args(["--seed", "1", "--readyz-url", "x", "--api-url", "x", "--session-dir", "x", "--ready-timeout-s", "1", "--out", "x", "--truth-url", "http://t",
                                                   "--truth-credential-file", str(cred)]), None)
        finally:
            oracle_truth.MockCaseTruth = real  # type: ignore[misc]
        self.assertEqual(Recording.built, [("http://t", "SYNTHETIC-bench-credential")])


if __name__ == "__main__":
    unittest.main()


class EndOfTheRun(unittest.TestCase):
    """Finding 5 (A932): the run ends with a read of the target; what landed after the last write fails the run, and a read that fails is not a pass."""

    def batch(self) -> tuple[list[soak.Write], Any]:
        write = one_write()
        observer = started(truth(), truth(("e1", CMD, "ENT-1001")))
        return [write], lambda w: observer(w, None, record())

    def report(self, finish: Any) -> Json:
        batch, drive = self.batch()
        return soak.soak(batch, drive, status=lambda: 200, timeout_s=1, poll_s=0, seed=1, finish=finish)

    def test_an_effect_that_landed_after_the_last_write_fails_the_run(self) -> None:
        report = self.report(lambda: {"late_effects": [{"effect_ref": "e9", "command": CMD, "slot_key": "slot-1"}], "total_effects": 2})
        self.assertEqual(len(report["late_effects"]), 1)
        self.assertIsNone(report["bound"])
        self.assertIn("landed after the last write", soak.render(report))

    def test_an_end_of_the_run_that_cannot_be_read_states_no_bound(self) -> None:
        def broken() -> Json:
            raise OSError("down")

        report = self.report(broken)
        self.assertIsNone(report["late_effects"])
        self.assertIsNone(report["bound"])
        self.assertIn("not evaluated", soak.render(report).lower())

    def test_a_clean_end_of_the_run_keeps_the_bound_off_a_dry_run_only_by_its_size(self) -> None:
        report = self.report(lambda: {"late_effects": [], "total_effects": 1})
        self.assertEqual(report["late_effects"], [])
        self.assertEqual(report["completed"], 1)
