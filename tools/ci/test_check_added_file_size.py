#!/usr/bin/env python3
"""A1106: no pull request adds a file over 1 MB (AGENTS.md section 15, the lesson of 2026-11-20; noema#721, noema#823, noema#1292). PLT-02."""
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import check_added_file_size as check  # noqa: E402

BIG, AT_LIMIT = 1_100_000, 1_000_000


class AddedFileSize(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.repo = Path(self.tmp.name)
        self.git("init", "-q")
        self.write("old.bin", BIG)  # already on the base: not this change's file
        self.base = self.commit("base")

    def tearDown(self):
        self.tmp.cleanup()

    def git(self, *args):
        return subprocess.run(["git", "-C", str(self.repo), "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "core.autocrlf=false", *args], check=True, capture_output=True, text=True).stdout.strip()

    def write(self, name, size):
        path = self.repo / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(b"\0" * size)

    def commit(self, message):
        self.git("add", "-A")
        self.git("commit", "-q", "--allow-empty", "-m", message)
        return self.git("rev-parse", "HEAD")

    def run_check(self, base=None, head="HEAD"):
        return check.main(["x", base if base is not None else self.base, head, str(self.repo)])

    def test_an_added_file_over_the_limit_is_refused_and_named(self):
        self.write("services/core/core", BIG)
        self.commit("a stray build")
        found = check.violations(self.repo, self.base, "HEAD")
        self.assertEqual(len(found), 1, found)
        self.assertIn("services/core/core", found[0])
        self.assertIn(str(BIG), found[0])
        self.assertEqual(self.run_check(), 1)

    def test_a_file_at_the_limit_passes(self):
        self.write("a.bin", AT_LIMIT)
        self.commit("at the limit")
        self.assertEqual(self.run_check(), 0)
        self.write("b.bin", AT_LIMIT + 1)
        self.commit("one byte over")
        self.assertEqual(self.run_check(), 1)

    def test_a_large_file_already_on_the_base_is_not_refused_when_edited(self):
        self.write("old.bin", BIG + 1)
        self.commit("edit")
        self.assertEqual(self.run_check(), 0)

    def test_a_renamed_or_copied_large_file_counts_as_added(self):
        self.git("mv", "old.bin", "new.bin")
        self.commit("rename")
        self.assertEqual(self.run_check(), 1)

    def test_a_file_added_and_removed_again_inside_the_change_is_refused(self):  # A1144: it stays in the history
        self.write("tmp.bin", BIG)
        added = self.commit("add")
        (self.repo / "tmp.bin").unlink()
        self.commit("remove")
        found = check.violations(self.repo, self.base, "HEAD")
        self.assertEqual(len(found), 1, found)
        self.assertIn("tmp.bin", found[0])
        self.assertIn(added[:12], found[0])  # the commit that holds it
        self.assertEqual(self.run_check(), 1)

    def test_a_new_file_that_grew_past_the_limit_in_a_middle_commit_is_refused(self):
        self.write("grows", 1)
        self.commit("small")
        self.write("grows", BIG)
        self.commit("grown")
        self.write("grows", 1)
        self.commit("shrunk again")
        self.assertEqual(self.run_check(), 1)

    def test_a_large_file_of_the_base_edited_in_a_middle_commit_passes(self):
        self.write("old.bin", BIG + 5)
        self.commit("edit")
        self.write("old.bin", BIG)
        self.commit("edit back")
        self.assertEqual(self.run_check(), 0)

    def test_merging_the_base_in_brings_none_of_its_files_into_the_change(self):
        self.git("switch", "-q", "-c", "work")
        self.write("small", 1)
        self.commit("work")
        self.git("switch", "-q", "-c", "moved", self.base)
        self.write("theirs.bin", BIG)
        moved = self.commit("their file")
        self.git("switch", "-q", "work")
        self.git("merge", "-q", "--no-ff", "-m", "merge", "moved")
        self.assertEqual(self.run_check(base=moved), 0)
        self.assertEqual(self.run_check(base=self.base, head="HEAD"), 1)  # against the old base the file is new to the change

    def test_a_large_file_a_merge_commit_itself_adds_is_refused_even_if_removed_later(self):
        self.git("switch", "-q", "-c", "side")
        self.write("side", 1)
        self.commit("side")
        self.git("switch", "-q", "-c", "work", self.base)
        self.write("small", 1)
        self.commit("work")
        self.git("merge", "-q", "--no-ff", "--no-commit", "side")
        self.write("in_the_merge.bin", BIG)
        self.commit("merge with an extra file")
        (self.repo / "in_the_merge.bin").unlink()
        self.commit("remove")
        self.assertEqual(self.run_check(), 1)

    def test_what_the_base_gained_since_the_branch_point_is_not_this_change(self):
        self.git("switch", "-q", "-c", "work")
        self.write("small", 1)
        self.commit("work")
        self.git("switch", "-q", "-c", "moved", self.base)
        self.write("theirs.bin", BIG)
        moved = self.commit("their file")
        self.assertEqual(self.run_check(base=moved, head="work"), 0)

    def test_a_base_that_cannot_be_read_fails(self):
        for base in ("", "0" * 40, "f" * 40):
            self.assertEqual(self.run_check(base=base), 1, repr(base))

    def test_the_safeguards_workflow_runs_the_check_and_these_tests(self):
        workflow = (HERE.parents[1] / ".github" / "workflows" / "safeguards.yml").read_text(encoding="utf-8")
        self.assertIn('tools/ci/check_added_file_size.py "$RANGE_BASE" "$RANGE_HEAD"', workflow)
        self.assertIn("tools/ci/test_check_added_file_size.py", workflow)
        self.assertIn("tools/ci/check_no_rapid_files.py", workflow)  # A798 stays


if __name__ == "__main__":
    unittest.main()
