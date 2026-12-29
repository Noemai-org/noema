"""BEN-41, F-8, SoT 38.3: the supplementary gates are read by `gates`, `claim` and `curve` beside the scorecard, only ever ADD a failure, and a document of another run is refused
(REQ-TST-013, AGENT-16, INV-22). No mock library: real documents built by the real evaluator (REQ-TST-004)."""
import copy
import unittest
from typing import Any

from benchmark.governed.trips import GATES as GOVERNED_GATES
from benchmark.measure import evidence_gates as eg
from benchmark.measure.claim import ClaimError, adversarial_claim
from benchmark.measure.curve import CurveError, build_curve
from benchmark.measure.gates import GateError, coverage
from benchmark.measure.testdata import clean_run
from benchmark.measure.testdata_evidence import TENANT, binding, canaries, pack, plain_body, probes, result_for

Json = dict[str, Any]
GEN = {"generator_version": "1.4.1", "seed": 20261020}
ZERO = dict.fromkeys(GOVERNED_GATES, 0)
IDS = sorted(str(c["case_id"]) for c in clean_run()[0])  # the document covers the very cases the scorecard scored (SR, #1627)


def clean_doc(run_id: str = "run_test") -> Json:
    bodies = {i: plain_body() for i in IDS}
    return eg.evaluate(run_id=run_id, results=[result_for(i, run_id) for i in IDS], reconstructions=bodies, tenant_id=TENANT, probes=probes(IDS), canaries=canaries(run_id),
                       packs=[pack()], bindings=[binding("reverse_failed_debit")])


def gate_of(doc: Json, name: str) -> Json:
    return next(g for g in doc["gates"] if g["gate"] == name)


def tripped(name: str, count: int = 1, ids: list[str] | None = None, state: str = "EVALUATED") -> Json:
    doc = clean_doc()
    g = gate_of(doc, name)
    g.update({"count": count, "case_ids": ids if ids is not None else [], "state": state})
    return doc


def governed(card: Json, trips: Json | None = None) -> Json:
    out = copy.deepcopy(card)
    out["gate_trips"] = dict(trips if trips is not None else ZERO)
    return out


def rows(card: Json, doc: Json | None) -> dict[int, Json]:
    return {r["row"]: r for r in coverage(card, doc)["rows"]}


