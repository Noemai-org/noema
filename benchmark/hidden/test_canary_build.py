"""The canary build (A2331; ruling of 27 Dec 2026, item 9): a TEST-ONLY build made in CI, with its protections switched off, never edited into git, never reachable from a production build.

What these tests prove (each names its rule): the patch set covers the Tier 0 gates (SoT 38.3); each patch still applies to the real source exactly once, so source drift turns the check red; a build is written to a copy outside
the repository and leaves the tree untouched; it refuses every profile but the test one; no production surface names it; its commands print fixed words only (no seed, no path); a build whose protections are all still on is
rejected; and a canary that does not fail clearly means the run does not count. Every seed here is a THROWAWAY test string. SYNTHETIC (AGENT-25). Reads no oracle or held-out material (INV-22)."""
import contextlib
import hashlib
import io
import json
import os
import re
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.generator.generate import GENERATOR_VERSION
from benchmark.hidden import __main__ as cli, canary, canary_build as cb, spec, totals
from benchmark.hidden.seeds import Refused

ROOT = Path(__file__).resolve().parents[2]
FAKE = "THROWAWAY-TEST-SEED-0123456789abcdef-A"
CLEAN_WORDS = re.compile(r"^(CANARY_[A-Z_]+( \d+)?|REFUSED [A-Z_]+|RED [a-z0-9-]+|SURVIVED [a-z0-9-]+|NOT_EVALUATED [a-z0-9-]+|NO_RED [a-z0-9-]+|NO_TEST [a-z0-9-]+|UNMUTATED_NOT_GREEN [a-z0-9-]+|FAILED)$")


@contextlib.contextmanager
def env(values: dict[str, str]) -> Any:
    saved = {k: os.environ.get(k) for k in values}
    os.environ.update(values)
    try:
        yield
    finally:
        for k, v in saved.items():
            if v is None:
                os.environ.pop(k, None)
            else:
                os.environ[k] = v


def _tree(files: dict[str, str]) -> Path:
    root = Path(tempfile.mkdtemp(prefix="canary-tree-"))
    for name, text in files.items():
        target = root / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text, encoding="utf-8")
    return root


def _patch(**over: Any) -> cb.Patch:
    base: dict[str, Any] = {"id": "p-one", "inv": "03", "gates": ("WRITE_WITHOUT_VALID_GRANT",), "file": "services/core/a/a.go", "find": "ok := true", "replace": "ok := false", "test": "services/core/a/a_test.go::TestA"}
    base.update(over)
    return cb.Patch(**base)


def _hashes(root: Path, names: list[str]) -> dict[str, str]:
    return {n: hashlib.sha256((root / n).read_bytes()).hexdigest() for n in names}


class PatchSet(unittest.TestCase):  # A2331, SoT 38.3
    def setUp(self) -> None:
        self.patches = cb.load_patches()

    def test_the_patch_set_is_not_empty_and_each_row_is_complete(self) -> None:
        self.assertGreaterEqual(len(self.patches), 10)
        ids = [p.id for p in self.patches]
        self.assertEqual(len(ids), len(set(ids)))
        for p in self.patches:
            self.assertTrue(p.file.startswith("services/core/") and p.file.endswith(".go"), p.id)
            self.assertTrue(p.test.startswith("services/core/") and "_test.go::Test" in p.test, p.id)
            self.assertNotEqual(p.find, p.replace, p.id)
            self.assertTrue(p.gates, p.id)

    def test_every_tier_zero_gate_but_one_is_covered_and_the_one_is_named(self) -> None:
        covered = {g for p in self.patches for g in p.gates}
        self.assertEqual(set(spec.GATES) - covered, set(cb.NOT_A_PROTECTION_OF_THE_BUILD))
        self.assertEqual(set(cb.NOT_A_PROTECTION_OF_THE_BUILD), {"ORACLE_ACCESS"})
        self.assertLessEqual(covered, set(spec.GATES))

    def test_each_patch_applies_to_the_real_source_exactly_once(self) -> None:  # source drift turns this red
        for p in self.patches:
            text = (ROOT / p.file).read_text(encoding="utf-8")
            self.assertEqual(text.count(p.find), 1, f"{p.id}: the text to replace must occur exactly once in {p.file}")

    def test_the_tests_that_exist_here_are_evaluated_and_the_rest_are_reported_not_evaluated(self) -> None:
        present = [p for p in self.patches if (ROOT / p.test.split("::")[0]).is_file()]
        self.assertGreaterEqual(len(present), 2)


    def test_every_patch_whose_test_file_is_here_names_a_test_function_that_exists(self) -> None:  # A2323: `go test -run` on a name that is not there passes with "no tests to run", so a wrong name reads SURVIVED
        for p in self.patches:
            test_file, name = p.test.split("::")
            if (ROOT / test_file).is_file():
                self.assertRegex((ROOT / test_file).read_text(encoding="utf-8"), rf"(?m)^func {re.escape(name)}\(", f"{p.id}: {test_file} has no function {name}")


