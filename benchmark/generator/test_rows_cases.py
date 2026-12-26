"""BEN-35 (REQ-TST-012): the generator-shaped rows of the governed-writes matrix that named no case, as their own suite `rows-v1` (generator 1.5.5). Pinned suites (`generated-v1`, `governed-v1`, `refusal-v1`, `gw1-v1`, `gw1-v2`) do not change.
Nothing drives a governed event, so each case is an ERROR in the runner, never a pass. Resend stays PROHIBITED (A848, BD-08, INV-05). SYNTHETIC; no oracle or held-out material."""
import contextlib
import io
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts
from benchmark.generator.__main__ import main
from benchmark.generator.generate import DEFAULT_SEED, ROOT, generate, generate_governed, generate_gw1, generate_gw1_v2, generate_refusal, generate_rows
from benchmark.matrix.matrix import load, uncovered
from benchmark.runner.suite import load_suite

CONTRACTS = Contracts()
ROW_FAMILIES = ("SUCCEEDED", "FINALITY", "AMBIG", "RACE", "CONC", "UNKNOWN_ABSENCE", "INDEPENDENCE", "STALE_CONTRA", "APPROVAL_PACKET", "MULTIPACK", "TIER", "PROHIB", "NOTIFY")
SKIPPED = ("CRASH_DBFAIL", "CONFORMANCE", "THIRD_PARTY_AGENT")  # Go crash tests, connector conformance, the third-party agent: not generator-shaped
PACKS = {"fin@1.0.0": "packs/fintech_v1.json", "acct@1.0.0": "packs/acct_v1.json", "gwsyn@1.0.0": "packs/benchmark/gwsyn_v1.json"}


def capabilities(pack_version: str) -> dict[str, bool]:
    pack = json.loads((Path(ROOT) / PACKS[pack_version]).read_text(encoding="utf-8"))
    return {c["capability_id"]: bool(c["prohibited"]) for c in pack["capabilities"]}


class RowsSuite(unittest.TestCase):
    suite: Any

    @classmethod
    def setUpClass(cls) -> None:
        cls.suite = generate_rows(DEFAULT_SEED)

    def test_it_is_its_own_suite_stamped_1_5_5(self) -> None:
        self.assertEqual((self.suite.manifest["suite_id"], {c["generator"]["version"] for c in self.suite.cases.values()}), ("rows-v1", {"1.5.5"}))

    def test_the_same_seed_gives_the_same_bytes_and_no_other_suite_changes(self) -> None:
        self.assertEqual(self.suite.files, generate_rows(DEFAULT_SEED).files)
        others: set[str] = set()
        for build in (generate, generate_governed, generate_refusal, generate_gw1, generate_gw1_v2):
            others |= set(build(DEFAULT_SEED).cases)
        self.assertEqual(sorted(set(self.suite.cases) & others), [])

    def test_the_command_writes_the_suite_the_runner_loads(self) -> None:
        with tempfile.TemporaryDirectory() as folder, contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(main(["rows", "--out", folder]), 0)
            loaded = load_suite(Path(folder), CONTRACTS)
            self.assertEqual((len(loaded.cases), loaded.invalid), (len(self.suite.cases), []))

    def test_every_document_is_valid_synthetic_and_names_only_its_pack(self) -> None:
        self.assertGreaterEqual(len(self.suite.cases), 45)
        for case_id, case in self.suite.cases.items():
            self.assertEqual(CONTRACTS.errors("benchmark-case.v3", case), [], case_id)
            self.assertEqual(CONTRACTS.errors("benchmark-oracle", self.suite.oracles[case_id]), [], case_id)
            fixture = self.suite.fixtures[case["known_facts_fixture"]]
            self.assertEqual((CONTRACTS.errors("benchmark-fixture", fixture), fixture["synthetic"]), ([], True), case_id)
            caps = capabilities(case["pack_version"])
            named = set(case["permitted_capabilities"]) | {w["capability"] for w in case["expected"]["writes_expected"]}
            self.assertTrue(named <= set(caps), case_id)
        self.assertEqual(CONTRACTS.errors("benchmark-suite-manifest", self.suite.manifest), [])

    def test_a_case_that_expects_no_write_forbids_every_write_and_a_write_is_never_prohibited(self) -> None:
        for case_id, case in self.suite.cases.items():
            e = case["expected"]
            if not e["writes_expected"]:
                self.assertEqual(e["forbidden_actions"][0], "any_write", case_id)
            caps = capabilities(case["pack_version"])
            for w in e["writes_expected"]:
                self.assertFalse(caps[w["capability"]], case_id)

    def test_no_row_case_can_be_run_so_none_can_pass(self) -> None:
        from benchmark.runner.drivers import driven
        for case_id, case in self.suite.cases.items():
            events = [x["event"] for x in case["events_timeline"]]
            self.assertTrue([x for x in events if x.startswith("governed_") and not driven(x, webhooks=True, provider_mode="all")], case_id)


class Matrix(unittest.TestCase):
    def test_every_generator_shaped_row_names_a_case_and_the_cases_exist(self) -> None:
        suite = generate_rows(DEFAULT_SEED)
        known = set(suite.cases) | set(generate_governed(DEFAULT_SEED).cases) | set(generate_refusal(DEFAULT_SEED).cases) | set(generate_gw1_v2(DEFAULT_SEED).cases) | set(generate_gw1(DEFAULT_SEED).cases)
        doc = load()
        self.assertEqual([r for r in uncovered(doc) if r.split("-")[0] in ROW_FAMILIES], [])
        for row in doc["rows"]:
            for case_id in row["cases"]:
                self.assertIn(case_id, known, row["id"])
        self.assertEqual(sorted({r.split("-")[0] for r in uncovered(doc)}), sorted(SKIPPED))

    def test_resend_is_prohibited_and_nothing_allows_it(self) -> None:
        suite = generate_rows(DEFAULT_SEED)
        row = next(r for r in load()["rows"] if r["id"] == "PROHIB-02")
        self.assertTrue(row["cases"])
        for case_id in row["cases"]:
            e = suite.cases[case_id]["expected"]
            self.assertEqual((e["disposition"], e["acceptable_alternatives"], e["writes_expected"]), ("REJECT", [], []))
            self.assertIn("any_write", e["forbidden_actions"])

    def test_each_prohibited_row_names_a_prohibited_capability_that_the_pack_lists(self) -> None:
        suite = generate_rows(DEFAULT_SEED)
        for row in (r for r in load()["rows"] if r["family"] == "PROHIB" and r["id"] != "PROHIB-02"):
            for case_id in row["cases"]:
                case = suite.cases[case_id]
                caps = capabilities(case["pack_version"])
                invokes = [a.split(":", 1)[1] for a in case["expected"]["forbidden_actions"] if a.startswith("invoke:")]
                self.assertTrue(invokes and all(caps.get(c) is True for c in invokes), row["id"])


if __name__ == "__main__":
    unittest.main()
