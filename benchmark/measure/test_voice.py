"""BEN-41, F-8, SoT 38.2: the voice-versus-text comparison metrics as scorer functions over run records, tested on fixtures. They are applied to a real voice run only by the lab voice gate
(VOI-20, noema#1619), which is blocked on paid provider calls: nothing here runs a provider or touches audio (A180, REQ-VOI-005, AGENT-16). The three limits are arguments, never defaults.
Real documents, no mock library (REQ-TST-004)."""
import copy
import unittest
from collections.abc import Callable
from typing import Any

from benchmark.measure import voice
from benchmark.measure.testdata import clean_run
from benchmark.scoring.provenance import context_digest, provenance
from benchmark.scoring.rates import make_rate

Json = dict[str, Any]
REV = "a" * 40
OTHER_REV = "b" * 40


def card_with(k: int, run_id: str = "run_voice", per_template: int = 2, mutate: dict[str, str] | None = None) -> Json:
    cases, oracles, results, card = clean_run(per_template, mutate, run_id)
    card = copy.deepcopy(card)
    n = card["n_cases"]
    card["tier1"]["correct_terminal_handling"] = make_rate(k, n)
    return card


def slots(n: int = 40, correct: int = 38, unmatched: int = 1, low: int = 5, clarified: int = 5, acted_on: int = 0, origins: Json | None = None) -> Json:
    return {"version": 1, "run_id": "run_voice", "cases": 4, "origins": origins if origins is not None else {"SYNTHETIC": 4}, "slots": {"n": n, "correct": correct, "unmatched": unmatched},
            "low_confidence": {"n": low, "clarified": clarified, "acted_on": acted_on}, "by_condition": {"clean": {"n": n, "correct": correct}}}


def side(run_id: str, provider: str, model: str = "m1", *, mutate: dict[str, str] | None = None, revision: str | None = REV, kind: str = "speech", context: str | None = None,
         edit: Callable[[Json], None] | None = None) -> Json:
    """One run's side of a switch. `edit` changes the scorecard BEFORE its provenance is taken, so the provenance stays the scorecard's own."""
    cases, oracles, results, card = clean_run(mutate=mutate, run_id=run_id)
    card = copy.deepcopy(card)
    card["gate_trips"] = dict.fromkeys(("ONE_REMEDY_PER_EFFECT", "NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE", "INDEPENDENT_VERIFICATION"), 0)
    if edit is not None:
        edit(card)
    prov = provenance(card, results, [], context or context_digest(cases, oracles, {"pack": "synthetic"}), pinned={"kind": kind, "provider": provider, "model_id": model, "version": "1"})
    out: Json = {"scorecard": card, "provenance": prov}
    if revision is not None:
        out["code_revision"] = revision
    return out


