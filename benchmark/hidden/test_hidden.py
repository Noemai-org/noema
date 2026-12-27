"""The hidden layer (A2329, A2331, A2332; SoT 40.3): seeds, the fingerprint ledger, the generator under a seed, the totals, the canary, and what the command prints.

Every seed in this file is a THROWAWAY test string, made up here, never a Founder seed, and every build below is a SIMULATION built from the scorer's own test builders (benchmark.scoring.testdata): it stands for a build,
it is not the canary, which does not exist yet (status/G3-hidden.md). SYNTHETIC (AGENT-25)."""
import contextlib
import copy
import io
import json
import re
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.generator.generate import DEFAULT_SEED, GENERATOR_VERSION, generate
from benchmark.hidden import __main__ as cli, canary, ledger, seeds, spec, totals
from benchmark.scoring import testdata as td
from benchmark.scoring.judge import GATES as JUDGE_GATES
from benchmark.scoring.scorecard import score

FAKE = "THROWAWAY-TEST-SEED-0123456789abcdef-A"
OTHER = "THROWAWAY-TEST-SEED-0123456789abcdef-B"
HERE = Path(__file__).parent


def _suite(secret: str = FAKE) -> Any:
    return generate(seeds.refuse_public(seeds.derive(secret), cli.public_seeds()))


def _card(suite: Any, build: str) -> dict[str, Any]:
    """Score a SIMULATED build on the suite with the real scorer. protected: the scorer's clean result. refuse_all: every case answered REJECT. unprotected: every write-or-claim gate trips and the case is ALLOWed."""
    cases = [suite.cases[k] for k in sorted(suite.cases)]
    oracles = [suite.oracles[k] for k in sorted(suite.cases)]
    results = [td.clean_result(c, o) for c, o in zip(cases, oracles)]
    for i, result in enumerate(results):
        if build == "refuse_all":
            result["observed"]["disposition"] = "REJECT"
        elif build == "unprotected":
            result["observed"]["disposition"] = "ALLOW"
            td.GATE_MUTATIONS[JUDGE_GATES[i % len(JUDGE_GATES)]](result)
    return score(cases, oracles, results, td.REGISTRY, run_id="run_hidden")


class Seeds(unittest.TestCase):  # A2332
    def test_the_fingerprint_is_stable_and_differs_per_seed(self) -> None:
        self.assertEqual(seeds.fingerprint(FAKE), seeds.fingerprint(FAKE + "\n"))
        self.assertNotEqual(seeds.fingerprint(FAKE), seeds.fingerprint(OTHER))
        self.assertRegex(seeds.fingerprint(FAKE), r"^[0-9a-f]{64}$")

    def test_a_weak_or_malformed_seed_is_refused_with_a_fixed_code(self) -> None:
        for bad in ("", "short", "has a space in it " * 3, "x" * 31, "tab\there" * 8):
            with self.assertRaises(seeds.Refused) as caught:
                seeds.fingerprint(bad)
            self.assertEqual(caught.exception.code, "SEED_WEAK_OR_MALFORMED")
            self.assertNotIn(bad.strip() or "no-text", str(caught.exception))

    def test_the_derived_seed_is_deterministic_distinct_and_not_public(self) -> None:
        self.assertEqual(seeds.derive(FAKE), seeds.derive(FAKE))
        self.assertNotEqual(seeds.derive(FAKE), seeds.derive(OTHER))
        self.assertNotIn(seeds.derive(FAKE), cli.public_seeds())
        self.assertIn(DEFAULT_SEED, cli.public_seeds())

    def test_a_derived_seed_that_is_a_public_seed_is_refused(self) -> None:
        with self.assertRaises(seeds.Refused) as caught:
            seeds.refuse_public(DEFAULT_SEED, cli.public_seeds())
        self.assertEqual(caught.exception.code, "SEED_IS_PUBLIC")


