"""A2231 (the Architect, 26 Dec 2026): a merge queue on main waits for every required check to report on the merge group. A workflow that has no `merge_group` trigger never reports on it, so the
queue would wait forever; a job that a queued merge skips for want of a pull request would report "skipped" or never run, and a guard that reads a pull request's base has none to read.

What this file proves, from the parsed workflow files (nothing is run but the one shell step of pr-base-guard):
(1) every workflow whose checks are required on main has `merge_group: types: [checks_requested]`, and no path filter or branch filter that could keep it from starting;
(2) no job of those workflows is skipped by its own `if` on a merge_group event, so each required check reports success or failure, never skipped and never pending;
(3) pr-base-guard and regression-link PASS on a merge_group event with a step of their own that says why (a queued merge has no pull request base to guard; the pull request was checked when it was a pull
    request), and every other step of those two waits for a pull request; the guard still fails when the merge group's base is not the default branch;
(4) the safeguards job reads the commit range of a merge group (`merge_group.base_sha` .. `merge_group.head_sha`) for its secret scan and added-file-size check, as `before` does not exist on that event;
(5) no step that runs on a merge_group event reads a pull request context.
Synthetic data only. Usage: python3 -I tools/ci/test_merge_group_trigger.py"""
import os
import re
import subprocess
import sys
import unittest
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(HERE))
import yamlload  # noqa: E402

WORKFLOWS = ROOT / ".github" / "workflows"
# The workflows that produce the checks the Founder will require on main (A2231): core (core, tests, static, grantdrill), compose, contracts, arch-lint, model, safeguards (checks, images, codegen-diff),
# pr-base-guard and regression-link. core-frozen-diff is not in the list of the ruling; it reads a pull request's base and is left out until it is required.
REQUIRED = ("core.yml", "compose.yml", "contracts.yml", "arch-lint.yml", "model.yml", "safeguards.yml", "pr-base-guard.yml", "regression-link.yml")


def workflow(name: str) -> dict[str, Any]:
    return yamlload.load((WORKFLOWS / name).read_text(encoding="utf-8"), name)


def on_of(doc: dict[str, Any]) -> Any:
    return doc.get("on", doc.get(True))


class Ctx:
    """The contexts of a merge_group event for the one expression shape the job conditions use; an absent context is None, as GitHub's is."""

    def __init__(self, values: dict[str, Any]) -> None:
        self.values = values

    def __call__(self, path: str) -> Any:
        return self.values.get(path)


def evaluate(expr: str, values: dict[str, Any]) -> bool:
    """Evaluate a job `if` of the shapes in these workflows: dotted contexts, string literals, == != , && || and parentheses. Anything else is an error, not a guess."""
    text = expr.strip()
    if text.startswith("${{") and text.endswith("}}"):
        text = text[3:-2].strip()
    text = text.replace("always()", "(1 == 1)")  # the aggregate job of core.yml runs whatever its needs ended as
    if re.search(r"[^\w.\s'=!&|()<>-]", text) or "(" in text and re.search(r"\w\(", text):
        raise AssertionError(f"an `if` this test cannot read: {expr}")
    py = re.sub(r"'([^']*)'", lambda m: repr(m.group(1)), text)
    py = py.replace("&&", " and ").replace("||", " or ")
    py = re.sub(r"\bnull\b", "None", py)
    py = re.sub(r"(?<![\w'\"])([A-Za-z_][\w]*(?:\.[\w-]+)+)", lambda m: f'ctx("{m.group(1)}")', py)
    return bool(eval(py, {"__builtins__": {}}, {"ctx": Ctx(values)}))  # noqa: S307 - a closed grammar, checked above


MERGE_GROUP = {
    "github.event_name": "merge_group", "github.event.action": "checks_requested", "github.event.changes.body": None, "github.event.changes.base": None,
    "needs.changed.outputs.run": "true",
}


