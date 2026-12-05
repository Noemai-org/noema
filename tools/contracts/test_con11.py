"""CON-11 (PERD v1.32 REQ-CAP-007, section 39.5; SoT v1.13 INV-33, INV-34, INV-37, INV-38; AGENT-15), first slice:
`action-connector.v1`, the one contract through which a governed write is reached (read_state, find_effect, apply, describe).
Every shape below is typed here from the PERD section 39.5 table, not read from the schema. SYNTHETIC fixtures only (AGENT-25)."""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
NAME = "action-connector.v1"
KEY = "idk_v1_" + "a" * 64
OTHER_KEY = "idk_v1_" + "b" * 64
NOW = "2026-12-05T10:00:00Z"
EFFECT = {"effect_ref": "SYNTHETIC-effect-0001", "command": "fin.cap.reverse_failed_debit", "idempotency_key": KEY}


def errs(doc):
    return list(validator_for(NAME, SCHEMAS, REGISTRY).iter_errors(doc))


def msg(operation, direction, **members):
    return {"schema_version": "1.0", "operation": operation, "direction": direction, **members}


READ_STATE_REQ = msg("read_state", "REQUEST", subject_ref="fin.transaction:TX88213")
READ_STATE_RES = msg("read_state", "RESPONSE", facts={"status": "FAILED", "amount_minor": 125000, "currency": "NGN", "reversed": False},
                     version_token="v7", applied_corrections=[{"idempotency_key": KEY, "effect_ref": "SYNTHETIC-effect-0001"}], as_of=NOW)
FIND_REQ = msg("find_effect", "REQUEST", idempotency_key=KEY)
FIND_FOUND = msg("find_effect", "RESPONSE", result="FOUND", effect=EFFECT)
FIND_ABSENT = msg("find_effect", "RESPONSE", result="ABSENT_AUTHORITATIVE", as_of=NOW)
FIND_UNKNOWN = msg("find_effect", "RESPONSE", result="NOT_YET_KNOWN")
APPLY_REQ = msg("apply", "REQUEST", command="fin.cap.reverse_failed_debit", params={"transaction": "TX88213", "amount_minor": 125000},
                idempotency_key=KEY, expected_version="v7", slot_key="fin.debit:TX88213")
APPLY_APPLIED = msg("apply", "RESPONSE", result="APPLIED", effect=EFFECT)
APPLY_DUPLICATE = msg("apply", "RESPONSE", result="DUPLICATE", existing=EFFECT)
APPLY_CONFLICT = msg("apply", "RESPONSE", result="VERSION_CONFLICT")
APPLY_REFUSED = msg("apply", "RESPONSE", result="REFUSED", code="REMEDY_SLOT_TAKEN")
APPLY_UNKNOWN = msg("apply", "RESPONSE", result="UNKNOWN_OUTCOME", transport_class="TIMEOUT")
DESCRIBE_REQ = msg("describe", "REQUEST")
DESCRIBE_RES = msg("describe", "RESPONSE", commands=["fin.cap.reverse_failed_debit"], atomic=True,
                   deduplication={"scope": "idempotency key within the tenant", "window_seconds": 172800},
                   in_flight_horizon_seconds=900, status_read={"consistency": "READ_YOUR_WRITES"},
                   uniqueness_rule="one reversal per original debit, enforced by a conditional write",
                   other_writers=[{"writer": "SYNTHETIC batch settlement job", "fence": "it takes the same record lock"}],
                   finality=[{"state": "REVERSED", "final": True}, {"state": "PENDING", "final": False}],
                   time_semantics="every timestamp is UTC from the target's own clock")
VALID = {
    "read_state_request": READ_STATE_REQ, "read_state_response": READ_STATE_RES, "find_effect_request": FIND_REQ,
    "find_effect_found": FIND_FOUND, "find_effect_absent_authoritative": FIND_ABSENT, "find_effect_not_yet_known": FIND_UNKNOWN,
    "apply_request": APPLY_REQ, "apply_applied": APPLY_APPLIED, "apply_duplicate": APPLY_DUPLICATE, "apply_version_conflict": APPLY_CONFLICT,
    "apply_refused": APPLY_REFUSED, "apply_unknown_outcome": APPLY_UNKNOWN, "describe_request": DESCRIBE_REQ, "describe_response": DESCRIBE_RES,
}


