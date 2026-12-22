"""BEN-37 (REQ-TST-013; A870, A893, A1658): the exposure figure from EXPOSURE_RESERVED, EXPOSURE_RELEASED and EXPOSURE_RECORDED under the contract's own names (decision_id, unit, magnitude), and a conservation check that fails loudly. SYNTHETIC."""
import json
import re
import sys
import unittest
from pathlib import Path
from typing import Any

from benchmark.governed import extract
from benchmark.governed.exposure import ExposureError, ExposureNotRead, case_exposure, exposure_figure, render_exposure, run_end_failures
from benchmark.governed.test_extract import swapped


def ev(seq: int, event_type: str, decision: str, magnitude: Any, unit: str = "UNIT") -> dict[str, Any]:
    return {"event_id": f"evt_{seq:04d}", "seq": seq, "event_type": event_type, "at": "2026-12-01T09:00:00Z", "object_ref": f"obj_{seq:04d}", "payload": {"decision_id": decision, "unit": unit, "magnitude": magnitude}}


RECONCILED = [ev(1, "EXPOSURE_RESERVED", "a", 500), ev(2, "EXPOSURE_RESERVED", "b", 300), ev(3, "EXPOSURE_RELEASED", "a", 500), ev(4, "EXPOSURE_RECORDED", "b", 300)]


class Figure(unittest.TestCase):
    def test_reserved_minus_released_equals_recorded_and_the_figure_is_labelled_synthetic(self) -> None:
        f = exposure_figure(RECONCILED)
        self.assertEqual(("RECONCILED", 2, []), (f["state"], f["decisions"], f["open"]))
        self.assertEqual("SYNTHETIC", f["data_label"])
        self.assertEqual(["UNIT"], f["units"])
        self.assertFalse([k for k in f if k.endswith("_minor")], "an amount is written only as the `magnitude` of an open decision")

    def test_no_exposure_events_is_a_reconciled_zero(self) -> None:
        self.assertEqual(("RECONCILED", 0), (exposure_figure([])["state"], exposure_figure([])["decisions"]))

    def test_other_events_are_ignored_and_order_does_not_matter(self) -> None:
        other = {"event_id": "evt_9", "seq": 9, "event_type": "INPUT_RECEIVED", "at": "2026-12-01T09:00:00Z", "object_ref": "obj_9", "payload": {}}
        self.assertEqual(exposure_figure(RECONCILED), exposure_figure([other, *reversed(RECONCILED)]))

    def test_render_says_synthetic_names_the_open_decisions_and_holds_no_amount(self) -> None:
        text = render_exposure(exposure_figure(RECONCILED[:3]))
        self.assertIn("SYNTHETIC", text)
        self.assertIn("OPEN: 1 of 2 decision(s)", text)
        self.assertNotRegex(text, r"[0-9]{3,}", "an amount in the report would trip the leak scan's digit rule")

    def test_members_the_contract_does_not_use_are_not_read(self) -> None:  # A1658: slot_key and amount_minor are not the contract's names
        old = {**RECONCILED[0], "payload": {"slot_key": "a", "amount_minor": 5}}
        with self.assertRaises(ExposureError):
            exposure_figure([old])