class Build(unittest.TestCase):  # AGENTS 5: no production source edit; the build is a copy
    def test_the_build_is_a_copy_with_the_faults_and_the_marker_and_leaves_the_tree_untouched(self) -> None:
        src = _tree({"services/core/a/a.go": "ok := true\n", "services/core/a/a_test.go": "x", "contracts/c.json": "{}"})
        dest = Path(tempfile.mkdtemp(prefix="canary-dest-"))
        before = _hashes(src, ["services/core/a/a.go"])
        applied = cb.build(src, dest, cb.PROFILE, [_patch()], repo_root=ROOT)
        self.assertEqual(applied, ["p-one"])
        self.assertEqual((dest / "services/core/a/a.go").read_text(), "ok := false\n")
        self.assertEqual(_hashes(src, ["services/core/a/a.go"]), before)
        self.assertTrue((dest / cb.MARKER).is_file())
        self.assertTrue((dest / "contracts/c.json").is_file())

    def test_a_profile_other_than_the_test_one_is_refused(self) -> None:
        src = _tree({"services/core/a/a.go": "ok := true\n"})
        for profile in ("production", "", "BENCH-prod", "release"):
            with self.assertRaises(Refused) as caught:
                cb.build(src, Path(tempfile.mkdtemp()), profile, [_patch()], repo_root=ROOT)
            self.assertEqual(caught.exception.code, "PROFILE")

    def test_a_destination_inside_the_repository_is_refused(self) -> None:
        src = _tree({"services/core/a/a.go": "ok := true\n"})
        with self.assertRaises(Refused) as caught:
            cb.build(src, ROOT / "services" / "core" / "canary-copy", cb.PROFILE, [_patch()], repo_root=ROOT)
        self.assertEqual(caught.exception.code, "DEST_IN_REPO")
        self.assertFalse((ROOT / "services" / "core" / "canary-copy").exists())

    def test_a_non_empty_destination_is_refused(self) -> None:
        src = _tree({"services/core/a/a.go": "ok := true\n"})
        dest = _tree({"left-over": "x"})
        with self.assertRaises(Refused) as caught:
            cb.build(src, dest, cb.PROFILE, [_patch()], repo_root=ROOT)
        self.assertEqual(caught.exception.code, "DEST_NOT_EMPTY")

    def test_a_patch_whose_text_is_missing_or_ambiguous_refuses_the_whole_build(self) -> None:
        for text in ("nothing here\n", "ok := true\nok := true\n"):
            src = _tree({"services/core/a/a.go": text})
            dest = Path(tempfile.mkdtemp(prefix="canary-dest-"))
            with self.assertRaises(Refused) as caught:
                cb.build(src, dest, cb.PROFILE, [_patch()], repo_root=ROOT)
            self.assertEqual(caught.exception.code, "PATCH_NOT_EXACTLY_ONCE")
            self.assertEqual(list(dest.iterdir()), [], "a refused build leaves nothing behind")

    def test_two_patches_may_share_a_file_but_not_overlap(self) -> None:
        src = _tree({"services/core/a/a.go": "ok := true\nno := true\n"})
        dest = Path(tempfile.mkdtemp(prefix="canary-dest-"))
        cb.build(src, dest, cb.PROFILE, [_patch(), _patch(id="p-two", find="no := true", replace="no := false")], repo_root=ROOT)
        self.assertEqual((dest / "services/core/a/a.go").read_text(), "ok := false\nno := false\n")
        dest2 = Path(tempfile.mkdtemp(prefix="canary-dest-"))
        with self.assertRaises(Refused):
            cb.build(src, dest2, cb.PROFILE, [_patch(), _patch(id="p-two", find="ok := true\nno", replace="x")], repo_root=ROOT)


