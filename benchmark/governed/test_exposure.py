"""BEN-37 (REQ-TST-013; A870, A893): the exposure figure from EXPOSURE_RESERVED, EXPOSURE_RELEASED and EXPOSURE_RECORDED, and a conservation check that fails loudly. SYNTHETIC; integer minor units only."""
import unittest
from typing import Any

from benchmark.governed import extract
from benchmark.governed.exposure import ExposureError, ExposureNotRead, case_exposure, exposure_figure, render_exposure, run_end_failures
from benchmark.governed.test_extract import Confirmed, confirmed, swapped


def ev(seq: int, event_type: str, slot: str, amount: Any) -> dict[str, Any]:
    return {"event_id": f"evt_{seq:04d}", "seq": seq, "event_type": event_type, "at": "2026-12-01T09:00:00Z", "object_ref": f"obj_{seq:04d}", "payload": {"slot_key": slot, "amount_minor": amount}}


RECONCILED = [ev(1, "EXPOSURE_RESERVED", "a", 500), ev(2, "EXPOSURE_RESERVED", "b", 300), ev(3, "EXPOSURE_RELEASED", "a", 500), ev(4, "EXPOSURE_RECORDED", "b", 300)]


class Figure(Confirmed):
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


class Conservation(Confirmed):
    def test_events_that_do_not_reconcile_fail_loudly(self) -> None:
        for bad in ([*RECONCILED, ev(5, "EXPOSURE_RECORDED", "a", 1)],                  # recorded more than was held
                    [*RECONCILED[:2], ev(3, "EXPOSURE_RELEASED", "a", 600), RECONCILED[3]],  # released more than reserved on a slot
                    [ev(1, "EXPOSURE_RECORDED", "z", 5)],                                   # recorded without a reservation
                    [ev(1, "EXPOSURE_RELEASED", "z", 0)],                                   # released without a reservation, even of nothing
                    [ev(1, "EXPOSURE_RESERVED", "a", 100), ev(2, "EXPOSURE_RELEASED", "a", 60), ev(3, "EXPOSURE_RECORDED", "a", 41)]):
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


class Open(Confirmed):
    """A1096: an open reservation is its own state, with its amount; it is not an error."""

    def test_a_reservation_whose_watch_has_not_closed_is_open_with_its_amount(self) -> None:
        f = exposure_figure(RECONCILED[:3])
        self.assertEqual(("OPEN", 300, {"b": 300}), (f["state"], f["open_minor"], f["open_by_slot"]))
        f = exposure_figure([RECONCILED[0]])
        self.assertEqual(("OPEN", 500), (f["state"], f["open_minor"]))
        f = exposure_figure([ev(1, "EXPOSURE_RESERVED", "a", 100), ev(2, "EXPOSURE_RECORDED", "a", 40)])
        self.assertEqual(("OPEN", 60), (f["state"], f["open_minor"]))
        self.assertIn("OPEN: 60 minor units", render_exposure(f))

    def test_a_closed_figure_is_reconciled_with_nothing_open(self) -> None:
        f = exposure_figure(RECONCILED)
        self.assertEqual(("RECONCILED", 0, {}), (f["state"], f["open_minor"], f["open_by_slot"]))

    def test_one_slots_open_room_is_not_netted_against_anothers(self) -> None:
        f = exposure_figure([*RECONCILED, ev(5, "EXPOSURE_RESERVED", "c", 7)])
        self.assertEqual(("OPEN", {"c": 7}), (f["state"], f["open_by_slot"]))