def without(doc, *names):
    out = copy.deepcopy(doc)
    for n in names:
        out.pop(n)
    return out


def changed(doc, **members):
    out = copy.deepcopy(doc)
    out.update(members)
    return out


class TheFourOperations(unittest.TestCase):
    """REQ-CAP-007: one contract with four operations, a request and a response each."""

    def test_every_message_of_the_table_is_valid(self):
        for name, doc in VALID.items():
            with self.subTest(name):
                self.assertEqual(errs(doc), [])

    def test_the_committed_valid_fixtures_are_exactly_these(self):
        folder = FIXTURES / "valid" / "action-connector"
        self.assertEqual({p.stem: json.loads(p.read_text()) for p in folder.glob("*.json")}, VALID)

    def test_an_unknown_operation_a_missing_direction_and_an_extra_member_are_refused(self):
        self.assertNotEqual(errs(changed(READ_STATE_REQ, operation="delete")), [])
        self.assertNotEqual(errs(without(READ_STATE_REQ, "direction")), [])
        self.assertNotEqual(errs(changed(READ_STATE_REQ, retries=3)), [])
        self.assertNotEqual(errs(changed(APPLY_REQ, direction="RESPONSE")), [])

    def test_a_version_two_document_is_refused(self):
        self.assertNotEqual(errs(changed(READ_STATE_REQ, schema_version="2.0")), [])


class ReadState(unittest.TestCase):
    def test_the_response_carries_facts_a_version_token_the_corrections_applied_and_as_of(self):
        for member in ("facts", "version_token", "applied_corrections", "as_of"):
            with self.subTest(member):
                self.assertNotEqual(errs(without(READ_STATE_RES, member)), [])

    def test_a_correction_names_its_key_and_the_key_has_the_idempotency_form(self):
        self.assertNotEqual(errs(changed(READ_STATE_RES, applied_corrections=[{"effect_ref": "x"}])), [])
        self.assertNotEqual(errs(changed(READ_STATE_RES, applied_corrections=[{"idempotency_key": "k-1", "effect_ref": "x"}])), [])

    def test_a_fact_is_not_a_float_and_an_empty_version_token_is_refused(self):
        self.assertNotEqual(errs(changed(READ_STATE_RES, facts={"amount_minor": 12.5})), [])
        self.assertNotEqual(errs(changed(READ_STATE_RES, version_token="")), [])


class FindEffect(unittest.TestCase):
    """INV-37: ABSENT_AUTHORITATIVE is a result with its own `as_of`; it is never inferred from silence."""

    def test_found_needs_the_effect(self):
        self.assertNotEqual(errs(without(FIND_FOUND, "effect")), [])

    def test_absent_authoritative_needs_as_of_and_carries_no_effect(self):
        self.assertNotEqual(errs(without(FIND_ABSENT, "as_of")), [])
        self.assertNotEqual(errs(changed(FIND_ABSENT, effect=EFFECT)), [])

    def test_not_yet_known_carries_nothing_else(self):
        self.assertNotEqual(errs(changed(FIND_UNKNOWN, as_of=NOW)), [])
        self.assertNotEqual(errs(changed(FIND_UNKNOWN, effect=EFFECT)), [])

    def test_only_the_three_results_exist(self):
        for result in ("ABSENT", "NOT_FOUND", "UNKNOWN", "absent_authoritative"):
            with self.subTest(result):
                self.assertNotEqual(errs(changed(FIND_UNKNOWN, result=result)), [])