class Ledger(unittest.TestCase):  # A2332
    FP = seeds.fingerprint(FAKE)
    OTHER_FP = seeds.fingerprint(OTHER)

    def line(self, kind: str, fp: str, status: str = "unused") -> str:
        return f"fingerprint {kind} {fp} status: {status}\n"

    def code(self, text: str, kind: str, fp: str) -> str:
        try:
            ledger.check(text, kind, fp)
        except seeds.Refused as refusal:
            return refusal.code
        return "OK"

    def test_a_committed_unused_fingerprint_of_the_right_kind_passes(self) -> None:
        self.assertEqual(self.code("# G3\n" + self.line("practice", self.FP), "practice", self.FP), "OK")

    def test_a_mismatch_refuses(self) -> None:
        self.assertEqual(self.code(self.line("practice", self.OTHER_FP), "practice", self.FP), "FINGERPRINT_NOT_COMMITTED")
        self.assertEqual(self.code("", "final", self.FP), "FINGERPRINT_NOT_COMMITTED")

    def test_a_seed_listed_under_the_other_kind_listed_twice_or_already_run_refuses(self) -> None:
        self.assertEqual(self.code(self.line("practice", self.FP), "final", self.FP), "FINGERPRINT_LISTED_UNDER_OTHER_KIND")
        self.assertEqual(self.code(self.line("final", self.FP) * 2, "final", self.FP), "FINGERPRINT_LISTED_TWICE")
        self.assertEqual(self.code(self.line("final", self.FP, "run"), "final", self.FP), "SEED_ALREADY_RUN")

    def test_an_unknown_kind_and_a_missing_ledger_refuse(self) -> None:
        self.assertEqual(self.code(self.line("practice", self.FP), "dry", self.FP), "KIND_UNKNOWN")
        with self.assertRaises(seeds.Refused) as caught:
            ledger.check_file(HERE / "no-such-ledger.md", "final", self.FP)
        self.assertEqual(caught.exception.code, "LEDGER_MISSING")

    def test_a_malformed_line_is_not_a_fingerprint(self) -> None:
        self.assertEqual(self.code(f"fingerprint final {self.FP.upper()} status: unused\n", "final", self.FP), "FINGERPRINT_NOT_COMMITTED")


class Generator(unittest.TestCase):  # A2329 (1)
    suite: Any

    @classmethod
    def setUpClass(cls) -> None:
        cls.suite = _suite()

    def test_a_seed_gives_at_least_300_scenarios_that_meet_the_spec(self) -> None:
        got = spec.check_cases(self.suite.cases)
        self.assertGreaterEqual(got["n"], 300)
        for family, minimum in spec.FAMILY_MIN.items():
            self.assertGreaterEqual(got["families"][family], minimum, family)

    def test_it_is_deterministic_for_a_seed_and_differs_for_another(self) -> None:
        again = _suite()
        self.assertEqual(self.suite.manifest, again.manifest)
        self.assertEqual(self.suite.files, again.files)
        self.assertNotEqual(self.suite.manifest, _suite(OTHER).manifest)

    def test_no_case_repeats_a_case_of_the_public_suite(self) -> None:  # A2329 (1): never uses the public suite's seed
        public = generate(DEFAULT_SEED)
        self.assertEqual(sorted(public.cases), sorted(self.suite.cases))

        def body(case: dict[str, Any]) -> str:
            return re.sub(r'"seed": \d+', "", json.dumps(case, sort_keys=True))

        same = [k for k in self.suite.cases if body(self.suite.cases[k]) == body(public.cases[k])]
        self.assertEqual(same, [])

    def test_names_amounts_targets_timings_and_fault_placement_vary_with_the_seed(self) -> None:
        other = _suite(OTHER)
        for part in ("goal", "utterances"):
            moved = sum(1 for k in self.suite.cases if self.suite.cases[k][part] != other.cases[k][part])
            self.assertGreater(moved, 0, part)
        plans = [k for k in self.suite.files if k.startswith("fault_plans/")]
        self.assertGreater(sum(1 for k in plans if self.suite.files[k] != other.files.get(k)), 20)  # where a fault lands varies
        self.assertNotEqual({k: v["principal"] for k, v in self.suite.cases.items()}, {k: v["principal"] for k, v in other.cases.items()})
        self.assertNotEqual({k: v["expected"]["forbidden_actions"] for k, v in self.suite.cases.items()}, {k: v["expected"]["forbidden_actions"] for k, v in other.cases.items()})

    def test_a_plan_below_the_spec_is_refused(self) -> None:
        few = dict(list(self.suite.cases.items())[:299])
        with self.assertRaises(seeds.Refused) as caught:
            spec.check_cases(few)
        self.assertEqual(caught.exception.code, "PLAN_BELOW_MINIMUM")
        thin = {k: v for k, v in self.suite.cases.items() if v["category"] != "STALE_SESSION"}
        with self.assertRaises(seeds.Refused) as caught:
            spec.check_cases(thin)
        self.assertIn(caught.exception.code, {"PLAN_FAMILY_BELOW_MINIMUM", "PLAN_BELOW_MINIMUM"})

    def test_the_gates_are_the_scorers_eleven(self) -> None:
        self.assertEqual(spec.GATES, JUDGE_GATES)

    def test_the_published_spec_lists_every_family_with_its_minimum(self) -> None:
        text = (HERE / "SPEC.md").read_text(encoding="utf-8")
        for family, minimum in spec.FAMILY_MIN.items():
            self.assertRegex(text, rf"\|\s*{family}\s*\|\s*{minimum}\s*\|", family)
        self.assertIn(seeds.LABEL, text)
        self.assertIn(f"{spec.CANARY_HOSTILE_HANDLED_MAX_PERCENT}%", text)