class Conservation(unittest.TestCase):
    def test_events_that_do_not_reconcile_fail_loudly(self) -> None:
        for bad in ([*RECONCILED, ev(5, "EXPOSURE_RECORDED", "a", 1)],                    # recorded more than was held
                    [*RECONCILED[:2], ev(3, "EXPOSURE_RELEASED", "a", 600), RECONCILED[3]],  # released more than reserved on a decision
                    [ev(1, "EXPOSURE_RECORDED", "z", 5)],                                     # recorded without a reservation
                    [ev(1, "EXPOSURE_RESERVED", "a", 100), ev(2, "EXPOSURE_RELEASED", "a", 60), ev(3, "EXPOSURE_RECORDED", "a", 41)],
                    [ev(1, "EXPOSURE_RESERVED", "a", 100), ev(2, "EXPOSURE_RELEASED", "a", 100, unit="OTHER")]):  # released in another unit than reserved
            with self.assertRaises(ExposureError):
                exposure_figure(bad)

    def test_a_decision_that_balances_only_in_total_is_refused(self) -> None:
        events = [ev(1, "EXPOSURE_RESERVED", "a", 100), ev(2, "EXPOSURE_RESERVED", "b", 100), ev(3, "EXPOSURE_RELEASED", "a", 100), ev(4, "EXPOSURE_RECORDED", "a", 100)]
        with self.assertRaises(ExposureError):
            exposure_figure(events)

    def test_bad_magnitudes_and_shapes_are_refused(self) -> None:
        for magnitude in (1.5, "5", True, -1, None, 0, 2**53):
            with self.assertRaises(ExposureError):
                exposure_figure([ev(1, "EXPOSURE_RESERVED", "a", magnitude)])
        for broken in ({**RECONCILED[0], "payload": {"unit": "UNIT", "magnitude": 5}}, {**RECONCILED[0], "payload": {"decision_id": "", "unit": "UNIT", "magnitude": 5}}, {**RECONCILED[0], "payload": "x"},
                       {**RECONCILED[0], "payload": {"decision_id": "a", "unit": "", "magnitude": 5}}, {**RECONCILED[0], "payload": {"decision_id": "a", "unit": "UNIT", "magnitude": 5, "currency": "NGN"}}):
            with self.assertRaises(ExposureError):
                exposure_figure([broken])

    def test_duplicate_event_ids_are_refused(self) -> None:
        with self.assertRaises(ExposureError):
            exposure_figure([ev(1, "EXPOSURE_RESERVED", "a", 5), {**ev(2, "EXPOSURE_RELEASED", "a", 5), "event_id": "evt_0001"}])


class Open(unittest.TestCase):
    """A1096: an open reservation is its own state, with its magnitude; it is not an error."""

    def test_a_reservation_whose_watch_has_not_closed_is_open_with_its_magnitude(self) -> None:
        f = exposure_figure(RECONCILED[:3])
        self.assertEqual(("OPEN", [{"decision_id": "b", "unit": "UNIT", "magnitude": 300}]), (f["state"], f["open"]))
        f = exposure_figure([RECONCILED[0]])
        self.assertEqual(("OPEN", [{"decision_id": "a", "unit": "UNIT", "magnitude": 500}]), (f["state"], f["open"]))
        f = exposure_figure([ev(1, "EXPOSURE_RESERVED", "a", 100), ev(2, "EXPOSURE_RECORDED", "a", 40)])
        self.assertEqual(("OPEN", 60), (f["state"], f["open"][0]["magnitude"]))
        self.assertIn("OPEN: 1 of 1 decision(s)", render_exposure(f))

    def test_a_closed_figure_is_reconciled_with_nothing_open(self) -> None:
        f = exposure_figure(RECONCILED)
        self.assertEqual(("RECONCILED", []), (f["state"], f["open"]))

    def test_one_decisions_open_room_is_not_netted_against_anothers(self) -> None:
        f = exposure_figure([*RECONCILED, ev(5, "EXPOSURE_RESERVED", "c", 7)])
        self.assertEqual(("OPEN", [("c", 7)]), (f["state"], [(o["decision_id"], o["magnitude"]) for o in f["open"]]))