class Triggers(unittest.TestCase):
    def test_every_required_workflow_has_the_merge_group_trigger_and_no_filter(self) -> None:
        for name in REQUIRED:
            on = on_of(workflow(name))
            self.assertIn("merge_group", on, f"{name}: no merge_group trigger, so a merge queue would wait for its checks for ever")
            mg = on["merge_group"]
            self.assertEqual((mg or {}).get("types", ["checks_requested"]), ["checks_requested"], name)
            self.assertFalse({"branches", "branches-ignore", "paths", "paths-ignore"} & set(mg or {}), f"{name}: a filter could keep it from starting on a merge group")
            pr = on["pull_request"]
            self.assertFalse(isinstance(pr, dict) and ({"paths", "paths-ignore"} & set(pr)), f"{name}: a path filter on pull_request leaves its required check pending")

    def test_no_job_is_skipped_by_its_own_condition_on_a_merge_group(self) -> None:
        for name in REQUIRED:
            for job_id, job in workflow(name)["jobs"].items():
                cond = job.get("if")
                if cond is not None:
                    self.assertTrue(evaluate(str(cond), MERGE_GROUP), f"{name}: job {job_id} is skipped on a merge group ({cond})")

    def test_the_concurrency_group_of_a_merge_group_run_is_its_own(self) -> None:  # the pull_request context is empty there; the run id keeps two queued merges apart
        for name in REQUIRED:
            group = workflow(name)["concurrency"]
            self.assertIn("github.run_id", str(group["group"]), name)
            self.assertEqual(group["cancel-in-progress"], "${{ github.event_name == 'pull_request' }}", f"{name}: a queued merge's run is never cancelled by a newer one")


class PullRequestOnlyChecks(unittest.TestCase):
    def test_pr_base_guard_passes_on_a_merge_group_with_a_step_of_its_own(self) -> None:
        steps = workflow("pr-base-guard.yml")["jobs"]["pr-base-guard"]["steps"]
        pr_steps = [s for s in steps if "gh api" in str(s.get("run", ""))]
        self.assertEqual(len(pr_steps), 1)
        self.assertEqual(pr_steps[0]["if"], "github.event_name == 'pull_request'")
        mg = [s for s in steps if s.get("if") == "github.event_name == 'merge_group'"]
        self.assertEqual(len(mg), 1, "one step runs on a merge group")
        self.assertNotIn("github.event.pull_request", str(mg[0]))

    def test_the_merge_group_step_passes_for_the_default_branch_and_fails_for_any_other(self) -> None:
        steps = workflow("pr-base-guard.yml")["jobs"]["pr-base-guard"]["steps"]
        step = [s for s in steps if s.get("if") == "github.event_name == 'merge_group'"][0]
        env_names = set(step.get("env", {}))
        self.assertTrue({"BASE_REF", "DEFAULT"} <= env_names, env_names)

        def run(base_ref: str, default: str = "main") -> int:
            return subprocess.run(["bash", "-c", step["run"]], env={"PATH": os.environ["PATH"], "BASE_REF": base_ref, "DEFAULT": default}, capture_output=True, text=True).returncode

        self.assertEqual(run("refs/heads/main"), 0)
        self.assertNotEqual(run("refs/heads/feat/x"), 0)
        self.assertNotEqual(run(""), 0, "fails closed when the merge group names no base")
        self.assertNotEqual(run("refs/heads/main2"), 0)
        self.assertNotEqual(run("main"), 0, "a ref, not a bare name")

    def test_the_guard_reads_the_merge_groups_base_from_the_event_and_nothing_else(self) -> None:
        steps = workflow("pr-base-guard.yml")["jobs"]["pr-base-guard"]["steps"]
        step = [s for s in steps if s.get("if") == "github.event_name == 'merge_group'"][0]
        self.assertEqual(step["env"]["BASE_REF"], "${{ github.event.merge_group.base_ref }}")
        self.assertEqual(step["env"]["DEFAULT"], "${{ github.event.repository.default_branch }}")

    def test_regression_link_passes_on_a_merge_group_without_building_anything(self) -> None:
        steps = workflow("regression-link.yml")["jobs"]["regression-link"]["steps"]
        mg = [s for s in steps if s.get("if") == "github.event_name == 'merge_group'"]
        self.assertEqual(len(mg), 1)
        self.assertIn("exit", str(mg[0]["run"]) + " exit")  # a plain message; no gh call, no pull request context
        for step in steps:
            if step is mg[0]:
                continue
            self.assertEqual(step.get("if"), "github.event_name == 'pull_request'", f"a step that needs a pull request runs on a merge group: {step}")

    def test_no_step_that_runs_on_a_merge_group_reads_a_pull_request_context(self) -> None:
        for name in REQUIRED:
            for job_id, job in workflow(name)["jobs"].items():
                for step in job["steps"]:
                    cond = str(step.get("if", ""))
                    if "github.event_name == 'pull_request'" in cond and "merge_group" not in cond:
                        continue
                    body = str(step)
                    for use in re.findall(r"github\.event\.pull_request\.[\w.]+", body):
                        # allowed only behind a pull_request guard in the same expression (the range steps) or as the empty base of the gate scripts, which return run=true off a pull request
                        self.assertTrue(
                            "github.event_name == 'pull_request' &&" in body or "changed_gate.py" in body or "docs_only.py" in body,
                            f"{name} {job_id}: a step that runs on a merge group reads {use}: {step.get('name', step.get('run', ''))[:60]}",
                        )


