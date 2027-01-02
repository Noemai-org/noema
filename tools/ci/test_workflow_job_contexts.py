"""Workflow files must only use a context where GitHub makes it available (REQ-TST-013, A2323).

GitHub rejects a workflow file at parse time, so the workflow never runs, when a job-level key uses a context that is not available there. The `runner`, `job` and `steps` contexts exist only inside a step (and `steps` also in a job's `outputs`).
So `${{ runner.temp }}` in a job's `env:` makes the whole file invalid. This test reads every workflow under .github/workflows and fails on the first such use; a step's own `env:` and `with:` are fine.
Each check has a planted fault in this file that it must catch (A2323). SYNTHETIC documents only.
"""
import copy
import pathlib
import re
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
WORKFLOWS = ROOT / ".github" / "workflows"
# The contexts GitHub does not offer at these places (GitHub's context-availability table). `outputs` and `steps` are not listed: a job's `outputs` may use all of them.
_FORBIDDEN = re.compile(r"\b(runner|job|steps)\.")
_JOB_KEYS = ("env", "if", "runs-on", "timeout-minutes", "container", "services", "strategy", "concurrency", "environment", "defaults", "continue-on-error", "permissions")
_EXPR = re.compile(r"\$\{\{(.*?)\}\}", re.S)


def _uses_forbidden(value) -> bool:
    if isinstance(value, str):
        text = value if "${{" in value else "${{ " + value + " }}"  # a bare `if:` is an expression without the braces
        return any(_FORBIDDEN.search(m) for m in _EXPR.findall(text))
    if isinstance(value, dict):
        return any(_uses_forbidden(v) for v in value.values())
    if isinstance(value, list):
        return any(_uses_forbidden(v) for v in value)
    return False


def context_problems(doc: dict) -> list[str]:
    """Every job-level (or workflow-level) key that uses a context GitHub does not offer there."""
    found = []
    if _uses_forbidden(doc.get("env")):
        found.append("workflow-level env uses the runner, job or steps context")
    for name, job in (doc.get("jobs") or {}).items():
        for key in _JOB_KEYS:
            if key in job and _uses_forbidden(job[key]):
                found.append(f"job {name}: `{key}` uses the runner, job or steps context")
    return found


class WorkflowContexts(unittest.TestCase):
    def test_no_workflow_uses_a_context_where_github_does_not_offer_it(self):
        bad = {}
        for path in sorted(WORKFLOWS.glob("*.yml")):
            doc = yaml.safe_load(path.read_text(encoding="utf-8")) or {}
            problems = context_problems(doc)
            if problems:
                bad[path.name] = problems
        self.assertEqual(bad, {})

    # Planted faults (A2323): the check must be able to fail.
    def test_a_job_env_using_the_runner_context_is_caught(self):
        doc = {"jobs": {"j": {"env": {"DIR": "${{ runner.temp }}/x"}, "steps": []}}}
        self.assertEqual(len(context_problems(doc)), 1)

    def test_other_job_keys_and_the_workflow_env_are_caught(self):
        doc = {"env": {"A": "${{ runner.os }}"}, "jobs": {"j": {"if": "steps.a.outputs.x == '1'", "timeout-minutes": "${{ job.status }}", "steps": []}}}
        self.assertEqual(len(context_problems(doc)), 3)

    def test_a_step_env_a_step_with_and_a_job_output_are_fine(self):
        doc = {"jobs": {"j": {"outputs": {"o": "${{ steps.s.outputs.x }}"}, "env": {"K": "${{ secrets.X }}", "I": "${{ inputs.kind }}"},
                              "steps": [{"env": {"DIR": "${{ runner.temp }}/x"}, "with": {"path": "${{ runner.temp }}/y"}, "run": "true"}]}}}
        self.assertEqual(context_problems(doc), [])

    def test_the_real_g3_hidden_workflow_is_checked_not_skipped(self):
        doc = yaml.safe_load((WORKFLOWS / "g3-hidden.yml").read_text(encoding="utf-8"))
        broken = copy.deepcopy(doc)
        broken["jobs"]["hidden"]["env"]["X"] = "${{ runner.temp }}/x"
        self.assertEqual(context_problems(doc), [])
        self.assertEqual(len(context_problems(broken)), 1)


if __name__ == "__main__":
    unittest.main()
