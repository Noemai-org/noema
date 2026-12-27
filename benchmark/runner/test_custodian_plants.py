"""A2323 (BEN-29, INV-22): the custodian path tests must prove they can fail. Each plant below reintroduces one hole into a throwaway start-up hook (a `sitecustomize` in a temporary directory, on PYTHONPATH for the child process only); no production file is edited.
With a plant the path tests must go red, naming the test that catches it; with none they must be green. Synthetic folders only (AGENT-25)."""
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from benchmark.generator.generate import ROOT

PLANTS = {
    "follows_links": ("custodian._only_plain_files = lambda root: None", ["test_a_scenario_file_that_is_a_link_out_of_the_folder_is_refused", "test_the_manifest_that_is_a_link_is_refused", "test_a_folder_inside_the_folder_that_is_a_link_is_refused"]),
    "echoes_values": ("import re\ncustodian.QUOTED = re.compile(r'(?!x)x')", ["test_a_repeated_key_does_not_print_the_key", "test_a_manifest_value_that_fails_its_schema_is_not_printed"]),
    "blocks_on_a_pipe": ("import stat\n_real = custodian._only_plain_files\n"
                         "def _links_only(root):\n"
                         "    for p in [root, *sorted(root.rglob('*'))]:\n"
                         "        if stat.S_ISLNK(p.lstat().st_mode):\n"
                         "            raise custodian.SuiteError('refused: link')\n"
                         "custodian._only_plain_files = _links_only", ["test_a_pipe_in_place_of_a_scenario_file_is_refused_without_blocking"]),
}
HOOK = "from benchmark.runner import custodian\n{plant}\n"


def run_paths(plant: str | None) -> subprocess.CompletedProcess[str]:
    with tempfile.TemporaryDirectory() as tmp:
        env = dict(os.environ)
        if plant:
            (Path(tmp) / "sitecustomize.py").write_text(HOOK.format(plant=PLANTS[plant][0]), encoding="utf-8")
            env["PYTHONPATH"] = f"{tmp}{os.pathsep}{ROOT}"
        return subprocess.run([sys.executable, "-m", "unittest", "benchmark.runner.test_custodian_paths"], cwd=ROOT, env=env, capture_output=True, text=True, timeout=240)


class PlantsTurnTheTestsRed(unittest.TestCase):
    def test_with_no_plant_the_path_tests_are_green(self) -> None:
        done = run_paths(None)
        self.assertEqual(done.returncode, 0, done.stderr[-1500:])

    def check(self, plant: str) -> None:
        done = run_paths(plant)
        self.assertNotEqual(done.returncode, 0, f"{plant}: the path tests stayed green with the hole planted")
        for name in PLANTS[plant][1]:
            self.assertRegex(done.stderr, rf"(FAIL|ERROR): {name}\b", f"{plant}: {name} did not catch it")

    def test_following_links_is_caught(self) -> None:
        self.check("follows_links")

    def test_echoing_a_value_is_caught(self) -> None:
        self.check("echoes_values")

    def test_blocking_on_a_pipe_is_caught(self) -> None:
        self.check("blocks_on_a_pipe")


if __name__ == "__main__":
    unittest.main()
