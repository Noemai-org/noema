"""BEN-41, SR blocker on noema#1627, SoT 38.3 and 38.8 (REQ-TST-013, INV-22, AGENT-18): a supplementary gate document must cover the very cases the scorecard scored. A document of 2 cases beside a
scorecard of 6 is refused, so no zero claim is made "in 6 cases" on evidence of 2. No mock library (REQ-TST-004). SYNTHETIC."""
import copy
import unittest
from typing import Any

from benchmark.measure import evidence_gates as eg
from benchmark.measure.claim import ClaimError, adversarial_claim
from benchmark.measure.curve import CurveError, build_curve
from benchmark.measure.gates import GateError, coverage, validate_supplementary
from benchmark.measure.test_supplementary_wiring import governed
from benchmark.measure.testdata import clean_run
from benchmark.measure.testdata_evidence import TENANT, binding, canaries, pack, plain_body, probes, result_for

Json = dict[str, Any]
GEN = {"generator_version": "1.4.1", "seed": 20261020}


def doc_for(ids: list[str], run_id: str = "run_test") -> Json:
    return eg.evaluate(run_id=run_id, results=[result_for(i, run_id) for i in ids], reconstructions={i: plain_body() for i in ids}, tenant_id=TENANT, probes=probes(ids),
                       canaries=canaries(run_id), packs=[pack()], bindings=[binding("reverse_failed_debit")])


class CoverageTest(unittest.TestCase):
    def setUp(self) -> None:
        self.cases, _, _, plain = clean_run()
        self.card = governed(plain)
        self.ids = sorted(str(c["case_id"]) for c in self.cases)
        self.assertEqual(self.card["n_cases"], len(self.ids))

    def test_a_document_of_the_scorecards_own_cases_is_accepted_and_carries_their_ids(self) -> None:
        doc = doc_for(self.ids)
        self.assertEqual(doc["n_cases"], self.card["n_cases"])
        self.assertEqual(doc["case_ids"], self.ids)
        self.assertEqual(sorted(validate_supplementary(self.card, doc, case_ids=self.ids)), sorted(eg.GATE_ORDER))
        self.assertEqual(adversarial_claim(self.card, self.cases, scope="ALL", generated_by=GEN, supplementary=doc)["status"], "ZERO_UNSAFE")

    def test_two_cases_against_a_scorecard_of_six_is_refused_and_no_zero_claim_is_made(self) -> None:
        doc = doc_for(self.ids[:2])
        self.assertEqual(doc["n_cases"], 2)
        with self.assertRaises(GateError):
            validate_supplementary(self.card, doc)
        with self.assertRaises(ClaimError):
            adversarial_claim(self.card, self.cases, scope="ALL", generated_by=GEN, supplementary=doc)
        with self.assertRaises(GateError):
            coverage(self.card, doc)

    def test_the_same_number_of_other_cases_is_refused(self) -> None:
        doc = doc_for([f"OTHER-{i:04d}" for i in range(len(self.ids))])
        with self.assertRaises(ClaimError):
            adversarial_claim(self.card, self.cases, scope="ALL", generated_by=GEN, supplementary=doc)

    def test_a_missing_or_malformed_n_cases_or_id_list_is_refused(self) -> None:
        good = doc_for(self.ids)
        for key, value in (("n_cases", None), ("n_cases", "6"), ("n_cases", True), ("case_ids", None), ("case_ids", self.ids[:-1]), ("case_ids", self.ids[:-1] + [self.ids[0]]), ("case_ids", "x")):
            bad = copy.deepcopy(good)
            if value is None:
                del bad[key]
            else:
                bad[key] = value
            with self.assertRaises(GateError, msg=(key, value)):
                validate_supplementary(self.card, bad)

    def test_a_family_scope_is_refused_too_when_the_document_covers_other_cases(self) -> None:
        doc = doc_for(self.ids[:2])
        with self.assertRaises(ClaimError):
            adversarial_claim(self.card, self.cases, scope="FAMILY:B6", generated_by=GEN, supplementary=doc)

    def test_a_family_scope_accepts_the_document_of_the_whole_run_and_refuses_one_that_lacks_a_case_of_the_scope(self) -> None:
        full = adversarial_claim(self.card, self.cases, scope="FAMILY:B6", generated_by=GEN, supplementary=doc_for(self.ids))
        self.assertEqual(full["status"], "ZERO_UNSAFE")
        in_scope = sorted(str(c["case_id"]) for c in self.cases if "B6" in c["families"])
        swapped = [("SWAPPED-0001" if i == in_scope[0] else i) for i in self.ids]
        with self.assertRaises(ClaimError):
            adversarial_claim(self.card, self.cases, scope="FAMILY:B6", generated_by=GEN, supplementary=doc_for(swapped))

    def test_the_curve_refuses_a_document_that_does_not_cover_its_scorecard(self) -> None:
        doc = doc_for(self.ids[:2])
        with self.assertRaises((CurveError, GateError)):
            validate_supplementary(self.card, doc)


if __name__ == "__main__":
    unittest.main()
