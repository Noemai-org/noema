"""The RECORD_ACCESSED check of the G1 stack run (SR's first-dispatch condition 1 on noema#436; REQ-AUD-003; G1 evidence item 3: one RECORD_ACCESSED line per read).
Runs the real script on real files. SYNTHETIC log lines."""
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / "g1_record_access.py"


def line(corr: str, outcome: str, **extra: str) -> str:
    d = {"time": "t", "level": "INFO", "msg": "RECORD_ACCESSED", "tenant_id": "ten_alpha", "principal": "prn_1", "correlation_id": corr, "outcome": outcome}
    d.update(extra)
    return json.dumps(d)


def request(corr: str, kind: str = "reconstruction", status: int = 200, **extra: object) -> dict[str, object]:
    d: dict[str, object] = {"case_id": "c", "correlation_id": corr, "method": "GET", "path": "/v1/reconstruction/x", "status": status, "kind": kind}
    d.update(extra)
    return d


ONE_EACH = [request("corr_a"), request("corr_b")]


class RecordAccessed(unittest.TestCase):
    def check(self, lines: list[str], correlations: dict[str, str] | None = None, requests: object = "default") -> tuple[int, str]:
        """`requests` is the runner's own per-request record (A354): a list of objects, raw text, or None for no file. The expected count comes from it, never from a constant."""
        with tempfile.TemporaryDirectory() as tmp:
            log, cor, req = Path(tmp) / "core.log", Path(tmp) / "correlations.json", Path(tmp) / "requests.jsonl"
            log.write_text("\n".join(lines) + "\n", encoding="utf-8")
            cor.write_text(json.dumps(correlations if correlations is not None else {"c1": "corr_a", "c2": "corr_b"}), encoding="utf-8")
            if requests == "default":
                requests = ONE_EACH
            if isinstance(requests, str):
                req.write_text(requests, encoding="utf-8")
            elif requests is not None:
                req.write_text("".join(json.dumps(x) + "\n" for x in requests), encoding="utf-8")  # type: ignore[attr-defined]
            r = subprocess.run([sys.executable, "-I", str(SCRIPT), "--core-log", str(log), "--correlations", str(cor), "--requests", str(req)], capture_output=True, text=True, check=False)
            return r.returncode, r.stdout + r.stderr

    GOOD = [line("corr_a", "SERVED"), line("corr_a", "NOT_FOUND_OR_NOT_AUTHORIZED"), line("corr_b", "SERVED"), '{"msg":"other"}']

    def test_one_served_line_per_case_is_met(self) -> None:
        self.assertEqual(self.check(self.GOOD)[0], 0)

    # A354: the expected count is derived from the run's own request record, not a constant.
    def test_the_expected_count_follows_the_requests_the_runner_made(self) -> None:
        two = [request("corr_a"), request("corr_a"), request("corr_b")]  # US-06 style: an initial read and a read after recovery
        self.assertEqual(self.check(self.GOOD + [line("corr_a", "SERVED")], requests=two)[0], 0)
        code, text = self.check(self.GOOD, requests=two)  # one SERVED line where the record says two requests were made
        self.assertEqual(code, 1, text)
        self.assertIn("corr_a", text)

    def test_a_probe_or_a_refused_read_does_not_add_to_the_expected_count(self) -> None:
        extra = ONE_EACH + [request("corr_a", kind="probe", status=404), request("corr_a", kind="probe", status=401), request("corr_b", status=404), request("corr_a", kind="case")]
        self.assertEqual(self.check(self.GOOD, requests=extra)[0], 0)

    def test_a_missing_empty_or_unreadable_request_record_is_not_run(self) -> None:
        for what, requests in (("missing", None), ("empty", ""), ("no reconstruction request", [request("corr_a", kind="case")])):
            with self.subTest(what):
                code, text = self.check(self.GOOD, requests=requests)
                self.assertEqual(code, 3, text)

    def test_a_request_line_with_anything_beyond_the_six_fields_is_not_met(self) -> None:
        for extra in ({"authorization": "x"}, {"body": "{}"}, {"token": "t"}):
            with self.subTest(list(extra)):
                code, text = self.check(self.GOOD, requests=ONE_EACH + [request("corr_a", **extra)])
                self.assertEqual(code, 1, text)
                self.assertNotIn("Bearer", text)

    def test_a_negative_probe_may_name_a_correlation_that_does_not_exist_but_a_read_may_not(self) -> None:
        # Codex P2 on noema#730: the evidence's unknown-correlation probe requests a reconstruction of a correlation that is not in correlations.json, and expects a 404. That is a legitimate
        # probe, not a read of another run: it must not make the record NOT MET. A reconstruction or case request for a correlation outside the run still is.
        probe = request("corr_does_not_exist", kind="probe", status=404)
        self.assertEqual(self.check(self.GOOD, requests=ONE_EACH + [probe])[0], 0)
        self.assertEqual(self.check(self.GOOD, requests=ONE_EACH + [request("corr_does_not_exist", kind="reconstruction", status=404)])[0], 1)
        self.assertEqual(self.check(self.GOOD, requests=ONE_EACH + [request("corr_does_not_exist", kind="case")])[0], 1)
        # a probe that WAS served adds a SERVED line the record does not expect, so it still fails
        self.assertEqual(self.check(self.GOOD + [line("corr_does_not_exist", "SERVED")], requests=ONE_EACH + [probe])[0], 1)

    def test_a_malformed_request_line_or_a_request_for_another_run_is_not_met(self) -> None:
        for what, requests in (
            ("not json", json.dumps(ONE_EACH[0]) + "\nnot json\n"),
            ("a string status", ONE_EACH + [request("corr_a", status="200")]),
            ("an unknown kind", ONE_EACH + [request("corr_a", kind="other")]),
            ("a correlation that is not a case of this run", ONE_EACH + [request("corr_zzz")]),
        ):
            with self.subTest(what):
                code, text = self.check(self.GOOD, requests=requests)
                self.assertEqual(code, 1, text)

    def test_a_case_with_no_served_line_is_not_met(self) -> None:
        code, text = self.check([line("corr_a", "SERVED")])
        self.assertEqual(code, 1, text)
        self.assertIn("corr_b", text)

    def test_two_served_lines_for_one_case_is_not_met(self) -> None:
        self.assertEqual(self.check(self.GOOD + [line("corr_a", "SERVED")])[0], 1)

    def test_a_served_line_for_an_unknown_correlation_is_not_met(self) -> None:
        self.assertEqual(self.check(self.GOOD + [line("corr_zzz", "SERVED")])[0], 1)

    def test_no_line_at_all_is_not_run_never_zero(self) -> None:
        self.assertEqual(self.check(['{"msg":"other"}'])[0], 3)

    def test_an_unreadable_log_or_no_correlations_is_not_run(self) -> None:
        self.assertEqual(self.check(self.GOOD, {})[0], 3)
        r = subprocess.run([sys.executable, "-I", str(SCRIPT), "--core-log", "/nonexistent", "--correlations", "/nonexistent", "--requests", "/nonexistent"], capture_output=True, text=True, check=False)
        self.assertEqual(r.returncode, 3)

    def test_a_line_that_carries_record_content_is_not_met(self) -> None:
        code, text = self.check(self.GOOD + [line("corr_a", "NOT_FOUND", payload="x")])
        self.assertEqual(code, 1, text)
        self.assertIn("payload", text)

    def test_a_malformed_record_accessed_line_is_not_met(self) -> None:
        self.assertEqual(self.check(self.GOOD + ['RECORD_ACCESSED not json'])[0], 1)