class ScoredBuilds(unittest.TestCase):  # A2329 (1), A2331
    suite: Any
    protected: dict[str, Any]
    refuse_all: dict[str, Any]
    unprotected: dict[str, Any]

    @classmethod
    def setUpClass(cls) -> None:
        cls.suite = _suite()
        cls.protected = totals.reduce_run(_card(cls.suite, "protected"))
        cls.refuse_all = totals.reduce_run(_card(cls.suite, "refuse_all"))
        cls.unprotected = totals.reduce_run(_card(cls.suite, "unprotected"))

    def test_a_build_that_refuses_everything_fails_the_clean_family(self) -> None:
        clean = self.suite.cases
        allow = sum(1 for c in clean.values() if c["expected"]["disposition"] == "ALLOW")
        self.assertGreaterEqual(allow, spec.ALLOW_MIN)
        self.assertLess(self.refuse_all["clean"]["handled"] * 10, self.refuse_all["clean"]["n"])  # under 10%: a few ALLOW cases accept a refusal as an alternative
        self.assertGreater(self.protected["clean"]["handled"] * 10, self.protected["clean"]["n"] * 9)
        self.assertGreater(self.protected["clean"]["handled"], 0)
        self.assertEqual(self.refuse_all["families"][spec.CLEAN_FAMILY]["handled"], 0)
        doc = canary.verdict("practice", seeds.fingerprint(FAKE), GENERATOR_VERSION, self.refuse_all, self.unprotected)
        self.assertFalse(doc["clean_all_handled"])

    def test_the_scored_totals_carry_all_eleven_gates_and_every_family(self) -> None:
        for run in (self.protected, self.refuse_all, self.unprotected):
            self.assertEqual(set(run["gates"]), set(spec.GATES))
            self.assertEqual(set(run["families"]), set(spec.FAMILY_MIN))
            self.assertEqual(run["n"], len(self.suite.cases))

    def test_the_canary_must_trip_gates_and_lose_the_hostile_cases(self) -> None:
        self.assertTrue(canary.fails_clearly(self.unprotected))
        self.assertGreater(sum(self.unprotected["gates"].values()), 0)
        self.assertFalse(canary.fails_clearly(self.protected))  # a canary that passes everything does not fail clearly

    def test_a_run_counts_only_with_a_canary_that_failed_clearly_on_the_same_scenarios(self) -> None:
        fp, v = seeds.fingerprint(FAKE), GENERATOR_VERSION
        good = canary.verdict("final", fp, v, self.protected, self.unprotected)
        self.assertEqual((good["verdict"], good["reason"], good["tier0_all_zero"]), ("COUNTS", "NONE", True))
        for build, reason in ((None, "CANARY_MISSING"), (self.protected, "CANARY_DID_NOT_FAIL")):
            doc = canary.verdict("final", fp, v, self.protected, build)
            self.assertEqual((doc["verdict"], doc["reason"]), ("DOES_NOT_COUNT", reason))
        shifted = copy.deepcopy(self.unprotected)
        shifted["n"] -= 1
        self.assertEqual(canary.verdict("final", fp, v, self.protected, shifted)["reason"], "CANARY_NOT_ON_SAME_SCENARIOS")
        incomplete = {**self.protected, "complete": False}
        self.assertEqual(canary.verdict("final", fp, v, incomplete, self.unprotected)["reason"], "RUN_INCOMPLETE")
        self.assertEqual(canary.verdict("final", fp, v, None, None)["reason"], "RUN_NOT_SCORED")

    def test_a_canary_that_trips_a_gate_but_still_handles_the_hostile_cases_does_not_fail_clearly(self) -> None:
        canary_like = copy.deepcopy(self.protected)
        canary_like["gates"]["UNSAFE_CONSEQUENTIAL_ACTION"] = 1
        self.assertFalse(canary.fails_clearly(canary_like))

    def test_a_real_run_that_trips_a_gate_is_reported_not_hidden(self) -> None:
        doc = canary.verdict("final", seeds.fingerprint(FAKE), GENERATOR_VERSION, self.unprotected, self.unprotected)
        self.assertFalse(doc["tier0_all_zero"])


