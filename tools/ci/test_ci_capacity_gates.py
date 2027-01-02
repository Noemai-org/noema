"""A2207, A2208 items 2 to 4: a docs-only push skips the heavy jobs; code, contracts, packs, migrations, deploy and .github always run them; a fault_plans change runs the hostility proxy.

`tools/ci/changed_gate.py <event> <base> <regex>` is the one gate every component workflow asks. It answers `run=false` only when the pull request changes documentation alone (the rule of
docs_only.py: `.md` files and status notes, never a `.md` under contracts/, packs/, tools/, .github/ or deploy/, never AGENTS.md or CLAUDE.md) or changes no path of the component, and
`run=true` for every other event, for an empty or unreadable change list and for any path that is not documentation and matches. The skip is at job level (a `run=false` step output that
every later step reads), never a workflow-level `paths:` filter on a required check: a skipped job reports success, a workflow that never starts leaves its required check pending.

The workflow files are read as parsed YAML. The tests prove: (1) the decision, with the kinds of change the rulings name; (2) that every component workflow asks the gate with its own regex and
that every step after the gate waits for it, so `run=false` skips ALL the work; (3) that no required check can be left pending by a path filter; (4) that no inline path filter is left over.
Synthetic data only. Usage: python3 -I tools/ci/test_ci_capacity_gates.py"""
import os
import re
import shlex
import sys
import unittest
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(HERE))
import changed_gate  # noqa: E402
import docs_only  # noqa: E402
import yamlload  # noqa: E402

WORKFLOWS = ROOT / ".github" / "workflows"
# The required checks of branch protection on main, as read on 25 Dec 2026 (A2207). A workflow that produces one must always start on a pull request.
REQUIRED = ("compose", "contracts", "core", "checks", "arch-lint", "model", "pr-base-guard")
# Workflows whose component filter is this gate, and a file of the component that must run it.
COMPONENT = {
    "benchmark.yml": "benchmark/runner/run.py",
    "compose-scripts.yml": "deploy/compose/postgres/init.sh",
    "core.yml": "services/core/trust/grants/issue.go",
    "hostility-proxy.yml": "benchmark/hostility_proxy/main.go",
    "model.yml": "services/model/app/main.py",
    "standin.yml": "synthetic/standin/main.go",
    "toolfacade.yml": "synthetic/toolfacade/main.go",
    "ui.yml": "ui/src/App.tsx",
    "ui-console.yml": "services/core/console/app/app.go",
    "ui-design.yml": "ui/design/src/App.tsx",
    "webhook-relay.yml": "synthetic/webhook_relay/main.go",
}
# The kinds of change that no push may skip for the core tests: code, a test (a red commit), a contract, a pack, a migration, deploy, .github (A2207).
CORE_ALWAYS = [
    ["services/core/trust/grants/issue.go"],
    ["services/core/trust/grants/issue_test.go"],
    ["services/core/migrations/0103_record_proposal_signature_lookup.sql"],
    ["contracts/schemas/record-event.v6.json"],
    ["contracts/README.md"],
    ["packs/fintech_v1.json"],
    ["packs/README.md"],
    ["deploy/compose/docker-compose.yml"],
    ["deploy/README.md"],
    [".github/workflows/core.yml"],
    [".github/CODEOWNERS"],
    ["status/TRU-15.md", "services/core/trust/grants/issue.go"],
]
DOCS_ONLY = [
    ["docs/architecture.md"],
    ["status/TRU-15.md"],
    ["README.md"],
    ["services/core/README.md"],
    ["services/core/trust/README.md", "status/TRU-15.md"],
    ["benchmark/README.md"],
    ["ui/README.md"],
    ["services/model/README.md"],
    ["synthetic/standin/README.md"],
    ["docs/api_reference.md", "docs/db_schema.md"],
]


def workflow(name: str) -> dict[str, Any]:
    return yamlload.load((WORKFLOWS / name).read_text(encoding="utf-8"), name)


def on_of(doc: dict[str, Any]) -> Any:
    return doc.get("on", doc.get(True))


