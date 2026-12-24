"""EXE-18 (A1857, A1858, A1868, A1883, A1884; PERD REQ-TRU-010, section 27.2; INV-14, AGENT-15): pack.v3 minor 3.1 adds the archetype DELIVER_HANDOFF and an optional `handoff` object. A pack
written at 3.0 stays valid and unchanged, and carries neither. SYNTHETIC fixtures only (AGENT-25).
Usage: python3 -I tools/contracts/test_exe18_pack_v3_handoff.py"""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
VALID = FIXTURES / "valid" / "pack.v3"


def errs(doc: dict) -> list:
    return list(validator_for("pack.v3", SCHEMAS, REGISTRY).iter_errors(doc))


def base() -> dict:
    return json.loads((VALID / "synthetic_handoff.json").read_text(encoding="utf-8"))


class HandoffContract(unittest.TestCase):
    def refused(self, **change) -> None:
        doc = base()
        for k, v in change.items():
            if v is None:
                del doc["handoff"][k]
            else:
                doc["handoff"][k] = v
        self.assertNotEqual(errs(doc), [], change)

    def test_a_pack_with_a_handoff_is_valid_at_minor_one(self) -> None:
        doc = base()
        self.assertEqual(errs(doc), [])
        self.assertEqual(doc["schema_version"], "3.1")

    def test_a_pack_at_minor_zero_is_unchanged_and_carries_no_handoff(self) -> None:
        self.assertEqual(errs(json.loads((VALID / "synthetic_fintech.json").read_text(encoding="utf-8"))), [])
        doc = base()
        doc["schema_version"] = "3.0"
        self.assertNotEqual(errs(doc), [])
        del doc["handoff"]
        self.assertNotEqual(errs(doc), [], "DELIVER_HANDOFF belongs to 3.1")
        doc["archetype_bindings"] = [b for b in doc["archetype_bindings"] if b["archetype"] != "DELIVER_HANDOFF"]
        self.assertEqual(errs(doc), [])

    def test_the_two_replaced_archetypes_stay_readable(self) -> None:
        doc = base()
        for kind in ("CREATE_WORK_ITEM", "ROUTE_WORK_ITEM", "APPEND_EVIDENCE", "LOG_REFERENCE", "DELIVER_HANDOFF"):
            doc["archetype_bindings"][0]["archetype"] = kind
            self.assertEqual(errs(doc), [], kind)

    def test_destinations_are_a_non_empty_set_of_two_neutral_words(self) -> None:
        for bad in ([], ["CONSOLE", "CONSOLE"], ["CHAT_PRODUCT"], ["console"], "CONSOLE"):
            self.refused(destinations=bad)
        for good in (["CONSOLE"], ["CONNECTOR"], ["CONNECTOR", "CONSOLE"]):
            doc = base()
            doc["handoff"]["destinations"] = good
            self.assertEqual(errs(doc), [], good)

    def test_terminal_statuses_are_there_exactly_when_the_destination_has_a_status(self) -> None:
        self.refused(terminal_statuses=None)
        self.refused(terminal_statuses=[])
        self.refused(terminal_statuses=[""])
        self.refused(terminal_statuses=["DONE", "DONE"])
        self.refused(destination_has_status=False)
        self.refused(destination_has_status=None)
        doc = base()
        doc["handoff"]["destination_has_status"] = False
        del doc["handoff"]["terminal_statuses"]
        self.assertEqual(errs(doc), [])

    def test_steps_are_unique_capability_references_and_nothing_else(self) -> None:
        step = base()["handoff"]["steps"][0]
        self.refused(steps=[step, copy.deepcopy(step)])
        self.refused(steps=[{**step, "archetype": "DELIVER_HANDOFF"}])
        self.refused(steps=[step["capability_id"]])
        self.refused(steps=None)

    def test_a_handoff_names_no_owner_queue_priority_category_service_level_or_channel(self) -> None:  # A1854, A1867
        for member in ("owner", "queue", "priority", "category", "service_level", "channel"):
            self.refused(**{member: "x"})


if __name__ == "__main__":
    unittest.main()
