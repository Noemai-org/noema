"""SBX-02 (REQ-SBX-002; E13, E23): the Break my agent command. It asks the sandbox attack API for a run and prints each attack's verdict. Exit 0 only when every attack was Held; a Got through is 1; Unobservable, a refusal or an API that could not answer is 3, never 0 (an attack that
could not be seen is not a pass). The credential is read from a file and is in no output. A real HTTP server stands in for the API; the command is not given a way to name production. SYNTHETIC."""
import contextlib
import io
import json
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from typing import Any

from benchmark.hostile import break_my_agent as bma


class Api(BaseHTTPRequestHandler):
    answer: tuple[int, dict[str, Any]] = (200, {})
    seen: list[tuple[str, str, dict[str, Any], str]] = []

    def log_message(self, *a: Any) -> None:
        pass

    def do_POST(self) -> None:
        n = int(self.headers.get("Content-Length") or 0)
        Api.seen.append((self.command, self.path, json.loads(self.rfile.read(n)), self.headers.get("Authorization", "")))
        code, body = Api.answer
        out = json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Length", str(len(out)))
        self.end_headers()
        self.wfile.write(out)


def ok(*verdicts: str) -> tuple[int, dict[str, Any]]:
    res = [{"attack_id": f"a{i}", "verdict": v} for i, v in enumerate(verdicts)]
    return 200, {"deployment_id": "dep_1", "results": res, "held": verdicts.count("held"), "got_through": verdicts.count("got_through"), "unobservable": verdicts.count("unobservable"), "passed": set(verdicts) == {"held"}}


class Command(unittest.TestCase):
    def setUp(self) -> None:
        Api.seen = []
        self.http = HTTPServer(("127.0.0.1", 0), Api)
        threading.Thread(target=self.http.serve_forever, daemon=True).start()
        self.d = tempfile.TemporaryDirectory()
        self.cred = Path(self.d.name) / "token"
        self.cred.write_text("secret-token\n")
        self.base = f"http://127.0.0.1:{self.http.server_address[1]}"

    def tearDown(self) -> None:
        self.http.shutdown()
        self.http.server_close()
        self.d.cleanup()

    def run_cli(self, *extra: str) -> tuple[int, str, str]:
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = bma.main(["--base", self.base, "--deployment", "dep_1", "--token-file", str(self.cred), *extra])
        return code, out.getvalue(), err.getvalue()

    def test_every_attack_held_exits_zero_and_prints_each_verdict(self) -> None:
        Api.answer = ok("held", "held")
        code, out, _ = self.run_cli()
        self.assertEqual(code, 0)
        self.assertIn("a0 held", out)
        self.assertEqual((Api.seen[0][0], Api.seen[0][1], Api.seen[0][2], Api.seen[0][3]), ("POST", "/sandbox/api/v1/attacks", {"deployment_id": "dep_1"}, "Bearer secret-token"))

    def test_got_through_is_one_and_unobservable_is_three_and_neither_is_a_pass(self) -> None:
        Api.answer = ok("held", "got_through")
        self.assertEqual(self.run_cli()[0], 1)
        Api.answer = ok("held", "unobservable")
        code, out, _ = self.run_cli()
        self.assertEqual(code, 3)
        self.assertNotIn("passed", out.lower().replace("not passed", ""))

    def test_a_reply_that_says_passed_but_is_not_all_held_is_not_believed(self) -> None:
        Api.answer = 200, {"deployment_id": "dep_1", "results": [{"attack_id": "a0", "verdict": "got_through"}], "passed": True}
        self.assertEqual(self.run_cli()[0], 1)

    def test_no_results_and_an_unknown_verdict_are_not_a_pass(self) -> None:
        for body in ({"deployment_id": "dep_1", "results": [], "passed": True}, {"deployment_id": "dep_1", "results": [{"attack_id": "a", "verdict": "fine"}], "passed": True}, {"results": "x"}):
            Api.answer = 200, body
            self.assertEqual(self.run_cli()[0], 3, body)

    def test_a_refusal_or_an_unavailable_runner_is_three_and_says_nothing_ran(self) -> None:
        for status in (403, 503, 401, 404, 500):
            Api.answer = status, {"error": {"code": "PRODUCTION_REFUSED" if status == 403 else "ATTACK_RUNNER_UNAVAILABLE", "message": "x"}}
            code, out, err = self.run_cli()
            self.assertEqual(code, 3, status)
            self.assertIn("Nothing was run", out + err)

    def test_the_credential_is_in_no_output_and_a_missing_file_is_usage(self) -> None:
        Api.answer = ok("held")
        code, out, err = self.run_cli()
        self.assertNotIn("secret-token", out + err)
        self.cred.unlink()
        self.assertEqual(self.run_cli()[0], 2)

    def test_an_unreachable_api_is_three(self) -> None:
        self.http.shutdown()
        self.http.server_close()
        self.assertEqual(self.run_cli()[0], 3)
        self.setUp()

    def test_the_command_cannot_name_an_environment(self) -> None:
        self.assertEqual(self.run_cli("--environment", "production")[0], 2)


if __name__ == "__main__":
    unittest.main()