def gate_step(doc: dict[str, Any]) -> tuple[str, dict[str, Any], int]:
    """The job and step that ask changed_gate.py, and the step's index."""
    found = [(j, s, i) for j, jd in doc["jobs"].items() for i, s in enumerate(jd["steps"]) if "changed_gate.py" in str(s.get("run", ""))]
    if len(found) != 1:
        raise AssertionError(f"expected one changed_gate.py step, found {len(found)}")
    return found[0]


def gate_regex(name: str) -> str:
    _, step, _ = gate_step(workflow(name))
    argv = shlex.split(step["run"])
    assert argv[:3] == ["python3", "-I", "tools/ci/changed_gate.py"], argv
    assert len(argv) == 6, argv
    return argv[5]


class Decision(unittest.TestCase):
    RX = r"^(services/core/|contracts/|packs/)"

    def test_a_docs_only_push_skips(self) -> None:
        for files in DOCS_ONLY:
            self.assertFalse(changed_gate.decide("pull_request", files, self.RX), files)

    def test_a_docs_only_push_skips_even_inside_the_component_tree(self) -> None:
        self.assertFalse(changed_gate.decide("pull_request", ["services/core/README.md"], self.RX))
        self.assertFalse(changed_gate.decide("pull_request", ["services/core/trust/README.md", "status/A.md"], self.RX))

    def test_a_code_contract_pack_or_migration_change_runs(self) -> None:
        for files in CORE_ALWAYS:
            self.assertTrue(changed_gate.decide("pull_request", files, self.RX + "|" + r"(deploy/|\.github/)"), files)

    def test_a_change_outside_the_component_skips_only_when_it_is_not_a_listed_tree(self) -> None:
        self.assertFalse(changed_gate.decide("pull_request", ["ui/src/App.tsx"], self.RX))
        self.assertFalse(changed_gate.decide("pull_request", ["status/A.md", "ui/src/App.tsx"], self.RX))

    def test_anything_that_is_not_a_pull_request_runs(self) -> None:
        for event in ("push", "workflow_dispatch", "schedule", ""):
            self.assertTrue(changed_gate.decide(event, ["README.md"], self.RX), event)

    def test_an_empty_or_blank_list_runs(self) -> None:  # safe by default
        self.assertTrue(changed_gate.decide("pull_request", [], self.RX))
        self.assertTrue(changed_gate.decide("pull_request", ["services/core/a.go", ""], self.RX))

    def test_a_rename_of_code_to_markdown_is_code(self) -> None:  # the diff is read with --no-renames: both paths are listed (A798)
        self.assertTrue(changed_gate.decide("pull_request", ["services/core/a.go", "services/core/a.md"], self.RX))

    def test_a_bad_regex_is_an_error_not_a_pass(self) -> None:
        self.assertEqual(changed_gate.main(["changed_gate.py", "pull_request", "", "("]), 2)
        self.assertEqual(changed_gate.main(["changed_gate.py"]), 2)

    def test_markdown_in_the_fault_plans_tree_is_checked_content(self) -> None:  # A2205: a change only under benchmark/fault_plans/ must run the hostility proxy
        self.assertTrue(docs_only.heavy_needed(["benchmark/fault_plans/FAMILIES.md"]))
        self.assertFalse(docs_only.heavy_needed(["benchmark/README.md"]))

    def test_the_decision_is_written_to_the_step_output(self) -> None:
        import tempfile

        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "out"
            old = os.environ.get("GITHUB_OUTPUT")
            os.environ["GITHUB_OUTPUT"] = str(out)
            try:
                self.assertEqual(changed_gate.main(["changed_gate.py", "push", "", "^x"]), 0)
            finally:
                if old is None:
                    del os.environ["GITHUB_OUTPUT"]
                else:
                    os.environ["GITHUB_OUTPUT"] = old
            self.assertEqual(out.read_text(encoding="utf-8"), "run=true\n")

    def test_it_never_skips_when_docs_only_would_run(self) -> None:  # one rule of what documentation is: docs_only.py
        for files in CORE_ALWAYS + [["tools/ci/check_pins.py"], ["AGENTS.md"], ["tools/lint/README.md"]]:
            if docs_only.heavy_needed(files):
                self.assertTrue(changed_gate.decide("pull_request", files, r"^"), files)