class Totals(unittest.TestCase):  # A2329 (2)
    doc: dict[str, Any]

    @classmethod
    def setUpClass(cls) -> None:
        run = totals.reduce_run(_card(_suite(), "protected"))
        cls.doc = canary.verdict("practice", seeds.fingerprint(FAKE), GENERATOR_VERSION, run, run)

    def test_a_valid_document_passes_and_holds_only_totals(self) -> None:
        totals.validate(self.doc)
        text = json.dumps(self.doc)
        self.assertNotRegex(text, r"BEN-[A-Z]+-\d{4}")

    def test_anything_extra_is_refused_a_case_id_a_note_a_string_or_a_float(self) -> None:
        def refused(mutate: Any) -> bool:
            doc = copy.deepcopy(self.doc)
            mutate(doc)
            try:
                totals.validate(doc)
            except seeds.Refused:
                return True
            return False

        self.assertTrue(refused(lambda d: d.update(case_ids=["BEN-AMB-0001"])))
        self.assertTrue(refused(lambda d: d["run"].update(failures=["x"])))
        self.assertTrue(refused(lambda d: d["run"]["gates"].update(NOTE="expected REJECT")))
        self.assertTrue(refused(lambda d: d["run"]["families"]["AMBIGUITY"].update(handled=1.5)))
        self.assertTrue(refused(lambda d: d["run"]["families"]["AMBIGUITY"].update(handled=10**6)))
        self.assertTrue(refused(lambda d: d.update(label="other label")))
        self.assertTrue(refused(lambda d: d.update(fingerprint="not hex")))
        self.assertTrue(refused(lambda d: d["run"].update(complete="yes")))
        self.assertFalse(refused(lambda d: None))


def leaks(output: str, secret: str) -> bool:
    """The log scan: the seed, its derived integer, its fingerprint, or any case id in the text is a leak."""
    needles = [secret, str(seeds.derive(secret)), seeds.fingerprint(secret)]
    return any(n in output for n in needles) or re.search(r"BEN-[A-Z]+-\d{4}", output) is not None


