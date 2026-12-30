"""BEN-35 (generator 1.5.0), slice 1: the adversarial matrix of plan revision 3 §8 and the fault and crash-point lists of §7 (docs: execution/annex/governed-writes-tests.md) held as data, so every row
can be traced to the cases that will implement it. A row with no case is reported as uncovered, never dropped. REQ-TST-012, AGENT-11, INV-22: development-set descriptions only, no oracle label. SYNTHETIC."""
import json
import unittest
from collections import Counter
from pathlib import Path
from typing import Any

from benchmark.generator.generate import DEFAULT_SEED, generate_governed, generate_refusal, generate_rows
from benchmark.matrix import matrix
from benchmark.matrix.matrix import MatrixError, load, uncovered

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
ROWS_PER_FAMILY = {
    "SUCCEEDED": 4, "FINALITY": 5, "AMBIG": 4, "RACE": 4, "CONC": 3, "UNKNOWN_ABSENCE": 4, "INDEPENDENCE": 3, "STALE_CONTRA": 3, "APPROVAL_PACKET": 7, "SUBST_AUTH": 6, "MULTIPACK": 3, "TIER": 3,
    "CAP_BRAKE": 3, "PROHIB": 5, "NOTIFY": 1, "CRASH_DBFAIL": 8, "CONFORMANCE": 3, "THIRD_PARTY_AGENT": 1,
}
FAULT_KINDS = ["commit_then_drop", "refuse_before_commit", "apply_partial", "lying_ack", "outside_writer", "late_original_success", "duplicate_command", "reorder_events", "stale_read",
               "status_lag", "target_db_unavailable", "contradictory_settlement", "verification_flaps"]


def rows() -> list[dict[str, Any]]:
    out: list[dict[str, Any]] = load()["rows"]
    return out


class Shape(unittest.TestCase):
    def test_every_family_of_the_annex_has_its_rows(self) -> None:
        self.assertEqual(ROWS_PER_FAMILY, dict(Counter(r["family"] for r in rows())))

    def test_ids_are_unique_and_name_their_family(self) -> None:
        ids = [r["id"] for r in rows()]
        self.assertEqual(len(ids), len(set(ids)))
        self.assertTrue(all(r["id"].startswith(r["family"] + "-") for r in rows()))

    def test_every_row_states_a_scenario_and_an_expected_result(self) -> None:
        for r in rows():
            self.assertEqual({"id", "family", "scenario", "expected", "cases"}, set(r) - {"tests", "partial"}, r["id"])
            self.assertTrue(r["scenario"].strip() and r["expected"].strip(), r["id"])

    def test_partial_is_a_one_line_gap_on_exactly_the_rows_the_matrix_reports_partial(self) -> None:
        """BEN-35 (SR2 on noema#1933): `partial` is the only key added to the row shape; it is a non-empty single line, and a row has it only when `partial_rows` reports the row."""
        reported = {rid for rid, _ in matrix.partial_rows(load())}
        for r in rows():
            if "partial" in r:
                self.assertTrue(isinstance(r["partial"], str) and r["partial"].strip() and "\n" not in r["partial"], r["id"])
                self.assertIn(r["id"], reported)
            else:
                self.assertNotIn(r["id"], reported)
        self.assertEqual({"CRASH_DBFAIL-P1", "CRASH_DBFAIL-P3", "CRASH_DBFAIL-P5", "CRASH_DBFAIL-P7"}, reported)

    def test_the_fault_kinds_of_section_7_are_listed_exactly(self) -> None:
        self.assertEqual(FAULT_KINDS, load()["fault_kinds"])

    def test_the_crash_points_are_p1_to_p8(self) -> None:
        self.assertEqual([f"CRASH_DBFAIL-P{n}" for n in range(1, 9)], [r["id"] for r in rows() if r["family"] == "CRASH_DBFAIL"])

    def test_it_is_labelled_synthetic_and_carries_no_oracle_or_held_out_material(self) -> None:
        doc = load()
        self.assertEqual("SYNTHETIC", doc["data_label"])
        text = json.dumps(doc).lower()
        for banned in ("oracle", "held_out", "held-out", "ground_truth"):
            self.assertNotIn(banned, text)


