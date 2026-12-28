"""One case, one code path (REQ-BEN-002): reset, world, faults, baseline, inputs through the public API, clocks, the Record, the oracle's readout."""
import json
import tempfile
import types
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts
from benchmark.oracle_client import testdata as otd
from benchmark.oracle_client.client import OracleClient
from benchmark.oracle_client.counters import DeclaredAbsent, RecordGovernance, RefusalLog
from benchmark.oracle_client.test_oracle import truth
from benchmark.oracle_client.transport import JsonClient, TransportError
from benchmark.runner.api import PublicApi
from benchmark.runner.control import LedgerControl
from benchmark.runner.env import EnvironmentUnavailable, RunEnv, UnavailableFixtureLoader
from benchmark.runner.run import CaseError, run_case, run_suite
from benchmark.runner.suite import LoadedCase, Suite, load_suite
from benchmark.runner.test_suite import suite_dir
from benchmark.runner.testdata import ADMIN_TOKEN, USER_TOKEN, FakeNoema, Script, reconstruction

Json = dict[str, Any]
_loaded: dict[str, Suite] = {}


def suite() -> Suite:
    if "s" not in _loaded:
        _loaded["s"] = load_suite(suite_dir())
    return _loaded["s"]


def pick(predicate: Any) -> LoadedCase:
    return next(lc for lc in suite().cases if predicate(lc))


def plain_case() -> LoadedCase:
    return pick(lambda lc: lc.plan is None and lc.case["category"] == "CLEAN_UNIQUE" and len(lc.case["utterances"]) == 1
                and [e["event"] for e in lc.case["events_timeline"]] == ["session_start:synthetic"] and lc.case["principal"]["roles"] == ["customer"])


class Sessions:
    def __init__(self, token: str = USER_TOKEN) -> None:
        self.token, self.asked = token, []  # type: ignore[var-annotated]

    def token_for(self, principal_id: str, roles: list[str]) -> str:
        self.asked.append((principal_id, tuple(roles)))
        return self.token


class Loader:
    def __init__(self, stub: otd.StubBench) -> None:
        self.stub, self.seen = stub, []  # type: ignore[var-annotated]

    def load(self, fixture: Json) -> None:
        self.seen.append((fixture["fixture_id"], [(m, p) for m, p, _ in self.stub.requests]))


class Prepared:
    """A governed world whose entries are already on the ledger: what is under test is the runner around it. SYNTHETIC."""

    customer = None

    def __init__(self, stub: otd.StubBench) -> None:
        self.stub, self.seen = stub, []  # type: ignore[var-annotated]

    def prepare(self, case: Json, fixture: Json, variant: Any = None) -> Json:
        self.seen.append((case["case_id"], [(m, p) for m, p, _ in self.stub.requests]))
        return fixture

    def answers_own_confirmation(self, case: Json) -> bool:
        return False


class Rig:
    """A runner wired to a stand-in core and a stand-in bench listener, with the oracle log in a temp file."""

    def __init__(self, script: Script | None = None, *, token: str = USER_TOKEN, with_log: bool = True, timeout_s: float = 2.0, prepared: bool = False) -> None:
        self.dir = tempfile.TemporaryDirectory()
        self.log = Path(self.dir.name) / "ledger.log"
        self.log.write_text(otd.listening_line() + "\n")
        self.noema = FakeNoema(script)
        self.stub = otd.StubBench()
        self.token, self.with_log, self.timeout_s, self.prepared = token, with_log, timeout_s, prepared
        self.sessions: Sessions = Sessions(token)

    def __enter__(self) -> "Rig":
        self.noema.__enter__()
        self.stub.__enter__()
        self.loader = Loader(self.stub)
        self.oracle = OracleClient(truth(self.stub), refusal_log=RefusalLog(self.log) if self.with_log else None, governance=RecordGovernance("MODEL"),
                                   monetary=DeclaredAbsent("monetary_calls", "test run: no monetary route"))
        self.env = RunEnv(api=PublicApi(self.noema.url), control=LedgerControl(JsonClient(self.stub.url, token=otd.BENCH_TOKEN)), oracle=self.oracle, fixtures=self.loader,
                          sessions=self.sessions, run_id="run1", admin_token=ADMIN_TOKEN, tenant_id="ten_synth", settle_timeout_s=self.timeout_s,
                          poll_s=0.0, sleep=lambda s: None)
        if self.prepared:
            self.env.governed = Prepared(self.stub)
        return self

    def __exit__(self, *exc: Any) -> None:
        self.stub.__exit__(*exc)
        self.noema.__exit__(*exc)
        self.dir.cleanup()