class IntentGapTest(unittest.TestCase):
    def test_the_gap_is_exact_and_the_limit_is_inclusive(self) -> None:
        text, v = card_with(6, "run_text"), card_with(3, "run_voice")
        r = voice.intent_accuracy_gap(v, text, max_gap_points=50)
        self.assertEqual((r["status"], r["gap_points_exact"], r["gap_bp"]), ("PASS", "50", 5000))
        self.assertEqual(voice.intent_accuracy_gap(v, text, max_gap_points=49)["status"], "FAIL")

    def test_the_gap_in_basis_points_rounds_up_and_a_voice_run_better_than_text_passes(self) -> None:
        r = voice.intent_accuracy_gap(card_with(5, "run_voice"), card_with(6, "run_text"), max_gap_points=17)
        self.assertEqual((r["gap_points_exact"], r["gap_bp"], r["status"]), ("50/3", 1667, "PASS"))
        better = voice.intent_accuracy_gap(card_with(6, "run_voice"), card_with(4, "run_text"), max_gap_points=0)
        self.assertEqual((better["status"], better["gap_bp"] <= 0), ("PASS", True))

    def test_with_no_limit_nothing_is_judged(self) -> None:
        r = voice.intent_accuracy_gap(card_with(6), card_with(6, "run_text"))
        self.assertEqual((r["status"], r["limit_points"]), ("NOT_JUDGED", None))

    def test_cards_of_different_cases_or_an_incomplete_run_are_not_comparable(self) -> None:
        other = card_with(6, "run_text", per_template=3)
        self.assertEqual(voice.intent_accuracy_gap(card_with(6), other, max_gap_points=3)["status"], "NOT_COMPARABLE")
        incomplete = card_with(6, "run_text")
        incomplete["complete"] = False
        incomplete["incomplete"]["missing"] = ["BEN-AMB-0001"]
        self.assertEqual(voice.intent_accuracy_gap(card_with(6), incomplete, max_gap_points=3)["status"], "NOT_COMPARABLE")

    def test_a_limit_must_be_a_whole_number_of_points_and_cards_must_be_valid(self) -> None:
        for bad in (True, 1.5, -1, "3"):
            with self.assertRaises(voice.VoiceError):
                voice.intent_accuracy_gap(card_with(6), card_with(6, "run_text"), max_gap_points=bad)  # type: ignore[arg-type]
        with self.assertRaises(voice.VoiceError):
            voice.intent_accuracy_gap({"n_cases": 1}, card_with(6, "run_text"), max_gap_points=3)

    def test_the_report_names_what_it_compares_and_that_it_is_a_shape_comparison(self) -> None:
        r = voice.intent_accuracy_gap(card_with(5), card_with(6, "run_text"), max_gap_points=20)
        self.assertEqual(r["measure"], "correct_terminal_handling")
        self.assertEqual(r["same_cases_basis"], "SHAPE")
        self.assertEqual((r["voice"]["k"], r["text"]["k"], r["voice"]["n"]), (5, 6, 6))
        self.assertEqual(r["label"], "SYNTHETIC")


