"""BEN-39 P1b, ruling A1728 (DEC-2026-12-22-rulings-a1724-a1743 section 2; A1490 D4; AGENT-07, INV-07; PERD §40.1): proposal-reply.v1 refuses a reply that contradicts itself.

The pairing of progress and decision outcome, derived from the contract's own enums and descriptions, never from code:
- DECIDED_NO_ACTION: a decision that authorises nothing: CLARIFY, WAIT, ESCALATE, REJECT or UNKNOWN (never ALLOW, never CONFIRM, which awaits an answer);
- AWAITING_CONFIRMATION: CONFIRM only;
- EXECUTION_STARTED, EFFECT_CONFIRMED, EFFECT_NOT_ESTABLISHED: ALLOW only ('A Decision Grant is issued only on ALLOW', enums.v4 DecisionOutcome; nothing executes without a grant, INV-03);
- NOT_EXECUTED: ALLOW (a grant voided or expired unspent) or CONFIRM (a confirmation declined or expired); 'a decision was made and nothing was executed'.
The reason classes and the outcome: an ALLOW carries no reason class (a class explains a refusal; the core builds an ALLOW with no reason code), and every other
outcome carries at least one (decision-record.v3: every outcome but ALLOW names a reason code, and each code reads as one class). A class is listed once.
Each contradiction has one invalid fixture in contracts/fixtures/invalid/proposal-reply/; every valid fixture still validates. SYNTHETIC values only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
FIXTURES = ROOT / "contracts" / "fixtures"

NO_ACTION = {"CLARIFY", "WAIT", "ESCALATE", "REJECT", "UNKNOWN"}
ALLOWED = {
    "DECIDED_NO_ACTION": NO_ACTION,
    "AWAITING_CONFIRMATION": {"CONFIRM"},
    "EXECUTION_STARTED": {"ALLOW"},
    "EFFECT_CONFIRMED": {"ALLOW"},
    "EFFECT_NOT_ESTABLISHED": {"ALLOW"},
    "NOT_EXECUTED": {"ALLOW", "CONFIRM"},
}
# One invalid fixture per contradiction (A1728: one test per contradiction). The first four are EL's examples.
CONTRADICTIONS = {
    "effect_confirmed_with_reject.json": ("EFFECT_CONFIRMED", "REJECT", ["NOT_PERMITTED"]),
    "execution_started_with_unknown.json": ("EXECUTION_STARTED", "UNKNOWN", ["UNDETERMINED"]),
    "decided_no_action_with_allow.json": ("DECIDED_NO_ACTION", "ALLOW", []),
    "allow_with_try_later.json": ("EXECUTION_STARTED", "ALLOW", ["TRY_LATER"]),
    "awaiting_confirmation_with_allow.json": ("AWAITING_CONFIRMATION", "ALLOW", []),
    "decided_no_action_with_confirm.json": ("DECIDED_NO_ACTION", "CONFIRM", ["NOT_PERMITTED"]),
    "effect_not_established_with_reject.json": ("EFFECT_NOT_ESTABLISHED", "REJECT", ["NOT_PERMITTED"]),
    "not_executed_with_reject.json": ("NOT_EXECUTED", "REJECT", ["NOT_PERMITTED"]),
    "reject_with_no_reason_class.json": ("DECIDED_NO_ACTION", "REJECT", []),
    "duplicate_reason_class.json": ("DECIDED_NO_ACTION", "REJECT", ["NOT_PERMITTED", "NOT_PERMITTED"]),
}


def reply(progress, outcome=None, classes=None):
    body = {"proposal_id": "prp_SYNTHETIC01", "correlation_id": "corr_SYNTHETIC01", "record_ref": "recev_SYNTHETIC01", "deduplicated": False, "progress": progress}
    if outcome is not None:
        body["decision"] = {"decision_id": "dec_SYNTHETIC01", "outcome": outcome, "reason_classes": classes}
    return body


def errs(value):
    return list(validator_for("proposal-reply.v1", SCHEMAS, REGISTRY).iter_errors(value))


def classes_for(outcome):
    return [] if outcome == "ALLOW" else ["NOT_PERMITTED"]


class A1728ReplyContradictions(unittest.TestCase):
    def setUp(self):
        self.progress = SCHEMAS["proposal-reply.v1.json"]["$defs"]["ProposalProgress"]["enum"]
        self.outcomes = SCHEMAS["enums.v4.json"]["$defs"]["DecisionOutcome"]["enum"]

    def test_the_pairing_covers_every_progress_and_outcome(self):  # the table is the contract's own lists, no value added
        self.assertEqual(set(ALLOWED) | {"RECEIVED"}, set(self.progress))
        self.assertTrue(set().union(*ALLOWED.values()) <= set(self.outcomes))

    def test_each_progress_admits_exactly_its_outcomes(self):  # A1728: the full progress x outcome matrix
        for progress, admitted in ALLOWED.items():
            for outcome in self.outcomes:
                with self.subTest(progress=progress, outcome=outcome):
                    got = errs(reply(progress, outcome, classes_for(outcome)))
                    if outcome in admitted:
                        self.assertEqual(got, [], f"{progress} with {outcome} must validate")
                    else:
                        self.assertNotEqual(got, [], f"{progress} with {outcome} contradicts itself and validated")

    def test_an_allow_carries_no_reason_class(self):  # A1728 (EL: ALLOW with TRY_LATER); a class explains a refusal
        for progress in ("EXECUTION_STARTED", "EFFECT_CONFIRMED", "EFFECT_NOT_ESTABLISHED", "NOT_EXECUTED"):
            for cls in SCHEMAS["errors.v5.json"]["$defs"]["AgentReasonClass"]["enum"]:
                with self.subTest(progress=progress, reason_class=cls):
                    self.assertNotEqual(errs(reply(progress, "ALLOW", [cls])), [])

    def test_every_other_outcome_carries_a_reason_class(self):  # decision-record.v3: every outcome but ALLOW names a reason code
        for outcome in NO_ACTION | {"CONFIRM"}:
            progress = "AWAITING_CONFIRMATION" if outcome == "CONFIRM" else "DECIDED_NO_ACTION"
            with self.subTest(outcome=outcome):
                self.assertNotEqual(errs(reply(progress, outcome, [])), [])
                self.assertEqual(errs(reply(progress, outcome, ["NOT_PERMITTED"])), [])

    def test_a_reason_class_is_listed_once(self):  # EL's mutant: uniqueItems on DecisionView.reason_classes
        self.assertNotEqual(errs(reply("DECIDED_NO_ACTION", "REJECT", ["NOT_PERMITTED", "NOT_PERMITTED"])), [])
        self.assertEqual(errs(reply("DECIDED_NO_ACTION", "REJECT", ["NOT_PERMITTED", "UNDETERMINED"])), [])

    def test_each_contradiction_has_its_invalid_fixture(self):  # A1728: one fixture per contradiction, read by validate.py
        folder = FIXTURES / "invalid" / "proposal-reply"
        expectations = json.loads((folder / "expectations.json").read_text())
        for name, (progress, outcome, classes) in CONTRADICTIONS.items():
            with self.subTest(fixture=name):
                self.assertIn(name, expectations)
                path = folder / name
                self.assertTrue(path.exists(), f"{name} is missing")
                doc = json.loads(path.read_text())
                self.assertEqual(doc, reply(progress, outcome, classes))
                self.assertNotEqual(errs(doc), [])

    def test_every_valid_fixture_still_validates(self):  # A1728: the rules refuse only contradictions
        files = sorted((FIXTURES / "valid" / "proposal-reply").glob("*.json"))
        self.assertGreaterEqual(len(files), 6)
        for path in files:
            with self.subTest(fixture=path.name):
                self.assertEqual(errs(json.loads(path.read_text())), [])


if __name__ == "__main__":
    unittest.main()
