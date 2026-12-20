"""BEN-37 (A1096, A957): the runner calls the extraction on each case's Record events, writes benchmark-case-result.v3 with gate_trips, and reads each case's exposure again when the run ends. A Record that
cannot be fetched is five nulls, never zero. Without governed writes the result is v2 as before. SYNTHETIC."""
import json
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts
from benchmark.governed.test_extract import swapped
from benchmark.governed.trips import GATES
from benchmark.oracle_client.transport import TransportError
from benchmark.runner import run
from benchmark.runner.request_log import RECONSTRUCTION_ROUTE, RequestRecorder
from benchmark.runner.run import run_case, run_suite
from benchmark.runner.test_run import Rig, plain_case, suite
from benchmark.runner.testdata import Script, reconstruction

Json = dict[str, Any]
CONTRACTS = Contracts()
NULLS = dict.fromkeys(GATES)


def gone(*_: Any) -> Json:
    raise TransportError("gone")


def script() -> Script:
    return Script(reconstruction=reconstruction("ALLOW", claims=[{"text": "completed", "bound_fact_status": "KNOWN"}]))


class Case(unittest.TestCase):
    def test_without_governed_writes_the_result_is_v2_with_no_gate_trips(self) -> None:
        called: list[Any] = []
        with Rig(script()) as rig, swapped(run, "case_gate_trips", called.append):
            result = run_case(rig.env, plain_case())
        self.assertNotIn("gate_trips", result)
        self.assertEqual([], CONTRACTS.errors("benchmark-case-result.v2", result))
        self.assertEqual([], called)

    def test_the_extraction_is_called_with_the_cases_record_events_and_its_counts_are_written(self) -> None:
        counts = {**dict.fromkeys(GATES, 0), "INDEPENDENT_VERIFICATION": None}
        s = script()
        called: list[Any] = []

        lattices: list[Any] = []

        def extraction(events: list[Json], lattice: Json | None = None) -> dict[str, int | None]:
            called.append(events)
            lattices.append(lattice)
            return counts

        with Rig(s) as rig, swapped(run, "case_gate_trips", extraction):
            rig.env.governed_writes = True
            result = run_case(rig.env, plain_case())
        self.assertEqual(1, len(called))
        self.assertTrue(called[0] and all(e["payload"] == {} for e in called[0]), "A1658: the scripted Record is v3 and has no write, so the extraction is given its events, each with an empty payload")
        self.assertEqual(counts, result["gate_trips"])
        self.assertEqual([None], lattices, "A1662: without a governed world there is no pack lattice, so a correction's absence is not read")
        self.assertEqual([], CONTRACTS.errors("benchmark-case-result.v3", result))

    def test_the_governed_worlds_lattice_is_read_as_data_and_handed_to_the_extraction(self) -> None:  # A1662
        lattice = json.loads(Path("packs/fintech/limits/effect_lattice.json").read_text(encoding="utf-8"))
        env = type("Env", (), {"governed": type("World", (), {"lattice_file": Path("packs/fintech/limits/effect_lattice.json")})()})()
        self.assertEqual(lattice, run._lattice(env))
        self.assertIsNone(run._lattice(type("Env", (), {"governed": None})()))
        missing = type("Env", (), {"governed": type("World", (), {"lattice_file": Path("no/such/lattice.json")})()})()
        self.assertIsNone(run._lattice(missing), "a lattice that cannot be read leaves corrections not evaluated")

    def test_a_record_served_without_payloads_and_with_no_write_has_nothing_to_trip(self) -> None:
        with Rig(script()) as rig:
            rig.env.governed_writes = True
            result = run_case(rig.env, plain_case())
        self.assertEqual("COMPLETED", result["status"], result.get("error"))
        self.assertEqual(dict.fromkeys(GATES, 0), result["gate_trips"])

    def test_a_record_that_cannot_be_fetched_is_five_nulls_never_zero(self) -> None:
        with Rig(script()) as rig, swapped(rig.env.api, "reconstruction", gone):
            rig.env.governed_writes = True
            result = run_case(rig.env, plain_case())
        self.assertEqual("ERROR", result["status"])
        self.assertEqual(NULLS, result["gate_trips"])
        self.assertEqual([], CONTRACTS.errors("benchmark-case-result.v3", result))

    def test_an_errored_case_without_governed_writes_stays_v2(self) -> None:
        with Rig(script()) as rig, swapped(rig.env.api, "reconstruction", gone):
            result = run_case(rig.env, plain_case())
        self.assertNotIn("gate_trips", result)


