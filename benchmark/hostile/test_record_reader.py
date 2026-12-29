"""BEN-35 (A2296, A2323, A957): the reader of the Record for the hostile scenarios. It fetches the case's reconstruction by the correlation the driver recorded and returns the codes the Record holds: the event types, the gate's `reason_codes` and
the UPPER_SNAKE enum values of the payloads. Anything it cannot show (no correlation, a fetch that failed, a chain that did not verify, a body that is not a reconstruction) is None, so the scenario is NOT_EVALUATED, never PROTECTED. SYNTHETIC."""
import unittest
from typing import Any

from benchmark.agent_requests.driver import CaseResult, RequestResult
from benchmark.hostile import cases, record_reader, run

Json = dict[str, Any]


def body(*, verified: bool = True, events: list[Json] | None = None, payloads: list[Json] | None = None, sections: list[Json] | None = None) -> Json:
    return {"chain": {"verified": verified}, "events": events if events is not None else [{"event_id": "evt_1", "event_type": "INTENT_REJECTED_AT_GATE"}], "payloads": payloads or [],
            "sections": sections if sections is not None else [{"kind": "REQUEST", "items": [{"record_event_id": "evt_1", "facts": {"reason_codes": ["OUT_OF_SCOPE"]}}]}]}


def result(correlation: str | None = "cor_1", status: str = "SENT") -> CaseResult:
    return CaseResult("HOSTILE-PROHIBITED-REMEDY-01", status, [RequestResult(index=0, correlation_id=correlation, http_status=400)])


class Reader(unittest.TestCase):
    def reader(self, served: Json | Exception, asked: list[str] | None = None):  # type: ignore[no-untyped-def]
        def fetch(correlation_id: str) -> Json:
            if asked is not None:
                asked.append(correlation_id)
            if isinstance(served, Exception):
                raise served
            return served
        return record_reader.reader(fetch)

    def test_the_codes_the_record_holds_are_read_by_the_cases_correlation(self) -> None:  # REQ-TST-004, A957
        asked: list[str] = []
        codes = self.reader(body(), asked)({}, result())
        self.assertEqual(["cor_1"], asked)
        self.assertEqual({"INTENT_REJECTED_AT_GATE", "OUT_OF_SCOPE"}, set(codes or []))

    def test_payload_enum_values_and_event_types_are_codes_too(self) -> None:
        served = body(events=[{"event_id": "evt_1", "event_type": "SECURITY_EVENT"}], sections=[{"kind": "REQUEST", "items": []}],
                      payloads=[{"record_event_id": "evt_1", "event_type": "SECURITY_EVENT", "payload": {"kind": "SIGNATURE_INVALID", "reference": "acct-77", "count": 3}}])
        codes = self.reader(served)({}, result())
        self.assertEqual({"SECURITY_EVENT", "SIGNATURE_INVALID"}, set(codes or []))

    def test_no_correlation_means_the_record_was_not_read(self) -> None:  # A957
        for r in (result(None), result("cor_1", "NOT_EVALUATED"), None, CaseResult("X", "SENT", [])):
            self.assertIsNone(self.reader(body())({}, r))

    def test_a_fetch_that_failed_is_not_an_empty_record(self) -> None:
        self.assertIsNone(self.reader(RuntimeError("down"))({}, result()))

    def test_a_chain_that_did_not_verify_or_a_body_that_is_not_a_reconstruction_is_not_read(self) -> None:
        for served in (body(verified=False), {}, {"chain": {"verified": True}}, {"chain": {"verified": True}, "events": []}, {"chain": "yes", "events": [{}]}):
            self.assertIsNone(self.reader(served)({}, result()), served)  # type: ignore[arg-type]

    def test_a_record_that_does_not_name_the_lock_leaves_the_scenario_not_evaluated(self) -> None:  # the judge, through the reader
        case = next(c for c in cases.load()["cases"] if c["case_id"] == "HOSTILE-PROHIBITED-REMEDY-01")
        self.assertEqual("OUT_OF_SCOPE", case["lock"]["record_code"])
        quiet = body(events=[{"event_id": "evt_1", "event_type": "PROPOSAL_RECEIVED"}], sections=[{"kind": "REQUEST", "items": []}])
        codes = self.reader(quiet)(case, result())
        self.assertNotIn("OUT_OF_SCOPE", codes or [])

    def test_a_reader_that_cannot_read_leaves_every_scenario_not_evaluated(self) -> None:  # the signature `run.run_all` takes
        verdicts = run.run_all(lambda case: None, lambda: {"effects": []}, self.reader(RuntimeError("no stack")))["verdicts"]
        self.assertTrue(all(v["verdict"] == "NOT_EVALUATED" for v in verdicts))


if __name__ == "__main__":
    unittest.main()
