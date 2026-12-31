#!/usr/bin/env python3
"""A2237 (the Architect, 28 Dec 2026): every new migration takes the next number above the highest on its base; a database upgraded with 0199 applied before 0103 would otherwise end up in a
different order from a fresh one. PLT-02; REQ-DATA-001, REQ-TST-005; INV-11. Synthetic repositories only. Usage: python3 -I tools/ci/test_check_migration_order.py"""
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import check_migration_order as check  # noqa: E402

DIR = "services/core/migrations"
WORKFLOW = HERE.parents[1] / ".github" / "workflows" / "safeguards.yml"


class MigrationOrder(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.repo = Path(self.tmp.name)
        self.git("init", "-q", "-b", "main")
        for name in ("0001_first.sql", "0102_middle.sql", "0199_last.sql", "README.md"):
            self.write(name)
        self.base = self.commit("base")
        self.git("checkout", "-q", "-b", "change")

    def tearDown(self):
        self.tmp.cleanup()

    def git(self, *args):
        return subprocess.run(["git", "-C", str(self.repo), "-c", "user.name=t", "-c", "user.email=t@example.invalid", *args], check=True, capture_output=True, text=True).stdout.strip()

    def write(self, name, where=DIR):
        path = self.repo / where / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text("-- SYNTHETIC\n")

    def commit(self, message):
        self.git("add", "-A")
        self.git("commit", "-q", "--allow-empty", "-m", message)
        return self.git("rev-parse", "HEAD")

    def advance_base(self, name):
        """A merge to the base after the change branched: the base moves on, the change does not."""
        self.git("checkout", "-q", "main")
        self.write(name)
        tip = self.commit("another change merges")
        self.git("checkout", "-q", "change")
        return tip

    def found(self, base=None):
        return check.violations(self.repo, base or self.base, "HEAD")

    def test_a_new_migration_above_the_highest_is_accepted(self):
        self.write("0200_next.sql")
        self.commit("add")
        self.assertEqual(self.found(), [])
        self.assertEqual(check.main(["x", self.base, "HEAD", str(self.repo)]), 0)

    def test_a_gap_above_the_highest_is_accepted(self):
        self.write("0230_gap.sql")
        self.commit("add")
        self.assertEqual(self.found(), [])

    def test_a_placeholder_below_the_highest_is_refused_and_named(self):
        self.write("0103_placeholder.sql")  # A2237: IO's 0103 against a base that holds 0199
        self.commit("add")
        found = self.found()
        self.assertEqual(len(found), 1, found)
        self.assertIn("0103_placeholder.sql", found[0])
        self.assertIn("0199", found[0])
        self.assertEqual(check.main(["x", self.base, "HEAD", str(self.repo)]), 1)

    def test_the_same_number_as_the_highest_is_refused(self):
        self.write("0199_twin.sql")
        self.commit("add")
        self.assertEqual(len(self.found()), 1)

    def test_a_number_that_was_free_when_the_branch_was_cut_is_refused_once_the_base_passes_it(self):
        self.write("0200_mine.sql")
        self.commit("add")
        self.assertEqual(self.found(), [])
        tip = self.advance_base("0200_theirs.sql")  # the real merge result: the base now holds 0200
        found = self.found(base=tip)
        self.assertEqual(len(found), 1, found)
        self.assertIn("0200_mine.sql", found[0])

    def test_a_branch_that_adds_nothing_is_not_charged_with_what_the_base_gained(self):
        self.write("notes.md", where="docs")
        self.commit("docs")
        tip = self.advance_base("0300_theirs.sql")
        self.assertEqual(self.found(base=tip), [])

    def test_a_file_the_base_removed_after_the_branch_was_cut_is_not_new(self):
        self.git("checkout", "-q", "main")
        (self.repo / DIR / "0102_middle.sql").unlink()
        tip = self.commit("the base drops a file")
        self.git("checkout", "-q", "change")
        self.write("0200_mine.sql")
        self.commit("add")
        self.assertEqual(self.found(base=tip), [])

    def test_two_new_migrations_with_one_number_are_refused(self):
        self.write("0200_a.sql")
        self.write("0200_b.sql")
        self.commit("add")
        found = self.found()
        self.assertEqual(len(found), 1, found)
        self.assertIn("0200", found[0])

    def test_a_duplicate_number_in_the_head_tree_is_refused_even_when_the_base_passed_it(self):  # 28 Dec rulings, item 8: a pair that merged apart is a new duplicate
        self.write("0150_one.sql")
        self.write("0150_two.sql")
        self.commit("two files, one number, on the base")
        base = self.git("rev-parse", "HEAD")
        self.write("0300_ok.sql")
        self.commit("add")
        found = check.violations(self.repo, base, "HEAD")
        self.assertEqual(len(found), 1, found)
        self.assertIn("0150", found[0])

    def test_the_two_known_pairs_are_the_only_exceptions(self):
        for name in ("0230_a.sql", "0230_b.sql", "0232_a.sql", "0232_b.sql"):
            self.write(name)
        self.commit("the known pairs")
        base = self.git("rev-parse", "HEAD")
        self.write("0300_ok.sql")
        self.commit("add")
        self.assertEqual(check.violations(self.repo, base, "HEAD"), [])
        self.write("0230_c.sql")  # a third file of a known pair is a new duplicate
        self.commit("third")
        self.assertEqual(len(check.violations(self.repo, base, "HEAD")), 2)  # below the highest, and a third file of one number

    def test_a_new_sql_file_that_is_not_named_nnnn_name_is_refused(self):
        self.write("0201-Bad.sql")
        self.commit("add")
        self.assertEqual(len(self.found()), 1)

    def test_a_file_that_is_not_a_migration_is_not_read(self):
        self.write("0050_notes.md")
        self.write("README2.md")
        self.commit("add")
        self.assertEqual(self.found(), [])

    def test_a_migration_outside_the_directory_is_not_read(self):
        self.write("0050_other.sql", where="somewhere/else")
        self.commit("add")
        self.assertEqual(self.found(), [])

    def test_a_changed_merged_migration_is_not_a_new_one(self):
        (self.repo / DIR / "0102_middle.sql").write_text("-- changed\n")  # editing a merged file is another rule's business (the checksum), not this one's
        self.commit("edit")
        self.assertEqual(self.found(), [])

    def test_an_unreadable_base_fails_closed(self):
        self.assertEqual(check.main(["x", "0" * 40, "HEAD", str(self.repo)]), 1)
        self.assertEqual(check.main(["x", "", "HEAD", str(self.repo)]), 1)

    def test_a_base_with_no_migration_directory_accepts_any_number(self):
        with tempfile.TemporaryDirectory() as other:
            repo = Path(other)
            run = lambda *a: subprocess.run(["git", "-C", other, "-c", "user.name=t", "-c", "user.email=t@example.invalid", *a], check=True, capture_output=True, text=True).stdout.strip()  # noqa: E731
            run("init", "-q", "-b", "main")
            (repo / "README.md").write_text("synthetic\n")
            run("add", "-A")
            run("commit", "-q", "-m", "base")
            base = run("rev-parse", "HEAD")
            (repo / DIR).mkdir(parents=True)
            (repo / DIR / "0005_first.sql").write_text("-- SYNTHETIC\n")
            run("add", "-A")
            run("commit", "-q", "-m", "first migration")
            self.assertEqual(check.violations(repo, base, "HEAD"), [])


class Wiring(unittest.TestCase):
    """A2237: the check runs in the safeguards job on a pull request, a push and a merge group, against the real merge result, and its own tests run there too."""

    def setUp(self):
        self.text = WORKFLOW.read_text(encoding="utf-8")

    def step(self, script):
        start = self.text.index(script)
        begin = self.text.rfind("      - name:", 0, start)
        end = self.text.find("\n      - ", start)
        return self.text[begin:end if end != -1 else len(self.text)]

    def test_the_check_runs_in_safeguards_with_the_live_base_and_the_merge_groups_base(self):
        step = self.step("check_migration_order.py \"$RANGE_BASE\"")
        self.assertIn("github.event.merge_group.base_sha", step)
        self.assertIn("github.event.merge_group.head_sha", step)
        self.assertIn("refs/remotes/origin/", step)  # a pull request is read against the live tip of its base, not the sha of when it was opened
        self.assertIn("github.event.action != 'edited'", step)

    def test_the_checks_own_tests_run_in_the_same_job(self):
        self.assertIn("python3 -I tools/ci/test_check_migration_order.py", self.text)


if __name__ == "__main__":
    unittest.main()
