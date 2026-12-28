"""pr-base-guard reads the base branch live (A818; AGENTS.md section 11). The edited trigger fires on a retarget, and the base comes from the API at run time, never from the event payload, so a re-run
of an older run cannot replay a stale base. It fails closed when the API gives nothing. Usage: python3 -I tools/ci/test_pr_base_guard_workflow.py (needs PyYAML)"""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import yamlload  # noqa: E402

WORKFLOW = Path(__file__).resolve().parents[2] / ".github" / "workflows" / "pr-base-guard.yml"


class BaseGuard(unittest.TestCase):
    def setUp(self) -> None:
        self.text = WORKFLOW.read_text()
        self.doc = yamlload.load(self.text, WORKFLOW.name)
        self.job = self.doc["jobs"]["pr-base-guard"]
        self.step = self.job["steps"][0]

    def test_it_runs_on_opened_synchronize_reopened_and_edited(self) -> None:
        on = self.doc.get("on", self.doc.get(True))
        self.assertEqual(sorted(on["pull_request"]["types"]), ["edited", "opened", "reopened", "synchronize"])

    def test_the_base_comes_from_the_live_api_and_not_from_the_payload(self) -> None:
        run = "\n".join(line for line in self.step["run"].splitlines() if not line.lstrip().startswith("#"))
        self.assertIn('gh api "repos/$GH_REPO/pulls/$PR_NUMBER" -q .base.ref', run)
        self.assertNotIn("event.pull_request.base", str(self.step.get("env")))
        self.assertNotIn("pull_request.base.ref", self.step["run"])

    def test_it_fails_closed_when_the_api_gives_nothing(self) -> None:
        run = self.step["run"]
        self.assertIn("|| {", run)
        self.assertIn('[ -z "$BASE" ]', run)
        self.assertEqual(self.doc["permissions"], {"contents": "read", "pull-requests": "read"})

    def test_a_title_only_edit_is_still_skipped_but_a_retarget_is_not(self) -> None:
        self.assertEqual(self.job["if"], "github.event.action != 'edited' || github.event.changes.base != null")


if __name__ == "__main__":
    unittest.main()