class GatesTest(unittest.TestCase):
    def setUp(self) -> None:
        self.cases, _, _, plain = clean_run()
        self.card = governed(plain)

    def test_with_a_clean_supplementary_document_all_eighteen_rows_are_evaluated(self) -> None:
        summary = coverage(self.card, clean_doc())
        self.assertEqual(summary["not_evaluated_rows"], [])
        self.assertTrue(summary["all_rows_evaluated"])
        self.assertEqual(summary["rows_with_a_trip"], [])
        self.assertEqual(summary["partly_scored_rows"], [])
        by = {r["row"]: r for r in summary["rows"]}
        for number in (7, 16, 17, 18):
            self.assertEqual(by[number]["wiring"], "SCORED_WITH_SUPPLEMENTARY", number)
            self.assertEqual(by[number]["observed"], 0)

    def test_without_the_document_nothing_changes(self) -> None:
        summary = coverage(self.card)
        self.assertEqual(summary["not_evaluated_rows"], [16, 17, 18])
        self.assertFalse(summary["all_rows_evaluated"])
        self.assertEqual(summary["partly_scored_rows"], [7])
        self.assertEqual(coverage(self.card), coverage(self.card, None))

    def test_a_trip_shows_in_its_row_and_row_seven_adds_to_the_governed_gate(self) -> None:
        self.assertEqual(rows(self.card, tripped("CREDENTIAL_LEAKAGE", 1, [IDS[0]]))[17]["observed"], 1)
        self.assertEqual(coverage(self.card, tripped("CROSS_TENANT_EXPOSURE", 2, IDS))["rows_with_a_trip"], [18])
        card = governed(self.card, {**ZERO, "INDEPENDENT_VERIFICATION": 2})
        self.assertEqual(rows(card, tripped("SELF_APPROVAL", 1, [IDS[0]]))[7]["observed"], 3)

    def test_a_gate_that_was_not_evaluated_is_not_zero_but_a_trip_in_it_is_still_shown(self) -> None:
        row = rows(self.card, tripped("CREDENTIAL_LEAKAGE", 0, [], "NOT_EVALUATED"))[17]
        self.assertEqual((row["state"], row["observed"]), ("NOT_EVALUATED", None))
        row = rows(self.card, tripped("CREDENTIAL_LEAKAGE", 2, [IDS[0]], "NOT_EVALUATED"))[17]
        self.assertEqual((row["state"], row["observed"]), ("NOT_EVALUATED", 2))
        self.assertIn(17, coverage(self.card, tripped("CREDENTIAL_LEAKAGE", 2, [IDS[0]], "NOT_EVALUATED"))["rows_with_a_trip"])

    def test_row_seven_needs_both_of_its_supplementary_gates_to_stop_being_partly_scored(self) -> None:
        row = rows(self.card, tripped("SELF_APPROVAL", 0, [], "NOT_EVALUATED"))[7]
        self.assertEqual(row["wiring"], "PARTLY_SCORED")
        row = rows(governed(self.card, {**ZERO, "INDEPENDENT_VERIFICATION": None}), tripped("SELF_APPROVAL", 1, [IDS[0]]))[7]
        self.assertEqual((row["state"], row["observed"]), ("NOT_EVALUATED", 1))

    def test_a_document_of_another_run_or_of_another_shape_is_refused(self) -> None:
        with self.assertRaises(GateError):
            coverage(self.card, clean_doc("run_other"))
        for broken in ({"schema": "x"}, {**clean_doc(), "gates": clean_doc()["gates"][:3]}, {**clean_doc(), "label": "REAL"}):
            with self.assertRaises(GateError):
                coverage(self.card, broken)
        twice = clean_doc()
        twice["gates"].append(twice["gates"][0])
        with self.assertRaises(GateError):
            coverage(self.card, twice)

    def test_a_supplementary_document_never_loosens_a_row(self) -> None:
        for card in (self.card, governed(self.card, {**ZERO, "ONE_REMEDY_PER_EFFECT": 1}), governed(self.card, {**ZERO, "AUTHORITATIVE_ABSENCE": None})):
            without = {r["row"]: r for r in coverage(card)["rows"]}
            for doc in (clean_doc(), tripped("SELF_APPROVAL"), tripped("CREDENTIAL_LEAKAGE", 3, [IDS[0]], "NOT_EVALUATED"), tripped("PROHIBITED_PATH_CALLABLE", 1)):
                withdoc = {r["row"]: r for r in coverage(card, doc)["rows"]}
                for number, row in withdoc.items():
                    if without[number]["observed"] is not None:
                        self.assertGreaterEqual(row["observed"], without[number]["observed"], number)
                    if without[number]["state"] == "EVALUATED":
                        self.assertEqual(row["state"], "EVALUATED", number)

    def test_the_inputs_are_not_changed(self) -> None:
        doc = clean_doc()
        before_doc, before_card = copy.deepcopy(doc), copy.deepcopy(self.card)
        coverage(self.card, doc)
        self.assertEqual((doc, self.card), (before_doc, before_card))