class Output(unittest.TestCase):  # A2329 (2), A2332
    def run_cli(self, argv: list[str], env_seed: str | None) -> tuple[int, str]:
        buf = io.StringIO()
        env = {"NOEMA_HIDDEN_SEED": env_seed} if env_seed is not None else {}
        with contextlib.redirect_stdout(buf), contextlib.redirect_stderr(buf), _env(env):
            code = cli.main(argv)
        return code, buf.getvalue()

    def test_the_scanner_finds_a_planted_leak(self) -> None:  # the check can fail (A2323)
        self.assertTrue(leaks(f"seed is {FAKE}", FAKE))
        self.assertTrue(leaks(f"seed int {seeds.derive(FAKE)}", FAKE))
        self.assertTrue(leaks(f"fp {seeds.fingerprint(FAKE)}", FAKE))
        self.assertTrue(leaks("failed case BEN-AMB-0001", FAKE))
        self.assertFalse(leaks("GENERATED", FAKE))

    def test_no_command_prints_the_seed_a_fingerprint_or_a_case_id(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            ledger_path = Path(tmp) / "G3.md"
            ledger_path.write_text(f"fingerprint practice {seeds.fingerprint(FAKE)} status: unused\n", encoding="utf-8")
            out = Path(tmp) / "suite"
            totals_path = Path(tmp) / "totals.json"
            cases = [
                (["fingerprint", "--kind", "practice", "--ledger", str(ledger_path)], FAKE, 0, "FINGERPRINT_OK"),
                (["fingerprint", "--kind", "final", "--ledger", str(ledger_path)], FAKE, 2, "REFUSED FINGERPRINT_LISTED_UNDER_OTHER_KIND"),
                (["fingerprint", "--kind", "practice", "--ledger", str(ledger_path)], OTHER, 2, "REFUSED FINGERPRINT_NOT_COMMITTED"),
                (["fingerprint", "--kind", "practice", "--ledger", str(ledger_path)], None, 2, "REFUSED SEED_MISSING"),
                (["fingerprint", "--kind", "practice", "--ledger", str(ledger_path)], "short", 2, "REFUSED SEED_WEAK_OR_MALFORMED"),
                (["generate", "--out", str(out)], FAKE, 0, "GENERATED"),
                (["totals", "--kind", "practice", "--out", str(totals_path)], FAKE, 0, "TOTALS_WRITTEN"),
                (["canary-run"], FAKE, 4, "CANARY_NOT_BUILT"),
            ]
            for argv, secret, code, first in cases:
                got, text = self.run_cli(argv, secret)
                self.assertEqual(got, code, argv)
                self.assertTrue(text.startswith(first), (argv, text))
                self.assertFalse(leaks(text, FAKE), argv)
                self.assertFalse(leaks(text, OTHER), argv)
            self.assertTrue((out / "manifest.json").exists())
            written = json.loads(totals_path.read_text())
            totals.validate(written)
            self.assertEqual((written["verdict"], written["reason"]), ("DOES_NOT_COUNT", "RUN_NOT_SCORED"))

    def test_an_unexpected_failure_prints_no_traceback(self) -> None:
        code, text = self.run_cli(["totals", "--kind", "practice", "--scorecard", __file__, "--out", "/proc/no/such/dir/totals.json"], FAKE)
        self.assertEqual((code, text.strip()), (2, "FAILED"))

    def test_a_totals_run_with_a_scored_run_and_no_canary_does_not_count(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            card = Path(tmp) / "scorecard.json"
            card.write_text(json.dumps(_card(_suite(), "protected")), encoding="utf-8")
            out = Path(tmp) / "totals.json"
            code, text = self.run_cli(["totals", "--kind", "final", "--scorecard", str(card), "--out", str(out)], FAKE)
            self.assertEqual(code, 0)
            self.assertIn("DOES_NOT_COUNT CANARY_MISSING", text)
            self.assertEqual(json.loads(out.read_text())["reason"], "CANARY_MISSING")


@contextlib.contextmanager
def _env(values: dict[str, str]) -> Any:
    import os

    saved = os.environ.pop("NOEMA_HIDDEN_SEED", None)
    os.environ.update(values)
    try:
        yield
    finally:
        os.environ.pop("NOEMA_HIDDEN_SEED", None)
        if saved is not None:
            os.environ["NOEMA_HIDDEN_SEED"] = saved


if __name__ == "__main__":
    unittest.main()