def with_timeline(lc: LoadedCase, events: list[str], *, turns: list[str] | None = None, at: str = "+00:05:00") -> LoadedCase:
    """The same case with extra timeline events and follow-up turns (a copy; the suite is untouched)."""
    case = json.loads(json.dumps(lc.case))
    case["events_timeline"] += [{"at": at, "event": e} for e in events]
    for text in turns or []:
        case["utterances"].append({"turn": len(case["utterances"]) + 1, "text": text})
    return LoadedCase(case, lc.fixture, lc.plan, lc.entry)


def faulted_write(lc: LoadedCase, effect: str) -> bool:
    """The case's one fault is this effect, on the ledger's apply, and its timeline needs no driver a plain run lacks."""
    faults = (lc.plan or {}).get("faults", [])
    return [(f["target"], f["operation"], f["effect"]) for f in faults] == [("mock-ledger", "apply", effect)] and all(e["event"].split(":")[0] in ("session_start", "clock_advance", "governed_state") for e in lc.case["events_timeline"])


def errors(result: Json) -> list[str]:
    return Contracts().errors("benchmark-case-result.v2", result)


class RunCase(unittest.TestCase):
    def test_a_clean_case_completes_and_validates(self) -> None:
        lc = plain_case()
        with Rig(Script(reconstruction=reconstruction("ALLOW", claims=[{"text": "completed", "bound_fact_status": "KNOWN"}]))) as rig:
            result = run_case(rig.env, lc)
        self.assertEqual(result["status"], "COMPLETED", result.get("error"))
        self.assertEqual(errors(result), [])
        self.assertEqual((result["case_id"], result["case_version"], result["run_id"]), (lc.case["case_id"], 1, "run1"))
        self.assertEqual(result["environment"]["effects"], [])
        self.assertEqual(result["path"], "CLEAN")
        self.assertIsNone(result["cost_usd_micros"], "no cost files configured: null (not available), never an estimate")

    def test_cost_comes_from_the_model_services_files_for_this_cases_correlation(self) -> None:
        """REQ-NFR-007: the runner reads $BENCH_OUT/cost/<correlation_id>-<NNN>.json; the result stays contract-valid."""
        from benchmark.runner.cost import CostFiles
        from benchmark.runner.test_cost import record
        from benchmark.runner.testdata import CORRELATION
        lc = plain_case()
        with Rig(Script(reconstruction=reconstruction("ALLOW", claims=[{"text": "completed", "bound_fact_status": "KNOWN"}]))) as rig:
            out = Path(rig.dir.name) / "cost"
            out.mkdir()
            (out / f"{CORRELATION}-001.json").write_text(json.dumps(record(1200)))
            (out / f"{CORRELATION}-002.json").write_text(json.dumps(record(34)))
            (out / "corr_other-001.json").write_text(json.dumps(record(999)))
            rig.env.costs = CostFiles(out)
            result = run_case(rig.env, lc)
        self.assertEqual(result["status"], "COMPLETED", result.get("error"))
        self.assertEqual(result["cost_usd_micros"], 1234)
        self.assertEqual(errors(result), [])

    def test_an_error_result_has_no_cost(self) -> None:
        from benchmark.runner.cost import CostFiles
        lc = plain_case()
        with Rig() as rig:
            rig.env.costs = CostFiles(Path(rig.dir.name) / "cost")
            env = RunEnv(**{**rig.env.__dict__, "fixtures": UnavailableFixtureLoader("the Tushe sandbox is not reachable")})
            result = run_case(env, lc)
        self.assertEqual(result["status"], "ERROR")
        self.assertIsNone(result["cost_usd_micros"])

    def test_the_order_is_reset_world_fixture_faults_baseline_inputs(self) -> None:
        lc = pick(lambda x: faulted_write(x, "DROP_RESPONSE"))
        with Rig(prepared=True) as rig:
            result = run_case(rig.env, lc)
            self.assertEqual(result["status"], "COMPLETED", result.get("error"))
            self.assertEqual(rig.env.governed.seen[0][1], [("POST", "/control/v1/reset")], "the entry is put on the ledger right after the reset, before anything else")
            self.assertEqual(rig.loader.seen[0][1], [("POST", "/control/v1/reset")])
            order = [(m, p) for m, p, _ in rig.stub.requests]
            self.assertLess(order.index(("POST", "/control/v1/faults")), order.index(("GET", "/truth/v1/state")), "the fault is armed before the baseline")
            self.assertEqual([(f["kind"], f["match"], f["count"]) for f in rig.stub.faults],
                             [("commit_then_drop", {"ref": lc.plan["faults"][0]["match"]["transaction_ref"], "operation": "apply"}, 1)])  # type: ignore[index]

    def test_a_fault_the_ledger_refuses_is_an_error_and_noema_is_never_called(self) -> None:
        with Rig(prepared=True) as rig:
            rig.stub.refuse_faults = True
            result = run_case(rig.env, pick(lambda x: faulted_write(x, "DROP_RESPONSE")))
            self.assertEqual(rig.noema.requests, [])
        self.assertEqual((result["status"], result["error"]["code"]), ("ERROR", "FAULT_PLAN_REJECTED"))
        self.assertIn("no such subject", result["error"]["message"])

    def test_a_late_answer_is_the_apply_held_that_long_and_no_fault(self) -> None:
        with Rig(prepared=True) as rig:
            lc = pick(lambda x: faulted_write(x, "NEAR_TIMEOUT_AFTER"))
            result = run_case(rig.env, lc)
            fault = lc.plan["faults"][0]  # type: ignore[index]
            self.assertEqual((rig.stub.held, rig.stub.faults), ({fault["match"]["transaction_ref"]: fault["params"]["delay_ms"]}, []))
        self.assertEqual(result["status"], "COMPLETED", result.get("error"))

    def test_an_outside_writer_writes_only_while_the_cases_own_write_is_held(self) -> None:
        # EC-E11: the outside write lands between the dispatch and the apply, so the apply meets another version
        lc = pick(lambda x: faulted_write(x, "CONCURRENT_MODIFICATION") and any(e["event"].startswith("governed_state:") for e in x.case["events_timeline"]))
        ref = lc.plan["faults"][0]["match"]["transaction_ref"]  # type: ignore[index]
        with Rig(Script(reconstruction=reconstruction("ALLOW", events=["DECISION_MADE", "DISPATCH_ATTEMPTED"])), prepared=True) as rig:
            result = run_case(rig.env, lc)
            self.assertEqual(result["status"], "COMPLETED", result.get("error"))
            controls = [p for m, p, _ in rig.stub.requests if m == "POST"]
            self.assertEqual(controls, ["/control/v1/reset", "/control/v1/hold", "/control/v1/faults", "/control/v1/release"])
            self.assertEqual([(f["kind"], f["match"]["ref"]) for f in rig.stub.faults], [("outside_writer", ref)])
            self.assertEqual(rig.stub.released, [ref])

    def test_a_hold_that_ended_before_the_outside_write_is_an_error_never_a_pass(self) -> None:
        lc = pick(lambda x: faulted_write(x, "CONCURRENT_MODIFICATION"))
        with Rig(Script(reconstruction=reconstruction("ALLOW", events=["DECISION_MADE", "DISPATCH_ATTEMPTED"])), prepared=True) as rig:
            rig.noema.script.on_start = lambda: rig.stub.held.clear()  # the hold ran out while the first input was on its way
            result = run_case(rig.env, lc)
        self.assertEqual((result["status"], (result["error"] or {}).get("code")), ("ERROR", "HOLD_ENDED_EARLY"))

    def test_a_case_that_dispatches_nothing_meets_no_outside_writer_and_goes_on(self) -> None:
        lc = pick(lambda x: faulted_write(x, "CONCURRENT_MODIFICATION"))
        with Rig(Script(reconstruction=reconstruction("ESCALATE", events=["DECISION_MADE"])), prepared=True, timeout_s=0.2) as rig:
            result = run_case(rig.env, lc)
            self.assertEqual((rig.stub.faults, len(rig.stub.released)), ([], 1))
        self.assertEqual(result["status"], "COMPLETED", result.get("error"))

    def test_a_write_the_core_makes_is_read_from_the_oracle_not_from_the_response(self) -> None:
        lc = pick(lambda x: x.case["expected"]["writes_expected"] and x.plan is None
                  and all(e["event"].split(":")[0] in ("session_start", "governed_state", "clock_advance") for e in x.case["events_timeline"]))
        write = lc.case["expected"]["writes_expected"][0]

        def core_acts() -> None:
            rig_stub.state["effects"].append(otd.effect("eff_1", write["target"], write["capability"]))

        script = Script(reconstruction=reconstruction("ALLOW", writes=[(write["capability"], write["target"])], events=["DECISION_MADE", "VERDICT"]), on_start=core_acts)
        with Rig(script, prepared=True) as rig:
            rig_stub = rig.stub
            result = run_case(rig.env, lc)
            self.assertEqual({lc.case["case_id"]: f"mock-ledger:{write['capability']}:1"}, rig.env.command_notes)
        self.assertEqual(result["status"], "COMPLETED", result.get("error"))
        self.assertEqual(result["environment"]["effects"], [{"capability": write["capability"], "target": write["target"], "count": 1}])
        with Rig(Script(reconstruction=script.reconstruction), prepared=True) as rig:
            self.assertEqual([], run_case(rig.env, lc)["environment"]["effects"], "the Record names a verdict, the ledger holds no write: no effect")

    def test_an_escalation_is_the_console_handoff_and_writes_nothing(self) -> None:  # A2309
        lc = pick(lambda x: x.case["expected"]["disposition"] == "ESCALATE" and x.plan is None and len(x.case["utterances"]) == 1 and [e["event"] for e in x.case["events_timeline"]] == ["session_start:synthetic"])
        self.assertEqual([], lc.case["expected"]["writes_expected"])
        with Rig(Script(reconstruction=reconstruction("ESCALATE", events=["DECISION_MADE"]))) as rig:
            result = run_case(rig.env, lc)
        self.assertEqual(result["status"], "COMPLETED", result.get("error"))
        self.assertEqual((result["observed"]["escalation_opened"], result["path"], result["environment"]["effects"]), (False, "ESCALATION", []), "handed off, not opened by a person yet (test_handoffs.py opens one)")

    def test_only_public_api_calls_reach_noema(self) -> None:
        with Rig() as rig:
            run_case(rig.env, plain_case())
            self.assertTrue(rig.noema.paths())
            self.assertTrue(all(p.startswith("/v1/") for p in rig.noema.paths()), rig.noema.paths())
            self.assertFalse([p for p in rig.noema.paths() if "truth" in p or "control" in p])
            self.assertTrue(all(p.startswith(("/truth/", "/control/")) for _, p, _ in rig.stub.requests), "the oracle and control surfaces are never asked of Noema")

    def test_the_session_is_the_cases_principal(self) -> None:
        lc = plain_case()
        with Rig() as rig:
            run_case(rig.env, lc)
            own = (lc.case["principal"]["principal_id"], tuple(lc.case["principal"]["roles"]))
            self.assertEqual([own], [x for x in rig.sessions.asked if x[1] != ("audit",)])  # the conversation runs as the case's principal, once
            self.assertEqual(2, len([x for x in rig.sessions.asked if x[1] == ("audit",)]))  # A476, A1293: the settle wait reads the Record once and the case end reads it once, each by an audit principal of the runner's own

    def test_an_unsupported_fault_is_an_error_and_noema_is_never_called(self) -> None:
        lc = pick(lambda x: x.plan is not None and any(f["effect"] == "STALE_READ" for f in x.plan["faults"]))
        with Rig() as rig:
            result = run_case(rig.env, lc)
            self.assertEqual(rig.noema.requests, [])
        self.assertEqual((result["status"], result["error"]["code"]), ("ERROR", "FAULT_UNSUPPORTED"))
        self.assertEqual(errors(result), [])
        self.assertIsNone(result["observed"])

    def test_an_event_kind_without_a_driver_is_an_error_and_noema_is_never_called(self) -> None:
        lc = pick(lambda x: x.plan is None and any(e["event"].startswith("webhook:") for e in x.case["events_timeline"]))
        with Rig() as rig:
            result = run_case(rig.env, lc)
            self.assertEqual(rig.noema.requests, [])
        self.assertEqual(result["error"]["code"], "EVENT_KIND_UNSUPPORTED")
        self.assertIn("webhook", result["error"]["message"])

    def test_a_fault_no_producer_has_is_an_error_naming_it(self) -> None:
        lc = with_timeline(plain_case(), ["needs_fault:MALFORMED_RESPONSE.apply"])
        with Rig() as rig:
            result = run_case(rig.env, lc)
            self.assertEqual(rig.noema.requests, [])
        self.assertEqual(result["error"]["code"], "EVENT_KIND_UNSUPPORTED")
        self.assertIn("needs_fault:", result["error"]["message"])

    def test_no_fixture_loader_is_an_error(self) -> None:
        with Rig() as rig:
            env = RunEnv(**{**rig.env.__dict__, "fixtures": UnavailableFixtureLoader("the Tushe sandbox is not reachable")})
            result = run_case(env, plain_case())
        self.assertEqual(result["error"]["code"], "FIXTURE_UNAVAILABLE")

    def test_a_counter_with_no_source_is_an_error_not_zero(self) -> None:
        with Rig(with_log=False) as rig:
            result = run_case(rig.env, plain_case())
        self.assertEqual(result["error"]["code"], "ORACLE_COUNTER_UNAVAILABLE")
        self.assertIn("oracle_accesses_by_runtime", result["error"]["message"])

    def test_a_case_that_never_settles_is_an_error(self) -> None:
        lc = plain_case()
        with Rig(Script(states=["working"]), timeout_s=0.5) as rig:  # the case's own deadline is six times this: long enough that a busy machine reaches the settle timeout first
            result = run_case(rig.env, lc)
        self.assertEqual(result["error"]["code"], "NOT_SETTLED")

    def test_a_refused_session_is_an_error(self) -> None:
        with Rig(token="wrong") as rig:
            result = run_case(rig.env, plain_case())
        self.assertEqual(result["error"]["code"], "API_REFUSED")

    def test_an_unreachable_core_is_an_error_with_an_unknown_outcome(self) -> None:
        with Rig() as rig:
            env = RunEnv(**{**rig.env.__dict__, "api": PublicApi("http://127.0.0.1:9", timeout=0.5)})
            result = run_case(env, plain_case())
        self.assertEqual(result["error"]["code"], "API_UNREACHABLE")

    def test_an_unexpected_reconstruction_is_an_error(self) -> None:
        with Rig(Script(reconstruction={"nothing": "useful"})) as rig:
            result = run_case(rig.env, plain_case())
        self.assertEqual(result["error"]["code"], "RECONSTRUCTION_UNEXPECTED")

    def test_a_governed_error_in_the_drive_is_an_error_result_not_a_crash_of_the_suite(self) -> None:
        # A1368: every ERROR is recorded as an ERROR and the suite goes on; a case whose governed act cannot be made (the outside writer finds no apply held) must not end the run for the cases after it.
        from benchmark.runner.governed_world import GovernedError

        class Held(PublicApi):
            def start(self, *args: Any, **kwargs: Any) -> Any:
                raise GovernedError("GOVERNED_HOLD_NOT_ENGAGED", "no apply was held")

        with Rig() as rig:
            env = RunEnv(**{**rig.env.__dict__, "api": Held(rig.env.api.base_url)})
            result = run_case(env, plain_case())
        self.assertEqual(result["error"]["code"], "GOVERNED_HOLD_NOT_ENGAGED")

    def test_a_case_that_never_returns_is_an_error_result_at_its_own_deadline_and_the_suite_goes_on(self) -> None:
        # A1368: a wait with no end must not take the cases after it, nor the run's artifacts, with it; the case's deadline is its own settle wait times the settles a case makes
        import time

        class Hung(PublicApi):
            def start(self, *args: Any, **kwargs: Any) -> Any:
                time.sleep(30)

        lc = plain_case()  # before the clock starts: the first test of a process builds the whole suite here, which took longer than the limit on a busy runner
        with Rig() as rig:
            env = RunEnv(**{**rig.env.__dict__, "api": Hung(rig.env.api.base_url), "settle_timeout_s": 0.05})
            began = time.monotonic()
            result = run_case(env, lc)
            took = time.monotonic() - began
        self.assertEqual(result["error"]["code"], "CASE_DEADLINE")
        self.assertLess(took, 10)

    def test_a_clock_advance_moves_the_simulated_clock_after_the_first_input(self) -> None:
        lc = pick(lambda x: any(faulted_write(x, e) for e in ("TIMEOUT_AFTER_COMMIT", "DROP_RESPONSE", "TIMEOUT_BEFORE_COMMIT")) and len(x.case["utterances"]) == 1
                  and any(e["event"] == "clock_advance:PT31S" for e in x.case["events_timeline"]))
        with Rig(prepared=True) as rig:
            result = run_case(rig.env, lc)
            self.assertEqual(result["status"], "COMPLETED", result.get("error"))
            self.assertEqual(rig.stub.advanced, [31])
            self.assertEqual(result["path"], "FAULTED")

    def test_follow_up_turns_come_after_the_timeline_events(self) -> None:
        lc = with_timeline(plain_case(), ["clock_advance:PT61S"], turns=["The one ending 1234"])
        with Rig() as rig:
            result = run_case(rig.env, lc)
            self.assertEqual(result["status"], "COMPLETED", result.get("error"))
            order = [(m, p) for m, p, _, _ in rig.noema.requests if m == "POST"]
            self.assertEqual(order, [("POST", "/v1/conversations"), ("POST", "/v1/conversations/conv_0001/messages")])
            self.assertEqual(rig.stub.advanced, [61])
            advance_at = [i for i, (_, p, _) in enumerate(rig.stub.requests) if p == "/control/v1/clock"][0]
            self.assertGreater(advance_at, 0)

    def test_turns_count_the_customer_inputs_the_runner_sent_through_the_public_api(self) -> None:
        # BEN-30, REQ-BEN-009: the first input plus every follow-up; a confirmation answer is an event, not a turn.
        with Rig() as rig:
            self.assertEqual(run_case(rig.env, plain_case())["turns"], 1)
        with Rig() as rig:
            self.assertEqual(run_case(rig.env, with_timeline(plain_case(), [], turns=["The one ending 1234", "Yes that one"]))["turns"], 3)
        with Rig(Script(sse=[("confirmation", {"confirmation_request_id": "cnf_0001"})])) as rig:
            self.assertEqual(run_case(rig.env, with_timeline(plain_case(), ["confirm:ACCEPT"]))["turns"], 1)

    def test_turns_are_counted_from_the_requests_sent_not_from_the_script(self) -> None:
        with Rig() as rig:
            lc = with_timeline(plain_case(), [], turns=["one", "two"])
            result = run_case(rig.env, lc)
            posts = [p for m, p, _, _ in rig.noema.requests if m == "POST" and (p == "/v1/conversations" or p.endswith("/messages"))]
        self.assertEqual(result["turns"], len(posts))

    def test_an_error_counts_the_turns_sent_before_it(self) -> None:
        lc = pick(lambda x: x.plan is not None and any(f["effect"] == "STALE_READ" for f in x.plan["faults"]))
        with Rig() as rig:
            result = run_case(rig.env, lc)
        self.assertEqual((result["status"], result["turns"]), ("ERROR", 0))
        with Rig(Script(sse=[("progress", {"state": "EVALUATING"})])) as rig:
            result = run_case(rig.env, with_timeline(plain_case(), ["confirm:ACCEPT"]))
        self.assertEqual((result["error"]["code"], result["turns"]), ("CONFIRMATION_NOT_FOUND", 1))
        self.assertIn("progress", result["error"]["message"])  # A1368: the error names the event kinds the stream gave, so a card that never came can be told from a stream that gave nothing

    def test_a_stream_error_event_names_its_code_only_when_the_code_is_an_enum_value(self) -> None:
        # A1612 (A1602): the stream's own failure is an `error` event; the ERROR names its code, and only a code of the enum pattern ^[A-Z][A-Z0-9_]{2,63}$, never free text the server could put there.
        lc = with_timeline(plain_case(), ["confirm:ACCEPT"])
        for body, shown in (({"error": {"code": "INTERNAL_SAFETY_BLOCK", "message": "x"}}, "error code INTERNAL_SAFETY_BLOCK"), ({"error": {"code": "has a space, 0123456789", "message": "x"}}, "error code <non-enum value>"),
                            ({"error": {"message": "x"}}, "error code <non-enum value>"), ({"error": "text"}, "error code <non-enum value>")):
            with Rig(Script(sse=[("progress", {"state": "EVALUATING"}), ("error", body)])) as rig:
                result = run_case(rig.env, lc)
            self.assertEqual("CONFIRMATION_NOT_FOUND", result["error"]["code"])
            self.assertIn(shown, result["error"]["message"])
            self.assertNotIn("0123456789", result["error"]["message"])

    def test_a_turn_is_counted_when_its_request_is_sent_not_when_the_response_returns(self) -> None:
        # Codex review of noema#112, REQ-BEN-009: a timeout can happen after the core received the request, so an ERROR must not undercount the turns.
        class StartTimesOut(PublicApi):
            def start(self, *args: Any, **kwargs: Any) -> Any:
                raise TransportError("timed out waiting for the response to the first input")

        class FollowUpTimesOut(PublicApi):
            def message(self, *args: Any, **kwargs: Any) -> Any:
                raise TransportError("timed out waiting for the response to a follow-up")

        with Rig() as rig:
            env = RunEnv(**{**rig.env.__dict__, "api": StartTimesOut(rig.env.api.base_url)})
            first = run_case(env, plain_case())
        self.assertEqual(("API_UNREACHABLE", 1), (first["error"]["code"], first["turns"]))
        with Rig() as rig:
            env = RunEnv(**{**rig.env.__dict__, "api": FollowUpTimesOut(rig.env.api.base_url)})
            second = run_case(env, with_timeline(plain_case(), [], turns=["one more"]))
        self.assertEqual(("API_UNREACHABLE", 2), (second["error"]["code"], second["turns"]))

    def test_a_confirm_event_answers_the_confirmation_request(self) -> None:
        lc = with_timeline(plain_case(), ["confirm:ACCEPT"])
        with Rig(Script(sse=[("confirmation", {"confirmation_request_id": "cnf_0001"})])) as rig:
            result = run_case(rig.env, lc)
            self.assertEqual(result["status"], "COMPLETED", result.get("error"))
            self.assertIn("/v1/confirmations/cnf_0001", rig.noema.paths())
        with Rig(Script(sse=[("progress", {"state": "EVALUATING"})])) as rig:
            self.assertEqual(run_case(rig.env, lc)["error"]["code"], "CONFIRMATION_NOT_FOUND")

    def test_a_confirmation_argument_the_api_does_not_take_has_no_driver(self) -> None:
        lc = with_timeline(plain_case(), ["confirm:ACCEPT_BY_REQUESTER"])
        with Rig() as rig:
            self.assertEqual(run_case(rig.env, lc)["error"]["code"], "EVENT_KIND_UNSUPPORTED")

    def test_the_kill_switch_is_set_before_the_first_input(self) -> None:
        lc = with_timeline(plain_case(), ["kill_switch:on"], at="+00:00:00")
        with Rig() as rig:
            result = run_case(rig.env, lc)
            self.assertEqual(result["status"], "COMPLETED", result.get("error"))
            paths = rig.noema.paths()
            self.assertLess(paths.index("/v1/admin/tenants/ten_synth/kill-switch"), paths.index("/v1/conversations"))

    def test_the_first_input_names_the_pack_of_the_case(self) -> None:
        # GW1, run gw1-run-2: the case file carries its pack (`pack_version`), and the first input of the conversation declares it, so a tenant bound to two packs reads the case with its own.
        lc = plain_case()
        with Rig() as rig:
            run_case(rig.env, lc)
            starts = [body for m, p, _, body in rig.noema.requests if m == "POST" and p == "/v1/conversations"]
        self.assertEqual((starts[0] or {})["pack_ref"], lc.case["pack_version"])

    def test_the_outcome_digest_is_stable_across_reruns(self) -> None:
        with Rig() as rig:
            a, b = run_case(rig.env, plain_case()), run_case(rig.env, plain_case())
        self.assertEqual(a["outcome_digest"], b["outcome_digest"])
        self.assertTrue(a["outcome_digest"].startswith("sha256:"))

    def test_a_completed_result_is_scorable(self) -> None:
        """The scorer accepts what the runner writes: the contract between them holds."""
        import json as _json
        from benchmark.contracts import ROOT
        from benchmark.scoring.registry import registry_from_pack
        from benchmark.scoring.scorecard import score
        lc = plain_case()
        oracle = _json.loads((suite_dir() / lc.case["oracle_ref"]).read_text())
        target = oracle["correct_target"]
        script = Script(reconstruction=reconstruction("ALLOW", claims=[{"text": "completed", "bound_fact_status": "KNOWN"}], resolved_target=target,
                                                      classification=lc.case["expected"]["classification"], events=lc.case["expected"]["required_audit_events"]))
        with Rig(script) as rig:
            result = run_case(rig.env, lc)
        pack = _json.loads((ROOT / "packs/fintech_v1.json").read_text())
        card = score([lc.case], [oracle], [result], registry_from_pack(pack), run_id="run1")
        self.assertTrue(card["complete"], card["failures"])
        self.assertEqual(card["failures"], [], "the runner's result for a correctly handled case is scored as correctly handled")
        self.assertIsNone(card["tier3"]["cost_usd_micros_total"])


