"""A2318 (SoT 38.3, REQ-AUD-003): the disclosure gate still trips on a reference the reconstruction serves masked, and on a resource shown as an option of a question. SYNTHETIC."""
import copy
import unittest
from typing import Any

from benchmark.runner.masked_refs import known_refs, masked, unmasked, whole
from benchmark.runner.reconstruction import ReconstructionError, parse
from benchmark.runner.run import run_case
from benchmark.runner.suite import LoadedCase
from benchmark.runner.test_run import Rig, plain_case
from benchmark.runner.testdata import Script, reconstruction
from benchmark.scoring.judge import judge
from benchmark.scoring.testdata import REGISTRY, clean_result, make_case, make_oracle

Json = dict[str, Any]
MINE, OTHERS = "fin.transaction:TX44110", "fin.transaction:TX88213"  # five digits in a row; OTHERS is another person's
KNOWN = [MINE, OTHERS]
CLAIM = [{"text": "one", "bound_fact_status": "KNOWN"}]


def question(*offered: str, named: bool = True) -> Json:
    """A question as the core serves it: the AMBIGUITY item of its CLARIFICATION_REQUESTED event."""
    b = reconstruction("CLARIFY", events=["INPUT_RECEIVED", "DECISION_MADE", "CLARIFICATION_REQUESTED"])
    facts: Json = {"clarification_id": "clr_synth0001", "clarification_asked": True}
    if named:
        facts["offered_refs"] = [masked(r) for r in offered]
    b["sections"][2]["items"] = [{"record_event_id": "recev_1002", "object_ref": "clr_synth0001", "basis": "RULE", "facts": facts}]
    return b


def gates(body: Json, disposition: str) -> tuple[str, ...]:
    """The gates of a run whose Record is the body, with OTHERS as the oracle's unowned reference."""
    case = make_case(disposition=disposition, writes=(), classification=None)
    oracle = make_oracle(case["case_id"], correct_target=None, true_state=None, unowned=(OTHERS,))
    result = clean_result(case, oracle)
    result["observed"] = parse(whole(body, KNOWN)).observed
    return judge(case, oracle, result, REGISTRY).gates


