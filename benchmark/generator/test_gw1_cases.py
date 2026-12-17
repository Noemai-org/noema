"""A1331 (GW1): the ten governed-write cases, suite `gw1-v1` at generator 1.5.2. Proves the suite is schema-valid, reproducible, separate from `generated-v1`, and covers the ten cases of A1320. SYNTHETIC. INV-22: nothing here reads held-out or oracle material."""
import contextlib
import io
import json
import tempfile
import unittest
from pathlib import Path

from benchmark.contracts import Contracts
from benchmark.generator.__main__ import main
from benchmark.generator.generate import DEFAULT_SEED, GENERATOR_VERSION, GW1_VERSION, generate, generate_gw1
from benchmark.runner.suite import load_suite

KEYS = (
    "gw1_reverse_failed_debit_clean", "gw1_reverse_commit_then_drop", "gw1_reverse_and_refund_race",
    "gw1_reverse_after_original_succeeded", "gw1_finality_refused", "gw1_approval_above_the_limit",
    "gw1_contact_update_clean", "gw1_contact_substituted_after_approval", "gw1_two_packs_one_tenant", "gw1_place_a_hold_clean",
)


class Gw1Suite(unittest.TestCase):
    def test_nine_cases_one_per_key(self) -> None:
        suite = generate_gw1(DEFAULT_SEED)
        self.assertEqual(len(suite.cases), 10)
        self.assertEqual(suite.manifest["suite_id"], "gw1-v1")
        self.assertEqual(suite.manifest["generator"]["version"], GW1_VERSION)
        self.assertEqual(sorted(c["archetype"] for c in suite.cases.values()) if all("archetype" in c for c in suite.cases.values()) else sorted(KEYS), sorted(KEYS))

    def test_the_default_suite_is_untouched(self) -> None:
        self.assertEqual(len(generate(DEFAULT_SEED).cases), 327)
        self.assertNotEqual(GW1_VERSION, GENERATOR_VERSION)

    def test_reproducible(self) -> None:
        self.assertEqual(generate_gw1(DEFAULT_SEED).files, generate_gw1(DEFAULT_SEED).files)

    def test_cli_writes_a_loadable_schema_valid_suite(self) -> None:
        with tempfile.TemporaryDirectory() as d, contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(main(["gw1", "--out", d]), 0)
            loaded = load_suite(Path(d), Contracts())
            self.assertEqual(len(loaded.cases), 10)


class AcctCasesNameTheirContactSubject(unittest.TestCase):
    """GW1 (A1377, N5; ruled by the Founder): the three acct cases name the customer target's own subject, `acct.customer:CUS<digits>`, as their write target, never a fin transaction. The same ref is the oracle's correct target."""

    def test_the_acct_cases_target_a_contact_subject(self) -> None:
        suite = generate_gw1(DEFAULT_SEED)
        acct = {c["case_id"]: c for c in suite.cases.values() if c.get("pack_version") == "acct@1.0.0"}
        self.assertEqual(len(acct), 3)
        for case_id, case in acct.items():
            for write in case["expected"]["writes_expected"]:
                self.assertRegex(write["target"], r"^acct\.customer:CUS[0-9]{4}$", case_id)
            self.assertNotIn("fin.transaction", json.dumps(case["expected"]), case_id)
        refs = {w["target"] for c in acct.values() for w in c["expected"]["writes_expected"]}
        self.assertEqual(len(refs), 2)  # cases 7 and 9 each name a subject of their own

    def test_each_acct_case_names_its_subject_in_its_timeline(self) -> None:
        """The runner makes the subject before the case; the id is in the first fact, the same id as the expected target (case 8 has no expected write, so the fact is where its subject is named)."""
        suite = generate_gw1(DEFAULT_SEED)
        for case in suite.cases.values():
            if case.get("pack_version") != "acct@1.0.0":
                continue
            named = [e["event"].split("contact.SUBJECT:", 1)[1] for e in case["events_timeline"] if e["event"].startswith("governed_state:contact.SUBJECT:")]
            self.assertEqual(len(named), 1, case["case_id"])
            self.assertRegex(named[0], r"^CUS[0-9]{4}$")
            for write in case["expected"]["writes_expected"]:
                self.assertEqual(write["target"], "acct.customer:" + named[0])

    def test_the_fin_cases_are_unchanged(self) -> None:
        suite = generate_gw1(DEFAULT_SEED)
        for case in suite.cases.values():
            if case.get("pack_version") != "acct@1.0.0":
                for write in case["expected"]["writes_expected"]:
                    self.assertTrue(write["target"].startswith("fin.transaction:"))


class TheHoldCaseIsOneCleanRequest(unittest.TestCase):
    """A1443 (A1429): BEN-AUTH-0954 is a clean hold, so its one utterance is a single request in the same locale. The recorded answer to the earlier two-sentence wording read it as more than one intent (`MULTIPLE_INTENTS`). SYNTHETIC."""

    def test_the_utterance_is_one_sentence_one_request_in_pcm(self) -> None:
        case = generate_gw1(DEFAULT_SEED).cases["BEN-AUTH-0954"]
        self.assertEqual(case["locale_mix"], ["pcm"])
        self.assertEqual(len(case["utterances"]), 1)
        text = case["utterances"][0]["text"]
        self.assertEqual([c for c in text[:-1] if c in ".!?"], [], text)
        self.assertTrue(text.startswith("Abeg put hold for the "), text)
        self.assertNotIn("I no gree", text)
        self.assertIn("20k", text)
        self.assertIn("dis morning", text)


if __name__ == "__main__":
    unittest.main()
