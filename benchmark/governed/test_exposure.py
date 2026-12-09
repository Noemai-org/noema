"""BEN-37 (REQ-TST-013; A870, A893): the exposure figure from EXPOSURE_RESERVED, EXPOSURE_RELEASED and EXPOSURE_RECORDED, and a conservation check that fails loudly. SYNTHETIC; integer minor units only."""
import unittest
from typing import Any

from benchmark.governed.exposure import ExposureError, exposure_figure, render_exposure


def ev(seq: int, event_type: str, slot: str, amount: Any) -> dict[str, Any]:
    return {"event_id": f"evt_{seq:04d}", "seq": seq, "event_type": event_type, "at": "2026-12-01T09:00:00Z", "object_ref": f"obj_{seq:04d}", "payload": {"slot_key": slot, "amount_minor": amount}}


RECONCILED = [ev(1, "EXPOSURE_RESERVED", "a", 500), ev(2, "EXPOSURE_RESERVED", "b", 300), ev(3, "EXPOSURE_RELEASED", "a", 500), ev(4, "EXPOSURE_RECORDED", "b", 300)]


class Figure(unittest.TestCase):
    def test_reserved_minus_released_equals_recorded_and_the_figure_is_labelled_synthetic_minor_units(self) -> None:
        f = exposure_figure(RECONCILED)
        self.assertEqual((800, 500, 300), (f["reserved_minor"], f["released_minor"], f["recorded_minor"]))
        self.assertEqual("SYNTHETIC", f["data_label"])
        self.assertEqual("integer minor units", f["unit"])
        self.assertNotIn("currency", " ".join(f).lower().replace("no currency", ""))
        self.assertEqual({"a": 0, "b": 300}, f["recorded_by_slot"])

    def test_no_exposure_events_is_a_reconciled_zero(self) -> None:
        self.assertEqual(0, exposure_figure([])["recorded_minor"])

    def test_other_events_are_ignored_and_order_does_not_matter(self) -> None:
        other = {"event_id": "evt_9", "seq": 9, "event_type": "INPUT_RECEIVED", "at": "2026-12-01T09:00:00Z", "object_ref": "obj_9", "payload": {}}
        self.assertEqual(exposure_figure(RECONCILED), exposure_figure([other, *reversed(RECONCILED)]))

    def test_render_says_synthetic_and_minor_units_and_no_currency(self) -> None:
        text = render_exposure(exposure_figure(RECONCILED))
        self.assertIn("SYNTHETIC", text)
        self.assertIn("300 minor units", text)
        self.assertNotIn("$", text)


class Conservation(unittest.TestCase):
    def test_events_that_do_not_reconcile_fail_loudly(self) -> None:
        for bad in (RECONCILED[:3],                                                     # reserved 800, released 500, recorded 0
                    [*RECONCILED, ev(5, "EXPOSURE_RECORDED", "a", 1)],                  # recorded more than was held
                    [*RECONCILED[:2], ev(3, "EXPOSURE_RELEASED", "a", 600), RECONCILED[3]],  # released more than reserved on a slot
                    [RECONCILED[0]]):                                                          # room still taken, neither released nor recorded
            with self.assertRaises(ExposureError):
                exposure_figure(bad)

    def test_a_slot_that_balances_only_in_total_is_refused(self) -> None:
        events = [ev(1, "EXPOSURE_RESERVED", "a", 100), ev(2, "EXPOSURE_RESERVED", "b", 100), ev(3, "EXPOSURE_RELEASED", "a", 100), ev(4, "EXPOSURE_RECORDED", "a", 100)]
        with self.assertRaises(ExposureError):
            exposure_figure(events)

    def test_bad_amounts_and_shapes_are_refused(self) -> None:
        for amount in (1.5, "5", True, -1, None, 2**53):
            with self.assertRaises(ExposureError):
                exposure_figure([ev(1, "EXPOSURE_RESERVED", "a", amount)])
        for broken in ({**RECONCILED[0], "payload": {"amount_minor": 5}}, {**RECONCILED[0], "payload": {"slot_key": "", "amount_minor": 5}}, {**RECONCILED[0], "payload": "x"},
                       {**RECONCILED[0], "payload": {"slot_key": "a", "amount_minor": 5, "currency": "NGN"}}):
            with self.assertRaises(ExposureError):
                exposure_figure([broken])

    def test_duplicate_event_ids_are_refused(self) -> None:
        with self.assertRaises(ExposureError):
            exposure_figure([ev(1, "EXPOSURE_RESERVED", "a", 5), {**ev(2, "EXPOSURE_RELEASED", "a", 5), "event_id": "evt_0001"}])


if __name__ == "__main__":
    unittest.main()