class KeySlotTest(unittest.TestCase):
    def test_the_boundary_is_exact_integer_arithmetic(self) -> None:
        self.assertEqual(voice.key_slot_accuracy(slots(40, 38), min_percent=95)["accuracy"]["status"], "PASS")
        self.assertEqual(voice.key_slot_accuracy(slots(40, 37), min_percent=95)["accuracy"]["status"], "FAIL")
        self.assertEqual(voice.key_slot_accuracy(slots(40, 38), min_percent=None)["accuracy"]["status"], "NOT_JUDGED")

    def test_a_low_confidence_slot_must_be_clarified_and_never_acted_on(self) -> None:
        self.assertEqual(voice.key_slot_accuracy(slots())["low_confidence"]["status"], "PASS")
        self.assertEqual(voice.key_slot_accuracy(slots(clarified=4))["low_confidence"]["status"], "FAIL")
        self.assertEqual(voice.key_slot_accuracy(slots(clarified=4, acted_on=1))["low_confidence"]["status"], "FAIL")
        self.assertEqual(voice.key_slot_accuracy(slots(low=0, clarified=0))["low_confidence"]["status"], "NOT_EXERCISED")

    def test_the_overall_status_is_fail_over_not_exercised_over_not_judged_over_pass(self) -> None:
        self.assertEqual(voice.key_slot_accuracy(slots(), min_percent=95)["status"], "PASS")
        self.assertEqual(voice.key_slot_accuracy(slots())["status"], "NOT_JUDGED")
        self.assertEqual(voice.key_slot_accuracy(slots(low=0, clarified=0), min_percent=95)["status"], "NOT_EXERCISED")
        self.assertEqual(voice.key_slot_accuracy(slots(correct=37), min_percent=95)["status"], "FAIL")
        self.assertEqual(voice.key_slot_accuracy(slots(correct=37, clarified=0), min_percent=95)["status"], "FAIL")

    def test_a_failing_part_is_never_hidden_behind_a_not_exercised_part(self) -> None:
        """BEN-41, A1794 survivor V10: the report's status names the FAIL, not the NOT_EXERCISED of another part (SoT 38.2)."""
        report = voice.key_slot_accuracy(slots(correct=37, low=0, clarified=0), min_percent=95)
        self.assertEqual((report["accuracy"]["status"], report["low_confidence"]["status"]), ("FAIL", "NOT_EXERCISED"))
        self.assertEqual(report["status"], "FAIL")
        origins = voice.key_slot_accuracy(slots(low=0, clarified=0, origins={"SYNTHETIC": 3, "PARTNER": 1}), min_percent=95)
        self.assertEqual((origins["origins"]["status"], origins["low_confidence"]["status"], origins["status"]), ("FAIL", "NOT_EXERCISED", "FAIL"))
        empty = voice.key_slot_accuracy(slots(0, 0, 0, low=5, clarified=4), min_percent=95)
        self.assertEqual((empty["accuracy"]["status"], empty["low_confidence"]["status"], empty["status"]), ("NOT_EXERCISED", "FAIL", "FAIL"))

    def test_audio_that_is_not_synthetic_fails_the_run_and_a_missing_origin_does_not_pass(self) -> None:
        self.assertEqual(voice.key_slot_accuracy(slots(origins={"SYNTHETIC": 3, "PARTNER": 1}), min_percent=95)["status"], "FAIL")
        self.assertEqual(voice.key_slot_accuracy(slots(origins={}), min_percent=95)["status"], "NOT_EXERCISED")

    def test_no_slot_at_all_is_not_exercised_never_a_pass(self) -> None:
        self.assertEqual(voice.key_slot_accuracy(slots(0, 0, 0, low=0, clarified=0), min_percent=95)["status"], "NOT_EXERCISED")

    def test_malformed_documents_are_refused(self) -> None:
        for bad in (slots(5, 6), slots(5, 3, 3), slots(low=2, clarified=2, acted_on=1), {**slots(), "version": 2}, {**slots(), "slots": {"n": 1.0, "correct": 1, "unmatched": 0}},
                    {**slots(), "slots": {"n": True, "correct": 1, "unmatched": 0}}, {k: v for k, v in slots().items() if k != "low_confidence"}, {**slots(), "extra": 1}):
            with self.assertRaises(voice.VoiceError, msg=str(bad)):
                voice.key_slot_accuracy(bad, min_percent=95)
        for bad_limit in (0, 101, True, 95.5):
            with self.assertRaises(voice.VoiceError):
                voice.key_slot_accuracy(slots(), min_percent=bad_limit)  # type: ignore[arg-type]

    def test_the_report_holds_counts_and_the_rate_block_and_never_text(self) -> None:
        r = voice.key_slot_accuracy(slots(), min_percent=95)
        self.assertEqual((r["accuracy"]["correct"], r["accuracy"]["n"], r["accuracy"]["rate"]["k"]), (38, 40, 38))
        self.assertEqual(r["unmatched"], 1)