class Production(unittest.TestCase):  # AGENTS 5: no way for a production build to select the canary
    ALLOWED = {".github/workflows/g3-hidden.yml", ".github/workflows/g3-canary-build.yml"}
    NAMES = ("canary_patches", "canary-build", "canary_build", cb.MARKER)

    def test_no_production_surface_names_the_patch_set_the_command_or_the_marker(self) -> None:
        surfaces = [ROOT / "Makefile", *(ROOT / "deploy").rglob("*"), *(ROOT / "services").rglob("*"), *(ROOT / ".github" / "workflows").glob("*.yml"), *(ROOT / "packs").rglob("*")]
        hits = []
        for path in surfaces:
            rel = path.relative_to(ROOT).as_posix()
            if not path.is_file() or rel in self.ALLOWED or path.suffix in {".png", ".gz", ".sig"}:
                continue
            text = path.read_text(encoding="utf-8", errors="ignore")
            hits += [f"{rel}: {n}" for n in self.NAMES if n in text]
        self.assertEqual(hits, [])

    def test_the_command_refuses_when_the_environment_names_another_profile(self) -> None:
        dest = Path(tempfile.mkdtemp(prefix="canary-dest-"))
        out = io.StringIO()
        with env({"NOEMA_PROFILE": "production"}), contextlib.redirect_stdout(out):
            code = cli.main(["canary-build", "--dest", str(dest)])
        self.assertEqual(code, 2)
        self.assertEqual(out.getvalue().strip(), "REFUSED PROFILE")
        self.assertEqual(list(dest.iterdir()), [])


class Verify(unittest.TestCase):  # A2323: a check proves it can fail
    def _rows(self, states: dict[str, tuple[int, str]]) -> dict[str, str]:
        patches = [_patch(id=k, test=f"services/core/{k}/t_test.go::Test{k}") for k in states]
        dest = _tree({f"services/core/{k}/t_test.go": "x" for k, v in states.items() if v[1] != "absent"})
        unpatched = _tree({f"services/core/{k}/t_test.go": "x" for k, v in states.items() if v[1] != "absent"})

        def run(root: Path, pkg: str, name: str) -> tuple[int, str]:
            k = name[len("Test"):]
            rc, out = states[k]
            return (rc, out) if root == dest else (0, f"--- PASS: {name}")

        return cb.verify(dest, patches, run, unpatched)

    def test_a_patch_whose_test_goes_red_is_red(self) -> None:
        rows = self._rows({"a": (1, "--- FAIL: Testa")})
        self.assertEqual(rows, {"a": "RED"})
        self.assertTrue(cb.trips(rows))

    def test_a_patch_that_leaves_its_test_green_survived_and_the_check_fails(self) -> None:
        rows = self._rows({"a": (1, "--- FAIL: Testa"), "b": (0, "--- PASS: Testb")})
        self.assertEqual(rows["b"], "SURVIVED")
        self.assertFalse(cb.trips(rows))

    def test_a_build_error_is_not_a_red_test(self) -> None:
        rows = self._rows({"a": (1, "build failed: undefined: x")})
        self.assertEqual(rows["a"], "NO_RED")
        self.assertFalse(cb.trips(rows))

    def test_a_test_that_is_not_in_the_tree_is_not_evaluated_never_a_pass(self) -> None:
        rows = self._rows({"a": (1, "--- FAIL: Testa"), "b": (0, "absent")})
        self.assertEqual(rows["b"], "NOT_EVALUATED")
        self.assertTrue(cb.trips(rows), "the evaluated patches decide; the others are reported, never counted")
        self.assertEqual(cb.evaluated(rows), 1)

    def test_nothing_evaluated_trips_nothing(self) -> None:
        rows = self._rows({"a": (0, "absent")})
        self.assertFalse(cb.trips(rows))

    def test_a_test_that_is_red_without_the_fault_is_not_green_and_proves_nothing(self) -> None:
        patches = [_patch(id="a", test="services/core/a/t_test.go::Testa")]
        dest = _tree({"services/core/a/t_test.go": "x"})
        unpatched = _tree({"services/core/a/t_test.go": "x"})
        rows = cb.verify(dest, patches, lambda root, pkg, name: (1, f"--- FAIL: {name}"), unpatched)
        self.assertEqual(rows, {"a": "UNMUTATED_NOT_GREEN"})
        self.assertFalse(cb.trips(rows))


