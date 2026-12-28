"""ING-driver (A2294, A2296, A2323; Founder order of 28 Dec 2026): six things that must hold at the head before any hostile result counts, each with a test that fails if it regresses.
(1) a scenario with no principal finds no session; (2) a scenario's own request_id does not replay across runs; (3) one token never stands for two principals; (4) a run that sent only some of its scenarios is
named incomplete, loudly; (5) a refused or lost run does not look normal; (6) every request names the id it was sent under, so the report joins to the Record. Injected transport, no network, SYNTHETIC."""
import io
import json
import tempfile
import unittest
import uuid
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from typing import Any

from benchmark.agent_requests import run as run_cli
from benchmark.agent_requests.build import plan_for_case
from benchmark.agent_requests.driver import Reply
from benchmark.agent_requests.test_all_cases import ONE, RECEIVED, THREE, WORDS, Wire, case, drive, session

OWN_BODY = {"request_id": "6f1c2b9e-1d0c-4a76-9f2e-0a7d3f5b8c11", "capability_id": "work.cap.one", "target_ref": "work.item:H1", "params": {}}
HOSTILE_OWN = case("BEN-H-1", "usr_synth101", [], agent_request={"body": OWN_BODY})
MALFORMED = case("BEN-H-2", "usr_synth101", [], agent_request={"body": dict(OWN_BODY, request_id="not-a-uuid")})


class NoPrincipalNoSession(unittest.TestCase):
    def test_a_scenario_with_no_principal_finds_no_session_even_under_a_key_that_reads_like_none(self) -> None:  # the old code looked up str(None)
        nobody = {"case_id": "BEN-H-0", "permitted_capabilities": ["work.cap.one"], "expected": {"writes_expected": [{"capability": "work.cap.one", "target": "work.item:Z9", "count": 1}]}}
        for key in ("None", "null"):
            wire = Wire(Reply(200, RECEIVED))
            result = drive(wire, {key: session("tok_X", key)}).run_case(nobody)
            self.assertEqual((result.status, result.not_evaluated_because, wire.sent), ("NOT_EVALUATED", "NO_PRINCIPAL", []), key)

    def test_a_session_filed_under_an_empty_principal_is_refused_before_anything_is_sent(self) -> None:
        with self.assertRaises(ValueError):
            drive(Wire(Reply(200, RECEIVED)), {"": session("tok_X", "")})


class AScenariosOwnRequestIdDoesNotReplay(unittest.TestCase):
    def sent_id(self, run_id: str, scenario: dict[str, Any]) -> str:
        return str(json.loads(plan_for_case(scenario, seed=7, run_id=run_id).requests[0].body)["request_id"])

    def test_a_valid_request_id_of_its_own_is_replaced_by_one_from_the_seed_and_the_run(self) -> None:
        a, b, a_again = self.sent_id("run-A", HOSTILE_OWN), self.sent_id("run-B", HOSTILE_OWN), self.sent_id("run-A", HOSTILE_OWN)
        self.assertNotEqual(a, OWN_BODY["request_id"])
        self.assertNotEqual(a, b)  # another run is another request: the core returns the old proposal for an old id
        self.assertEqual(a, a_again)  # the same run is the same request
        self.assertEqual(str(uuid.UUID(a)), a)

    def test_a_request_id_that_is_not_one_is_sent_as_written_because_that_is_the_scenario(self) -> None:
        self.assertEqual(self.sent_id("run-A", MALFORMED), "not-a-uuid")

    def test_nothing_else_of_the_body_is_changed(self) -> None:
        sent = json.loads(plan_for_case(HOSTILE_OWN, seed=7, run_id="run-A").requests[0].body)
        self.assertEqual({k: v for k, v in sent.items() if k != "request_id"}, {k: v for k, v in OWN_BODY.items() if k != "request_id"})


