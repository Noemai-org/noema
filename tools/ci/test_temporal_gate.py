"""STM-04, A2164 (INV-30, REQ-EXE-006): the job that runs the core's tests against a real Temporal server cannot be green without having run them.

`tools/ci/temporal_gate.py` finds the gated tests, and refuses a `go test -json` log in which one of them is absent, skipped or failed. The workflow that uses it is read here as parsed YAML. Synthetic data only.
Usage: python3 -I tools/ci/test_temporal_gate.py"""
import contextlib
import io
import json
import re
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import temporal_gate as gate  # noqa: E402
import yamlload  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = ROOT / ".github" / "workflows" / "core-temporal.yml"
PKG, TEST = "example/cmd/core", "TestOnARealServer"


def log(*events: tuple[str, str]) -> str:
    """A `go test -json` log: (action, test) for each event, and the package's own pass."""
    lines = [{"Action": a, "Package": PKG, **({"Test": t} if t else {})} for a, t in events]
    return "\n".join(json.dumps(e) for e in lines) + "\n"


class Check(unittest.TestCase):
    def problems(self, text: str) -> list[str]:
        return gate.problems(text, {("cmd/core", TEST)})

    def test_a_run_in_which_every_gated_test_passed_is_accepted(self) -> None:
        self.assertEqual(self.problems(log(("run", TEST), ("output", TEST), ("pass", TEST), ("pass", ""))), [])

    def test_a_skipped_test_is_refused_although_the_package_passed(self) -> None:
        self.assertEqual(self.problems(log(("run", TEST), ("skip", TEST), ("pass", ""))), [f"cmd/core {TEST}: skip"])

    def test_a_skipped_part_of_a_test_is_refused(self) -> None:
        self.assertEqual(self.problems(log(("skip", TEST + "/part"), ("pass", TEST), ("pass", ""))), [f"cmd/core {TEST}/part: skip"])

    def test_a_test_that_did_not_run_is_refused(self) -> None:
        for text in ("", log(("pass", "")), log(("run", TEST)), log(("skip", ""))):
            self.assertIn(f"cmd/core {TEST}: did not pass", self.problems(text), text)

    def test_the_same_name_in_another_package_does_not_count(self) -> None:
        self.assertEqual(self.problems(log(("pass", TEST)).replace("cmd/core", "cmd/other")), [f"cmd/core {TEST}: did not pass"])

    def test_a_failure_is_refused(self) -> None:
        self.assertIn(f"cmd/core {TEST}: fail", self.problems(log(("fail", TEST), ("fail", ""))))
        self.assertIn("cmd/core: fail", self.problems(log(("pass", TEST), ("fail", ""))))

    def test_a_log_that_is_not_json_is_refused(self) -> None:
        self.assertIn("the log holds a line that is not a go test -json event", self.problems(log(("pass", TEST)) + "panic: no\n"))

    def test_nothing_to_look_for_is_never_a_pass(self) -> None:
        self.assertEqual(gate.problems(log(("pass", "")), set()), ["no gated test is known"])


class Command(unittest.TestCase):
    """The exit code is what the job reads (SR2 on noema#1843): a problem that is found and printed must also fail it."""

    def check(self, text: str) -> tuple[int, str]:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "log.json"
            path.write_text(text, encoding="utf-8")
            said = io.StringIO()
            with contextlib.redirect_stdout(said):
                code = gate.main(["temporal_gate.py", "check", str(path)])
        return code, said.getvalue()

    def every(self, action: str) -> str:
        return "\n".join(json.dumps({"Action": action, "Package": "example/" + folder, "Test": test}) for folder, test in sorted(gate.gated(gate.CORE)))

    def test_the_command_ends_0_only_when_every_gated_test_passed(self) -> None:
        self.assertEqual(self.check(self.every("pass"))[0], 0)
        for text in ("", self.every("skip"), self.every("fail"), self.every("pass") + "\nnot json", self.every("pass").split("\n", 1)[1] if "\n" in self.every("pass") else "{}"):
            code, said = self.check(text)
            self.assertEqual((code, "temporal gate FAIL" in said), (1, True), text[:80])

    def test_a_command_that_is_not_one_ends_2(self) -> None:
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(gate.main(["temporal_gate.py", "check"]), 2)