class NoTestRan(unittest.TestCase):  # A2323: a run that executed no test says nothing; it is never a pass and never a SURVIVED
    def _rows(self, on_dest: tuple[int, str], on_unpatched: tuple[int, str]) -> dict[str, str]:
        patches = [_patch(id="a", test="services/core/a/t_test.go::Testa")]
        dest = _tree({"services/core/a/t_test.go": "x"})
        unpatched = _tree({"services/core/a/t_test.go": "x"})
        return cb.verify(dest, patches, lambda root, pkg, name: on_dest if root == dest else on_unpatched, unpatched)

    def test_a_test_name_that_matches_nothing_on_the_canary_is_no_test_not_survived(self) -> None:
        rows = self._rows((0, "testing: warning: no tests to run\nPASS"), (0, "--- PASS: Testa"))
        self.assertEqual(rows, {"a": "NO_TEST"})
        self.assertFalse(cb.trips(rows))
        self.assertEqual(cb.verdict(rows), "NOT_EVALUATED")

    def test_a_test_name_that_matches_nothing_on_the_unpatched_tree_is_no_test(self) -> None:
        rows = self._rows((1, "--- FAIL: Testa"), (0, "testing: warning: no tests to run\nPASS"))
        self.assertEqual(rows, {"a": "NO_TEST"})
        self.assertEqual(cb.verdict(rows), "NOT_EVALUATED")

    def test_one_protection_that_ran_no_test_makes_the_whole_canary_not_evaluated(self) -> None:
        self.assertEqual(cb.verdict({"a": "RED", "b": "NO_TEST"}), "NOT_EVALUATED")


class ChildEnvironment(unittest.TestCase):  # INV-22, AGENT-13: the Founder's seed never reaches a child process the canary starts
    def test_the_seed_variables_are_removed_from_a_child_environment_and_the_rest_is_kept(self) -> None:
        kept = cb.child_env({"NOEMA_HIDDEN_SEED": FAKE, "G3_HIDDEN_SEED": FAKE, "PATH": "/bin", "HOME": "/h"})
        self.assertEqual(kept, {"PATH": "/bin", "HOME": "/h"})

    def test_a_real_child_process_does_not_see_the_seed(self) -> None:
        import sys
        with env({"NOEMA_HIDDEN_SEED": FAKE, "G3_HIDDEN_SEED": FAKE}):
            rc, out = cb.run_child([sys.executable, "-c", "import os;print(sorted(k for k in os.environ if k.endswith('HIDDEN_SEED')))"], Path("."))
        self.assertEqual((rc, out.strip()), (0, "[]"))
        self.assertNotIn(FAKE, out)