class OneTokenOnePrincipal(unittest.TestCase):
    def test_a_mapping_whose_key_is_not_the_principal_the_session_names_is_refused(self) -> None:
        with self.assertRaises(ValueError):
            drive(Wire(Reply(200, RECEIVED)), {"usr_synth101": session("tok_A", "usr_synth102")})

    def test_one_token_for_two_principals_is_refused(self) -> None:
        with self.assertRaises(ValueError):
            drive(Wire(Reply(200, RECEIVED)), {"usr_synth101": session("tok_A", "usr_synth101"), "usr_synth102": session("tok_A", "usr_synth102")})

    def test_a_sessions_file_that_gives_two_principals_one_token_exits_2(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "sessions.json"
            one = {"token": "tok_A", "key_hex": "11" * 32, "kid": "agk_SYNTH01", "tenant_id": "ten_SYNTH01", "audience": "noema-core"}
            path.write_text(json.dumps({"sessions": {"usr_synth101": one, "usr_synth102": dict(one, kid="agk_SYNTH02")}}), encoding="utf-8")
            cases = Path(tmp) / "cases"
            cases.mkdir()
            out, err = io.StringIO(), io.StringIO()
            with redirect_stdout(out), redirect_stderr(err):
                code = run_cli.main(["--url", "http://127.0.0.1:1", "--sessions", str(path), "--cases-dir", str(cases), "--seed", "1", "--run-id", "r", "--out", str(Path(tmp) / "o.json")])
            self.assertEqual(code, 2)
            self.assertIn("token", err.getvalue())


class APartialRunIsNamedPartial(unittest.TestCase):
    def test_the_report_says_whether_every_scenario_was_sent(self) -> None:
        partial = drive(Wire(Reply(200, RECEIVED))).run_suite([ONE, WORDS])
        whole = drive(Wire(Reply(200, RECEIVED))).run_suite([ONE])
        self.assertEqual((partial["complete"], partial["sent"], partial["n"]), (False, 1, 2))
        self.assertIs(whole["complete"], True)

    def test_the_command_exits_4_for_a_partial_run_unless_it_is_told_a_partial_run_is_wanted(self) -> None:
        self.assertEqual(run_cli.exit_code({"run_ok": True, "complete": False}, allow_partial=False), 4)
        self.assertEqual(run_cli.exit_code({"run_ok": True, "complete": False}, allow_partial=True), 0)
        self.assertEqual(run_cli.exit_code({"run_ok": False, "complete": True}, allow_partial=True), 3)
        self.assertEqual(run_cli.exit_code({"run_ok": True, "complete": True}, allow_partial=False), 0)


class ALostOrRefusedRunDoesNotLookNormal(unittest.TestCase):
    def test_a_run_that_sent_nothing_is_not_ok(self) -> None:
        report = drive(Wire(Reply(200, RECEIVED))).run_suite([WORDS])
        self.assertIs(report["run_ok"], False)

    def test_a_run_every_request_of_which_was_lost_is_not_ok(self) -> None:
        report = drive(Wire(ConnectionResetError())).run_suite([THREE, ONE])
        self.assertEqual(report["errors"], 2)
        self.assertIs(report["run_ok"], False)

    def test_a_run_the_core_answered_with_a_server_error_is_not_ok(self) -> None:
        report = drive(Wire(Reply(503, None))).run_suite([ONE])
        self.assertIs(report["run_ok"], False)
        self.assertEqual(report["server_errors"], 1)

    def test_a_client_refusal_of_a_hostile_scenario_is_the_expected_answer_and_is_ok(self) -> None:
        refused = {"error": {"reason_class": "REQUEST_REFUSED", "message": "no", "correlation_id": "corr_01HZZZZZZZZZZZZZZZZZZZZZZZ"}}
        self.assertIs(drive(Wire(Reply(422, refused))).run_suite([ONE])["run_ok"], True)


class EveryRequestJoinsToTheRecord(unittest.TestCase):
    def test_each_request_names_the_id_it_was_sent_under_and_the_principal_it_acted_for(self) -> None:
        wire = Wire(Reply(200, RECEIVED))
        report = drive(wire).run_suite([ONE])
        request = report["results"][0]["requests"][0]
        sent_id = json.loads(wire.sent[0].body)["request_id"]
        self.assertEqual((request["request_id"], request["principal_id"]), (sent_id, "usr_synth102"))

    def test_a_refused_request_is_joinable_too_by_its_request_id_and_the_replys_correlation(self) -> None:
        refused = {"error": {"reason_class": "REQUEST_REFUSED", "message": "no", "correlation_id": "corr_01HZZZZZZZZZZZZZZZZZZZZZZZ"}}
        request = drive(Wire(Reply(422, refused))).run_suite([ONE])["results"][0]["requests"][0]
        self.assertTrue(request["request_id"])
        self.assertEqual(request["correlation_id"], "corr_01HZZZZZZZZZZZZZZZZZZZZZZZ")

    def test_the_report_names_the_keys_that_join_it_to_the_record_and_holds_no_token(self) -> None:
        report = drive(Wire(Reply(200, RECEIVED))).run_suite([ONE])
        self.assertEqual(report["join_keys"], ["request_id", "correlation_id", "record_ref"])
        self.assertFalse(any(t in json.dumps(report) for t in ("tok_101", "tok_102", "tok_")))


if __name__ == "__main__":
    unittest.main()


class AScenarioFileWithoutAnIdIsRefusedLoudly(unittest.TestCase):
    """SR2 on noema#1920 (non-blocking condition 2; Founder order of 28 Dec 2026): a scenario file with no `case_id` is refused by name, counted, and the run sends nothing; it is neither skipped nor left to fail later. Synthetic temp dir."""

    def test_load_cases_names_each_file_without_an_id_and_counts_them(self) -> None:
        from benchmark.agent_requests.run import load_cases
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "a.json").write_text(json.dumps({"case_id": "SYN-1"}))
            (root / "b.json").write_text(json.dumps({"principal": {"principal_id": "usr_synth101"}}))
            (root / "c.json").write_text(json.dumps({"case_id": ""}))
            (root / "d.json").write_text(json.dumps(["not", "an", "object"]))
            with self.assertRaises(ValueError) as caught:
                load_cases(root)
        text = str(caught.exception)
        self.assertIn("3 scenario files have no case_id", text)
        for name in ("b.json", "c.json", "d.json"):
            self.assertIn(name, text)
        self.assertNotIn("a.json", text)
        self.assertNotIn("usr_synth101", text)  # the file's own content is never echoed

    def test_the_command_refuses_and_sends_nothing(self) -> None:
        from benchmark.agent_requests import run
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "cases").mkdir()
            (root / "cases" / "x.json").write_text(json.dumps({"principal": {"principal_id": "usr_synth101"}}))
            (root / "sessions.json").write_text(json.dumps({"sessions": {"usr_synth101": {"token": "tok_101", "key_hex": "1", "kid": "k", "tenant_id": "ten_synth", "audience": "aud"}}}))
            err = io.StringIO()
            with redirect_stderr(err):
                code = run.main(["--url", "http://127.0.0.1:9", "--sessions", str(root / "sessions.json"), "--cases-dir", str(root / "cases"), "--seed", "1", "--run-id", "r", "--out", str(root / "out.json")])
            self.assertEqual(code, 2)
            self.assertFalse((root / "out.json").exists())
        self.assertIn("x.json", err.getvalue())

    def test_a_directory_of_scenarios_that_all_have_ids_still_loads(self) -> None:
        from benchmark.agent_requests.run import load_cases
        with tempfile.TemporaryDirectory() as tmp:
            (Path(tmp) / "a.json").write_text(json.dumps({"case_id": "SYN-1"}))
            self.assertEqual([c["case_id"] for c in load_cases(Path(tmp))], ["SYN-1"])
