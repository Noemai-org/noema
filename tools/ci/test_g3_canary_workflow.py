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

ALLOWED_USES = ("actions/checkout@", "actions/setup-python@", "actions/setup-go@")
PUBLISHES = re.compile(r"docker|upload|release|\bgh\b|curl|wget|git\s+push|ghcr|registry|cache", re.IGNORECASE)


def publish_problems(doc: dict) -> list[str]:
    """Everything that could carry a patched tree or binary out of the job (Codex on noema#1949): an action other than checkout and the two setups, a step that uploads, caches, pushes or releases, a secret, a write permission, a trigger that is not a pull request or a push to main."""
    found = []
    if doc.get("permissions") != {"contents": "read"}:
        found.append("permissions are not exactly contents: read")
    triggers = doc.get(True) or doc.get("on") or {}
    if set(triggers) != {"pull_request", "push"} or triggers.get("push") != {"branches": ["main"]}:
        found.append("the triggers are not a pull request and a push to main")
    if "secrets." in yaml.safe_dump(doc):
        found.append("the workflow names a secret")
    for i, s in enumerate(steps(doc)):
        if "uses" in s and not str(s["uses"]).startswith(ALLOWED_USES):
            found.append(f"step {i} uses an action that is not checkout or a setup")
        if PUBLISHES.search(str(s.get("run", ""))):
            found.append(f"step {i} runs something that can publish or upload")
    return found


class NothingPatchedLeavesTheJob(unittest.TestCase):  # Codex on noema#1949, A2323: the check can fail; the real workflow passes and each plant below is refused
    def planted(self, mutate: object) -> dict:
        doc = copy.deepcopy(DOC)
        mutate(doc)  # type: ignore[operator]
        return doc

    def test_the_real_workflow_publishes_nothing(self) -> None:
        self.assertEqual(publish_problems(DOC), [])

    def test_each_way_out_is_refused(self) -> None:
        for name, mutate in {
            "upload step": lambda d: steps(d).append({"uses": "actions/upload-artifact@x", "with": {"path": "canary-tree"}}),
            "cache save": lambda d: steps(d).append({"uses": "actions/cache/save@x", "with": {"path": "canary-tree", "key": "k"}}),
            "docker push": lambda d: steps(d).append({"run": "docker push ghcr.io/x/y"}),
            "gh release": lambda d: steps(d).append({"run": "gh release create v0 canary-tree"}),
            "curl out": lambda d: steps(d).append({"run": "curl -T canary-tree https://example.invalid"}),
            "write permission": lambda d: d.update(permissions={"contents": "write"}),
            "a secret": lambda d: steps(d)[-1].update(env={"T": "${{ secrets.X }}"}),
            "dispatch trigger": lambda d: d[True].update(workflow_dispatch=None),
        }.items():
            with self.subTest(name=name):
                self.assertNotEqual(publish_problems(self.planted(mutate)), [])



if __name__ == "__main__":
    unittest.main()