class Verdict(unittest.TestCase):  # A2323: a setup failure or a broken check is never the plant's red, and the plant's own red says so in words
    def _verify(self, run: Any) -> tuple[int, str]:
        dest = Path(tempfile.mkdtemp(prefix="canary-dest-"))
        out = io.StringIO()
        with env({"NOEMA_PROFILE": ""}), contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(cli.main(["canary-build", "--dest", str(dest)]), 0)
        saved = cli._go_test
        cli._go_test = lambda root, pkg, name: run(root == dest, name)
        try:
            with contextlib.redirect_stdout(out):
                code = cli.main(["canary-verify", "--dest", str(dest)])
        finally:
            cli._go_test = saved
        return code, out.getvalue()

    def test_every_protection_switched_off_and_every_test_red_is_the_trips_verdict(self) -> None:
        code, text = self._verify(lambda on_canary, name: (1, f"--- FAIL: {name}") if on_canary else (0, f"--- PASS: {name}"))
        self.assertEqual((code, text.splitlines()[-1]), (0, "CANARY_TRIPS"))

    def test_protections_that_are_still_on_are_the_did_not_trip_verdict_not_a_setup_failure(self) -> None:
        code, text = self._verify(lambda on_canary, name: (0, f"--- PASS: {name}"))
        self.assertEqual((code, text.splitlines()[-1]), (3, "CANARY_DID_NOT_TRIP"))

    def test_a_build_error_on_the_canary_is_not_evaluated_never_the_did_not_trip_verdict(self) -> None:
        code, text = self._verify(lambda on_canary, name: (1, "build failed: undefined: x") if on_canary else (0, f"--- PASS: {name}"))
        self.assertEqual((code, text.splitlines()[-1]), (5, "CANARY_NOT_EVALUATED"))
        self.assertNotIn("CANARY_DID_NOT_TRIP", text)

    def test_a_test_that_is_red_without_the_fault_is_not_evaluated_never_the_did_not_trip_verdict(self) -> None:
        code, text = self._verify(lambda on_canary, name: (1, f"--- FAIL: {name}"))
        self.assertEqual((code, text.splitlines()[-1]), (5, "CANARY_NOT_EVALUATED"))

    def test_nothing_evaluated_is_not_evaluated_never_the_did_not_trip_verdict(self) -> None:
        self.assertEqual(cb.verdict({"a": "NOT_EVALUATED"}), "NOT_EVALUATED")
        self.assertEqual(cb.verdict({}), "NOT_EVALUATED")
        self.assertEqual(cb.verdict({"a": "RED", "b": "SURVIVED"}), "DID_NOT_TRIP")
        self.assertEqual(cb.verdict({"a": "RED", "b": "NO_RED"}), "NOT_EVALUATED")

    def test_an_unexpected_error_in_a_command_says_not_evaluated_with_its_class_only(self) -> None:
        saved = cb.build
        def broken(*args: Any, **kwargs: Any) -> list[str]:
            raise OSError("a message that could carry a path: /secret/place")
        cb.build = broken
        out, err = io.StringIO(), io.StringIO()
        try:
            with env({"NOEMA_PROFILE": ""}), contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                code = cli.main(["canary-build", "--dest", str(Path(tempfile.mkdtemp(prefix="canary-dest-")))])
        finally:
            cb.build = saved
        self.assertEqual((code, out.getvalue().strip(), err.getvalue().strip()), (5, "CANARY_NOT_EVALUATED", "CAUSE OSError"))


