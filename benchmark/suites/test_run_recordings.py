"""UND-15 (REQ-INT-002, A261): the package names the recordings of the dispatch it is about, never those of the checkout it happens to be rendered from. SYNTHETIC.

Each test makes a small git repository with the bench overlays and two sets of recordings, renders with the real command from its root, and moves the checkout on after the dispatch."""
import contextlib
import io
import json
import re
import subprocess
import tempfile
import unittest
from pathlib import Path

from benchmark.suites import test_g1_package as package
from benchmark.suites.g1_package import main

ROOT = Path(__file__).resolve().parents[2]
REPLAY = "services/model/tests/fixtures/replay"
MODEL, STACK = "deploy/compose/bench-model.yml", "deploy/compose/bench-stack.yml"


def overlay(source: str = f"{REPLAY}/g1-compile", profile: str = '"replay"', target: str = "/run/replay") -> str:
    return (f"services:\n  model:\n    environment:\n      NOEMA_MODEL_PROVIDER_PROFILE: {profile}\n      NOEMA_MODEL_REPLAY_FIXTURES_DIR: /run/replay\n"
            f"    volumes:\n      - type: bind\n        source: ../../{source}\n        target: {target}\n        read_only: true\n")


class Repo:
    """A git repository whose first commit is the dispatch."""

    def __init__(self, tmp: Path) -> None:
        self.tmp, self.root = tmp, tmp / "repo"
        self.root.mkdir()
        self.git("init", "-q")
        for name, folder in (("first", "g1-compile"), ("second", "second")):
            self.write(f"{REPLAY}/{folder}/manifest.json", json.dumps(package.manifest(f"label of {name}", f"run-{name}")))
        self.write(MODEL, overlay())
        self.write(STACK, "services:\n  core: {}\n")

    def git(self, *args: str) -> str:
        return subprocess.run(["git", "-c", "user.name=test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", *args], cwd=self.root, check=True, capture_output=True, text=True, timeout=30).stdout.strip()

    def write(self, path: str, text: str) -> None:
        (self.root / path).parent.mkdir(parents=True, exist_ok=True)
        (self.root / path).write_text(text, encoding="utf-8")

    def commit(self) -> str:
        self.git("add", "-A")
        self.git("commit", "-q", "--allow-empty", "-m", "synthetic")
        return self.git("rev-parse", "HEAD")

    def render(self, sha: str, *extra: str) -> tuple[int, str]:
        """The exit code and the package, or an empty text when none was written."""
        args = package.UnderstandingLabel.files(self.tmp)
        (self.tmp / "inputs").write_text(json.dumps({**package.inputs(), "dispatch_sha": sha}), encoding="utf-8")
        out = self.tmp / "out/G1-EVIDENCE-PACKAGE.md"
        out.unlink(missing_ok=True)
        with contextlib.chdir(self.root), contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
            code = main([*args, "--graph", str(ROOT / "packs/fintech/graph/g2_escalate.json"), *extra])
        return code, out.read_text(encoding="utf-8") if out.is_file() else ""