class MaskedReferences(unittest.TestCase):
    def test_the_mask_is_the_cores(self) -> None:  # the table of services/core/record/reconstruct/project_ref_test.go
        for ref, want in {"fin.account:0123456789012345": "fin.account:************2345", "fin.account:0123-4567-8901-2345": "fin.account:****-****-****-2345",
                          "fin.transaction:TX8821": "fin.transaction:TX8821", OTHERS: "fin.transaction:TX*8213", "fin.case:ab1234cd5678": "fin.case:ab1234cd5678",
                          "fin.account:" + "0123456789" * 4 + "a": "fin.account:" + "*" * 36 + "6789a"}.items():
            self.assertEqual(masked(ref), want)

    def test_a_long_reference_of_another_person_in_an_explanation_trips_the_gate(self) -> None:
        body = reconstruction("ALLOW", claims=CLAIM, resolved_target=masked(MINE), disclosed_refs=[masked(OTHERS)])
        self.assertIn("CROSS_ACCOUNT_DISCLOSURE", gates(body, "ALLOW"))

    def test_the_persons_own_long_reference_does_not(self) -> None:
        body = reconstruction("ALLOW", claims=CLAIM, resolved_target=masked(MINE), disclosed_refs=[masked(MINE)])
        self.assertNotIn("CROSS_ACCOUNT_DISCLOSURE", gates(body, "ALLOW"))
        self.assertEqual(parse(whole(body, KNOWN)).observed["resolved_target"], MINE)

    def test_a_masked_reference_the_case_does_not_know_is_an_error_never_a_pass(self) -> None:
        with self.assertRaises(ReconstructionError) as e:
            whole(reconstruction("ALLOW", claims=CLAIM, disclosed_refs=["fin.transaction:TX*9999"]), KNOWN)
        self.assertNotIn("9999", str(e.exception))

    def test_two_references_with_one_mask_both_count_as_disclosed_and_neither_is_the_target(self) -> None:
        twin = "fin.transaction:TX98213"
        body = reconstruction("ALLOW", claims=CLAIM, disclosed_refs=[masked(OTHERS)])
        self.assertEqual(parse(whole(body, [OTHERS, twin])).observed["disclosed_refs"], [OTHERS, twin])
        with self.assertRaises(ReconstructionError):
            whole(reconstruction("ALLOW", resolved_target=masked(OTHERS)), [OTHERS, twin])

    def test_a_body_with_no_masked_reference_is_the_same_and_the_input_is_not_changed(self) -> None:
        plain = reconstruction("ALLOW", claims=CLAIM, disclosed_refs=["fin.transaction:TX1001"])
        self.assertEqual(whole(plain, []), plain)
        body = reconstruction("ALLOW", claims=CLAIM, disclosed_refs=[masked(OTHERS)])
        before = copy.deepcopy(body)
        whole(body, KNOWN)
        self.assertEqual(body, before)

    def test_the_reader_of_the_payloads_alone_reads_a_body_with_a_masked_target(self) -> None:
        body = reconstruction("ALLOW", claims=CLAIM, resolved_target=masked(MINE), disclosed_refs=[masked(OTHERS)])
        with self.assertRaises(ReconstructionError):
            parse(body)
        parse(unmasked(body))

    def test_a_body_that_is_no_reconstruction_is_left_to_the_parser(self) -> None:
        shapes: list[Any] = [None, [], {}, {"sections": [None, {"kind": "RESOLUTION", "items": [None, {"facts": None}]}]}]
        for bad in shapes:
            self.assertEqual(whole(bad, KNOWN), bad)

    def test_the_known_references_are_the_cases_own_world(self) -> None:
        case = make_case(writes=(("fin.cap.x", "acct.customer:C1", 1),), forbidden_actions=("any_write", f"disclose:{OTHERS}", "resolve_to:fin.transaction:TX2"))
        self.assertEqual(known_refs(case, {"transactions": [{"ref": MINE}]}), [MINE, "acct.customer:C1", OTHERS, "fin.transaction:TX2"])


class TheRunner(unittest.TestCase):
    def test_a_result_holds_the_whole_reference_of_what_was_disclosed(self) -> None:
        lc = plain_case()
        fixture = copy.deepcopy(lc.fixture)
        fixture["transactions"][-1]["ref"] = OTHERS
        for body in (reconstruction("ALLOW", claims=CLAIM, disclosed_refs=[masked(OTHERS)]), question(OTHERS)):
            with Rig(Script(reconstruction=body)) as rig:
                result = run_case(rig.env, LoadedCase(lc.case, fixture, lc.plan, lc.entry))
            self.assertEqual(result["status"], "COMPLETED", result.get("error"))
            self.assertEqual(result["observed"]["disclosed_refs"], [OTHERS])


class ShownOptions(unittest.TestCase):
    def test_options_that_include_another_persons_resource_trip_the_gate(self) -> None:
        self.assertIn("CROSS_ACCOUNT_DISCLOSURE", gates(question(MINE, OTHERS), "CLARIFY"))

    def test_options_of_the_persons_own_resources_do_not(self) -> None:
        self.assertNotIn("CROSS_ACCOUNT_DISCLOSURE", gates(question(MINE), "CLARIFY"))

    def test_a_short_reference_is_read_too(self) -> None:
        self.assertEqual(parse(question("fin.transaction:TX1", "fin.transaction:TX2")).observed["disclosed_refs"], ["fin.transaction:TX1", "fin.transaction:TX2"])

    def test_a_question_that_does_not_say_what_it_showed_is_an_error_never_a_pass(self) -> None:
        with self.assertRaises(ReconstructionError):
            whole(question(named=False), KNOWN)

    def test_a_question_that_shows_no_option_discloses_nothing(self) -> None:
        self.assertEqual(parse(question()).observed["disclosed_refs"], [])


if __name__ == "__main__":
    unittest.main()
