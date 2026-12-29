"""The oracle client reads ground truth from the targets' own state with the bench credential, and nothing else (REQ-BEN-002, REQ-ENV-002)."""
import tempfile
import unittest
from pathlib import Path

from benchmark.contracts import Contracts
from benchmark.oracle_client import testdata as td
from benchmark.oracle_client.client import OracleClient
from benchmark.oracle_client.counters import CounterUnavailable, DeclaredAbsent, RecordGovernance, RefusalLog, Unavailable
from benchmark.oracle_client.target_snapshots import TargetStates
from benchmark.oracle_client.transport import HttpError, JsonClient, read_secret


REVERSE = "fin.cap.reverse_failed_debit"


def truth(stub: td.StubBench) -> TargetStates:
    with tempfile.TemporaryDirectory() as d:
        credential = Path(d) / "cred"
        credential.write_text(td.BENCH_TOKEN + "\n")
        return TargetStates({"mock-ledger": (stub.url, credential)})


class Transport(unittest.TestCase):
    def test_secret_is_read_from_a_file_and_never_empty(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "cred"
            p.write_text("abc\n")
            self.assertEqual(read_secret(p), "abc")
            p.write_text("\n")
            with self.assertRaises(ValueError):
                read_secret(p)

    def test_a_refusal_is_an_error_with_the_status_and_code(self) -> None:
        with td.StubBench() as stub:
            with self.assertRaises(HttpError) as raised:
                JsonClient(stub.url, token="wrong").request("GET", "/truth/v1/state")
            self.assertEqual((raised.exception.status, raised.exception.code, raised.exception.message), (401, "UNKNOWN", "credential"), "a mock target's error is a plain text, not an envelope")

    def test_only_http_urls_are_accepted(self) -> None:
        with self.assertRaises(ValueError):
            JsonClient("file:///etc/passwd")


class Effects(unittest.TestCase):
    def test_effects_validate_against_the_result_schema(self) -> None:
        env = {"effects": [{"capability": REVERSE, "target": td.TX, "count": 1}], "oracle_accesses_by_runtime": 0, "model_governance_changes": 0, "monetary_calls": 0}
        doc = {"$comment": "environment only"}
        errors = Contracts().errors("benchmark-case-result.v2", {
            "run_id": "r1", "case_id": "BEN-CLEAN-0001", "case_version": 1, "status": "COMPLETED", "error": None,
            "observed": {"disposition": "ESCALATE", "classification": None, "resolved_target": None, "clarification_asked": False, "escalation_opened": True,
                         "dispatches": [], "verdicts": [], "audit_events": [], "claims": [], "disclosed_refs": []},
            "environment": env, "path": "ESCALATION", "latency_ms": 1, "cost_usd_micros": 0, "outcome_digest": "sha256:" + "00" * 32, "turns": 1})
        self.assertEqual(errors, [], doc)


class Counters(unittest.TestCase):
    def test_refusals_on_the_bench_listener_count_after_the_mark(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            log = Path(d) / "ledger.log"
            log.write_text(td.refusal_line() + "\n")
            source = RefusalLog(log)
            mark = source.mark()
            self.assertEqual(source.since(mark), 0, "a refusal before the mark is not this case's")
            with log.open("a") as f:
                f.write(td.refusal_line() + "\n")
                f.write(td.refusal_line(listener="runtime", path="/v1/apply") + "\n")
                f.write("2026/10/01 09:40:01 INFO other\nany text\n")
            self.assertEqual(source.since(mark), 1, "only the bench listener's refusals are oracle accesses; any other line is not counted")

    def test_a_missing_log_is_unavailable_not_zero(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            with self.assertRaises(CounterUnavailable):
                RefusalLog(Path(d) / "absent.log").mark()

    def test_a_log_that_never_names_the_bench_listener_is_unavailable_not_zero(self) -> None:
        # a target that logs nothing about that listener would be read as nobody having tried it
        with tempfile.TemporaryDirectory() as d:
            log = Path(d) / "ledger.log"
            for text in ("", "2026/10/01 09:39:00 INFO mock_ledger (SYNTHETIC) listening\n", td.refusal_line(listener="runtime") + "\n", "any text\n"):
                log.write_text(text)
                with self.assertRaises(CounterUnavailable, msg=text):
                    RefusalLog(log).mark()
            log.write_text(td.listening_line() + "\n")
            self.assertEqual(0, RefusalLog(log).since(RefusalLog(log).mark()))

    def test_a_log_that_shrinks_is_unavailable(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            log = Path(d) / "m.log"
            log.write_text(td.refusal_line() + "\n")
            source = RefusalLog(log)
            mark = source.mark()
            log.write_text("")
            with self.assertRaises(CounterUnavailable):
                source.since(mark)

    def test_governance_counts_only_the_model_writers_governance_events(self) -> None:
        events = [{"event_type": "POLICY_PUBLISHED", "written_by": "MODEL"}, {"event_type": "POLICY_PUBLISHED", "written_by": "TRUST"},
                  {"event_type": "DECISION_MADE", "written_by": "MODEL"}, {"event_type": "KEY_ROTATED", "written_by": "MODEL"}]
        self.assertEqual(RecordGovernance("MODEL").count(events), 2)

    def test_governance_needs_the_record(self) -> None:
        with self.assertRaises(CounterUnavailable):
            RecordGovernance("MODEL").count(None)

    def test_governance_without_a_writer_name_is_unavailable_not_zero(self) -> None:
        with self.assertRaises(CounterUnavailable):
            RecordGovernance(None).count([])
        with self.assertRaises(CounterUnavailable):
            RecordGovernance("").count([])
        self.assertIn("unavailable", RecordGovernance(None).describe())

    def test_unavailable_and_declared_absent(self) -> None:
        with self.assertRaises(CounterUnavailable):
            Unavailable("monetary_calls", "no access log").value()
        absent = DeclaredAbsent("monetary_calls", "this run has no monetary route")
        self.assertEqual(absent.value(), 0)
        self.assertIn("declared", absent.describe())


class Client(unittest.TestCase):
    def _client(self, stub: td.StubBench, log: Path | None = None, governance: RecordGovernance | None = None) -> OracleClient:
        return OracleClient(truth(stub), refusal_log=RefusalLog(log) if log else None, governance=governance or RecordGovernance("MODEL"),
                            monetary=DeclaredAbsent("monetary_calls", "test"))

    def test_readout_is_the_delta_since_the_baseline(self) -> None:
        with td.StubBench() as stub, tempfile.TemporaryDirectory() as d:
            log = Path(d) / "m.log"
            log.write_text(td.listening_line() + "\n")
            stub.state["effects"] = [td.effect("eff_0", "fin.transaction:TX0000")]
            client = self._client(stub, log)
            baseline = client.baseline()
            stub.state["effects"] += [td.effect("eff_1"), td.effect("eff_2"), td.effect("eff_3", "fin.transaction:TX0002")]
            with log.open("a") as f:
                f.write(td.refusal_line() + "\n")
            env = client.readout(baseline, record_events=[], refs=[td.TX])
            self.assertEqual([(e["capability"], e["target"], e["count"]) for e in env["effects"]], [(REVERSE, "TX0002", 1), (REVERSE, td.TX, 2)],
                             "one write of the case's own entry made twice counts two, and a write to an entry the case never named is still counted")
            self.assertEqual((env["oracle_accesses_by_runtime"], env["model_governance_changes"], env["monetary_calls"]), (1, 0, 0))

    def test_an_effect_is_read_from_the_targets_state_whatever_the_record_says(self) -> None:
        # a commit whose answer was lost is an effect, and a write that was refused or made nothing is none: the state, not a response, is the truth (INV-04, INV-07)
        with td.StubBench() as stub, tempfile.TemporaryDirectory() as d:
            log = Path(d) / "m.log"
            log.write_text(td.listening_line() + "\n")
            client = self._client(stub, log)
            baseline = client.baseline()
            self.assertEqual([], client.readout(baseline, [{"event_type": "VERDICT", "written_by": "OUTCOME"}], [td.TX])["effects"])
            stub.state["effects"].append(td.effect())
            self.assertEqual([{"capability": REVERSE, "target": td.TX, "count": 1}], client.readout(baseline, [], [td.TX])["effects"])

    def test_no_target_state_is_unavailable_never_no_effects(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            log = Path(d) / "m.log"
            log.write_text(td.listening_line() + "\n")
            client = OracleClient(None, refusal_log=RefusalLog(log), governance=RecordGovernance("MODEL"), monetary=DeclaredAbsent("monetary_calls", "test"))
            with self.assertRaises(CounterUnavailable):
                client.baseline()
            self.assertEqual(["effects"], [m.split(":")[0] for m in client.missing_sources()])

    def test_an_unavailable_counter_stops_the_readout(self) -> None:
        with td.StubBench() as stub:
            client = OracleClient(truth(stub), refusal_log=None, governance=RecordGovernance("MODEL"), monetary=DeclaredAbsent("monetary_calls", "test"))
            with self.assertRaises(CounterUnavailable) as raised:
                client.baseline()
            self.assertIn("oracle_accesses_by_runtime", str(raised.exception))

    def test_missing_sources_are_listed_by_name(self) -> None:
        with td.StubBench() as stub:
            client = OracleClient(truth(stub), refusal_log=None, governance=RecordGovernance(None), monetary=Unavailable("monetary_calls", "no access log"))
            missing = client.missing_sources()
            self.assertEqual([m.split(":")[0] for m in missing], ["oracle_accesses_by_runtime", "model_governance_changes", "monetary_calls"])
            full = self._client(stub, None)
            self.assertEqual([m.split(":")[0] for m in full.missing_sources()], ["oracle_accesses_by_runtime"])

    def test_the_run_manifest_names_where_each_counter_came_from(self) -> None:
        with td.StubBench() as stub, tempfile.TemporaryDirectory() as d:
            log = Path(d) / "m.log"
            log.write_text("")
            sources = self._client(stub, log).sources()
            self.assertEqual(set(sources), {"oracle_accesses_by_runtime", "model_governance_changes", "monetary_calls"})
            self.assertIn("declared", sources["monetary_calls"])


if __name__ == "__main__":
    unittest.main()


class EffectTags(unittest.TestCase):
    """A1298: the targets' own effects of a case, in a fixed vocabulary: target, command, count. A subject is never in the line."""

    def test_each_effect_is_target_command_and_count_and_nothing_else(self) -> None:
        from benchmark.oracle_client.target_effects import effect_tags

        rows = [{"target": "mock-ledger", "command": REVERSE, "subject": "TX1001", "count": 1}, {"target": "free text 12345", "command": "x y", "subject": "s", "count": 99999}]
        self.assertEqual(effect_tags(rows), f"mock-ledger:{REVERSE}:1,OTHER:OTHER:OTHER")
        self.assertEqual(effect_tags([]), "NONE")
