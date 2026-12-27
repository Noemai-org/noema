"""G3 canary workflow (A2331, A2323; REQ-TST-013): what .github/workflows/g3-canary-build.yml must do before it runs the canary, read from the PARSED file.

The canary job failed once for the wrong reason: the benchmark package needs `jsonschema`, the job never installed it, and the step died with ImportError. A setup failure is not the plant's red (A2323), so every step that
runs a `benchmark` module must come after the benchmark's hash-locked install, the same one the other benchmark jobs use. The check has a planted fault in this file that it must catch. SYNTHETIC; no secret, no seed.
"""
import copy
import pathlib
import re
import sys
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT))
PATH = ROOT / ".github" / "workflows" / "g3-canary-build.yml"
DOC = yaml.safe_load(PATH.read_text(encoding="utf-8")) if PATH.exists() else {}
LOCKED = re.compile(r"pip install\s+--require-hashes\s+-r\s+benchmark/requirements\.lock\b")
USES_PACKAGE = re.compile(r"python3?\s+(-\S+\s+)*-m\s+benchmark\b")


def steps(doc: dict) -> list[dict]:
    return doc["jobs"]["canary"]["steps"]


def setup_problems(doc: dict) -> list[str]:
    """Every step that runs a benchmark module before the hash-locked install of the benchmark's requirements."""
    found = []
    installed = False
    for i, s in enumerate(steps(doc)):
        run = str(s.get("run", ""))
        if LOCKED.search(run):
            installed = True
        if USES_PACKAGE.search(run) and not installed:
            found.append(f"step {i} runs a benchmark module before the hash-locked install")
    return found


class Setup(unittest.TestCase):
    def test_the_workflow_installs_the_benchmark_requirements_with_hashes_before_it_runs_a_benchmark_module(self) -> None:
        self.assertEqual(setup_problems(DOC), [])

    def test_the_check_has_something_to_check(self) -> None:
        self.assertGreaterEqual(sum(1 for s in steps(DOC) if USES_PACKAGE.search(str(s.get("run", "")))), 2)

    def test_planted_a_missing_install_is_found(self) -> None:
        doc = copy.deepcopy(DOC)
        doc["jobs"]["canary"]["steps"] = [s for s in steps(doc) if not LOCKED.search(str(s.get("run", "")))]
        self.assertTrue(setup_problems(doc))

    def test_planted_an_install_without_hashes_is_found(self) -> None:
        doc = copy.deepcopy(DOC)
        for s in steps(doc):
            if LOCKED.search(str(s.get("run", ""))):
                s["run"] = "python3 -m pip install jsonschema"
        self.assertTrue(setup_problems(doc))

    def test_planted_an_install_after_the_first_use_is_found(self) -> None:
        doc = copy.deepcopy(DOC)
        order = steps(doc)
        install = [s for s in order if LOCKED.search(str(s.get("run", "")))]
        rest = [s for s in order if s not in install]
        doc["jobs"]["canary"]["steps"] = rest + install
        self.assertTrue(setup_problems(doc))


if __name__ == "__main__":
    unittest.main()
