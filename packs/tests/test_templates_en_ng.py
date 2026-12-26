"""EXP-01 slice 2 (rulings A8, A18; REQ-EXP-002, INV-13, AGENT-17): the en-NG fallback templates of the fintech pack, as pack data.

Run: python -m unittest discover -s packs/tests

Every outcome x classification the pack can produce has an en-NG template; a template is static text that states no figure, time or name (those come only from the
facts, REQ-EXP-001); a template for an uncertain classification says so and claims nothing done; no forbidden claim appears (PERD 31.2). Other locales are EXP-04's.
"""
import json
import re
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
sys.path.insert(0, str(ROOT / "tools" / "packcheck"))
import checks  # noqa: E402

PACK = json.loads((ROOT / "packs" / "fintech_v1.json").read_text())
FILE = ROOT / "packs" / "fintech" / "templates" / "en-NG.json"
FORBIDDEN_FILE = ROOT / "packs" / "fintech" / "templates" / "en-NG.forbidden.json"
FORBIDDEN = json.loads(FORBIDDEN_FILE.read_text())  # pack data (Architect decision A3); one source for this test and for the Go validator
SLOT = re.compile(r"\{fact:([a-z][a-z0-9_]*(?:\.[a-z][a-z0-9_]*)*)\}")
# The slot inventory of noema#586 as approved (ruling A155): the fact kinds each outcome's templates hold, in the order the sentence holds them. The kinds the inventory marked [REC]
# (case.team, case.clock) are not in the pack yet, and there is no recipient kind (A711, A676).
GROUP_SLOTS = {
    "fin.outcome.exception.status_explained": ["payment.amount", "account", "payment.time"],
    "fin.outcome.exception.case_opened": ["case.ref"],
    "fin.outcome.exception.case_routed": ["case.ref"],
    "fin.outcome.exception.complaint_logged": ["case.ref"],
    "fin.outcome.exception.evidence_recorded": ["case.ref"],
    # A1649 (Founder pack-edit approval at the PR, A155): the three governed-write outcomes are explained by the Outcome verdict and state the amount and the account, each from a KNOWN fact.
    "fin.outcome.debit.reversed_once": ["payment.amount", "account"],
    "fin.outcome.charge.refunded_once": ["payment.amount", "account"],
    "fin.outcome.hold.present_once": ["payment.amount", "account"],
}
VERDICT_OUTCOMES = {"fin.outcome.debit.reversed_once", "fin.outcome.charge.refunded_once", "fin.outcome.hold.present_once"}
APPROVED_KINDS = {"payment.amount", "account", "payment.time", "case.ref"}
SAMPLE = {"payment.amount": "NGN 5,000", "account": "ending 0001", "payment.time": "10:42 on 12 Nov", "case.ref": "CASE-AB12"}  # SYNTHETIC masked values
UNCERTAIN = {"CONTRADICTORY_STATE", "POSSIBLE_DUPLICATE", "EXECUTION_OUTCOME_UNKNOWN", "SETTLEMENT_PENDING", "INSUFFICIENT_EVIDENCE", "EVENT_ORDER_UNCERTAIN"}
UNCERTAINTY_MARKERS = ("not yet confirmed", "cannot confirm", "not been confirmed", "could not confirm", "cannot yet confirm")


def texts() -> dict[str, str]:
    return json.loads(FILE.read_text())


def templates() -> dict[str, str]:
    """The fallback summaries: keyed <outcome_id>/<classification>. A key with no slash is a question (A757), not a summary: `questions()` holds those. The parts of an answer (A1957) and the
    plain declines (UND-07) have their own readers below, because neither holds a fact."""
    return {k: v for k, v in texts().items() if k.count("/") == 1 and k not in declines()}


def parts() -> dict[str, str]:
    """The parts of the structured answer: keyed <outcome_id>/<classification>/<part> (A1957)."""
    return {k: v for k, v in texts().items() if k.count("/") == 2}


def declines() -> dict[str, str]:
    """The sentences for a refusal the core says without a fact: outside the scope, a prohibited capability, and a confirmation that no longer matches, one for each class (UND-07, A1967)."""
    return {k: v for k, v in texts().items() if re.fullmatch(r"[^/]+/REJECT_(OUT_OF_SCOPE|PROHIBITED_CAPABILITY|NOT_FOUND_OR_NOT_AUTHORIZED|CONFIRMATION_BINDING_MISMATCH_[A-Z_]+)", k)}