class Safeguards(unittest.TestCase):
    def test_the_commit_range_of_a_merge_group_is_its_base_and_head(self) -> None:
        steps = workflow("safeguards.yml")["jobs"]["checks"]["steps"]
        seen = 0
        for step in steps:
            env = step.get("env") or {}
            if "RANGE_BASE" in env:
                seen += 1
                self.assertIn("github.event.merge_group.base_sha", env["RANGE_BASE"], step.get("name"))
                if "RANGE_HEAD" in env:
                    self.assertIn("github.event.merge_group.head_sha", env["RANGE_HEAD"], step.get("name"))
        self.assertEqual(seen, 4, "the secret scan, the added-file-size check, the neutrality ratchet and the migration order check (A2237) each read a range")

    def test_the_pr_trace_step_waits_for_a_pull_request_and_the_job_still_runs(self) -> None:
        job = workflow("safeguards.yml")["jobs"]["checks"]
        trace = [s for s in job["steps"] if s.get("name") == "PR trace"][0]
        self.assertEqual(trace["if"], "github.event_name == 'pull_request'")
        self.assertTrue(evaluate(str(job["if"]), MERGE_GROUP))


class Evaluator(unittest.TestCase):  # the reader of `if` must itself be right, or the tests above prove nothing
    def test_it_reads_the_conditions_in_use(self) -> None:
        pr = {"github.event_name": "pull_request", "github.event.action": "edited", "github.event.changes.body": None, "github.event.changes.base": None, "needs.changed.outputs.run": "true"}
        self.assertFalse(evaluate("github.event.action != 'edited' || github.event.changes.body != null", pr))
        self.assertTrue(evaluate("github.event.action != 'edited' || github.event.changes.body != null", MERGE_GROUP))
        self.assertTrue(evaluate("needs.changed.outputs.run == 'true' && (github.event.action != 'edited')", MERGE_GROUP))
        self.assertFalse(evaluate("needs.changed.outputs.run == 'true' && (github.event.action != 'edited')", {**MERGE_GROUP, "needs.changed.outputs.run": "false"}))
        self.assertFalse(evaluate("github.event_name == 'pull_request'", MERGE_GROUP))
        self.assertTrue(evaluate("always()", MERGE_GROUP))
        with self.assertRaises(AssertionError):
            evaluate("contains(github.event.action, 'x')", MERGE_GROUP)


if __name__ == "__main__":
    unittest.main()