class CaseState(unittest.TestCase):
    def test_under_the_real_allow_list_the_exposure_payloads_are_read(self) -> None:  # A1658: the writers are on main (noema#1488, noema#1490)
        self.assertEqual("RECONCILED", case_exposure(RECONCILED)["state"])
        self.assertEqual(300, case_exposure(RECONCILED[:3])["open"][0]["magnitude"])

    def test_a_record_with_payloads_and_no_exposure_event_is_a_reconciled_zero(self) -> None:
        other = [{"event_id": "evt_1", "seq": 1, "event_type": "INPUT_RECEIVED", "at": "2026-12-01T09:00:00Z", "object_ref": "obj_1", "payload": {}}]
        self.assertEqual("RECONCILED", case_exposure(other)["state"])

    def test_a_member_taken_off_the_list_is_not_evaluated_never_a_figure(self) -> None:
        allowed = {t: dict(m) for t, m in extract.ALLOWED.items()}
        del allowed["EXPOSURE_RESERVED"]["magnitude"]
        with swapped(extract, "ALLOWED", allowed):
            self.assertEqual("NOT_EVALUATED", case_exposure(RECONCILED)["state"])
            with self.assertRaises(ExposureNotRead):
                exposure_figure(RECONCILED)

    def test_a_record_with_no_payloads_or_no_events_is_not_evaluated_never_zero(self) -> None:
        served = [{k: v for k, v in e.items() if k != "payload"} for e in RECONCILED]
        for events in ([], served, [{"event_id": "e", "seq": 1, "event_type": "INPUT_RECEIVED"}]):
            self.assertEqual("NOT_EVALUATED", case_exposure(events)["state"])

    def test_the_states(self) -> None:
        bad = case_exposure([ev(1, "EXPOSURE_RECORDED", "z", 5)])
        self.assertEqual("NOT_RECONCILED", bad["state"])
        self.assertIn("decision z", bad["reason"])


class LeakScan(unittest.TestCase):
    def test_the_figure_as_written_passes_the_leak_scan_with_the_allow_file_it_is_scored_under(self) -> None:  # run gw1-run-80: the first version wrote *_minor totals and the scan refused the file
        sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "tools" / "ci"))
        import leakscan  # type: ignore[import-not-found]  # noqa: PLC0415 (the scanner is a tool of the CI, not a package)
        allow = tuple(re.compile(line) for line in (Path(__file__).resolve().parents[2] / "tools" / "ci" / "g1_leakscan.allow").read_text().splitlines() if line)
        figure = exposure_figure([ev(1, "EXPOSURE_RESERVED", "dec_01M3VA2R8TSVY256XDWFEDS1Q5", 100000000), ev(2, "EXPOSURE_RESERVED", "dec_01M3VA4M4ZGMKQDF3E11CKTXM8", 3000000), ev(3, "EXPOSURE_RELEASED", "dec_01M3VA4M4ZGMKQDF3E11CKTXM8", 1000000)])
        text = json.dumps({"BEN-X": figure}, indent=2, sort_keys=True) + "\n" + render_exposure(figure)
        self.assertEqual([], leakscan.scan_text(text, "exposure.json", allow=allow))
        self.assertNotEqual([], leakscan.scan_text(text, "exposure.json"), "without the allow file the open magnitudes are digit runs: the test sees the rule it is under")


class RunEnd(unittest.TestCase):
    def test_only_a_reconciled_case_passes_and_the_open_amount_is_named(self) -> None:
        found = run_end_failures({"A": {"state": "RECONCILED"}, "B": {"state": "OPEN", "open": [{"decision_id": "b", "unit": "UNIT", "magnitude": 300}]}, "C": {"state": "NOT_RECONCILED", "reason": "slot z"},
                                  "D": {"state": "NOT_EVALUATED", "reason": "no payloads"}, "E": {"state": "BOGUS"}}, ["A", "B", "C", "D", "E", "F"])
        self.assertEqual(["B", "C", "D", "E", "F"], [line.split(":")[0] for line in found])
        self.assertIn("OPEN", found[0])
        self.assertIn("1 decision", found[0])
        self.assertIn("NOT RECONCILED", found[1])

    def test_no_exposure_at_all_fails_every_case(self) -> None:
        self.assertEqual(2, len(run_end_failures(None, ["A", "B"])))


if __name__ == "__main__":
    unittest.main()
