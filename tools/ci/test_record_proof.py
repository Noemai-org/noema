"""G3 Record proof (REC-07, REC-08; REQ-AUD-006, REQ-AUD-007): a run of the named tests becomes one record; a skipped, failed or absent test is never proof.
Usage: python3 -I tools/ci/test_record_proof.py. Synthetic go test lines only (AGENT-25)."""
import json
import re
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import record_proof as rp  # noqa: E402
import record_proof_faults as rpf  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
PROV = ["--commit", "0123abcd", "--run-id", "9001", "--database-version", "17.11", "--recorded-at", "2026-12-26T00:00:00Z"]

ALL = "\n".join(f"--- PASS: {t} (0.01s)" for t in rp.REQUIRED)


class RecordProof(unittest.TestCase):
    def test_every_required_test_passing_is_a_proof_that_names_the_unknown_store(self) -> None:
        rec = rp.build(ALL)
        self.assertEqual(rec["missing"], [])
        self.assertEqual(rec["real_store_anchor"], "UNKNOWN (SEC-16): not a pass")
        self.assertEqual(rec["data_label"], "SYNTHETIC")
        self.assertEqual({r["req"] for r in rec["tests"]}, {"REC-07", "REC-08"})

    def test_the_record_says_tamper_evident_and_never_proof_or_tamper_proof(self) -> None:  # BO1 attack pass, 28 Dec: the word was not pinned (hand mutant MG survived)
        rec = rp.build(ALL)
        self.assertEqual(rec["word"], "tamper-evident")

    def test_a_missing_test_is_named_never_read_as_proof(self) -> None:
        rec = rp.build("\n".join(ALL.splitlines()[1:]))
        self.assertEqual(rec["missing"], [rp.REQUIRED[0]])

    def test_a_skipped_test_is_not_a_pass(self) -> None:
        rec = rp.build(ALL.replace(f"--- PASS: {rp.REQUIRED[0]}", f"--- SKIP: {rp.REQUIRED[0]}"))
        self.assertEqual(rec["missing"], [rp.REQUIRED[0]])
        self.assertEqual(rec["skipped"], [rp.REQUIRED[0]])

    def test_exit_codes(self) -> None:
        t = tempfile.TemporaryDirectory()
        self.addCleanup(t.cleanup)
        d = Path(t.name)
        for name, text, code in (("ok", ALL, 0), ("empty", "", 3), ("fail", ALL + f"\n--- FAIL: {rp.REQUIRED[1]} (1s)", 1), ("skip", ALL.replace("--- PASS", "--- SKIP", 1), 3)):
            (d / name).write_text(text)
            self.assertEqual(rp.main(["--log", str(d / name), "--out", str(d / (name + ".json"))] + PROV), code, name)
        self.assertEqual(json.loads((d / "ok.json").read_text())["missing"], [])
        self.assertEqual(rp.main(["--log", str(d / "none"), "--out", str(d / "x.json")] + PROV), 2)


def _sub(parent: str, sub: str, result: str) -> str:
    return f"--- PASS: {parent} (0.01s)\n    --- {result}: {parent}/{sub} (0.00s)"