class Discovery(unittest.TestCase):
    def tree(self, files: dict[str, str]) -> Path:
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        for name, text in files.items():
            path = Path(work.name) / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text, encoding="utf-8")
        return Path(work.name)

    def test_a_test_is_found_by_the_setting_or_by_the_constant_that_holds_it(self) -> None:
        root = self.tree({
            "a/x_test.go": f'package a\nconst envT = "{gate.SETTING}"\nfunc TestOne(t *testing.T) {{\n\tos.Getenv(envT)\n}}\n',
            "a/y_test.go": "package a\nfunc TestTwo(t *testing.T) {\n\tos.Getenv(envT)\n}\nfunc TestFree(t *testing.T) {\n}\n",
            "b/z_test.go": f'package b\nfunc TestThree(t *testing.T) {{\n\tos.Getenv("{gate.SETTING}")\n}}\n',
            "c/w_test.go": "package c\nfunc TestElsewhere(t *testing.T) {\n\tos.Getenv(envT)\n}\n",
        })
        self.assertEqual(gate.gated(root), {("a", "TestOne"), ("a", "TestTwo"), ("b", "TestThree")})

    def test_a_gate_in_a_helper_is_refused_because_its_tests_would_not_be_found(self) -> None:
        root = self.tree({"a/x_test.go": f'package a\nfunc dial(t *testing.T) {{\n\tos.Getenv("{gate.SETTING}")\n}}\nfunc TestOne(t *testing.T) {{\n\tdial(t)\n}}\n'})
        with self.assertRaises(ValueError):
            gate.gated(root)

    def test_a_setting_named_by_a_constant_of_another_file_is_found(self) -> None:
        root = self.tree({"a/setting.go": f'package a\nconst address = "{gate.SETTING}"\n', "a/x_test.go": "package a\nfunc TestOne(t *testing.T) {\n\tos.Getenv(address)\n}\n"})
        self.assertEqual(gate.gated(root), {("a", "TestOne")})

    def test_a_tree_with_no_gated_test_is_refused(self) -> None:
        with self.assertRaises(ValueError):
            gate.gated(self.tree({"a/x_test.go": "package a\nfunc TestOne(t *testing.T) {\n}\n"}))

    def test_the_real_test_of_the_timer_is_found(self) -> None:
        self.assertIn(("cmd/core", "TestAMB05TheTimerRunsOnARealTemporalServerAndSurvivesAWorkerThatDies"), gate.gated(ROOT / "services" / "core"))


class Image(unittest.TestCase):
    def test_the_image_is_the_one_the_stack_pins(self) -> None:
        image = gate.image((ROOT / "deploy" / "compose" / "docker-compose.yml").read_text(encoding="utf-8"))
        self.assertRegex(image, r"\Atemporalio/auto-setup:[0-9.]+@sha256:[0-9a-f]{64}\Z")

    def test_no_digest_or_two_images_is_refused(self) -> None:
        pinned = "    image: temporalio/auto-setup:1.0.0@sha256:" + "a" * 64 + "\n"
        self.assertEqual(gate.image(pinned), pinned.split()[1])
        for text in ("", "    image: temporalio/auto-setup:1.0.0\n", pinned + pinned.replace("1.0.0", "1.0.1"), "    # " + pinned.strip() + "\n"):
            with self.assertRaises(ValueError, msg=text):
                gate.image(text)


class Workflow(unittest.TestCase):
    def setUp(self) -> None:
        self.text = WORKFLOW.read_text(encoding="utf-8")
        self.doc = yamlload.load(self.text, WORKFLOW.name)
        self.run = "\n".join(s.get("run", "") for s in self.doc["jobs"]["real-server"]["steps"])

    def test_the_log_is_checked_and_the_address_is_set(self) -> None:
        self.assertIn(gate.SETTING, self.doc["jobs"]["real-server"]["env"])
        self.assertIn("go test -race -count=1 -json", self.run)
        self.assertRegex(self.run, r"temporal_gate\.py check \"\$RUNNER_TEMP/temporal\.json\"")

    def test_the_server_is_read_from_the_stack_and_not_written_a_second_time(self) -> None:
        self.assertIn("temporal_gate.py image", self.run)
        self.assertNotIn("temporalio/", self.text)

    def test_a_change_of_what_the_tests_run_on_starts_the_real_run(self) -> None:
        (step,) = [s for s in self.doc["jobs"]["changed"]["steps"] if s.get("id") == "changed"]
        (pattern,) = re.findall(r"changed_gate\.py [^']*'([^']+)'", step["run"])  # the one gate every component workflow asks (A2207, PLT-02)
        for path in ("services/core/cmd/core/compose_lapses.go", "deploy/compose/docker-compose.yml", ".github/workflows/core-temporal.yml", "tools/ci/temporal_gate.py"):
            self.assertRegex(path, pattern)
        self.assertNotRegex("ui/src/main.tsx", pattern)

    def test_no_secret_no_environment_no_write_and_a_time_limit(self) -> None:
        self.assertEqual(self.doc["permissions"], {"contents": "read"})
        self.assertNotIn("secrets.", self.text)
        for name, job in self.doc["jobs"].items():
            self.assertNotIn("environment", job, name)
            self.assertNotIn("permissions", job, name)
            self.assertNotIn("continue-on-error", str(job), name)
            self.assertGreater(job["timeout-minutes"], 0, name)

    def test_the_last_job_fails_when_the_real_run_is_skipped_or_cancelled(self) -> None:
        last = self.doc["jobs"]["core-temporal"]
        self.assertEqual((last["needs"], last["if"]), (["changed", "real-server"], "always()"))
        self.assertIn('[ "$REAL" != "success" ]', last["steps"][0]["run"])


if __name__ == "__main__":
    unittest.main()