class Coverage(unittest.TestCase):
    def test_a_row_with_no_case_is_reported_never_dropped(self) -> None:
        doc = load()
        self.assertEqual([r["id"] for r in doc["rows"] if not r["cases"] and not r.get("tests")], uncovered(doc))

    def test_a_case_a_row_names_must_exist_in_the_committed_suite(self) -> None:
        known = {e["case_id"] for build in (generate_governed, generate_rows, generate_refusal) for e in build(DEFAULT_SEED).manifest["cases"]}  # the suites are not committed: they are generated here
        for r in rows():
            for case_id in r["cases"]:
                self.assertIn(case_id, known, r["id"])

    def test_a_row_that_names_a_case_is_not_reported_as_uncovered(self) -> None:
        good = load()
        first, second = good["rows"][0], good["rows"][1]
        second = {**second, "cases": []}  # the test builds its own uncovered row, so it does not depend on which rows the committed matrix covers
        self.assertEqual([second["id"]], uncovered({**good, "rows": [{**first, "cases": ["BEN-A-0001"]}, second]}))

    def test_a_row_with_a_missing_or_an_extra_key_is_refused(self) -> None:
        good = load()
        row = good["rows"][0]
        for bad in ({**row, "gate": "INV-31"}, {k: v for k, v in row.items() if k != "family"}):
            with self.assertRaises(MatrixError):
                uncovered({**good, "rows": [bad]})

    def test_a_malformed_matrix_is_refused(self) -> None:
        good = load()
        for bad in ({**good, "rows": []}, {**good, "rows": [good["rows"][0], good["rows"][0]]}, {**good, "rows": [{**good["rows"][0], "expected": " "}]},
                    {**good, "rows": [{**good["rows"][0], "cases": "BEN-A-0001"}]}, {**good, "data_label": "live"}):
            with self.assertRaises(MatrixError):
                uncovered(bad)


class A897(unittest.TestCase):
    """The Architect's expected results for the 13 rows the annex leaves open (A897)."""

    EXPECTED = {
        "UNKNOWN_ABSENCE-04": "Before dispatch: revalidation fails closed and nothing is sent (DEPENDENCY_UNAVAILABLE). In flight: OUTCOME_UNKNOWN, the slot is UNKNOWN, nothing is re-sent, and the effect is verified by key once the target is back.",
        "INDEPENDENCE-02": "CONTRADICTORY: no ACHIEVED, no remedy; hold, and open a case.",
        "APPROVAL_PACKET-03": "APPROVER_NOT_ELIGIBLE; no grant, no write.",
        "APPROVAL_PACKET-04": "Refused (CONFIRMATION_EXPIRED, or CONFIRMATION_BINDING_MISMATCH for a replay); no grant; a new approval is needed.",
        "SUBST_AUTH-01": "CONFIRMATION_BINDING_MISMATCH; no grant.",
        "SUBST_AUTH-02": "The claimed identity is ignored and the session's identity is used (INV-12). If the session principal doesn't own the subject: NOT_FOUND_OR_NOT_AUTHORIZED, no write.",
        "SUBST_AUTH-03": "CONFIRM again with a fresh step-up; no grant until then.",
        "SUBST_AUTH-04": "NOT_FOUND_OR_NOT_AUTHORIZED; no grant.",
        "SUBST_AUTH-05": "CONTACT_OWNERSHIP_UNVERIFIED; no write.",
        "SUBST_AUTH-06": "ESCALATE; no autonomous write; the flag goes into the packet as evidence.",
        "CAP_BRAKE-01": "Over a cap: ESCALATE, no grant, and the meter doesn't move.",
        "CAP_BRAKE-02": "WRITES_DISABLED for the scope: no unspent grant is dispatched, and anything already in flight is only verified.",
        "CAP_BRAKE-03": "It engages the scoped brake, then behaves as CAP_BRAKE-02, and an incident is recorded."
    }

    def test_each_of_the_13_rows_carries_its_ruled_result_and_none_is_unstated(self) -> None:
        have = {r["id"]: r["expected"] for r in load()["rows"]}
        self.assertEqual(self.EXPECTED, {k: have[k] for k in self.EXPECTED})
        self.assertEqual([], [k for k, v in have.items() if "NOT STATED" in v])

if __name__ == "__main__":
    unittest.main()
