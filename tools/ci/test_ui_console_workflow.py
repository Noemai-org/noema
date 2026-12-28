"""UI-08 (REQ-UI-003, REQ-SEC-001; A2141): the console's Playwright suite runs in CI, in ui-console.yml, against the real console and the real migrated database.

`npm run test:console` (ui/playwright.console.config.mjs) starts the Go harness services/core/console/app/browserstack_test.go, which needs the CI database of core.yml (PostgreSQL with pgsodium,
built from the pinned Dockerfile; the migrations need the extension). The job reads no secret, uses no Environment, adds no dependency and makes no network call but the pinned installs.
"""
import pathlib
import re
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
WORKFLOW = (ROOT / ".github" / "workflows" / "ui-console.yml").read_text(encoding="utf-8")
UI_WORKFLOW = (ROOT / ".github" / "workflows" / "ui.yml").read_text(encoding="utf-8")


def job(name: str, text: str = WORKFLOW) -> str:
    m = re.search(r"(?ms)^  %s:\n(.*?)(?=^  [A-Za-z0-9_-]+:\n|\Z)" % re.escape(name), text)
    return m.group(1) if m else ""


class UiConsoleWorkflow(unittest.TestCase):
    def test_the_console_suite_is_a_job_of_its_own_workflow(self):
        self.assertTrue(job("ui-console"), "no ui-console job in ui-console.yml")

    def test_it_runs_the_console_suite_on_a_migrated_pgsodium_database(self):
        j = job("ui-console")
        self.assertIn("npm run test:console", j)
        self.assertIn("go-version-file: services/core/go.mod", j)
        self.assertIn("docker build -q -t noema-pg-sig:ci deploy/spike/pgsodium", j)
        self.assertIn("NOEMA_TEST_DATABASE_URL: postgres://postgres@127.0.0.1:5432/postgres?sslmode=disable", j)
        self.assertIn("npm ci --ignore-scripts", j)

    def test_it_runs_when_the_console_or_what_it_runs_on_changes(self):
        j = job("ui-console")
        for path in ("ui/", "services/core/console/", "services/core/migrations/", r"\.github/workflows/ui-console\.yml"):  # the workflow file itself, under its own name
            self.assertIn(path, j, path)

    def test_it_reads_no_secret_and_uses_no_environment(self):
        j = job("ui-console")
        self.assertNotIn("secrets.", j)
        self.assertNotIn("environment:", j)
        self.assertIn("persist-credentials: false", j)
        self.assertNotRegex(j, r"(?m)^\s*(?:GH_TOKEN|GITHUB_TOKEN)")

    def test_every_action_is_pinned_to_a_commit(self):
        for line in job("ui-console").splitlines():
            m = re.search(r"uses: (\S+)", line)
            if m:
                self.assertRegex(m.group(1), r"@[0-9a-f]{40}$", line)

    def test_the_existing_ui_job_is_unchanged_in_what_it_runs(self):
        j = job("ui", UI_WORKFLOW)
        self.assertIn("npm test", j)
        self.assertIn("docker build -t noema-ui:ci ui", j)

    def test_the_customer_ui_image_does_not_carry_the_console(self):
        """UI-08 (design note 3: the console is its own bundle and host; SR on #1774): ui/Dockerfile builds both, and the stage the customer image copies from drops dist/console first."""
        docker = (ROOT / "ui" / "Dockerfile").read_text(encoding="utf-8")
        build, _, final = docker.partition("\nFROM nginxinc")
        self.assertIn("rm -rf dist/console", build.split("npm run build", 1)[1], "the console bundle is removed after the build and before the customer image copies dist")
        self.assertIn("COPY --from=build /src/dist /usr/share/nginx/html", final)
        self.assertNotIn("dist/console", final)

    def test_the_console_job_runs_for_every_path_it_builds_from(self):
        """SR on #1774: the path filter of ui-console.yml covers the console's own commands, the operator token code and the workflow file."""
        text = WORKFLOW
        for path in ("ui/", "services/core/console/", "services/core/cmd/console/", "services/core/cmd/ops/", "services/core/platform/operatoraction/", "services/core/trust/operator/",
                     "services/core/migrations/", "services/core/internal/testpg/", "deploy/spike/pgsodium/", ".github/workflows/ui-console.yml"):
            self.assertIn(path.replace(".", r"\."), text, path)


if __name__ == "__main__":
    unittest.main()