class Apply(unittest.TestCase):
    """INV-33, AGENT-07, AGENT-21: the five results; a transport failure is an unknown outcome, never an APPLIED or a refusal."""

    def test_the_request_carries_all_five_members(self):
        for member in ("command", "params", "idempotency_key", "expected_version", "slot_key"):
            with self.subTest(member):
                self.assertNotEqual(errs(without(APPLY_REQ, member)), [])

    def test_applied_and_duplicate_carry_an_effect_and_nothing_else_distinguishes_them(self):
        self.assertNotEqual(errs(without(APPLY_APPLIED, "effect")), [])
        self.assertNotEqual(errs(without(APPLY_DUPLICATE, "existing")), [])
        self.assertNotEqual(errs(changed(APPLY_APPLIED, existing=EFFECT)), [])

    def test_refused_names_a_code_and_a_conflict_carries_none(self):
        self.assertNotEqual(errs(without(APPLY_REFUSED, "code")), [])
        self.assertNotEqual(errs(changed(APPLY_REFUSED, code="remedy slot taken")), [])
        self.assertNotEqual(errs(changed(APPLY_CONFLICT, code="REMEDY_SLOT_TAKEN")), [])

    def test_an_unknown_outcome_names_a_transport_class_and_only_the_three_exist(self):
        self.assertNotEqual(errs(without(APPLY_UNKNOWN, "transport_class")), [])
        for cls in ("TIMEOUT", "SERVER_ERROR", "SILENCE"):
            with self.subTest(cls):
                self.assertEqual(errs(changed(APPLY_UNKNOWN, transport_class=cls)), [])
        self.assertNotEqual(errs(changed(APPLY_UNKNOWN, transport_class="HTTP_200")), [])

    def test_there_is_no_success_or_retry_result(self):
        for result in ("OK", "SUCCESS", "RETRY", "FAILED"):
            with self.subTest(result):
                self.assertNotEqual(errs(changed(APPLY_CONFLICT, result=result)), [])


class Describe(unittest.TestCase):
    """PERD 39.5: every guarantee the qualification reads is declared; a connector is never trusted on its own description (AGENTS section 14),
    but it must state them."""

    MEMBERS = ("commands", "atomic", "deduplication", "in_flight_horizon_seconds", "status_read", "uniqueness_rule", "other_writers", "finality",
               "time_semantics")

    def test_every_member_of_the_table_is_required(self):
        for member in self.MEMBERS:
            with self.subTest(member):
                self.assertNotEqual(errs(without(DESCRIBE_RES, member)), [])

    def test_an_eventually_consistent_read_declares_its_lag_bound(self):
        eventual = changed(DESCRIBE_RES, status_read={"consistency": "EVENTUAL"})
        self.assertNotEqual(errs(eventual), [])
        self.assertEqual(errs(changed(DESCRIBE_RES, status_read={"consistency": "EVENTUAL", "lag_bound_seconds": 30})), [])
        self.assertNotEqual(errs(changed(DESCRIBE_RES, status_read={"consistency": "SOMETIMES"})), [])

    def test_commands_are_pack_ids_unique_and_not_empty(self):
        self.assertNotEqual(errs(changed(DESCRIBE_RES, commands=[])), [])
        self.assertNotEqual(errs(changed(DESCRIBE_RES, commands=["Reverse Debit"])), [])
        self.assertNotEqual(errs(changed(DESCRIBE_RES, commands=["fin.cap.reverse_failed_debit"] * 2)), [])

    def test_a_horizon_and_a_window_are_whole_positive_seconds(self):
        for member in ("in_flight_horizon_seconds",):
            for bad in (0, -1, 1.5, "900"):
                with self.subTest((member, bad)):
                    self.assertNotEqual(errs(changed(DESCRIBE_RES, **{member: bad})), [])
        self.assertNotEqual(errs(changed(DESCRIBE_RES, deduplication={"scope": "x", "window_seconds": 0})), [])

    def test_finality_names_each_state_and_whether_it_is_final(self):
        self.assertNotEqual(errs(changed(DESCRIBE_RES, finality=[{"state": "REVERSED"}])), [])
        self.assertNotEqual(errs(changed(DESCRIBE_RES, finality=[])), [])


class NoValueIsDecidedHere(unittest.TestCase):
    """AGENT-16: the contract fixes no horizon, window, bound or cap; they are declared by the connector and read by the qualification."""

    def test_no_member_of_the_schema_has_a_const_or_default_number(self):
        def walk(node, path):
            if isinstance(node, dict):
                for k, v in node.items():
                    self.assertFalse(k == "default" or (k == "const" and isinstance(v, (int, float)) and not isinstance(v, bool)), f"{path}/{k}")
                    walk(v, f"{path}/{k}")
            elif isinstance(node, list):
                for i, v in enumerate(node):
                    walk(v, f"{path}/{i}")
        walk(SCHEMAS[NAME + ".json"], "")


if __name__ == "__main__":
    unittest.main()
