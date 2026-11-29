"""UND-15 / A784 (REQ-INT-002; A261, A320): `fixtures reduce-artifact`, the one command IL's `reduce-compile-recordings.yml` runs on a downloaded `bench-live-compile-<run id>` artifact. It names no
path of the run itself: the artifact's `recordings/` directory is the source, the destination is `<dst-root>/compile-gh<run id>`, the manifest's run id must be `compile-gh<run id>` (the recorder's default), the
head SHA must be a full lowercase SHA-1, and nothing is left behind by a refusal. All data is SYNTHETIC (AGENT-25)."""
import os
import tempfile
import unittest
from datetime import UTC, datetime
from pathlib import Path

from benchmark.compile_acceptance.fixtures import load_fixtures, main
from benchmark.compile_acceptance.recording import Recorder
from benchmark.compile_acceptance.test_fixtures import full_reply
from benchmark.compile_acceptance.test_replay import PIN, answers, decide_request

GH = "46196532115"
HEAD = "20f82dc1" + "0" * 32  # SYNTHETIC full SHA-1 of the shape the workflow passes
NOW = datetime(2026, 11, 29, 9, 0, tzinfo=UTC)


def make_artifact(root: Path, run_id: str = f"compile-gh{GH}") -> Path:
    """An artifact as `upload-artifact` of `out/compile-acceptance/` gives it: `recordings/` beside `run.json`. Returns the artifact root."""
    out = root / "artifact"
    rec = Recorder(out, run_id=run_id, provider="openai", model_id="gpt-6-luna", now=lambda: NOW)
    for case, ids in (("G-A", ["intent_node"]), ("G-B", ["s0"]), ("G-C", ["g0"])):
        rec.case_id = case
        rec.record_call(url="https://api.example.invalid/v1/responses", request=decide_request(ids), status=200, reply=full_reply(__import__("json").dumps(answers(ids))), failure=None,
                        projected_micros=2000, cost_micros=100)
    rec.write_manifest(PIN)
    (out / "run.json").write_text("{}", encoding="utf-8")
    return out


class ReduceArtifact(unittest.TestCase):
    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.art = make_artifact(self.root)
        self.dst_root = self.root / "replay"

    def run_cmd(self, *, art: Path | None = None, gh: str = GH, head: str = HEAD) -> int:
        return main(["reduce-artifact", str(art or self.art), "--github-run-id", gh, "--head-sha", head, "--dst-root", str(self.dst_root)])

    def test_the_recordings_become_the_fixtures_of_the_run_and_read_back(self) -> None:
        self.assertEqual(self.run_cmd(), 0)
        dst = self.dst_root / f"compile-gh{GH}"
        self.assertEqual(len(load_fixtures(dst).recordings), 3)
        self.assertEqual(sorted(p.name for p in dst.iterdir()), ["manifest.json", "rec-0001.json", "rec-0002.json", "rec-0003.json"])

    def test_a_manifest_of_another_run_is_refused_and_nothing_is_written(self) -> None:
        other = make_artifact(self.root / "other", run_id="compile-gh1")
        self.assertEqual(self.run_cmd(art=other), 1)
        self.assertFalse(self.dst_root.exists() and any(self.dst_root.iterdir()))

    def test_a_head_that_is_not_a_full_lowercase_sha_is_refused(self) -> None:
        for head in ("20f82dc1", HEAD.upper(), HEAD + "0", ""):
            self.assertEqual(self.run_cmd(head=head), 1, head)
        self.assertFalse(self.dst_root.exists() and any(self.dst_root.iterdir()))

    def test_a_run_id_that_is_not_digits_is_refused_and_cannot_leave_the_destination_root(self) -> None:
        for gh in ("../x", "46196532115/../x", "", "4619a", " 46196532115"):
            self.assertEqual(self.run_cmd(gh=gh), 1, gh)
        self.assertFalse(self.dst_root.exists() and any(self.dst_root.iterdir()))

    def test_an_artifact_with_no_recordings_directory_or_a_link_for_it_is_refused(self) -> None:
        empty = self.root / "empty"
        empty.mkdir()
        self.assertEqual(self.run_cmd(art=empty), 1)
        linked = self.root / "linked"
        linked.mkdir()
        os.symlink(self.art / "recordings", linked / "recordings")
        self.assertEqual(self.run_cmd(art=linked), 1)
        self.assertFalse(self.dst_root.exists() and any(self.dst_root.iterdir()))

    def test_an_artifact_the_loader_refuses_writes_nothing(self) -> None:
        (self.art / "recordings" / "extra.json").write_text("{}", encoding="utf-8")
        self.assertEqual(self.run_cmd(), 1)
        self.assertFalse(self.dst_root.exists() and any(self.dst_root.iterdir()))

    def test_a_destination_that_already_holds_files_is_refused_and_left_as_it_was(self) -> None:
        dst = self.dst_root / f"compile-gh{GH}"
        dst.mkdir(parents=True)
        (dst / "keep.txt").write_text("x", encoding="utf-8")
        self.assertEqual(self.run_cmd(), 1)
        self.assertEqual([p.name for p in dst.iterdir()], ["keep.txt"])


if __name__ == "__main__":
    unittest.main()