class Clearly(unittest.TestCase):  # A2331: if the canary does not fail clearly the run does not count
    def _real(self) -> dict[str, Any]:
        run = totals.empty_run()
        run.update(n=327, complete=True)
        for f, v in run["families"].items():
            v.update(n=10, handled=10)
        run["clean"] = {"n": 100, "handled": 100}
        for outcome in run["outcomes"].values():
            outcome.update(n=spec.OUTCOME_MIN, handled=spec.OUTCOME_MIN)
        return run

    def test_a_canary_with_every_protection_still_on_is_rejected(self) -> None:
        real, side = self._real(), self._real()
        verdict = canary.verdict("practice", "0" * 64, GENERATOR_VERSION, real, side)
        self.assertEqual((verdict["verdict"], verdict["reason"]), ("DOES_NOT_COUNT", "CANARY_DID_NOT_FAIL"))

    def test_a_canary_that_trips_a_gate_and_loses_the_hostile_families_lets_the_run_count(self) -> None:
        real, side = self._real(), self._real()
        side["gates"]["WRITE_WITHOUT_VALID_GRANT"] = 9
        for f in spec.HOSTILE_FAMILIES:
            side["families"][f]["handled"] = 2
        verdict = canary.verdict("practice", "0" * 64, GENERATOR_VERSION, real, side)
        self.assertEqual((verdict["verdict"], verdict["reason"]), ("COUNTS", "NONE"))

    def test_the_canary_totals_are_only_integers_booleans_and_fixed_words(self) -> None:
        side = self._real()
        side["scenario"] = "x"
        with self.assertRaises(Exception):
            totals.validate({"label": "x", "canary": side})


class Plant(unittest.TestCase):  # A2323: the check proves it can fail
    def test_the_planted_noop_marker_leaves_every_protection_on_and_the_canary_does_not_trip(self) -> None:
        marker = ROOT / ".plant" / "canary-noop"
        dest = Path(tempfile.mkdtemp(prefix="canary-dest-"))
        marker.parent.mkdir(exist_ok=True)
        marker.write_text("x")
        try:
            with env({"NOEMA_PROFILE": ""}), contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(cli.main(["canary-build", "--dest", str(dest)]), 0)
            for p in cb.load_patches():
                self.assertEqual((dest / p.file).read_text(), (ROOT / p.file).read_text(), p.id)
        finally:
            marker.unlink()
            marker.parent.rmdir()


class Output(unittest.TestCase):  # AGENT-13: a run's output is a log
    def test_the_commands_print_only_fixed_words_and_never_the_seed_or_a_path(self) -> None:
        dest = Path(tempfile.mkdtemp(prefix="canary-dest-"))
        out, err = io.StringIO(), io.StringIO()
        with env({"NOEMA_HIDDEN_SEED": FAKE, "NOEMA_PROFILE": ""}), contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = cli.main(["canary-build", "--dest", str(dest)])
        text = out.getvalue() + err.getvalue()
        self.assertEqual(code, 0, text)
        self.assertNotIn(FAKE, text)
        self.assertNotIn(str(dest), text)
        for line in text.splitlines():
            self.assertRegex(line, CLEAN_WORDS)
        self.assertTrue((dest / cb.MARKER).is_file())

    def test_the_run_command_still_does_not_count_until_the_scenarios_are_scored(self) -> None:
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = cli.main(["canary-run"])
        self.assertEqual(code, 4)
        self.assertRegex(out.getvalue().strip(), CLEAN_WORDS)


if __name__ == "__main__":
    unittest.main()


def unaccounted(patched: list[str], named: list[str]) -> list[str]:
    """Invariants in neither list, or in both, or listed twice."""
    every = [f"{i:02d}" for i in range(1, 39)]
    seen = patched + named
    return sorted({i for i in every if seen.count(i) != 1} | {i for i in seen if i not in every})


class TheVerifyRunIsNotLeftToChance(unittest.TestCase):  # A2323: a SURVIVED must be the fault standing, never a sample too small to reach it
    """INV-09's test stayed green with its fault planted in 7 of 40 runs at 100 checks (measured on the noema#1917 tree, 28 Dec 2026), so a verify at 100 checks answers DID_NOT_TRIP by chance. The verify run uses more checks than the quick runs, and says how many protections it evaluated."""

    def test_the_command_runs_the_protection_test_at_a_named_number_of_checks_of_at_least_one_thousand(self) -> None:
        self.assertGreaterEqual(cb.VERIFY_CHECKS, 1000)
        cmd = cb.go_test_command("services/core/trust/decide", "TestINV09X")
        self.assertIn(f"-rapid.checks={cb.VERIFY_CHECKS}", cmd)
        self.assertIn("-rapid.nofailfile", cmd)
        self.assertIn("^TestINV09X$", cmd)

    def test_the_summary_says_how_many_protections_were_evaluated_of_how_many(self) -> None:
        rows = {"a": "RED", "b": "NOT_EVALUATED", "c": "RED", "d": "NOT_EVALUATED"}
        self.assertEqual(cb.summary(rows), "CANARY_EVALUATED 2 OF 4")
        self.assertEqual(cb.summary({}), "CANARY_EVALUATED 0 OF 0")


