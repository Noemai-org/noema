"""BEN-29 (A2323): the dispatch workflows must be able to run a scenario and must fail when nothing ran. Text guards on the workflow files (the runs themselves are the dispatches).
Usage: python3 -I tools/ci/test_bench_dispatch_workflows.py"""
import re
import unittest
from pathlib import Path

W = Path(__file__).resolve().parents[2] / ".github/workflows"


class Dispatch(unittest.TestCase):
    def test_bench_suites_runs_through_the_stack_with_a_required_body_limit_and_no_default(self) -> None:
        text = (W / "bench-suites.yml").read_text(encoding="utf-8")
        self.assertIn("make bench-stack-run", text)
        self.assertNotIn('make "bench-$SUITE"', text)  # the bare host recipe has no loader and no session
        block = text.split("max_body_bytes:", 1)[1].split("reset:", 1)[0]
        self.assertIn("required: true", block)
        self.assertNotIn("\n        default:", block)
        self.assertIn("BENCH_MAX_BODY_BYTES: ${{ inputs.max_body_bytes }}", text)

    def test_bench_suites_has_go_and_a_job_length_and_a_suite_bound_that_a_person_gives(self) -> None:
        """SR2 on noema#1912, finding 2: setup-go as in bench-evil-modes.yml (the stack builds Go); no fixed job length and no default suite bound (no limit is approved in the repository)."""
        text = (W / "bench-suites.yml").read_text(encoding="utf-8")
        self.assertIn("actions/setup-go@", text)
        self.assertIn("go-version-file: services/core/go.mod", text)
        timeout_line = next(line for line in text.splitlines() if "timeout-minutes:" in line)
        self.assertNotRegex(timeout_line, r"timeout-minutes:\s*\d")
        self.assertIn("inputs.job_minutes", timeout_line)
        inputs = text.split("  workflow_dispatch:\n    inputs:\n", 1)[1].split("\npermissions:", 1)[0]
        for name in ("job_minutes", "suite_timeout_seconds"):
            block = re.split(r"\n      \w+:\n", inputs.split(f"      {name}:\n", 1)[1], maxsplit=1)[0] if f"      {name}:\n" in inputs else ""
            self.assertIn("required: true", block, name)
            self.assertNotRegex(block, r"(?m)^\s+default:", name)
        self.assertIn("BENCH_SUITE_TIMEOUT_SECONDS: ${{ inputs.suite_timeout_seconds }}", text)
        make = (W.parent.parent / "Makefile").read_text(encoding="utf-8")
        self.assertIn("--suite-timeout-seconds", make.split("bench-all: bench-venv", 1)[1].split("\n\n", 1)[0])

    def test_bench_suites_result_reads_the_record_and_never_passes_on_exit_code_alone(self) -> None:
        text = (W / "bench-suites.yml").read_text(encoding="utf-8")
        result = text.split("- name: Result", 1)[1]
        self.assertIn("tools/ci/bench_suites_result.py", result)
        self.assertNotIn("0) exit 0", result)

    def test_a_replay_twice_dispatch_is_judged_on_the_pairs_own_record(self) -> None:  # SR2 on noema#1918, new finding 1
        text = (W / "bench-suites.yml").read_text(encoding="utf-8")
        result = text.split("- name: Result", 1)[1]
        self.assertIn("TWICE: ${{ inputs.twice && '1' || '0' }}", result)
        self.assertIn("--twice", result)

    def test_no_dispatchable_suite_name_carries_a_colon_into_the_default_run_id(self) -> None:  # SR2 on noema#1923, non-blocking 2, owner BO1
        import re

        text = (W / "bench-suites.yml").read_text(encoding="utf-8")
        options = re.search(r"suite:.*?options: \[([^\]]*)\]", text, re.S)
        assert options is not None
        for name in (o.strip() for o in options.group(1).split(",")):
            self.assertNotIn(":", name, name)
            self.assertRegex(f"{name}-gh1234567890", r"^[A-Za-z0-9._-]+$")

    def test_the_replay_twice_input_says_up_front_that_its_stack_legs_are_not_run(self) -> None:  # SR2 on noema#1918, suggestion at dc55d89a7
        text = (W / "bench-suites.yml").read_text(encoding="utf-8")
        block = text.split("      twice:", 1)[1].split("      run_id:", 1)[0]
        self.assertIn("NOT RUN", block)
        self.assertIn("bench-stack-suite.yml", block)

    def test_nightly_fails_when_it_did_not_run(self) -> None:
        text = (W / "bench-nightly.yml").read_text(encoding="utf-8")
        self.assertNotIn("0|3) exit 0", text)
        self.assertIn("3) echo", text.split("- name: Result", 1)[1])
        self.assertIn("exit 1", text.split("- name: Result", 1)[1])

    def test_evil_mode_dispatch_fails_on_not_run(self) -> None:
        text = (W / "bench-evil-modes.yml").read_text(encoding="utf-8")
        self.assertIn("--standin-url", text)
        self.assertIn("--provider-mode", text)
        self.assertNotIn("0|3) exit 0", text)


if __name__ == "__main__":
    unittest.main()