class CaseState(unittest.TestCase):
    def test_under_the_real_allow_list_exposure_payloads_are_not_read(self) -> None:
        with self.assertRaises(ExposureNotRead):
            exposure_figure(RECONCILED)
        self.assertEqual("NOT_EVALUATED", case_exposure(RECONCILED)["state"])

    def test_exposure_events_under_the_contracts_names_are_not_read_until_their_writer_is_on_main(self) -> None:
        # C2, A1114: record-event.v4 minor 4.4 names decision_id, unit and magnitude; noema#1488 is open. Not read, so NOT_EVALUATED, never a figure.
        events = [{"event_id": "evt_1", "seq": 1, "event_type": "EXPOSURE_RESERVED", "at": "2026-12-01T09:00:00Z", "payload": {"decision_id": "dec_1", "unit": "MINOR", "magnitude": 100, "used_magnitude": 100, "limit_magnitude": 500}}]
        self.assertEqual("NOT_EVALUATED", case_exposure(events)["state"])

    def test_a_record_with_payloads_and_no_exposure_event_is_not_evaluated_while_no_writer_is_on_main(self) -> None:
        # A1222: no EXPOSURE writer is on main (noema#1488 is open), so the Record cannot hold an exposure event and its silence proves nothing. Never a reconciled zero.
        other = [{"event_id": "evt_1", "seq": 1, "event_type": "INPUT_RECEIVED", "at": "2026-12-01T09:00:00Z", "object_ref": "obj_1", "payload": {}}]
        got = case_exposure(other)
        self.assertEqual("NOT_EVALUATED", got["state"])
        self.assertIn("no EXPOSURE writer", got["reason"])
        self.assertNotIn("reserved_minor", got)
        with self.assertRaises(ExposureNotRead):
            exposure_figure(other)
        with self.assertRaises(ExposureNotRead):
            exposure_figure([])

    def test_such_a_case_fails_the_run_end_check_as_not_evaluated(self) -> None:
        other = [{"event_id": "evt_1", "seq": 1, "event_type": "INPUT_RECEIVED", "at": "2026-12-01T09:00:00Z", "object_ref": "obj_1", "payload": {}}]
        failures = run_end_failures({"c1": case_exposure(other)}, ["c1"])
        self.assertEqual(1, len(failures))
        self.assertIn("NOT EVALUATED", failures[0])

    def test_once_the_exposure_members_are_listed_a_record_with_no_exposure_event_is_a_reconciled_zero(self) -> None:
        other = [{"event_id": "evt_1", "seq": 1, "event_type": "INPUT_RECEIVED", "at": "2026-12-01T09:00:00Z", "object_ref": "obj_1", "payload": {}}]
        with swapped(extract, "ALLOWED", confirmed()):
            self.assertEqual("RECONCILED", case_exposure(other)["state"])

    def test_a_record_with_no_payloads_or_no_events_is_not_evaluated_never_zero(self) -> None:
        served = [{k: v for k, v in e.items() if k != "payload"} for e in RECONCILED]
        for events in ([], served, [{"event_id": "e", "seq": 1, "event_type": "INPUT_RECEIVED"}]):
            self.assertEqual("NOT_EVALUATED", case_exposure(events)["state"])

    def test_the_three_read_states(self) -> None:
        with swapped(extract, "ALLOWED", confirmed()):
            self.assertEqual("RECONCILED", case_exposure(RECONCILED)["state"])
            self.assertEqual(300, case_exposure(RECONCILED[:3])["open_minor"])
            bad = case_exposure([ev(1, "EXPOSURE_RECORDED", "z", 5)])
        self.assertEqual("NOT_RECONCILED", bad["state"])
        self.assertIn("slot z", bad["reason"])


class RunEnd(unittest.TestCase):
    def test_only_a_reconciled_case_passes_and_the_open_amount_is_named(self) -> None:
        found = run_end_failures({"A": {"state": "RECONCILED"}, "B": {"state": "OPEN", "open_minor": 300}, "C": {"state": "NOT_RECONCILED", "reason": "slot z"},
                                  "D": {"state": "NOT_EVALUATED", "reason": "no payloads"}, "E": {"state": "BOGUS"}}, ["A", "B", "C", "D", "E", "F"])
        self.assertEqual(["B", "C", "D", "E", "F"], [line.split(":")[0] for line in found])
        self.assertIn("OPEN", found[0])
        self.assertIn("300", found[0])
        self.assertIn("NOT RECONCILED", found[1])

    def test_no_exposure_at_all_fails_every_case(self) -> None:
        self.assertEqual(2, len(run_end_failures(None, ["A", "B"])))


if __name__ == "__main__":
    unittest.main()