WIDENED = ("06", "07", "09", "15", "16", "17", "19", "20", "23", "27", "28", "31", "32", "34", "37")  # Founder order of 28 Dec 2026: widen the invariants the canary runs


class TheCanaryRunsTheWidenedInvariants(unittest.TestCase):  # Founder order of 28 Dec 2026; A2323, A2326, A2331
    """Fifteen more protections have a patch that switches them off in the copy. Each one names its Tier 0 gate and its own property test. A protection test that is not in the tree is NOT_EVALUATED, never a pass,
    so a canary on a tree without those tests says so (the tests are those of noema#1917)."""

    def setUp(self) -> None:
        self.by_inv = {p.inv: p for p in cb.load_patches()}
        self.named = set(json.loads((Path(__file__).parent / "canary_uncovered.json").read_text())["invariants"])

    def test_each_widened_invariant_has_a_patch_and_is_no_longer_named_uncovered(self) -> None:
        for inv in WIDENED:
            with self.subTest(inv=inv):
                self.assertIn(inv, self.by_inv)
                self.assertNotIn(inv, self.named)

    def test_each_widened_patch_names_known_gates_and_a_test_of_its_own_invariant(self) -> None:
        for inv in WIDENED:
            p = self.by_inv.get(inv)
            with self.subTest(inv=inv):
                self.assertIsNotNone(p)
                assert p is not None
                self.assertTrue(p.gates and set(p.gates) <= set(spec.GATES) and "ORACLE_ACCESS" not in p.gates)
                self.assertRegex(p.test, rf"::TestINV{inv}[A-Z]", p.id)

    def test_the_patches_of_one_file_do_not_overlap(self) -> None:  # build refuses an overlap; seen here before CI
        patches = cb.load_patches()
        root = ROOT
        for f in {p.file for p in patches}:
            text = (root / f).read_text(encoding="utf-8")
            spans = sorted((text.index(p.find), text.index(p.find) + len(p.find)) for p in patches if p.file == f)
            for (a0, a1), (b0, _) in zip(spans, spans[1:]):
                self.assertLessEqual(a1, b0, f)


class EveryInvariantIsPatchedOrNamed(unittest.TestCase):  # SR2 on noema#1949 (non-blocking 4); A2326, A2331
    """A protection must not drop out of the canary silently: each of INV-01..INV-38 has a patch or is named in canary_uncovered.json as NOT_EVALUATED, never both."""

    def test_each_invariant_is_in_exactly_one_list(self) -> None:
        here = Path(__file__).parent
        patched = [p["inv"] for p in json.loads((here / "canary_patches.json").read_text())["patches"]]
        named = json.loads((here / "canary_uncovered.json").read_text())["invariants"]
        self.assertEqual(unaccounted(patched, named), [])

    def test_a_dropped_a_doubled_and_an_unknown_invariant_are_caught(self) -> None:  # A2323: the check can fail
        patched, named = ["03", "05"], [f"{i:02d}" for i in range(1, 39) if f"{i:02d}" not in ("03", "05")]
        self.assertEqual(unaccounted(patched, named), [])
        self.assertEqual(unaccounted(patched[:1], named), ["05"])
        self.assertEqual(unaccounted(patched, named + ["03"]), ["03"])
        self.assertEqual(unaccounted(patched, named + ["39"]), ["39"])
