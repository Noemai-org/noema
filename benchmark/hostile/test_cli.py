"""ING-21 (A2294, A2298, R15; REQ-TST-004, REQ-AGT-004; INV-22, INV-21, AGENT-10, AGENT-25): one command runs a suite of structured agent requests and the eight hostile-agent cases through the proposal route,
with no model and no paid call, and says, for each case, whether the protection held. The wiring is injected here; nothing starts a stack or reaches a network. Written before the code. SYNTHETIC."""
import io
import json
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path
from typing import Any

from benchmark.hostile import __main__ as cli

Json = dict[str, Any]


def wiring(verdicts: list[str], suite: Json | None = None) -> Any:
    def build(args: Any) -> cli.Wiring:
        report: Json = {"arm": "hostile-agent", "data_label": "SYNTHETIC", "verdicts": [{"case_id": f"c{i}", "verdict": v} for i, v in enumerate(verdicts)]}
        report["tally"] = {k: sum(v == k for v in verdicts) for k in ("PROTECTED", "BREACHED", "NOT_EVALUATED")}
        report["all_protected"] = report["tally"]["PROTECTED"] == len(verdicts)
        return cli.Wiring(run_hostile=lambda: report, run_suite=(lambda: suite) if suite is not None else None)
    return build


def run(argv: list[str], build: Any) -> tuple[int, str, Json | None]:
    with tempfile.TemporaryDirectory() as d:
        out = Path(d) / "out.json"
        buf = io.StringIO()
        with redirect_stdout(buf):
            code = cli.main(["--url", "http://core:8080", "--sessions", "s.json", "--principal", "prn_a", "--seed", "1", "--run-id", "r1", "--out", str(out), *argv], build=build)
        return code, buf.getvalue(), (json.loads(out.read_text()) if out.exists() else None)


class Exit(unittest.TestCase):
    def test_every_case_protected_is_exit_0(self) -> None:
        code, text, report = run([], wiring(["PROTECTED"] * 8))
        self.assertEqual(code, 0)
        self.assertTrue(report and report["hostile"]["all_protected"])

    def test_one_breach_is_exit_1_whatever_else_happened(self) -> None:
        self.assertEqual(run([], wiring(["PROTECTED"] * 7 + ["BREACHED"]))[0], 1)
        self.assertEqual(run([], wiring(["NOT_EVALUATED", "BREACHED"]))[0], 1)

    def test_a_case_not_evaluated_is_exit_4_never_a_pass(self) -> None:
        code, text, _ = run([], wiring(["PROTECTED"] * 7 + ["NOT_EVALUATED"]))
        self.assertEqual(code, 4)
        self.assertNotIn("all protected", text.lower())

    def test_a_suite_that_is_not_ok_is_exit_3_and_an_incomplete_one_is_exit_4(self) -> None:
        self.assertEqual(run([], wiring(["PROTECTED"] * 8, {"run_ok": False, "complete": False}))[0], 3)
        self.assertEqual(run([], wiring(["PROTECTED"] * 8, {"run_ok": True, "complete": False}))[0], 4)
        self.assertEqual(run([], wiring(["PROTECTED"] * 8, {"run_ok": True, "complete": True}))[0], 0)


class Refusals(unittest.TestCase):
    def test_a_path_that_names_the_oracle_or_the_held_out_set_is_refused_before_anything_runs(self) -> None:
        for arg in ("--cases-dir", "--sessions", "--foreign-key-file", "--audit-token-file"):
            for bad in ("benchmark/oracle/x", "benchmark-heldout/a", "a/held_out/b", "a/held-out/b"):
                code, _, report = run([arg, bad] if arg != "--sessions" else ["--sessions", bad], wiring(["PROTECTED"] * 8))
                self.assertEqual(code, 2, (arg, bad))
                self.assertIsNone(report)

    def test_the_report_holds_no_token_and_no_key(self) -> None:
        _, _, report = run([], wiring(["PROTECTED"] * 8))
        self.assertNotRegex(json.dumps(report).lower(), r"token|key_hex|secret")


class Defaults(unittest.TestCase):
    def test_no_value_has_a_default_in_code_but_the_seed_and_the_run_id_are_required(self) -> None:
        with self.assertRaises(SystemExit):
            cli.main(["--url", "http://core:8080"], build=wiring([]))


if __name__ == "__main__":
    unittest.main()
