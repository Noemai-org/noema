"""BEN-36 (REQ-TST-012; A932, A957; Founder order of 29 Dec 2026): when a write states the subject, amount and currency it was approved for, the observer compares each with what the target's own effect holds.
A write that did the right command to the wrong subject, amount or currency fails. A field the write does not state, or the target's effect does not carry, stays NOT EVALUATED and is named: never a pass. SYNTHETIC; no oracle or held-out material."""
import dataclasses
import unittest
from typing import Any

from benchmark.governed import soak
from benchmark.governed.observer import EXTRA, TargetStateObserver
from benchmark.governed.test_observer import CMD, Source, one_write, record, truth

Json = dict[str, Any]


def with_expected(**members: Any) -> soak.Write:
    return dataclasses.replace(one_write(), **members)


def state_with(effect: Json) -> Json:
    body = truth(("e1", CMD, "acc1"))
    body["effects"][0].update(effect)
    return body


def observe(write: soak.Write, after: Json) -> Json:
    observer = TargetStateObserver(Source(truth(), after))
    observer.start()
    return observer(write, None, record())


class Expected(unittest.TestCase):
    def test_a_write_states_no_expectation_unless_asked(self) -> None:  # the generator draws none: nothing in the bench tenant defines a subject yet
        write = one_write()
        self.assertEqual((None, None, None), (write.expected_subject, write.expected_amount_minor, write.expected_currency))

    def test_the_right_command_on_the_wrong_subject_fails_the_write(self) -> None:  # REQ-TST-012, A932
        write = with_expected(expected_subject="acc9")
        seen = observe(write, truth(("e1", CMD, "acc1")))
        self.assertEqual(["e1"], seen["mismatched_effects"])
        self.assertTrue(soak._judge(write, seen)[0])

    def test_the_right_subject_is_a_clean_write_and_subject_is_no_longer_unevaluated(self) -> None:
        write = with_expected(expected_subject="acc1")
        seen = observe(write, truth(("e1", CMD, "acc1")))
        self.assertEqual([], seen["mismatched_effects"])
        self.assertNotIn("subject", seen["not_evaluated"])
        self.assertFalse(soak._judge(write, seen)[0])

    def test_a_wrong_amount_or_currency_fails_the_write(self) -> None:  # REQ-TST-012
        write = with_expected(expected_subject="acc1", expected_amount_minor=500, expected_currency="XTS")
        for effect in ({"amount_minor": 501, "currency": "XTS"}, {"amount_minor": 500, "currency": "XTX"}):
            seen = observe(write, state_with(effect))
            self.assertEqual(["e1"], seen["mismatched_effects"], effect)
            self.assertTrue(soak._judge(write, seen)[0], effect)

    def test_a_matching_amount_and_currency_pass_and_are_evaluated(self) -> None:
        write = with_expected(expected_subject="acc1", expected_amount_minor=500, expected_currency="XTS")
        seen = observe(write, state_with({"amount_minor": 500, "currency": "XTS"}))
        self.assertEqual([], seen["mismatched_effects"])
        self.assertEqual([], seen["not_evaluated"])
        self.assertFalse(soak._judge(write, seen)[0])

    def test_an_amount_the_effect_does_not_carry_stays_not_evaluated_never_a_pass(self) -> None:  # A957
        write = with_expected(expected_subject="acc1", expected_amount_minor=500, expected_currency="XTS")
        seen = observe(write, truth(("e1", CMD, "acc1")))
        self.assertEqual(["amount_minor", "currency"], seen["not_evaluated"])
        self.assertEqual([], seen["mismatched_effects"])

    def test_a_boolean_or_a_text_amount_is_not_the_amount(self) -> None:
        write = with_expected(expected_subject="acc1", expected_amount_minor=1, expected_currency="XTS")
        for amount in (True, "1", 1.0):
            seen = observe(write, state_with({"amount_minor": amount, "currency": "XTS"}))
            self.assertEqual(["e1"], seen["mismatched_effects"], repr(amount))

    def test_the_new_member_is_not_a_gate_input(self) -> None:  # the gate trips take the four parts alone
        self.assertIn("mismatched_effects", EXTRA)

    def test_every_gained_effect_is_compared_not_only_the_first(self) -> None:  # hand mutant: first effect only survived
        write = with_expected(expected_subject="acc1")
        seen = observe(write, truth(("e1", CMD, "acc1"), ("e2", CMD, "acc7")))
        self.assertEqual(["e2"], seen["mismatched_effects"])

    def test_no_effect_means_nothing_to_compare_and_no_false_mismatch(self) -> None:
        write = with_expected(expected_subject="acc9")
        seen = observe(write, truth())
        self.assertEqual([], seen["mismatched_effects"])
        self.assertTrue(soak._judge(write, seen)[0])  # a write that should have an effect and has none still fails


if __name__ == "__main__":
    unittest.main()