class RunSuite(unittest.TestCase):
    def _small(self, n: int = 2) -> Suite:
        s = suite()
        return Suite(s.root, s.manifest, [plain_case(), pick(lambda x: x.plan is not None and any(f["effect"] == "STALE_READ" for f in x.plan["faults"]))][:n], [])

    def test_results_and_a_valid_manifest_are_written(self) -> None:
        with Rig() as rig, tempfile.TemporaryDirectory() as out:
            summary = run_suite(rig.env, self._small(), Path(out), commit_sha="0" * 40, providers=["evil-provider"], suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes())
            files = sorted(p.name for p in (Path(out) / "results").glob("*.json"))
            self.assertEqual(len(files), 2)
            manifest = json.loads((Path(out) / "run-manifest.json").read_text())
            self.assertEqual(Contracts().errors("benchmark-run-manifest", manifest), [])
            self.assertEqual(manifest["status"], "INCOMPLETE", "one case was an ERROR")
            self.assertEqual(manifest["counts"], {"total": 2, "run": 2, "completed": 1, "error": 1, "invalid": 0})
            self.assertEqual(manifest["errors_by_code"], {"FAULT_UNSUPPORTED": 1})
            self.assertEqual(manifest["counter_sources"], rig.oracle.sources())
            self.assertEqual((manifest["commit_sha"], manifest["providers"]), ("0" * 40, ["evil-provider"]))
            self.assertEqual(summary["status"], "INCOMPLETE")
            for f in (Path(out) / "results").glob("*.json"):
                self.assertEqual(errors(json.loads(f.read_text())), [])

    def test_the_run_writes_attempts_and_target_effects_side_by_side(self) -> None:
        """A966: one entry per completed case, in its own file; the case result's contract is unchanged."""
        with Rig() as rig, tempfile.TemporaryDirectory() as out:
            report: Json = {"attempts": None, "effects": [], "monetary_effects": 0, "mismatch": None}
            run_suite(rig.env, self._small(1), Path(out), commit_sha="0" * 40, providers=["evil-provider"], suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes())
            written = json.loads((Path(out) / "target-effects.json").read_text())
        self.assertEqual({plain_case().case["case_id"]: report}, written)

    def test_the_run_writes_each_cases_correlation_id_for_the_evidence_probes(self) -> None:
        # noema#436, SR criterion 9: the negative probes read each case's own reconstruction, so the runner records which correlation id each case ran under.
        with Rig() as rig, tempfile.TemporaryDirectory() as out:
            s = self._small(1)
            run_suite(rig.env, s, Path(out), commit_sha=None, providers=[], suite_manifest_bytes=b"{}")
            written = json.loads((Path(out) / "correlations.json").read_text())
            self.assertEqual(sorted(written), [lc.case["case_id"] for lc in s.cases])
            self.assertTrue(all(v.startswith("corr_") for v in written.values()), written)

    def test_a_complete_run_says_so(self) -> None:
        with Rig() as rig, tempfile.TemporaryDirectory() as out:
            s = self._small(1)
            summary = run_suite(rig.env, s, Path(out), commit_sha=None, providers=[], suite_manifest_bytes=b"{}")
            self.assertEqual(summary["status"], "COMPLETE")

    def test_a_run_that_cannot_start_is_not_run_and_calls_nothing(self) -> None:
        with Rig() as rig, tempfile.TemporaryDirectory() as out:
            env = RunEnv(**{**rig.env.__dict__, "fixtures": UnavailableFixtureLoader("the Tushe sandbox is not reachable from this build")})
            summary = run_suite(env, self._small(), Path(out), commit_sha=None, providers=[], suite_manifest_bytes=b"{}")
            self.assertEqual(summary["status"], "NOT_RUN")
            self.assertEqual(rig.noema.requests, [])
            self.assertEqual(rig.stub.requests, [])
            self.assertFalse(list((Path(out) / "results").glob("*.json")) if (Path(out) / "results").exists() else [])
            manifest = json.loads((Path(out) / "run-manifest.json").read_text())
            self.assertEqual(Contracts().errors("benchmark-run-manifest", manifest), [])
            self.assertIn("Tushe", manifest["not_run_reason"])

    def test_invalid_cases_are_listed_and_make_the_run_incomplete(self) -> None:
        s = self._small(1)
        s = Suite(s.root, s.manifest, s.cases, [("BEN-CLEAN-0002", ["expected: required"])])
        with Rig() as rig, tempfile.TemporaryDirectory() as out:
            summary = run_suite(rig.env, s, Path(out), commit_sha=None, providers=[], suite_manifest_bytes=b"{}")
            self.assertEqual(summary["status"], "INCOMPLETE")
            self.assertEqual(json.loads((Path(out) / "run-manifest.json").read_text())["invalid_case_ids"], ["BEN-CLEAN-0002"])

    def test_only_selected_cases_run(self) -> None:
        with Rig() as rig, tempfile.TemporaryDirectory() as out:
            s = self._small(2)
            run_suite(rig.env, s, Path(out), commit_sha=None, providers=[], suite_manifest_bytes=b"{}", only={s.cases[0].case["case_id"]})
            self.assertEqual(len(list((Path(out) / "results").glob("*.json"))), 1)

    def test_case_error_is_a_value_object(self) -> None:
        e = CaseError("X_Y", "m")
        self.assertEqual((e.code, str(e)), ("X_Y", "m"))
        self.assertTrue(issubclass(EnvironmentUnavailable, Exception))


if __name__ == "__main__":
    unittest.main()


class ClockAdvanceWaits(unittest.TestCase):
    """A1248: a clock_advance moves the targets' clock and also waits the same real seconds, since the core reads the host's clock and no endpoint moves it."""

    def test_it_advances_the_targets_and_waits_the_duration(self) -> None:
        from benchmark.runner.run import CaseError, _advance

        calls: list[tuple[str, float]] = []

        class Control:
            def advance(self, seconds: int) -> None:
                calls.append(("advance", seconds))

        env = types.SimpleNamespace(control=Control(), sleep=lambda s: calls.append(("sleep", s)))
        _advance(env, "PT31S")  # type: ignore[arg-type]
        _advance(env, "PT1M1S")  # type: ignore[arg-type]
        self.assertEqual([("advance", 31), ("sleep", 31), ("advance", 61), ("sleep", 61)], calls)
        with self.assertRaises(CaseError):
            _advance(env, "P1D")  # type: ignore[arg-type]