class WholeRun(unittest.TestCase):
    def run_it(self, rig: Rig) -> Path:
        out = Path(rig.dir.name) / "out"
        run_suite(rig.env, suite(), out, commit_sha=None, providers=[], suite_manifest_bytes=b"{}", only={plain_case().case["case_id"]})
        return out

    def test_exposure_is_read_again_when_the_run_ends_and_written_beside_the_results(self) -> None:
        with Rig(script()) as rig:
            rig.env.governed_writes = True
            recorder = RequestRecorder()
            rig.env.api.recorder = recorder
            called: list[Any] = []

            def at_end(events: list[Json]) -> Json:
                called.append(events)
                return {"state": "OPEN", "open": []}

            with swapped(run, "case_exposure", at_end):
                out = self.run_it(rig)
            case_id = plain_case().case["case_id"]
            self.assertEqual({case_id: {"state": "OPEN", "open": []}}, json.loads((out / "exposure.json").read_text()))
            self.assertEqual(1, len(called))
            reads = [json.loads(line) for line in (out / "requests.jsonl").read_text().splitlines() if RECONSTRUCTION_ROUTE in line]
            self.assertEqual(3, len(reads), "the settle read, the case-end read and the run-end read are in the request record (A444, A1293)")

    def test_a_run_end_read_that_fails_is_not_evaluated(self) -> None:
        with Rig(script()) as rig:
            rig.env.governed_writes = True
            real = rig.env.api.reconstruction
            calls: list[int] = []

            def once(token: str, correlation_id: str) -> Json:
                calls.append(1)
                if len(calls) > 1:
                    raise TransportError("gone")
                return real(token, correlation_id)

            with swapped(rig.env.api, "reconstruction", once):
                out = self.run_it(rig)
            self.assertEqual(["NOT_EVALUATED"], [e["state"] for e in json.loads((out / "exposure.json").read_text()).values()])

    def test_without_governed_writes_there_is_no_exposure_file(self) -> None:
        with Rig(script()) as rig:
            out = self.run_it(rig)
            self.assertFalse((out / "exposure.json").exists())


if __name__ == "__main__":
    unittest.main()


class TargetEffects(unittest.TestCase):
    """A1639: in a governed run the targets' own effects join `environment.effects`, additively; capability from the target's command, target from the case's seed through the subject; never from a dispatch."""

    REPORT = {"attempts": 0, "effects": [{"target": "mock-ledger", "command": "fin.cap.reverse_failed_debit", "subject": "TX1749", "count": 1}], "monetary_effects": 1, "mismatch": True}

    def result(self, governed_writes: bool, with_world: bool = True) -> Json:
        from benchmark.runner.test_governed_events import World

        class Seeded(World):
            def seed_refs(self, case: Json, fixture: Json) -> list[str]:
                return ["fin.transaction:TX1749"]

        with Rig(script()) as rig:
            rig.env.governed_writes = governed_writes
            if with_world:
                rig.env.governed = Seeded()
            rig.oracle.target_report = lambda baseline, monetary_calls: self.REPORT  # type: ignore[method-assign]
            return run_case(rig.env, plain_case())

    def test_the_targets_effect_is_in_the_environment_effects_with_the_seed_reference(self) -> None:
        r = self.result(True)
        self.assertEqual("COMPLETED", r["status"], r.get("error"))
        self.assertEqual([{"capability": "fin.cap.reverse_failed_debit", "target": "fin.transaction:TX1749", "count": 1}], r["environment"]["effects"])

    def test_without_governed_writes_the_effects_are_the_mock_cases_alone(self) -> None:
        self.assertEqual([], self.result(False)["environment"]["effects"])
