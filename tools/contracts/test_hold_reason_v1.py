"""TRU-14 (A2381, O3, O9; AGENT-15; REQ-TRU-010, REQ-STM-001): hold-reason.v1, the closed list of reasons a held action carries.

What is proved here, against the schema and never against code:
- the list is exactly the ten reasons the Founder approved, in that order, and a word outside it is refused;
- no word of it is a core reason code of enums.v6 (a hold reason is not a refusal reason), so one list cannot stand for the other;
- INVENTORY.md has the migration note.
SYNTHETIC values only (AGENT-25)."""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
HOLD_REASONS = [
    "WAITING_FOR_EXTERNAL_CONDITION",
    "AWAITING_CLARIFICATION",
    "AWAITING_AUTHENTICATED_CONFIRMATION",
    "STATE_CONFLICT",
    "EXECUTION_OUTCOME_UNKNOWN",
    "DEPENDENCY_UNAVAILABLE",
    "EVIDENCE_PROVENANCE_UNRESOLVED",
    "AWAITING_AUTHORITY",
    "AWAITING_HUMAN_OWNERSHIP",
    "OPERATOR_STOP",
]


def errs(value):
    return list(validator_for("hold-reason.v1", SCHEMAS, REGISTRY, "HoldReason").iter_errors(value))


class HoldReasonV1(unittest.TestCase):
    def test_the_list_is_exactly_the_ten_approved_reasons_in_order(self):
        self.assertEqual(SCHEMAS["hold-reason.v1.json"]["$defs"]["HoldReason"]["enum"], HOLD_REASONS)

    def test_each_reason_is_accepted_and_nothing_else_is(self):
        for word in HOLD_REASONS:
            with self.subTest(word):
                self.assertEqual(errs(word), [])
        for word in ("", "HOLD", "operator_stop", "OPERATOR_STOP ", "KILL_SWITCH", "EVALUATION_FAILED", None, 7):
            with self.subTest(repr(word)):
                self.assertNotEqual(errs(word), [])

    def test_a_hold_reason_is_never_a_core_reason_code(self):
        core = set(SCHEMAS["enums.v6.json"]["$defs"]["CoreReasonCode"]["enum"])
        self.assertEqual(core & set(HOLD_REASONS), set())

    def test_inventory_has_the_migration_note(self):
        text = (ROOT / "contracts" / "INVENTORY.md").read_text(encoding="utf-8")
        self.assertIn("hold-reason.v1.json", text)
        self.assertIn("Migration note (AGENT-15), the reasons of a held action", text)


if __name__ == "__main__":
    unittest.main()
