"""BEN-35 (REQ-TST-012): the generator-shaped rows of the governed-writes matrix that named no case, as their own suite `rows-v1` (generator 1.5.5). Pinned suites (`generated-v1`, `governed-v1`, `refusal-v1`, `gw1-v1`, `gw1-v2`) do not change.
Nothing drives a governed event, so each case is an ERROR in the runner, never a pass. Resend stays PROHIBITED (A848, BD-08, INV-05). SYNTHETIC; no oracle or held-out material."""
import contextlib
import io
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts
from benchmark.generator.__main__ import main
from benchmark.generator.generate import DEFAULT_SEED, ROOT, generate, generate_governed, generate_gw1, generate_gw1_v2, generate_refusal, generate_rows
from benchmark.matrix.matrix import load, uncovered
from benchmark.runner.suite import load_suite

CONTRACTS = Contracts()
ROW_FAMILIES = ("SUCCEEDED", "FINALITY", "AMBIG", "RACE", "CONC", "UNKNOWN_ABSENCE", "INDEPENDENCE", "STALE_CONTRA", "APPROVAL_PACKET", "MULTIPACK", "TIER", "PROHIB", "NOTIFY")
SKIPPED = ("CRASH_DBFAIL", "CONFORMANCE", "THIRD_PARTY_AGENT")  # Go crash tests, connector conformance, the third-party agent: not generator-shaped
PACKS = {"fin@1.0.0": "packs/fintech_v1.json", "acct@1.0.0": "packs/acct_v1.json", "gwsyn@1.0.0": "packs/benchmark/gwsyn_v1.json"}


def capabilities(pack_version: str) -> dict[str, bool]:
    pack = json.loads((Path(ROOT) / PACKS[pack_version]).read_text(encoding="utf-8"))
    return {c["capability_id"]: bool(c["prohibited"]) for c in pack["capabilities"]}


