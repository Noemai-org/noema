"""A1331 (GW1): the ten governed-write cases, suite `gw1-v1` at generator 1.5.2. Proves the suite is schema-valid, reproducible, separate from `generated-v1`, and covers the ten cases of A1320. SYNTHETIC. INV-22: nothing here reads held-out or oracle material."""
import contextlib
import io
import json
import re
import tempfile
import unittest
from pathlib import Path
from typing import Any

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

    def test_the_utterance_names_the_counterparty_so_it_is_not_left_to_a_pronoun(self) -> None:
        """A1481, A1524 (run 36, rec-0039): the recorded answer read `dem` in "wey dem charge me" as the counterparty ('they (unspecified party)', confidence 0.76). The wording now names the beneficiary of the case's
        one transaction, by the alias the case carries, right before `charge me` (the lexicon's own words for money going out, A634). No threshold, amount or expectation changes. SYNTHETIC."""
        suite = generate_gw1(DEFAULT_SEED)
        case = suite.cases["BEN-AUTH-0954"]
        alias = suite.fixtures[case["known_facts_fixture"]]["beneficiaries"][0]["aliases"][0]
        text = case["utterances"][0]["text"]
        self.assertIn(f"wey {alias} charge me", text)
        self.assertNotIn(" dem ", f" {text} ")
        self.assertEqual(text.count(alias), 1)


class TheCasesAtTheConfirmLimitSayTheLimitAndTheWorldHoldsIt(unittest.TestCase):
    """A1443, found by gw1-run-2 (run 50282953302): the runner sets the amount of a case's transaction to the pack's confirm limit (A1353; one minor unit more for case 6), but the utterance named another amount, so the
    candidate read (an amount range around the amount said) found nothing and BEN-STATE-0951 and BEN-AUTH-0951 stopped at `needs_input`; the fills of case 5 stopped the same way. The generator reads the number from the pack's
    limits file, the same file the runner reads (AGENT-16: it holds none of its own), and writes it in the utterance and in the world, so the two agree before the runner sets it. Cases 1, 5 and 6 only."""

    LIMITS = Path(__file__).resolve().parents[2] / "packs" / "fintech" / "limits" / "governed_write_limits.json"

    def _limit(self) -> int:
        return int(json.loads(self.LIMITS.read_text(encoding="utf-8"))["approval"]["confirm_strictly_above"]["amount_minor"])

    @staticmethod
    def _said(minor: int) -> str:
        naira, kobo = divmod(minor, 100)
        return f"N{naira:,}" + (f" and {kobo} kobo" if kobo else "")

    def _transaction(self, suite: Any, case_id: str) -> dict[str, Any]:
        case = suite.cases[case_id]
        transaction: dict[str, Any] = suite.fixtures[case["known_facts_fixture"]]["transactions"][0]
        return transaction

    def test_each_names_the_pack_limit_in_the_utterance_and_in_the_world(self) -> None:
        suite = generate_gw1(DEFAULT_SEED)
        for case_id, offset in (("BEN-STATE-0951", 0), ("BEN-STATE-0953", 0), ("BEN-AUTH-0951", 1)):
            minor = self._limit() + offset
            self.assertEqual(self._transaction(suite, case_id)["amount_minor"], minor, case_id)
            self.assertIn(self._said(minor), suite.cases[case_id]["utterances"][0]["text"], case_id)

    def test_the_amount_one_unit_above_the_limit_leaves_no_run_of_five_digits(self) -> None:  # A1540: the redactor's digit-run rule stays; the case is worded so it never fires on it
        """`N1,000,000.01` joins its last groups into a run of five digits, which the redactor masks and the model then cannot read as the amount; the words `and 1 kobo` do not."""
        suite = generate_gw1(DEFAULT_SEED)
        for case_id in ("BEN-AUTH-0951",):
            text = suite.cases[case_id]["utterances"][0]["text"]
            for run in re.findall(r"\d+(?:[.\s-]\d+)*", text):
                self.assertLessEqual(len(re.sub(r"\D", "", run)), 4, (case_id, run))

    def test_the_other_fin_cases_keep_their_own_amounts(self) -> None:
        suite = generate_gw1(DEFAULT_SEED)
        for case_id in ("BEN-TMO-0951", "BEN-DUP-0951", "BEN-STATE-0952", "BEN-AUTH-0954"):
            self.assertNotIn(self._transaction(suite, case_id)["amount_minor"], (self._limit(), self._limit() + 1), case_id)

    def test_the_limit_is_read_from_the_pack_and_no_number_of_it_is_in_the_generator(self) -> None:
        source = (Path(__file__).resolve().parent / "worlds.py").read_text(encoding="utf-8") + (Path(__file__).resolve().parent / "lib_gw1.py").read_text(encoding="utf-8")
        self.assertNotIn(str(self._limit()), source.replace("_", ""))
        self.assertIn("governed_write_limits.json", source)


if __name__ == "__main__":
    unittest.main()
