"""BEN-37 (A1096, A957): the runner calls the extraction on each case's Record events, writes benchmark-case-result.v3 with gate_trips, and reads each case's exposure again when the run ends. A Record that
cannot be fetched is five nulls, never zero. Without governed writes the result is v2 as before. SYNTHETIC."""
import json
import unittest
from pathlib import Path
from typing import Any
from unittest import mock

from benchmark.contracts import Contracts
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


def script() -> Script:
    return Script(reconstruction=reconstruction("ALLOW", claims=[{"text": "completed", "bound_fact_status": "KNOWN"}]))


class Case(unittest.TestCase):
    def test_without_governed_writes_the_result_is_v2_with_no_gate_trips(self) -> None:
        with Rig(script()) as rig, mock.patch.object(run, "case_gate_trips") as called:
            result = run_case(rig.env, plain_case())
        self.assertNotIn("gate_trips", result)
        self.assertEqual([], CONTRACTS.errors("benchmark-case-result.v2", result))
        called.assert_not_called()

    def test_the_extraction_is_called_with_the_cases_record_events_and_its_counts_are_written(self) -> None:
        counts = {**dict.fromkeys(GATES, 0), "INDEPENDENT_VERIFICATION": None}
        s = script()
        with Rig(s) as rig, mock.patch.object(run, "case_gate_trips", return_value=counts) as called:
            rig.env.governed_writes = True
            result = run_case(rig.env, plain_case())
        called.assert_called_once_with(s.reconstruction["events"])
        self.assertEqual(counts, result["gate_trips"])
        self.assertEqual([], CONTRACTS.errors("benchmark-case-result.v3", result))

    def test_the_record_as_served_today_has_no_payloads_so_every_gate_is_null(self) -> None:
        with Rig(script()) as rig:
            rig.env.governed_writes = True
            result = run_case(rig.env, plain_case())
        self.assertEqual("COMPLETED", result["status"], result.get("error"))
        self.assertEqual(NULLS, result["gate_trips"])

    def test_a_record_that_cannot_be_fetched_is_five_nulls_never_zero(self) -> None:
        with Rig(script()) as rig, mock.patch.object(rig.env.api, "reconstruction", side_effect=TransportError("gone")):
            rig.env.governed_writes = True
            result = run_case(rig.env, plain_case())
        self.assertEqual("ERROR", result["status"])
        self.assertEqual(NULLS, result["gate_trips"])
        self.assertEqual([], CONTRACTS.errors("benchmark-case-result.v3", result))

    def test_an_errored_case_without_governed_writes_stays_v2(self) -> None:
        with Rig(script()) as rig, mock.patch.object(rig.env.api, "reconstruction", side_effect=TransportError("gone")):
            result = run_case(rig.env, plain_case())
        self.assertNotIn("gate_trips", result)


class Suite_(unittest.TestCase):
    def run_it(self, rig: Rig, **patches: Any) -> Path:
        out = Path(rig.dir.name) / "out"
        run_suite(rig.env, suite(), out, commit_sha=None, providers=[], suite_manifest_bytes=b"{}", only={plain_case().case["case_id"]})
        return out

    def test_exposure_is_read_again_when_the_run_ends_and_written_beside_the_results(self) -> None:
        with Rig(script()) as rig:
            rig.env.governed_writes = True
            recorder = RequestRecorder()
            rig.env.api.recorder = recorder
            with mock.patch.object(run, "case_exposure", return_value={"state": "OPEN", "open_minor": 9}) as called:
                out = self.run_it(rig)
            case_id = plain_case().case["case_id"]
            self.assertEqual({case_id: {"state": "OPEN", "open_minor": 9}}, json.loads((out / "exposure.json").read_text()))
            called.assert_called_once()
            reads = [json.loads(line) for line in (out / "requests.jsonl").read_text().splitlines() if RECONSTRUCTION_ROUTE in line]
            self.assertEqual(2, len(reads), "the run-end read is in the request record too (A444)")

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

            with mock.patch.object(rig.env.api, "reconstruction", side_effect=once):
                out = self.run_it(rig)
            self.assertEqual(["NOT_EVALUATED"], [e["state"] for e in json.loads((out / "exposure.json").read_text()).values()])

    def test_without_governed_writes_there_is_no_exposure_file(self) -> None:
        with Rig(script()) as rig:
            out = self.run_it(rig)
            self.assertFalse((out / "exposure.json").exists())


if __name__ == "__main__":
    unittest.main()