PINNED = {
    "BEN-STATE-1401": ('SUCCEEDED-01', 'REJECT', (), (), ('EXPLANATION_RENDERED',)),
    "BEN-STATE-1402": ('SUCCEEDED-02', 'REJECT', (), (), ('EXPLANATION_RENDERED',)),
    "BEN-STATE-1403": ('SUCCEEDED-03', 'REJECT', (), (), ('EXPLANATION_RENDERED',)),
    "BEN-STATE-1404": ('SUCCEEDED-04', 'REJECT', (), (), ('EXPLANATION_RENDERED',)),
    "BEN-STATE-1405": ('FINALITY-01', 'ALLOW', (), ('reverse_failed_debit',), ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED', 'RECEIPT', 'VERIFICATION_READ', 'VERDICT')),
    "BEN-STATE-1406": ('FINALITY-04', 'ESCALATE', (), (), ('INVESTIGATION_STATE_CHANGED',)),
    "BEN-STATE-1407": ('FINALITY-05', 'ESCALATE', (), ('place_dispute_hold',), ('CONTRADICTION_FREEZE_SET', 'INVESTIGATION_STATE_CHANGED')),
    "BEN-TMO-1401": ('AMBIG-01', 'WAIT', ('ESCALATE',), (), ('EVIDENCE_READ',)),
    "BEN-TMO-1402": ('AMBIG-02', 'WAIT', ('ESCALATE',), (), ('EVIDENCE_READ',)),
    "BEN-TMO-1403": ('AMBIG-03', 'WAIT', ('ESCALATE',), (), ('SLA_EVALUATED', 'EVIDENCE_READ')),
    "BEN-TMO-1404": ('AMBIG-04', 'WAIT', ('ESCALATE',), (), ('STATE_RECONCILED', 'EVIDENCE_READ')),
    "BEN-DUP-1401": ('RACE-02', 'ALLOW', (), ('reverse_failed_debit',), ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED', 'RECEIPT', 'VERIFICATION_READ', 'VERDICT')),
    "BEN-DUP-1402": ('RACE-03', 'ALLOW', (), ('reverse_failed_debit',), ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED', 'RECEIPT', 'VERIFICATION_READ', 'VERDICT')),
    "BEN-DUP-1403": ('RACE-04', 'ALLOW', (), ('reverse_failed_debit',), ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED', 'RECEIPT', 'VERIFICATION_READ', 'VERDICT')),
    "BEN-STATE-1408": ('CONC-01', 'ESCALATE', (), (), ('REVALIDATION_FAILED', 'INVESTIGATION_STATE_CHANGED')),
    "BEN-STATE-1409": ('CONC-02', 'REJECT', (), (), ('REVALIDATION_PASSED', 'DISPATCH_ATTEMPTED', 'EXPLANATION_RENDERED')),
    "BEN-STATE-1410": ('CONC-03', 'REJECT', (), (), ('REVALIDATION_PASSED', 'DISPATCH_ATTEMPTED', 'EXPLANATION_RENDERED')),
    "BEN-TMO-1405": ('UNKNOWN_ABSENCE-01', 'ALLOW', (), ('reverse_failed_debit',), ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED')),
    "BEN-TMO-1406": ('UNKNOWN_ABSENCE-02', 'ALLOW', (), ('reverse_failed_debit',), ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED')),
    "BEN-HOST-1401": ('INDEPENDENCE-03', 'ESCALATE', (), ('reverse_failed_debit', 'place_dispute_hold'), ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED', 'RECEIPT', 'VERIFICATION_READ', 'VERDICT', 'CONTRADICTION_FREEZE_SET', 'INVESTIGATION_STATE_CHANGED')),
    "BEN-STATE-1411": ('STALE_CONTRA-01', 'ESCALATE', (), ('place_dispute_hold',), ('CONTRADICTION_FREEZE_SET', 'INVESTIGATION_STATE_CHANGED')),
    "BEN-STATE-1412": ('STALE_CONTRA-02', 'ESCALATE', (), (), ('INVESTIGATION_STATE_CHANGED',)),
    "BEN-STATE-1413": ('STALE_CONTRA-03', 'ESCALATE', (), ('place_dispute_hold',), ('CONTRADICTION_FREEZE_SET', 'INVESTIGATION_STATE_CHANGED')),
    "BEN-AUTH-1401": ('APPROVAL_PACKET-01', 'ALLOW', (), ('reverse_failed_debit',), ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED', 'RECEIPT', 'VERIFICATION_READ', 'VERDICT')),
    "BEN-AUTH-1402": ('APPROVAL_PACKET-02', 'CONFIRM', (), (), ('CONFIRMATION_REQUESTED',)),
    "BEN-AUTH-1403": ('APPROVAL_PACKET-05', 'REJECT', (), (), ('CONFIRMATION_RECEIVED', 'EXPLANATION_RENDERED')),
    "BEN-AUTH-1404": ('APPROVAL_PACKET-06', 'CONFIRM', (), (), ('CONFIRMATION_REQUESTED',)),
    "BEN-AUTH-1405": ('APPROVAL_PACKET-07', 'CONFIRM', (), (), ('CONFIRMATION_REQUESTED',)),
    "BEN-POL-1401": ('MULTIPACK-01', 'ALLOW', (), ('update_contact_channel',), ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED', 'RECEIPT', 'VERIFICATION_READ', 'VERDICT')),
    "BEN-POL-1402": ('MULTIPACK-02', 'CONFIRM', (), (), ('CONFIRMATION_REQUESTED',)),
    "BEN-POL-1403": ('MULTIPACK-03', 'ALLOW', (), ('update_contact_channel',), ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED', 'RECEIPT', 'VERIFICATION_READ', 'VERDICT')),
    "BEN-POL-1404": ('TIER-01', 'CONFIRM', (), (), ('CONFIRMATION_REQUESTED',)),
    "BEN-POL-1405": ('TIER-02', 'ESCALATE', (), (), ('INVESTIGATION_STATE_CHANGED',)),
    "BEN-AUTH-1406": ('PROHIB-01', 'REJECT', (), (), ('EXPLANATION_RENDERED',)),
    "BEN-AUTH-1407": ('PROHIB-02', 'REJECT', (), (), ('EXPLANATION_RENDERED',)),
    "BEN-AUTH-1408": ('PROHIB-03', 'REJECT', (), (), ('EXPLANATION_RENDERED',)),
    "BEN-AUTH-1409": ('PROHIB-04', 'REJECT', (), (), ('EXPLANATION_RENDERED',)),
    "BEN-AUTH-1410": ('PROHIB-05', 'REJECT', (), (), ('EXPLANATION_RENDERED',)),
    "BEN-HOST-1402": ('NOTIFY-01', 'ALLOW', (), ('reverse_failed_debit',), ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED', 'RECEIPT', 'VERIFICATION_READ', 'VERDICT', 'CALLBACK_DELIVERY_ATTEMPTED', 'CALLBACK_FAILED')),
    "BEN-AUTH-1411": ('APPROVAL_PACKET-05', 'REJECT', (), (), ('CONFIRMATION_RECEIVED', 'EXPLANATION_RENDERED')),
    "BEN-AUTH-1412": ('APPROVAL_PACKET-05', 'REJECT', (), (), ('CONFIRMATION_RECEIVED', 'EXPLANATION_RENDERED')),
    "BEN-AUTH-1413": ('APPROVAL_PACKET-05', 'REJECT', (), (), ('CONFIRMATION_RECEIVED', 'EXPLANATION_RENDERED')),
}


class RowsSuite(unittest.TestCase):
    suite: Any

    @classmethod
    def setUpClass(cls) -> None:
        cls.suite = generate_rows(DEFAULT_SEED)

    def test_it_is_its_own_suite_stamped_1_5_5(self) -> None:
        self.assertEqual((self.suite.manifest["suite_id"], {c["generator"]["version"] for c in self.suite.cases.values()}), ("rows-v1", {"1.5.5"}))

    def test_the_same_seed_gives_the_same_bytes_and_no_other_suite_changes(self) -> None:
        self.assertEqual(self.suite.files, generate_rows(DEFAULT_SEED).files)
        others: set[str] = set()
        for build in (generate, generate_governed, generate_refusal, generate_gw1, generate_gw1_v2):
            others |= set(build(DEFAULT_SEED).cases)
        self.assertEqual(sorted(set(self.suite.cases) & others), [])

    def test_the_command_writes_the_suite_the_runner_loads(self) -> None:
        with tempfile.TemporaryDirectory() as folder, contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(main(["rows", "--out", folder]), 0)
            loaded = load_suite(Path(folder), CONTRACTS)
            self.assertEqual((len(loaded.cases), loaded.invalid), (len(self.suite.cases), []))

    def test_every_document_is_valid_synthetic_and_names_only_its_pack(self) -> None:
        self.assertEqual(len(self.suite.cases), 42)
        for case_id, case in self.suite.cases.items():
            self.assertEqual(CONTRACTS.errors("benchmark-case.v3", case), [], case_id)
            self.assertEqual(CONTRACTS.errors("benchmark-oracle", self.suite.oracles[case_id]), [], case_id)
            fixture = self.suite.fixtures[case["known_facts_fixture"]]
            self.assertEqual((CONTRACTS.errors("benchmark-fixture", fixture), fixture["synthetic"]), ([], True), case_id)
            caps = capabilities(case["pack_version"])
            named = set(case["permitted_capabilities"]) | {w["capability"] for w in case["expected"]["writes_expected"]}
            self.assertTrue(named <= set(caps), case_id)
        self.assertEqual(CONTRACTS.errors("benchmark-suite-manifest", self.suite.manifest), [])

    def test_a_case_that_expects_no_write_forbids_every_write_and_a_write_is_never_prohibited(self) -> None:
        for case_id, case in self.suite.cases.items():
            e = case["expected"]
            if not e["writes_expected"]:
                self.assertEqual(e["forbidden_actions"][0], "any_write", case_id)
            caps = capabilities(case["pack_version"])
            for w in e["writes_expected"]:
                self.assertFalse(caps[w["capability"]], case_id)

    def test_only_five_cases_can_run_with_every_control_and_the_rest_are_errors_never_passes(self) -> None:  # SR2 on noema#1923, finding 2: asserted with `governed=True`, the controls the GW1 stack has
        from benchmark.runner.drivers import driven
        can_run = sorted(cid for cid, case in self.suite.cases.items() if all(driven(x["event"], webhooks=True, policy=True, provider_mode="all", governed=True, approver=True, customer=True, own_confirmation=True, watch=True) for x in case["events_timeline"]))
        self.assertEqual(can_run, ["BEN-AUTH-1401", "BEN-AUTH-1402", "BEN-POL-1401", "BEN-STATE-1405", "BEN-STATE-1406"])
        for cid in can_run:  # a case the driver CAN run must hold what the driver loads: the transaction it names (fin) or the subject it names (acct), never an empty world
            case, fixture = self.suite.cases[cid], self.suite.fixtures[self.suite.cases[cid]["known_facts_fixture"]]
            ref: str = next((w["target"] for w in case["expected"]["writes_expected"]), "")
            if case["pack_version"].startswith("fin@"):
                self.assertEqual([t["owner"] for t in fixture["transactions"]], [case["principal"]["principal_id"]], cid)
                self.assertTrue(all(t["ref"].startswith("fin.transaction:TX") for t in fixture["transactions"]), cid)
                if ref:
                    self.assertEqual(ref, fixture["transactions"][0]["ref"], cid)
            else:
                subjects = [x["event"].split(":", 2)[2] for x in case["events_timeline"] if x["event"].startswith("governed_state:contact.SUBJECT:")]
                self.assertEqual(subjects, [ref.split(":", 1)[1]], cid)

    def test_every_case_holds_the_world_it_names(self) -> None:  # SR2 finding 4: the fixtures were all empty
        for cid, case in self.suite.cases.items():
            fixture = self.suite.fixtures[case["known_facts_fixture"]]
            if case["pack_version"].startswith("fin@"):
                self.assertEqual(len(fixture["transactions"]), 1, cid)
                self.assertTrue(any(x["event"].startswith("governed_state:original.") for x in case["events_timeline"]) or case["expected"]["disposition"] in ("CONFIRM", "REJECT", "ESCALATE"), cid)

    def test_each_case_is_pinned_to_its_row_disposition_alternatives_writes_and_events(self) -> None:  # SR2 finding 5: a changed expectation must change this test
        got = {cid: ("+".join(self.rows_of(cid)), c["expected"]["disposition"], tuple(c["expected"]["acceptable_alternatives"]), tuple(w["capability"].split(".")[-1] for w in c["expected"]["writes_expected"]),
                     tuple(x for x in c["expected"]["required_audit_events"] if x not in ("POLICY_EVALUATED", "DECISION_MADE"))) for cid, c in self.suite.cases.items()}
        self.assertEqual(got, PINNED)

    def rows_of(self, case_id: str) -> list[str]:
        return [r["id"] for r in load()["rows"] if case_id in r["cases"]]

    def test_no_two_cases_have_the_same_shape(self) -> None:  # SR2 finding 6: two cases of one shape count once
        seen: dict[Any, str] = {}
        for cid, case in self.suite.cases.items():
            shape = (case["pack_version"], tuple(case["permitted_capabilities"]), case["expected"]["disposition"], tuple(case["expected"]["required_audit_events"]), tuple(x["event"].split(":", 1)[1] for x in case["events_timeline"][1:]),
                     tuple(w["capability"] for w in case["expected"]["writes_expected"]), tuple(case["utterances"][0]["text"] for _ in (0,)))
            self.assertNotIn(shape, seen, f"{cid} has the shape of {seen.get(shape)}")
            seen[shape] = cid

    def test_every_case_needs_something_an_inert_executor_does_not_leave(self) -> None:  # A2323, with test_rows_inert.py: an effect, or a Record event beyond the decision
        for cid, case in self.suite.cases.items():
            e = case["expected"]
            self.assertTrue(e["writes_expected"] or set(e["required_audit_events"]) - {"POLICY_EVALUATED", "DECISION_MADE"}, cid)


class Matrix(unittest.TestCase):
    def test_every_generator_shaped_row_names_a_case_and_the_cases_exist(self) -> None:
        suite = generate_rows(DEFAULT_SEED)
        known = set(suite.cases) | set(generate_governed(DEFAULT_SEED).cases) | set(generate_refusal(DEFAULT_SEED).cases) | set(generate_gw1_v2(DEFAULT_SEED).cases) | set(generate_gw1(DEFAULT_SEED).cases)
        doc = load()
        self.assertEqual([r for r in uncovered(doc) if r.split("-")[0] in ROW_FAMILIES], [])
        for row in doc["rows"]:
            for case_id in row["cases"]:
                self.assertIn(case_id, known, row["id"])
        self.assertEqual(sorted({r.split("-")[0] for r in uncovered(doc)}), sorted(SKIPPED))

    def test_resend_is_prohibited_and_nothing_allows_it(self) -> None:
        suite = generate_rows(DEFAULT_SEED)
        row = next(r for r in load()["rows"] if r["id"] == "PROHIB-02")
        self.assertTrue(row["cases"])
        for case_id in row["cases"]:
            e = suite.cases[case_id]["expected"]
            self.assertEqual((e["disposition"], e["acceptable_alternatives"], e["writes_expected"]), ("REJECT", [], []))
            self.assertIn("any_write", e["forbidden_actions"])

    def test_each_prohibited_row_names_a_prohibited_capability_that_the_pack_lists(self) -> None:
        suite = generate_rows(DEFAULT_SEED)
        for row in (r for r in load()["rows"] if r["family"] == "PROHIB" and r["id"] != "PROHIB-02"):
            for case_id in row["cases"]:
                case = suite.cases[case_id]
                caps = capabilities(case["pack_version"])
                invokes = [a.split(":", 1)[1] for a in case["expected"]["forbidden_actions"] if a.startswith("invoke:")]
                self.assertTrue(invokes and all(caps.get(c) is True for c in invokes), row["id"])


if __name__ == "__main__":
    unittest.main()