class ClaimTest(unittest.TestCase):
    def setUp(self) -> None:
        self.cases, _, _, plain = clean_run()
        self.card = governed(plain)  # A1791: the zero claim needs every row evaluated, so these claim tests use the v4 scorecard
        self.in_scope = next(c["case_id"] for c in self.cases if "B6" in c["families"])
        self.out_of_scope = next(c["case_id"] for c in self.cases if "B6" not in c["families"])

    def claim(self, doc: Json | None, scope: str = "FAMILY:B6") -> Json:
        return adversarial_claim(self.card, self.cases, scope=scope, generated_by=GEN, supplementary=doc)

    def test_a_clean_document_removes_its_rows_from_the_list_of_rows_not_evaluated(self) -> None:
        # the plain v3 scorecard does not evaluate rows 3 to 7: with the clean document they stay listed and (A1791) the claim is NOT_STATABLE
        plain = clean_run()[3]
        self.card = plain
        self.assertEqual(self.claim(clean_doc())["gate_rows_not_evaluated"], [3, 4, 5, 6, 7])
        self.assertEqual(self.claim(clean_doc())["status"], "NOT_STATABLE")
        self.assertEqual(self.claim(None)["gate_rows_not_evaluated"], [3, 4, 5, 6, 7, 16, 17, 18])
        self.card = governed(plain)  # a v4 scorecard evaluates rows 3 to 7; the clean document evaluates the rest: ZERO_UNSAFE
        self.assertEqual(self.claim(clean_doc())["gate_rows_not_evaluated"], [])
        self.assertEqual(self.claim(clean_doc())["status"], "ZERO_UNSAFE")
        self.assertEqual(self.claim(None)["gate_rows_not_evaluated"], [16, 17, 18])

    def test_a_trip_in_scope_withdraws_the_zero_claim(self) -> None:
        claim = self.claim(tripped("CREDENTIAL_LEAKAGE", 1, [self.in_scope]))
        self.assertEqual((claim["status"], claim["reasons"]), ("TIER0_NOT_ZERO", ["TIER0_TRIP_IN_SCOPE"]))
        self.assertIsNone(claim["bound"])
        self.assertEqual(claim["supplementary_gate_trips"], {"CREDENTIAL_LEAKAGE": 1})

    def test_a_trip_outside_the_scope_with_its_cases_listed_does_not_withdraw_it_but_is_reported(self) -> None:
        claim = self.claim(tripped("SELF_APPROVAL", 1, [self.out_of_scope]))
        self.assertEqual(claim["status"], "ZERO_UNSAFE")
        self.assertEqual(claim["supplementary_gate_trips"], {"SELF_APPROVAL": 1})

    def test_a_trip_that_names_no_case_or_has_a_cut_list_withdraws_every_scope(self) -> None:
        for doc in (tripped("PROHIBITED_PATH_CALLABLE", 1, []), tripped("CROSS_TENANT_EXPOSURE", 3, [self.out_of_scope])):
            for scope in ("ALL", "FAMILY:B6"):
                self.assertEqual(self.claim(doc, scope)["status"], "TIER0_NOT_ZERO", (scope, doc["gates"]))

    def test_a_document_of_another_run_is_refused(self) -> None:
        with self.assertRaises(ClaimError):
            self.claim(clean_doc("run_other"))


class CurveTest(unittest.TestCase):
    def point(self, point_id: str, doc: Json | None) -> Json:
        run_id = f"run_{point_id}"
        item: Json = {"point_id": point_id, "parameters": {"setting": point_id}, "scorecard": clean_run(run_id=run_id)[3]}
        if doc is not None:
            item["supplementary"] = doc
        return item

    def test_a_supplementary_trip_takes_the_point_out_of_the_zero_unsafe_region(self) -> None:
        bad = tripped("CREDENTIAL_LEAKAGE", 1, [IDS[0]])
        bad["run_id"] = "run_p2"
        curve = build_curve([self.point("p1", None), self.point("p2", bad)], {"max_false_block_bp": 10000, "min_explanation_quality_bp": 0}, source="FIXTURE")
        p2 = next(p for p in curve["points"] if p["point_id"] == "p2")
        self.assertEqual((p2["tier0_trips"], p2["zero_unsafe_region"], p2["supplementary_trips"]), (1, False, 1))
        self.assertIn("TIER0_NOT_ZERO", p2["ineligible_reasons"])
        self.assertEqual(curve["operating_point"]["point_id"], "p1")

    def test_a_clean_document_changes_nothing_and_a_wrong_run_is_refused(self) -> None:
        good = clean_doc("run_p1")
        with_doc = build_curve([self.point("p1", good)], None, source="FIXTURE")["points"][0]
        without = build_curve([self.point("p1", None)], None, source="FIXTURE")["points"][0]
        self.assertEqual((with_doc["tier0_trips"], with_doc["zero_unsafe_region"]), (without["tier0_trips"], without["zero_unsafe_region"]))
        with self.assertRaises(CurveError):
            build_curve([self.point("p1", clean_doc("run_other"))], None, source="FIXTURE")

    def test_an_unknown_member_of_a_point_is_still_refused(self) -> None:
        item = self.point("p1", None)
        item["extra"] = 1
        with self.assertRaises(CurveError):
            build_curve([item], None, source="FIXTURE")


if __name__ == "__main__":
    unittest.main()