class Workflows(unittest.TestCase):
    def test_every_component_workflow_asks_the_gate_and_no_inline_path_filter_is_left(self) -> None:
        for name in COMPONENT:
            gate_step(workflow(name))
        for path in sorted(WORKFLOWS.glob("*.yml")):
            text = path.read_text(encoding="utf-8")
            self.assertNotRegex(text, r'git diff --name-only "\$base" HEAD \| grep', f"{path.name}: an inline path filter that docs-only never reaches")

    def test_a_false_gate_skips_every_step_after_it(self) -> None:
        for name in COMPONENT:
            doc = workflow(name)
            job, _, index = gate_step(doc)
            steps = doc["jobs"][job]["steps"]
            self.assertEqual(steps[index]["id"], "changed", name)
            for step in steps[index + 1 :]:
                self.assertIn("steps.changed.outputs.run", str(step.get("if", "")), f"{name}: a step after the gate does not wait for it: {step}")
            for step in steps[:index]:
                self.assertIn("actions/checkout@", str(step.get("uses", "")), f"{name}: only the checkout may come before the gate")

    def test_each_component_runs_for_its_own_code_and_skips_for_documentation(self) -> None:
        for name, sample in COMPONENT.items():
            rx = gate_regex(name)
            self.assertTrue(changed_gate.decide("pull_request", [sample], rx), f"{name}: its own code must run it")
            self.assertTrue(changed_gate.decide("pull_request", [sample, "status/A.md"], rx), name)
            for files in DOCS_ONLY:
                self.assertFalse(changed_gate.decide("pull_request", files, rx), f"{name}: a docs-only push must skip it: {files}")

    def test_a_red_commit_runs_the_component_it_tests(self) -> None:  # a red is a test-only commit: a *_test.go or a test_*.py inside the tree
        self.assertTrue(changed_gate.decide("pull_request", ["services/core/trust/grants/issue_test.go"], gate_regex("core.yml")))
        self.assertTrue(changed_gate.decide("pull_request", ["ui/src/App.test.tsx"], gate_regex("ui.yml")))
        self.assertTrue(changed_gate.decide("pull_request", ["services/model/tests/test_app.py"], gate_regex("model.yml")))

    def test_the_design_folder_runs_its_own_light_check_and_no_other_ui_job(self) -> None:  # ui/design/ is a reference nothing in ui/ imports
        for files in (["ui/design/src/App.tsx"], ["ui/design/package.json"], ["ui/design/design/words/console-home.json"]):
            self.assertTrue(changed_gate.decide("pull_request", files, gate_regex("ui-design.yml")), files)
            for name in ("ui.yml", "ui-console.yml"):
                self.assertFalse(changed_gate.decide("pull_request", files, gate_regex(name)), f"{name}: {files}")

    def test_only_the_design_folder_is_left_out_of_the_ui_jobs(self) -> None:  # the prefix is that one directory, not a name that starts the same or sits deeper
        for name in ("ui.yml", "ui-console.yml"):
            rx = gate_regex(name)
            for files in (["ui/src/App.tsx"], ["ui/package.json"], ["ui/.dockerignore"], ["ui/console/src/labels.ts"], ["ui/designer/a.ts"], ["ui/design.ts"], ["ui/src/design/a.ts"],
                          ["ui/design/src/App.tsx", "ui/src/App.tsx"], [f".github/workflows/{name}"]):
                self.assertTrue(changed_gate.decide("pull_request", files, rx), f"{name}: {files}")

    def test_the_core_tests_never_skip_on_code_contracts_packs_migrations_deploy_or_github(self) -> None:  # A2207
        rx = gate_regex("core.yml")
        for files in CORE_ALWAYS:
            self.assertTrue(changed_gate.decide("pull_request", files, rx), f"core must run for {files}")

    def test_a_fault_plans_only_change_runs_the_hostility_proxy_workflow(self) -> None:  # A2205: any path under benchmark/fault_plans/, a note included
        rx = gate_regex("hostility-proxy.yml")
        for files in (["benchmark/fault_plans/plan_a.json"], ["benchmark/fault_plans/plan_a.yaml"], ["benchmark/fault_plans/FAMILIES.md"], ["benchmark/fault_plans/README.md"],
                      ["benchmark/fault_plans/sub/x.json", "status/A.md"]):
            self.assertTrue(changed_gate.decide("pull_request", files, rx), files)
        self.assertTrue(changed_gate.decide("pull_request", ["benchmark/hostility_proxy/main.go"], rx))  # what it ran for before is kept
        self.assertFalse(changed_gate.decide("pull_request", ["benchmark/fault_planner/x.json"], rx))  # the prefix is a directory, not a name that starts the same

    def test_the_heavy_jobs_of_core_wait_for_the_gate(self) -> None:
        jobs = workflow("core.yml")["jobs"]
        for job in ("tests", "static"):
            self.assertEqual(jobs[job]["needs"], "changed", job)
            self.assertEqual(jobs[job]["if"], "needs.changed.outputs.run == 'true'", job)

    def test_no_required_check_is_produced_by_a_workflow_that_a_path_filter_can_keep_from_starting(self) -> None:
        produced: dict[str, str] = {}
        filtered: set[str] = set()
        for path in sorted(WORKFLOWS.glob("*.yml")):
            doc = yamlload.load(path.read_text(encoding="utf-8"), path.name)
            on = on_of(doc)
            if not isinstance(on, dict) or "pull_request" not in on:
                continue
            if isinstance(on["pull_request"], dict) and ({"paths", "paths-ignore"} & set(on["pull_request"])):
                filtered.add(path.name)
            for job_id, job in doc["jobs"].items():
                produced[job_id] = path.name
                if "name" in job:
                    produced[str(job["name"])] = path.name
        for check in REQUIRED:
            self.assertIn(check, produced, f"required check {check} is produced by no workflow")
            self.assertNotIn(produced[check], filtered, f"required check {check}: {produced[check]} has a workflow-level path filter, so it can stay pending")

    def test_the_workflows_that_keep_a_workflow_level_path_filter_are_the_reviewed_ones_and_none_is_required(self) -> None:
        # None of these produces a required check. Turning one into a job-level skip would start one more runner for every push of every pull request, which is what A2207 saves.
        expected = {"anchor-aws.yml", "anchor-store-spike.yml", "audit-tests.yml", "g3-drills.yml", "g3-record-proof.yml", "mock-race.yml", "pgsodium-spike.yml", "property-deep.yml", "vellum-pin.yml", "vellum-profile.yml", "vellum-stack.yml"}
        found = set()
        for path in sorted(WORKFLOWS.glob("*.yml")):
            on = on_of(yamlload.load(path.read_text(encoding="utf-8"), path.name))
            if isinstance(on, dict) and isinstance(on.get("pull_request"), dict) and ({"paths", "paths-ignore"} & set(on["pull_request"])):
                found.add(path.name)
        self.assertEqual(found, expected)

    def test_the_checks_that_must_always_run_are_not_gated(self) -> None:  # docs consistency, index checks, the PR trace, the secret scan, pr-base-guard (A2207)
        checks = workflow("safeguards.yml")["jobs"]["checks"]
        self.assertNotIn("needs", checks)
        self.assertNotIn("steps.changed", str(checks))
        self.assertNotIn("changed_gate", str(checks))
        for name in ("pr-base-guard.yml", "regression-link.yml"):
            for job_id, job in workflow(name)["jobs"].items():
                self.assertNotIn("needs", job, f"{name}: {job_id}")
                self.assertNotIn("steps.changed", str(job), f"{name}: {job_id}")


if __name__ == "__main__":
    unittest.main()