def questions() -> dict[str, str]:
    return {k: v for k, v in texts().items() if "/" not in k}


class EnNgTemplates(unittest.TestCase):
    def test_every_outcome_and_classification_has_a_template_and_no_other_key_exists(self) -> None:
        want = set(checks.required_template_keys(PACK, ROOT / "packs"))
        self.assertTrue(want)
        verdicts = {f"{o['outcome_id']}/{v}" for o in PACK["outcome_definitions"] for v in o["terminal_states"]} & set(templates())  # A1649: a verdict variant of an outcome the pack explains by verdict
        self.assertEqual({k for k in verdicts if k.split("/")[0].split(".")[2] in ("debit", "charge", "hold")}, verdicts, "only the three governed-write outcomes are explained by verdict")
        self.assertEqual({f"{o}/{v}" for o in ("fin.outcome.debit.reversed_once", "fin.outcome.charge.refunded_once", "fin.outcome.hold.present_once") for v in ("ACHIEVED", "NOT_ACHIEVED")}, verdicts)
        rejects = {k for k in templates() if "/REJECT_" in k}  # A1650: an explainable REJECT reason of the no-write outcome
        self.assertEqual({f"fin.outcome.exception.status_explained/REJECT_{r}" for r in ("ALREADY_CORRECTED", "OPEN_CASE_EXISTS")}, rejects)
        advised = {f"{o['outcome_id']}/{c}" for o in PACK["outcome_definitions"] for c in UNCERTAIN}  # A1974: every state of the unclear list has a sentence, produced by a rule or not yet
        self.assertEqual(want | advised | verdicts | rejects, set(templates()))
        # A757: the only other keys are the questions the pack names: a slot's own, the question that offers the choices, and one for each attribute that tells them apart. No more and no fewer.
        choices = [n["disambiguation"] for n in PACK["intent_nodes"] if n.get("disambiguation")]
        chosen = {d["options_key"] for d in choices} | {a["question_key"] for d in choices for a in d["attribute_order"]}
        self.assertEqual({k for _, _, k in checks.slot_question_keys(PACK)} | chosen, set(questions()))

    def test_packcheck_reports_no_en_ng_problem_in_the_real_pack(self) -> None:
        problems = [m for _, m in checks.check_templates(PACK, ROOT / "packs") if m.startswith("en-NG:")]
        self.assertEqual([], problems)

    def test_a_missing_locale_fails_closed_in_packcheck(self) -> None:
        problems = [m for _, m in checks.check_templates(PACK, ROOT / "packs") if m.startswith("xx-XX:")]
        self.assertEqual([], problems)  # xx-XX is not declared; only declared locales are required
        declared = checks.template_locales(PACK)
        self.assertIn("en-NG", declared)
        tampered = {**PACK, "understanding": {**PACK["understanding"], "locales": [*PACK["understanding"]["locales"], {"code": "xx-XX"}]}}
        missing = [m for _, m in checks.check_templates(tampered, ROOT / "packs") if m.startswith("xx-XX:")]
        self.assertTrue(missing and "missing" in missing[0])

    def test_a_template_states_no_figure_time_or_name_outside_its_fact_slots(self) -> None:
        # Ruling A155 (the slot inventory, noema#586): the only braces are well-formed {fact:<kind>} slots of an approved kind; every figure, time, name and reference comes from a fact.
        for key, text in templates().items():
            outside = SLOT.sub("", text)
            self.assertFalse(re.search(r"\d", outside), f"{key}: a digit in a fixed template invents a figure or time")
            self.assertNotRegex(outside, r"[{}]", f"{key}: a brace that is not a well-formed {{fact:<kind>}} slot")

    def test_each_template_holds_exactly_the_slots_of_its_outcome_once_and_in_order(self) -> None:
        for key, text in templates().items():
            outcome = key.split("/")[0]
            self.assertIn(outcome, GROUP_SLOTS, f"{key}: an outcome the slot inventory does not cover")
            by_verdict = key.split("/")[1] in ("ACHIEVED", "NOT_ACHIEVED") or outcome not in VERDICT_OUTCOMES  # the classification keys of a verdict-explained outcome are never chosen (A1649) and hold no slot
            self.assertEqual(GROUP_SLOTS[outcome] if by_verdict else [], SLOT.findall(text), f"{key}: the slots of its outcome, once each, in the inventory's order")

    def test_every_slot_kind_is_one_the_inventory_approves(self) -> None:
        for key, text in templates().items():
            for kind in SLOT.findall(text):
                self.assertIn(kind, APPROVED_KINDS, f"{key}: {kind} is not an approved fact kind")

    def test_a_template_filled_with_masked_facts_passes_the_forbidden_list_and_the_digit_guard(self) -> None:
        for key, text in texts().items():
            filled = SLOT.sub(lambda m: SAMPLE[m.group(1)], text)
            self.assertNotIn("{", filled, key)
            self.assertIsNone(re.search(r"\d{5,}", filled), f"{key}: a digit run over four in the filled text")
            self.assertLessEqual(len(filled), 400, key)
            for pattern in FORBIDDEN:
                self.assertIsNone(re.search(pattern, filled, re.IGNORECASE), f"{key}: the filled text matches the forbidden claim {pattern}")

    def test_no_forbidden_claim_appears_in_any_template(self) -> None:
        for key, text in texts().items():
            for pattern in FORBIDDEN:
                self.assertIsNone(re.search(pattern, text, re.IGNORECASE), f"{key}: matches the forbidden claim {pattern}")

    def test_an_uncertain_classification_says_it_is_uncertain_and_claims_no_success(self) -> None:
        for key, text in templates().items():
            cls = key.split("/")[1]
            lowered = text.lower()
            if cls in UNCERTAIN:
                self.assertTrue(any(m in lowered for m in UNCERTAINTY_MARKERS), f"{key}: an uncertain state must say it is not confirmed")
                self.assertNotRegex(lowered, r"\b(successful|succeeded|completed|reversed|refunded)\b", f"{key}: an uncertain state must not claim an outcome")

    def test_a_part_or_a_decline_holds_no_fact_and_an_unclear_state_claims_no_success(self) -> None:  # A1957, A1967, A1974, UND-07
        self.assertTrue(parts() and declines())
        for key, text in {**parts(), **declines()}.items():
            claimed = key.endswith("/advice_do_not") or "MISMATCH_" in key and key.count("/") == 1  # kept as a claim, so it names its fact (A1641); the test below holds it to that
            self.assertNotRegex(SLOT.sub("", text) if claimed else text, r"[{}\d]", f"{key}: a part or a decline states no other fact, figure or time")
        for key, text in parts().items():
            if key.split("/")[1] in UNCERTAIN:
                self.assertNotRegex(text.lower(), r"\b(successful|succeeded|completed|reversed|refunded)\b", f"{key}: an uncertain state must not claim an outcome")

    def test_every_unclear_state_tells_the_person_not_to_send_again(self) -> None:  # A1974, A1957: the pack's DO_NOT_RESEND advice has its sentence in every outcome
        missing = [f"{o['outcome_id']}/{c}/advice_do_not" for o in PACK["outcome_definitions"] for c in sorted(UNCERTAIN & set(PACK["explanation_advice"])) if f"{o['outcome_id']}/{c}/advice_do_not" not in parts()]
        self.assertEqual([], missing)

    def test_every_state_of_the_answer_says_what_happens_next(self) -> None:  # A1957: customer-answer.v1 asks for it, so without it no structured answer is stored
        prefix = "fin.outcome.exception.status_explained/"
        states = {k.removeprefix(prefix) for k in templates() if k.startswith(prefix) and "REJECT_" not in k}
        late = {f"REJECT_CONFIRMATION_BINDING_MISMATCH_{c}" for c in states}  # A1967: a confirmation that came too late is answered with the same parts
        self.assertEqual({f"{prefix}{c}/next_what" for c in states | late}, {k for k in parts() if k.endswith("/next_what")})
        unclear = {k for k in parts() if k.startswith(prefix) and k.endswith("/advice_do_not") and "REJECT_" not in k}
        refused = {k for k in parts() if k.startswith(f"{prefix}REJECT_") and k.endswith("/advice_do_not")}
        self.assertEqual({k.replace(prefix, f"{prefix}REJECT_CONFIRMATION_BINDING_MISMATCH_") for k in unclear}, refused)

    def test_a_confirmation_that_no_longer_matches_has_a_sentence_for_every_class(self) -> None:  # A1967: the plain reason and the new state
        prefix = "fin.outcome.exception.status_explained/"
        classes = {k.removeprefix(prefix) for k in templates() if k.startswith(prefix) and "REJECT_" not in k}
        self.assertEqual({f"{prefix}REJECT_CONFIRMATION_BINDING_MISMATCH_{c}" for c in classes}, {k for k in declines() if "MISMATCH_" in k})

    def test_a_sentence_kept_as_a_claim_names_a_fact_it_states(self) -> None:
        """A1641, REQ-RES-003, INV-13: the answer and its advice are claims in the Record, and a claim that names no KNOWN fact is a FALSE_CERTAINTY finding. A refusal made before anything is read has no fact to name (OD-P-312)."""
        read = {k: v for k, v in {**declines(), **parts()}.items() if "MISMATCH_" in k or k.endswith("/advice_do_not")}
        for key, text in read.items():
            outcome, is_advice = key.split("/")[0], key.endswith("/advice_do_not")
            if outcome in VERDICT_OUTCOMES or (not is_advice and key.count("/") == 2):
                continue  # an outcome explained by its verdict never shows its classification texts (A1649); the other parts are kept in the structured answer, not as claims
            slots = SLOT.findall(text)
            self.assertEqual(GROUP_SLOTS[outcome][:1] if is_advice else GROUP_SLOTS[outcome], slots, key)

    def test_a_refused_second_case_says_that_one_is_open_and_claims_no_new_one(self) -> None:  # EC-E05, US-05 (A2252): the refusal of the rule that keeps one case for one payment is told, and never as a new case
        text = templates()["fin.outcome.exception.status_explained/REJECT_OPEN_CASE_EXISTS"]
        self.assertIn("already open", text)
        self.assertNotRegex(text.lower(), r"new case|second case|successful|completed|has been (opened|created)")
        self.assertIn("fin.reason.open_case_exists", {r["code"] for r in PACK["reason_catalogue"]})
        self.assertIn("fin.reason.open_case_exists", {r["reason_code"] for r in PACK["policy"]["rules"]})

    def test_a_confirmed_classification_names_the_confirmed_state(self) -> None:
        got = templates()
        for key, text in got.items():
            cls = key.split("/")[1]
            if cls == "SUCCESS_CONFIRMED":
                self.assertIn("confirmed", text.lower())
            if cls == "REVERSED_CONFIRMED":
                self.assertIn("reversal", text.lower())
                self.assertIn("confirmed", text.lower())

    def test_the_words_a_reviewer_found_unclear_are_not_used(self) -> None:  # A2171 (SR2 on noema#1831)
        for key, text in texts().items():
            self.assertNotRegex(text, r"\b(I|me|my)\b", f"{key}: every other sentence speaks as we")
            self.assertNotRegex(text, r"as settled|has gone\.|which came first", key)
        labels = (ROOT / "packs/fintech/labels/packet_labels.json").read_text(encoding="utf-8")
        self.assertNotIn("is recorded once for the item shown", labels)

    def test_text_is_plain_english_for_a_customer_and_carries_no_internal_code(self) -> None:
        for key, text in texts().items():
            self.assertNotRegex(text, r"[A-Z]{2,}_[A-Z_]+", f"{key}: an internal code in customer text")
            self.assertNotIn("fin.", text)
            self.assertEqual(text, text.strip())
            self.assertLessEqual(len(text), 400)


if __name__ == "__main__":
    unittest.main()


class ForbiddenClaimsFile(unittest.TestCase):
    """Architect decision A3: the forbidden-claim lists are pack data next to the templates, <locale>.forbidden.json, an array of regular expressions."""

    def test_the_file_is_an_array_of_distinct_non_blank_patterns_that_compile(self) -> None:
        self.assertIsInstance(FORBIDDEN, list)
        self.assertEqual(len(FORBIDDEN), len(set(FORBIDDEN)))
        for pattern in FORBIDDEN:
            self.assertIsInstance(pattern, str)
            self.assertTrue(pattern.strip())
            re.compile(pattern)

    def test_the_file_covers_every_claim_perd_31_2_names(self) -> None:
        said = ["Your money is safe.", "It will be reversed in 24 hours.", "The receiving bank failed.", "It is resolved.", "It is done.", "We fixed it."]
        for text in said:
            self.assertTrue(any(re.search(p, text) for p in FORBIDDEN), f"{text!r} is not caught by the forbidden list")

    def test_the_sibling_file_is_not_a_locale_for_packcheck(self) -> None:
        problems = [m for _, m in checks.check_templates(PACK, ROOT / "packs") if "forbidden" in m]
        self.assertEqual([], problems)