class WorstResultWins(unittest.TestCase):  # SR2 finding 1 on noema#1915: the record said PASS for a test that FAILED
    def test_a_failing_subtest_under_a_passing_parent_is_a_failure(self) -> None:
        t = rp.REQUIRED[0]
        rec = rp.build(ALL.replace(f"--- PASS: {t} (0.01s)", f"--- PASS: {t} (0.01s)\n    --- FAIL: {t}/bad_sig (0.00s)\n    --- PASS: {t}/good (0.00s)"))
        self.assertEqual(rec["failed"], [t])
        self.assertEqual(rec["verdict"], "FAIL")

    def test_a_later_pass_never_overwrites_an_earlier_failure_whatever_the_subtest_order(self) -> None:
        t = rp.REQUIRED[2]
        for order in (("FAIL", "PASS"), ("PASS", "FAIL")):
            lines = "\n".join(f"    --- {r}: {t}/s{i} (0.00s)" for i, r in enumerate(order))
            rec = rp.build(ALL.replace(f"--- PASS: {t} (0.01s)", f"{lines}\n--- PASS: {t} (0.01s)"))
            self.assertEqual(rec["failed"], [t], order)

    def test_a_skipped_subtest_is_not_hidden_by_a_passing_one(self) -> None:
        t = rp.REQUIRED[3]
        rec = rp.build(ALL.replace(f"--- PASS: {t} (0.01s)", f"    --- SKIP: {t}/a (0.00s)\n    --- PASS: {t}/b (0.00s)\n--- PASS: {t} (0.01s)"))
        self.assertEqual(rec["skipped"], [t])
        self.assertIn(t, rec["missing"])
        self.assertEqual(rec["verdict"], "NOT_EVALUATED")

    def test_a_failure_beats_a_skip_for_the_same_test(self) -> None:
        t = rp.REQUIRED[4]
        rec = rp.build(ALL.replace(f"--- PASS: {t} (0.01s)", f"    --- SKIP: {t}/a (0.00s)\n    --- FAIL: {t}/b (0.00s)\n--- FAIL: {t} (0.01s)"))
        self.assertEqual((rec["failed"], rec["skipped"]), ([t], []))


class TheRequiredListCoversWhatSR2Named(unittest.TestCase):  # SR2 finding 2: three mutants left all nine green
    def test_the_tail_drop_chain_break_and_publisher_tests_are_required(self) -> None:
        for name in ("TestEveryTamperingIsDetectedAlertedAndStopsThatTenantOnly", "TestAMissingOrStaleHeadStaysABreakWheneverTheTenantHasOrHadEvents",
                     "TestTickAnchorsEveryTenantAndAMissedOneDoesNotStopTheOthers", "TestAnchoringRunsEndToEndAndAnOfflineRewriteIsDetectedAgainstTheAnchors",
                     "TestAGenuinelySignedEventIsStoredForEveryPower", "TestWriterCannotReadOrListAndVerifierCannotWrite"):
            self.assertIn(name, rp.REQUIRED)

    def test_every_required_test_exists_in_the_go_tree_so_a_rename_cannot_turn_the_proof_into_nothing(self) -> None:
        text = "\n".join(p.read_text(encoding="utf-8", errors="replace") for p in (ROOT / "services/core").rglob("*_test.go"))
        for name in rp.REQUIRED:
            self.assertIn(f"func {name}(", text, name)

    def test_the_workflow_runs_every_required_test_in_the_packages_that_hold_them(self) -> None:
        wf = (ROOT / ".github/workflows/g3-record-proof.yml").read_text(encoding="utf-8")
        for name in rp.REQUIRED:
            self.assertIn(name, wf, name)
        self.assertIn("./cmd/record-anchor", wf)


class TheRecordIsTiedToWhatWasTested(unittest.TestCase):  # SR2 finding 5
    def test_the_record_carries_commit_run_database_and_time(self) -> None:
        rec = rp.build(ALL, commit="0123abcd", run_id="9001", database_version="17.11", recorded_at="2026-12-26T00:00:00Z")
        self.assertEqual((rec["commit"], rec["run_id"], rec["database_version"], rec["recorded_at"]), ("0123abcd", "9001", "17.11", "2026-12-26T00:00:00Z"))

    def test_a_run_with_no_provenance_is_bad_input_and_writes_no_record(self) -> None:
        t = tempfile.TemporaryDirectory()
        self.addCleanup(t.cleanup)
        d = Path(t.name)
        (d / "log").write_text(ALL)
        self.assertEqual(rp.main(["--log", str(d / "log"), "--out", str(d / "o.json")]), 2)
        self.assertEqual(rp.main(["--log", str(d / "log"), "--out", str(d / "o.json"), "--commit", "", "--run-id", "1", "--database-version", "17.11", "--recorded-at", "t"]), 2)
        self.assertFalse((d / "o.json").exists())