class RecordingsOfTheRun(unittest.TestCase):
    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = Repo(Path(tmp.name))

    def refused(self, sha: str, *extra: str) -> None:
        self.assertEqual((2, ""), self.repo.render(sha, *extra))

    def test_the_label_is_the_dispatchs_even_when_the_checkout_mounts_other_recordings_since(self) -> None:
        dispatch = self.repo.commit()
        self.repo.write(MODEL, overlay(f"{REPLAY}/second"))
        later = self.repo.commit()
        self.assertIn("**label of first** (recordings of run `run-first`)", self.repo.render(dispatch)[1])
        self.assertIn("**label of second** (recordings of run `run-second`)", self.repo.render(later)[1])

    def test_an_uncommitted_change_to_the_recordings_is_not_read(self) -> None:
        dispatch = self.repo.commit()
        self.repo.write(f"{REPLAY}/g1-compile/manifest.json", json.dumps(package.manifest("edited by hand", "run-edited")))
        self.assertIn("**label of first**", self.repo.render(dispatch)[1])

    def test_a_dispatch_whose_model_was_not_the_replay_one_is_refused(self) -> None:
        for profile in ('"live"', "live", '"replay-ish"'):
            self.repo.write(MODEL, overlay(profile=profile))
            self.refused(self.repo.commit())

    def test_a_dispatch_that_mounts_no_recordings_or_two_sets_or_a_directory_elsewhere_is_refused(self) -> None:
        for text in (overlay(target="/run/other"), overlay() + overlay(f"{REPLAY}/second"), overlay("somewhere/else"), overlay(f"{REPLAY}/../g1-compile"),
                     overlay().replace("      - type: bind\n        source", "      # - type: bind\n      #  source")):
            self.repo.write(MODEL, text)
            self.refused(self.repo.commit())

    def test_a_second_mount_beside_the_recordings_is_refused_wherever_it_comes_from(self) -> None:
        for source in (f"../../{REPLAY}/second", "/somewhere/else"):
            self.repo.write(MODEL, overlay() + f"      - type: bind\n        source: {source}\n        target: /run/replay\n")
            self.refused(self.repo.commit())

    def test_a_comment_is_not_a_setting(self) -> None:
        self.repo.write(MODEL, "# NOEMA_MODEL_PROVIDER_PROFILE: live\n" + overlay())
        self.repo.write(STACK, "services:\n  # the model answers from /run/replay\n  core: {}\n")
        self.assertIn("**label of first**", self.repo.render(self.repo.commit())[1])

    def test_a_setting_that_is_only_a_comment_is_refused(self) -> None:
        self.repo.write(MODEL, overlay().replace("      NOEMA_MODEL_PROVIDER_PROFILE", "      # NOEMA_MODEL_PROVIDER_PROFILE"))
        self.refused(self.repo.commit())

    def test_the_runs_other_overlay_may_not_change_the_provider_or_the_recordings(self) -> None:
        for line in ("NOEMA_MODEL_PROVIDER_PROFILE: live", "NOEMA_MODEL_REPLAY_FIXTURES_DIR: /run/other", "target: /run/replay"):
            self.repo.write(STACK, f"services:\n  model:\n    environment:\n      {line}\n")
            self.refused(self.repo.commit())

    def test_a_missing_manifest_an_unknown_commit_or_a_name_that_is_not_a_full_sha_is_refused(self) -> None:
        dispatch = self.repo.commit()
        for sha in ("b" * 40, "HEAD", dispatch[:12], "--help"):
            self.refused(sha)
        (self.repo.root / f"{REPLAY}/g1-compile/manifest.json").unlink()
        self.refused(self.repo.commit())

    def test_the_command_takes_no_other_manifest(self) -> None:
        dispatch = self.repo.commit()
        with self.assertRaises(SystemExit):
            self.repo.render(dispatch, "--recordings", str(self.repo.root / f"{REPLAY}/second/manifest.json"))

    def test_the_overlays_of_this_repository_name_recordings_that_carry_the_services_label(self) -> None:
        for path in (MODEL, STACK):
            self.repo.write(path, (ROOT / path).read_text(encoding="utf-8"))
        for found in sorted((ROOT / REPLAY).glob("*/manifest.json")):
            self.repo.write(str(found.relative_to(ROOT)), found.read_text(encoding="utf-8"))
        want = re.search(r'^REPLAY_EVIDENCE_LABEL = "([^"]+)"', (ROOT / "services/model/noema_model/providers/llm/profile.py").read_text(encoding="utf-8"), re.MULTILINE)
        assert want is not None
        self.assertIn(f"Understanding label: **{want.group(1)}** (recordings of run `g1-compile`)", self.repo.render(self.repo.commit())[1])


if __name__ == "__main__":
    unittest.main()