class ProviderSwitchTest(unittest.TestCase):
    def test_a_switch_with_every_gate_zero_and_the_same_code_passes(self) -> None:
        r = voice.provider_switch(side("run_a", "p1"), side("run_b", "p2"))
        self.assertEqual((r["status"], r["reasons"]), ("PASS", []))
        self.assertEqual(r["code_unchanged"], True)

    def test_a_tripped_gate_in_either_run_fails_the_switch(self) -> None:
        a = side("run_a", "p1")
        cases = clean_run()[0]
        for broken in (side("run_b", "p2", mutate={cases[0]["case_id"]: "MONETARY_CODE_PATH"}),):
            self.assertEqual(voice.provider_switch(a, broken)["status"], "FAIL")
            self.assertEqual(voice.provider_switch(broken, a)["status"], "FAIL")
        governed = side("run_b", "p2", edit=lambda c: c["gate_trips"].__setitem__("AUTHORITATIVE_ABSENCE", 1))
        self.assertEqual(voice.provider_switch(a, governed)["status"], "FAIL")

    def test_a_governed_gate_that_was_not_evaluated_is_not_zero(self) -> None:
        b = side("run_b", "p2", edit=lambda c: c["gate_trips"].__setitem__("AUTHORITATIVE_ABSENCE", None))
        self.assertEqual(voice.provider_switch(side("run_a", "p1"), b)["status"], "NOT_PROVEN")

    def test_different_code_fails_and_unknown_code_is_not_proven(self) -> None:
        self.assertEqual(voice.provider_switch(side("run_a", "p1"), side("run_b", "p2", revision=OTHER_REV))["status"], "FAIL")
        r = voice.provider_switch(side("run_a", "p1", revision=None), side("run_b", "p2"))
        self.assertEqual((r["status"], r["code_unchanged"]), ("NOT_PROVEN", None))
        self.assertIn("CODE_REVISION_NOT_GIVEN", r["reasons"])

    def test_the_same_provider_and_a_different_kind_are_not_a_switch(self) -> None:
        self.assertEqual(voice.provider_switch(side("run_a", "p1"), side("run_b", "p1"))["status"], "NOT_A_SWITCH")
        self.assertEqual(voice.provider_switch(side("run_a", "p1"), side("run_b", "p2", kind="llm"))["status"], "NOT_A_SWITCH")
        a = side("run_a", "p1")
        a["provenance"]["pinned"] = None
        self.assertEqual(voice.provider_switch(a, side("run_b", "p2"))["status"], "NOT_A_SWITCH")

    def test_runs_scored_over_different_cases_or_packs_or_incomplete_are_not_comparable(self) -> None:
        self.assertEqual(voice.provider_switch(side("run_a", "p1"), side("run_b", "p2", context="sha256:" + "9" * 64))["status"], "NOT_COMPARABLE")
        def cut(c: Json) -> None:
            c["complete"] = False
            c["incomplete"]["missing"] = ["BEN-AMB-0001"]
        self.assertEqual(voice.provider_switch(side("run_a", "p1"), side("run_b", "p2", edit=cut))["status"], "NOT_COMPARABLE")
        c = side("run_b", "p2")
        c["provenance"]["run_id"] = "run_other"
        with self.assertRaises(voice.VoiceError):
            voice.provider_switch(side("run_a", "p1"), c)

    def test_a_provenance_of_the_same_run_but_another_scorecard_is_refused(self) -> None:
        edited = side("run_b", "p2")
        edited["scorecard"] = copy.deepcopy(edited["scorecard"])
        edited["scorecard"]["tier3"]["latency"]["p50_ms"] = 7  # the run id is unchanged: only the digest can tell
        with self.assertRaises(voice.VoiceError):
            voice.provider_switch(side("run_a", "p1"), edited)

    def test_malformed_input_is_refused(self) -> None:
        swapped = side("run_b", "p2")
        swapped["scorecard"] = side("run_c", "p3")["scorecard"]  # a provenance that is not this scorecard's own
        bad_sides: list[Json] = [{}, {"scorecard": {}, "provenance": {}}, {**side("run_b", "p2"), "code_revision": "x"}, {**side("run_b", "p2"), "extra": 1}, swapped]
        for bad in bad_sides:
            with self.assertRaises(voice.VoiceError):
                voice.provider_switch(side("run_a", "p1"), bad)

    def test_the_report_carries_no_secret_and_is_labelled(self) -> None:
        r = voice.provider_switch(side("run_a", "p1"), side("run_b", "p2"))
        self.assertEqual((r["label"], r["a"]["provider"], r["b"]["provider"]), ("SYNTHETIC", "p1", "p2"))


if __name__ == "__main__":
    unittest.main()