class TheRecordNamesTheCommitUnderReviewAndTheTreeThatRan(unittest.TestCase):  # SR2 new finding 3 on noema#1915: on a pull request GITHUB_SHA is the merge commit, not the head
    def test_the_record_keeps_the_commit_and_adds_the_tree_that_was_tested(self) -> None:
        rec = rp.build(ALL, commit="0123abcd", run_id="9001", database_version="17.11", recorded_at="t", tested_tree="beef0001")
        self.assertEqual((rec["commit"], rec["tested_tree"]), ("0123abcd", "beef0001"))

    def test_with_no_separate_tree_the_tree_is_the_commit(self) -> None:
        rec = rp.build(ALL, commit="0123abcd", run_id="9001", database_version="17.11", recorded_at="t")
        self.assertEqual(rec["tested_tree"], "0123abcd")

    def test_the_command_writes_the_tree_when_it_is_given(self) -> None:
        t = tempfile.TemporaryDirectory()
        self.addCleanup(t.cleanup)
        d = Path(t.name)
        (d / "log").write_text(ALL)
        self.assertEqual(rp.main(["--log", str(d / "log"), "--out", str(d / "o.json"), *PROV, "--tested-tree", "beef0001"]), 0)
        rec = json.loads((d / "o.json").read_text())
        self.assertEqual((rec["commit"], rec["tested_tree"]), ("0123abcd", "beef0001"))

    def test_the_workflow_records_the_pull_request_head_and_the_merge_tree_that_ran(self) -> None:
        wf = (ROOT / ".github/workflows/g3-record-proof.yml").read_text(encoding="utf-8")
        self.assertIn("PROOF_COMMIT: ${{ github.event.pull_request.head.sha || github.sha }}", wf)
        calls = [ln for ln in wf.splitlines() if "../../tools/ci/record_proof.py" in ln]
        self.assertEqual(len(calls), 2)
        for ln in calls:
            self.assertIn('--commit "$PROOF_COMMIT"', ln)
            self.assertIn('--tested-tree "$GITHUB_SHA"', ln)
            self.assertNotIn('--commit "$GITHUB_SHA"', ln)


class TheRecordSaysWhatIsStillOpen(unittest.TestCase):  # SR2 finding 4: heads anchored is not met by the product, and the record must not say it is
    def test_the_open_items_are_named_and_the_g3_item_is_not_ticked(self) -> None:
        rec = rp.build(ALL)
        self.assertEqual(rec["g3_item"], "OPEN")
        text = " ".join(rec["open_items"])
        for word in ("run boundary", "publisher", "SEC-16"):
            self.assertIn(word, text)

    def test_nothing_run_is_not_evaluated_never_a_pass(self) -> None:
        for log in ("", "ok  \tgithub.com/x/y\t0.1s [no tests to run]\n"):
            rec = rp.build(log)
            self.assertEqual(rec["verdict"], "NOT_EVALUATED")
        self.assertEqual(rp.build(ALL)["verdict"], "PASS")


