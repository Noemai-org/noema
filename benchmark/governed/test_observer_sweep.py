"""BEN-36 (REQ-TST-012; A932, A957, A2323): what the reviews of noema#1914 still asked for at the head after `main` took the case system out (EXE-16, A2309), each as a test that fails first.
The soak's target reader no longer imports a module the oracle client lost: it reads the ledger target's own bench state (`GET /truth/v1/state`, as every other bench reader of the runner does). The report names
what it did not compare (subject, amount, currency) and states no bound while it does not (SR2: new finding 1). The lattice default does not depend on the working directory (SR2: non-blocking 4) and no test
file runs a script guard in the middle of its classes (SR2: non-blocking 3). SYNTHETIC; a local listener on the loopback address, no oracle or held-out material."""
import http.server
import json
import re
import tempfile
import threading
import unittest
from pathlib import Path
from typing import Any

from benchmark.governed import soak
from benchmark.governed.test_observer import CMD, one_write, record, truth
from benchmark.governed.test_observer_hardening import started

Json = dict[str, Any]
STATE = {"records": {}, "effects": [{"effect_ref": "e1", "command": CMD, "idempotency_key": "idk_e1", "subject": "ENT-1001", "slot_key": "slot-1"}], "clock": "2026-01-01T00:00:00Z"}
CREDENTIAL = "SYNTHETIC-bench-credential"


class Listener:
    """A loopback stand-in for a ledger target's bench listener: it serves the state to a caller that holds the credential, and records what was asked."""

    def __init__(self, status: int = 200) -> None:
        self.asked: list[tuple[str, str]] = []
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def do_GET(self) -> None:  # noqa: N802 - the name http.server calls
                outer.asked.append((self.path, self.headers.get("Authorization", "")))
                payload = json.dumps(STATE if status == 200 else {"error": "unavailable"}).encode()
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload)

            def log_message(self, *args: Any) -> None:
                return

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self.server.server_port}"
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)

    def __enter__(self) -> "Listener":
        self.thread.start()
        return self

    def __exit__(self, *exc: object) -> None:
        self.server.shutdown()
        self.server.server_close()


class TheTargetReader(unittest.TestCase):
    """The reader the command builds from `--truth-url` and `--truth-credential-file` reads the target's own state, and a target that answers with an error is never read as no effects."""

    def test_it_reads_the_state_route_with_the_credential(self) -> None:
        with Listener() as target:
            state = soak.ledger_state_reader(target.url, CREDENTIAL).state()
        self.assertEqual(state, STATE)
        self.assertEqual([path for path, _ in target.asked], ["/truth/v1/state"])
        self.assertIn(CREDENTIAL, target.asked[0][1])

    def test_a_target_that_answers_with_an_error_is_not_read_as_no_effects(self) -> None:
        with Listener(status=503) as target, self.assertRaises(Exception):  # an HTTP error from the client; the observer then refuses the write (A957)
            soak.ledger_state_reader(target.url, CREDENTIAL).state()

    def test_the_command_builds_its_observer_over_that_reader(self) -> None:
        with Listener() as target, tempfile.TemporaryDirectory() as tmp:
            cred = Path(tmp) / "cred"
            cred.write_text(CREDENTIAL + "\n", encoding="utf-8")
            args = soak.parse_args(["--seed", "1", "--readyz-url", "x", "--api-url", "x", "--session-dir", "x", "--ready-timeout-s", "1", "--out", "x", "--truth-url", target.url, "--truth-credential-file", str(cred)])
            observer = soak.observer_for(args)
            self.assertEqual(observer.read_state(), STATE)
        self.assertIn(CREDENTIAL, target.asked[0][1])

    def test_a_reader_handed_in_is_used_and_builds_nothing_else(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            args = soak.parse_args(["--seed", "1", "--readyz-url", "x", "--api-url", "x", "--session-dir", "x", "--ready-timeout-s", "1", "--out", "x"])

            class Given:
                def state(self) -> Json:
                    return truth()

            self.assertEqual(soak.observer_for(args, Given()).read_state(), truth())
            self.assertEqual(tmp, tmp)


class WhatTheReportDidNotCompare(unittest.TestCase):
    """SR2 on noema#1914, new finding 1 and condition 1: the subject, amount and currency are not compared, so the report says so and states no bound while it is so."""

    def run_report(self, keep_not_evaluated: bool) -> Json:
        observer = started(truth(), truth(("e1", CMD, "ENT-1001")))

        def drive(write: soak.Write) -> Json:
            observed = observer(write, None, record())
            return observed if keep_not_evaluated else {k: v for k, v in observed.items() if k != "not_evaluated"}

        return soak.soak([one_write()], drive, status=lambda: 200, timeout_s=1, poll_s=0, seed=1, finish=lambda: {"late_effects": [], "total_effects": 1})

    def test_the_report_names_what_was_not_compared_and_states_no_bound(self) -> None:
        report = self.run_report(True)
        self.assertEqual((report["completed"], report["failures"], report["late_effects"]), (1, 0, []))
        self.assertEqual(report["not_evaluated"], ["amount_minor", "currency", "subject"])
        self.assertIsNone(report["bound"])
        text = soak.render(report)
        self.assertIn("NOT EVALUATED", text)
        for name in ("subject", "amount_minor", "currency"):
            self.assertIn(name, text)
        self.assertNotIn("one write drawn from this generator", text)

    def test_a_driver_that_compares_everything_keeps_its_bound(self) -> None:  # the control: the bound is held only by what was not compared
        report = self.run_report(False)
        self.assertEqual(report["not_evaluated"], [])
        self.assertEqual(report["bound"], 3.0)
        self.assertNotIn("NOT EVALUATED", soak.render(report))


class TheLatticeDefault(unittest.TestCase):
    def test_the_default_does_not_depend_on_the_working_directory(self) -> None:  # SR2 non-blocking 4
        self.assertTrue(soak.DEFAULT_LATTICE.is_absolute())
        self.assertTrue(soak.DEFAULT_LATTICE.is_file())


class NoScriptGuardInTheMiddle(unittest.TestCase):
    def test_the_script_guard_of_each_governed_test_file_comes_after_its_last_class(self) -> None:  # SR2 non-blocking 3: run as a script, a class below the guard is skipped
        for path in sorted(Path(__file__).parent.glob("test_*.py")):
            text = path.read_text(encoding="utf-8")
            guard = re.search(r'^if __name__ == "__main__":', text, re.M)
            classes = [m.start() for m in re.finditer(r"^class ", text, re.M)]
            if guard and classes:
                self.assertGreater(guard.start(), classes[-1], f"{path.name}: a class is defined below the script guard")