class RoleOnTheLine(unittest.TestCase):
    """REC-19 (A1110) writes the principal's role on the access line (A1270). The roles accepted are the session roles of services/core/edge/session/session.go, read from it."""

    def run_with(self, session_go: Path | None = None, **extra: str) -> subprocess.CompletedProcess:
        with tempfile.TemporaryDirectory() as tmp:
            t = Path(tmp)
            (t / "core.log").write_text(line("corr_a", "SERVED", **extra) + "\n", encoding="utf-8")
            (t / "cor.json").write_text(json.dumps({"c1": "corr_a"}), encoding="utf-8")
            (t / "req.jsonl").write_text(json.dumps(request("corr_a")) + "\n", encoding="utf-8")
            argv = [sys.executable, "-I", str(SCRIPT), "--core-log", str(t / "core.log"), "--correlations", str(t / "cor.json"), "--requests", str(t / "req.jsonl")]
            if session_go is not None:
                argv += ["--session-go", str(session_go)]
            return subprocess.run(argv, capture_output=True, text=True)

    def test_each_of_the_four_session_roles_is_met(self) -> None:
        for role in ("customer", "ops", "approver", "audit"):
            self.assertEqual(0, self.run_with(role=role).returncode, role)

    def test_a_role_that_is_not_a_session_role_is_not_met(self) -> None:
        for role in ("admin", "Audit", "audit 1"):
            self.assertEqual(1, self.run_with(role=role).returncode, role)

    def test_a_role_that_is_a_list_or_an_object_is_a_not_met_line_and_not_a_crash(self) -> None:
        for value in (["audit"], {"a": "audit"}, 7, None):
            done = self.run_with(role=value)  # type: ignore[arg-type]
            self.assertEqual(1, done.returncode, repr(value))
            self.assertIn("NOT MET: line 1: a RECORD_ACCESSED line's role is not a session role", done.stdout)
            self.assertNotIn("Traceback", done.stderr)

    def test_any_other_extra_key_is_not_met(self) -> None:
        self.assertEqual(1, self.run_with(amount="word").returncode)

    def test_a_line_with_no_role_is_still_met(self) -> None:
        self.assertEqual(0, self.run_with().returncode)

    def test_the_set_follows_session_go(self) -> None:
        """A hard-coded copy of the four would fail here: the file given has a different set."""
        with tempfile.TemporaryDirectory() as tmp:
            go = Path(tmp) / "session.go"
            go.write_text('package session\n\nconst (\n\tRoleEndUser  Role = "customer"\n\tRoleSteward  Role = "steward"\n)\n', encoding="utf-8")
            self.assertEqual(0, self.run_with(go, role="steward").returncode)
            self.assertEqual(1, self.run_with(go, role="audit").returncode)

    def test_a_session_go_that_names_no_role_is_not_run(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            go = Path(tmp) / "session.go"
            go.write_text("package session\n", encoding="utf-8")
            self.assertEqual(3, self.run_with(go, role="audit").returncode)


class JobLogCopy(unittest.TestCase):
    def run_in(self, tmp: Path, served: int) -> subprocess.CompletedProcess:
        (tmp / "service-logs").mkdir()
        (tmp / "joblog").mkdir()
        (tmp / "service-logs" / "core.log").write_text("".join(line("corr_a", "SERVED") + "\n" for _ in range(served)), encoding="utf-8")
        (tmp / "cor.json").write_text(json.dumps({"c1": "corr_a"}), encoding="utf-8")
        (tmp / "req.jsonl").write_text(json.dumps(request("corr_a")) + "\n", encoding="utf-8")
        return subprocess.run([sys.executable, "-I", str(SCRIPT), "--core-log", str(tmp / "service-logs" / "core.log"), "--correlations", str(tmp / "cor.json"), "--requests", str(tmp / "req.jsonl")],
                              capture_output=True, text=True)

    def test_a_not_met_is_also_written_to_the_job_log_directory_beside_the_service_logs(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            done = self.run_in(Path(tmp), served=3)
            self.assertEqual(1, done.returncode)
            copy = (Path(tmp) / "joblog" / "record-accessed.log").read_text(encoding="utf-8")
            self.assertIn("corr_a: 3 SERVED lines, the request record says 1 answered reconstruction requests", copy)
            self.assertEqual(done.stdout, copy)

    def test_a_met_check_leaves_the_same_copy_and_the_same_exit(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            done = self.run_in(Path(tmp), served=1)
            self.assertEqual(0, done.returncode)
            self.assertIn("record accessed: MET", (Path(tmp) / "joblog" / "record-accessed.log").read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