class PlantedFaults(unittest.TestCase):  # A2323: each check proves it can fail, against the real Record path
    def test_every_fault_targets_text_that_is_in_the_tree_exactly_once(self) -> None:
        self.assertGreaterEqual(len(rpf.FAULTS), 9)
        self.assertEqual(len(rpf.FAULTS), 10, "ten faults were planted and all ten are proved by a test that fails with the fault in")
        for name, f in rpf.FAULTS.items():
            text = (ROOT / "services/core" / f.path).read_text(encoding="utf-8")
            self.assertEqual(text.count(f.old), 1, name)
            self.assertNotEqual(f.old, f.new, name)
            self.assertTrue(f.expect, name)
            for t in f.expect:
                self.assertIn(t, rp.REQUIRED, name)

    def test_the_faults_cover_forgery_tail_drop_chain_break_truncation_anchor_and_publisher(self) -> None:
        names = " ".join(rpf.FAULTS)
        for word in ("forged", "tail", "chain_break", "truncat", "anchor_comparison", "publisher"):
            self.assertIn(word, names)

    def test_the_workflow_matrix_is_exactly_the_proved_faults_and_an_unproved_fault_is_named_as_open(self) -> None:
        text = (ROOT / ".github/workflows/g3-record-proof.yml").read_text(encoding="utf-8")
        legs = re.findall(r"^          - (\w+)$", text, re.M)
        self.assertEqual(sorted(legs), sorted(["none", *rpf.FAULTS]))
        for name, f in rpf.UNPROVED.items():
            self.assertNotIn(name, rpf.FAULTS)
            self.assertNotIn(name, legs, "a fault that is not caught must not sit in the matrix as a leg that is red")
            self.assertEqual((ROOT / "services/core" / f.path).read_text(encoding="utf-8").count(f.old), 1, name)
            self.assertTrue(any(name in item and "NOT PROVED" in item for item in rp.OPEN_ITEMS), name)

    def test_the_tenth_fault_writer_identity_is_proved_by_the_test_that_signs_with_another_emitters_real_key(self) -> None:
        # REC-07 / REC-08, SR2 condition 3 on noema#1915: the identity check must be decided by a test that only it can fail.
        name, test = "wrong_writer_identity_accepted", "TestAnEventSignedByAnotherEmittersRealKeyIsRefused"
        self.assertIn(name, rpf.FAULTS)
        self.assertNotIn(name, rpf.UNPROVED)
        self.assertEqual(rpf.FAULTS[name].expect, (test,))
        self.assertIn(test, rp.REQUIRED)
        text = (ROOT / ".github/workflows/g3-record-proof.yml").read_text(encoding="utf-8")
        self.assertIn(f"          - {name}\n", text)
        self.assertIn(test, re.search(r"-run '([^']*)'", text).group(1))
        self.assertFalse(any(name in item for item in rp.OPEN_ITEMS), "the fault is proved: it is no longer an open item")

    def test_apply_changes_only_the_named_file_in_a_copy_and_a_rotted_fault_is_refused(self) -> None:
        t = tempfile.TemporaryDirectory()
        self.addCleanup(t.cleanup)
        copy = Path(t.name)
        name, f = next(iter(rpf.FAULTS.items()))
        (copy / "services/core" / Path(f.path).parent).mkdir(parents=True)
        (copy / "services/core" / f.path).write_text((ROOT / "services/core" / f.path).read_text(encoding="utf-8"), encoding="utf-8")
        rpf.apply(copy, name)
        self.assertIn(f.new, (copy / "services/core" / f.path).read_text(encoding="utf-8"))
        with self.assertRaises(rpf.FaultError):
            rpf.apply(copy, name)  # the old text is gone now: a rotted fault is an error, never a silent no-op
        with self.assertRaises(rpf.FaultError):
            rpf.apply(copy, "no_such_fault")

    def test_a_planted_run_counts_only_when_a_named_test_failed_and_the_build_was_fine(self) -> None:
        name, f = next(iter(rpf.FAULTS.items()))
        red = ALL.replace(f"--- PASS: {f.expect[0]}", f"--- FAIL: {f.expect[0]}")
        self.assertEqual(rpf.judge(name, red), 0)
        self.assertEqual(rpf.judge(name, ALL), 1, "a planted fault that leaves every test green is a check that cannot fail")
        self.assertEqual(rpf.judge(name, ""), 3, "nothing run is not a red")
        self.assertEqual(rpf.judge(name, "FAIL\tgithub.com/x/y [build failed]\n" + red), 3, "a build that does not compile is refused as malformed, never a red")
        other = next(t for t in rp.REQUIRED if t not in f.expect)
        self.assertEqual(rpf.judge(name, ALL.replace(f"--- PASS: {other}", f"--- FAIL: {other}")), 1, "a failure of a test the fault does not target is not this fault being caught")


if __name__ == "__main__":
    unittest.main()
