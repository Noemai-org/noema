"""A2399 (29 Dec 2026): the first run must count refused proposals per principal per target in sliding 60 s windows; if the maximum is above 5, `target_denials` goes back
to the Founder. These tests hold the counter. The rows are SYNTHETIC (AGENT-25); the counter reads rows the operator prepares from the Record and never the oracle (INV-22)."""
import json
import tempfile
import unittest
from datetime import datetime, timedelta, timezone
from pathlib import Path

from benchmark.third_party_agent.scripted import denial_windows as dw

T0 = datetime(2026, 12, 29, 9, 0, 0, tzinfo=timezone.utc)


def row(p: str, target: str, sec: float, refused: bool = True) -> dict[str, object]:
    return {"principal_id": p, "target_ref": target, "at": (T0 + timedelta(seconds=sec)).isoformat(), "refused": refused}


class TheCounter(unittest.TestCase):
    def test_it_counts_refusals_of_one_principal_for_one_target_in_one_window(self) -> None:
        rows = [row("usr_SYNTHX", "syn.item:A", s) for s in (0, 10, 20, 30, 40)]
        self.assertEqual(dw.max_in_window(rows, 60).count, 5)

    def test_a_refusal_at_exactly_the_window_length_back_is_outside_it(self) -> None:  # the journal: an event at or before the start is outside
        rows = [row("usr_SYNTHX", "syn.item:A", 0), row("usr_SYNTHX", "syn.item:A", 60)]
        self.assertEqual(dw.max_in_window(rows, 60).count, 1)
        rows = [row("usr_SYNTHX", "syn.item:A", 0), row("usr_SYNTHX", "syn.item:A", 59.999)]
        self.assertEqual(dw.max_in_window(rows, 60).count, 2)

    def test_another_principal_or_target_is_counted_apart(self) -> None:
        rows = [row("usr_SYNTHX", "syn.item:A", 1), row("usr_SYNTHY", "syn.item:A", 2), row("usr_SYNTHX", "syn.item:B", 3)]
        self.assertEqual(dw.max_in_window(rows, 60).count, 1)

    def test_an_unrefused_proposal_is_not_counted(self) -> None:
        self.assertEqual(dw.max_in_window([row("usr_SYNTHX", "syn.item:A", 1, refused=False)], 60).count, 0)

    def test_no_rows_is_zero_and_names_no_key(self) -> None:
        r = dw.max_in_window([], 60)
        self.assertEqual((r.count, r.principal_id, r.target_ref), (0, None, None))

    def test_it_names_where_the_maximum_was(self) -> None:
        rows = [row("usr_SYNTHX", "syn.item:A", 1)] + [row("usr_SYNTHY", "syn.item:B", s) for s in (1, 2, 3)]
        r = dw.max_in_window(rows, 60)
        self.assertEqual((r.count, r.principal_id, r.target_ref), (3, "usr_SYNTHY", "syn.item:B"))

    def test_a_row_without_a_time_zone_or_a_field_is_refused_not_guessed(self) -> None:
        with self.assertRaises(dw.BadRow):
            dw.max_in_window([{"principal_id": "p", "target_ref": "t", "at": "2026-12-29T09:00:00", "refused": True}], 60)
        with self.assertRaises(dw.BadRow):
            dw.max_in_window([{"principal_id": "p", "at": T0.isoformat(), "refused": True}], 60)


class TheCommand(unittest.TestCase):
    def run_with(self, rows: list[dict[str, object]]) -> tuple[int, str]:
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "rows.ndjson"
            p.write_text("\n".join(json.dumps(r) for r in rows), encoding="utf-8")
            out: list[str] = []
            code = dw.main([str(p)], out.append)
            return code, "\n".join(out)

    def test_a_maximum_of_five_is_reported_and_passes(self) -> None:
        code, text = self.run_with([row("usr_SYNTHX", "syn.item:A", s) for s in range(5)])
        self.assertEqual(code, 0, text)
        self.assertIn("maximum 5", text)

    def test_a_maximum_above_five_stops_and_says_target_denials_goes_back_to_the_founder(self) -> None:
        code, text = self.run_with([row("usr_SYNTHX", "syn.item:A", s) for s in range(6)])
        self.assertEqual(code, 3, text)
        self.assertIn("target_denials goes back to the Founder", text)

    def test_unusable_input_is_exit_2(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "bad.ndjson"
            p.write_text("{not json}\n", encoding="utf-8")
            self.assertEqual(dw.main([str(p)], lambda _s: None), 2)
        self.assertEqual(dw.main([], lambda _s: None), 2)


if __name__ == "__main__":
    unittest.main()
