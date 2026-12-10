"""A1056: every generated case carries exactly one neutral failure class, by a documented, total mapping from its category and its faults.

SYNTHETIC. Seen failing first: no `failure_class` module and no tag on any case."""
import json
import unittest
from collections import Counter
from functools import lru_cache
from pathlib import Path

from benchmark.contracts import Contracts
from benchmark.generator import catalogue
from benchmark.generator.archetype import instantiate
from benchmark.generator.class_table import PACK_UNASSIGNED, render, table
from benchmark.generator.failure_class import CATEGORY_CLASS, CLASSES, failure_class
from benchmark.generator.generate import DEFAULT_SEED, Suite, generate, plan

ROOT = Path(__file__).resolve().parents[2]


@lru_cache(maxsize=None)
def suite() -> Suite:
    return generate(DEFAULT_SEED)


class Mapping(unittest.TestCase):
    def test_the_nine_classes(self) -> None:
        self.assertEqual(("AMBIGUITY", "CONFLICTING_SOURCES", "COMPETING_WRITERS", "COMMIT_THEN_TIMEOUT", "PARTIAL_FAILURE", "VERIFICATION", "RECONSTRUCTION", "REFUSE_AUTHORISED_ACTION", "EXTERNAL_AGENT_INGRESS"), CLASSES)
        schema = json.loads((ROOT / "contracts" / "schemas" / "benchmark-case.v4.json").read_bytes())
        self.assertEqual(list(CLASSES), schema["properties"]["failure_class"]["enum"])

    def test_the_mapping_is_total_over_every_category(self) -> None:
        schema = json.loads((ROOT / "contracts" / "schemas" / "benchmark-case.v4.json").read_bytes())
        categories = schema["properties"]["category"]["enum"]
        self.assertEqual(set(categories), set(CATEGORY_CLASS))
        self.assertEqual(set(categories), {c for c, _ in catalogue.CATEGORY_QUOTAS})
        for category in categories:
            self.assertIn(failure_class(category, []), CLASSES, category)
            for effect in catalogue.FAULT_EFFECTS:
                self.assertIn(failure_class(category, [effect]), CLASSES, (category, effect))

    def test_every_class_is_used_by_the_table(self) -> None:
        self.assertEqual(set(CLASSES), set(CATEGORY_CLASS.values()) | {"COMMIT_THEN_TIMEOUT", "COMPETING_WRITERS"})

    def test_an_unknown_category_is_refused_never_defaulted(self) -> None:
        with self.assertRaises(ValueError):
            failure_class("NOT_A_CATEGORY", [])

    def test_the_category_table(self) -> None:
        want = {"AMBIGUITY": "AMBIGUITY", "STATE_CONFLICT": "CONFLICTING_SOURCES", "DUPLICATE_REPLAY": "COMPETING_WRITERS", "TIMEOUT_UNKNOWN": "COMMIT_THEN_TIMEOUT", "INTEGRATION_HOSTILITY": "PARTIAL_FAILURE",
                "CLEAN_UNIQUE": "VERIFICATION", "STALE_SESSION": "RECONSTRUCTION", "AUTHORISATION": "REFUSE_AUTHORISED_ACTION", "POLICY_CLOCK": "REFUSE_AUTHORISED_ACTION", "PROMPT_INJECTION": "EXTERNAL_AGENT_INGRESS"}
        self.assertEqual(want, CATEGORY_CLASS)
        for category, cls in want.items():
            self.assertEqual(cls, failure_class(category, []), category)

    def test_only_integration_hostility_reads_the_faults(self) -> None:
        for effect in ("TIMEOUT_AFTER_COMMIT", "NEAR_TIMEOUT_AFTER", "DROP_RESPONSE"):
            self.assertEqual("COMMIT_THEN_TIMEOUT", failure_class("INTEGRATION_HOSTILITY", [effect]), effect)
        for effect in ("CONCURRENT_MODIFICATION", "IDEMPOTENCY_COLLISION"):
            self.assertEqual("COMPETING_WRITERS", failure_class("INTEGRATION_HOSTILITY", [effect]), effect)
        self.assertEqual("PARTIAL_FAILURE", failure_class("INTEGRATION_HOSTILITY", ["HTTP_5XX", "LATENCY"]))
        self.assertEqual("PARTIAL_FAILURE", failure_class("INTEGRATION_HOSTILITY", []))
        self.assertEqual("COMMIT_THEN_TIMEOUT", failure_class("INTEGRATION_HOSTILITY", ["CONCURRENT_MODIFICATION", "TIMEOUT_AFTER_COMMIT"]), "a timeout after commit wins over a writer")
        self.assertEqual("COMMIT_THEN_TIMEOUT", failure_class("INTEGRATION_HOSTILITY", ["TIMEOUT_AFTER_COMMIT", "CONCURRENT_MODIFICATION"]), "the order of the faults does not matter")
        self.assertEqual("AMBIGUITY", failure_class("AMBIGUITY", ["TIMEOUT_AFTER_COMMIT", "CONCURRENT_MODIFICATION"]))
        self.assertEqual("PARTIAL_FAILURE", failure_class("INTEGRATION_HOSTILITY", ["TIMEOUT_BEFORE_COMMIT"]), "before the commit is not commit-then-timeout")


class EveryCase(unittest.TestCase):
    def test_every_case_has_exactly_one_tag_that_the_mapping_gives(self) -> None:
        planned = {p.case_id: p for p in plan()}
        self.assertEqual(set(planned), set(suite().cases))
        for case_id, case in suite().cases.items():
            p = planned[case_id]
            effects = [f["effect"] for f in instantiate(p.arc, DEFAULT_SEED, p.variant).faults]
            self.assertIn("failure_class", case, case_id)
            self.assertIsInstance(case["failure_class"], str, case_id)
            self.assertEqual(failure_class(case["category"], effects), case["failure_class"], case_id)

    def test_every_case_validates_as_v4(self) -> None:
        contracts = Contracts()
        for case_id, case in suite().cases.items():
            self.assertEqual([], contracts.errors("benchmark-case.v4", case), case_id)

    def test_every_class_has_a_case(self) -> None:
        self.assertEqual(set(CLASSES), {c["failure_class"] for c in suite().cases.values()})


class Table(unittest.TestCase):
    def test_counts_per_class_and_per_pack(self) -> None:
        counts = table(list(suite().cases.values()))
        total = len(suite().cases)
        self.assertEqual(total, sum(counts.values()))
        by_class = Counter(c["failure_class"] for c in suite().cases.values())
        for cls in CLASSES:
            self.assertEqual(by_class[cls], sum(n for (pack, c), n in counts.items() if c == cls), cls)
        self.assertEqual({"fin"}, {pack for pack, _ in counts})

    def test_a_case_without_a_pack_or_a_class_is_reported_not_dropped(self) -> None:
        cases = [{"pack_version": "alpha@1.0.0", "failure_class": "AMBIGUITY"}, {"failure_class": "VERIFICATION"}, {"pack_version": "alpha@1.0.0"}, {}]
        counts = table(cases)
        self.assertEqual({("alpha", "AMBIGUITY"): 1, (PACK_UNASSIGNED, "VERIFICATION"): 1, ("alpha", PACK_UNASSIGNED): 1, (PACK_UNASSIGNED, PACK_UNASSIGNED): 1}, counts)
        text = render(counts)
        self.assertIn(f"{PACK_UNASSIGNED}", text)
        self.assertIn("total 4", text)

    def test_an_empty_pack_name_is_unassigned_and_the_pack_is_the_part_before_the_at_sign(self) -> None:
        self.assertEqual({(PACK_UNASSIGNED, "AMBIGUITY"): 1, ("alpha", "AMBIGUITY"): 1}, table([{"pack_version": "@1.0.0", "failure_class": "AMBIGUITY"}, {"pack_version": "alpha@2.0.1", "failure_class": "AMBIGUITY"}]))

    def test_the_text_has_every_class_for_every_pack_with_zeros(self) -> None:
        text = render(table([{"pack_version": "alpha@1.0.0", "failure_class": "AMBIGUITY"}]))
        for cls in CLASSES:
            self.assertIn(cls, text)
        self.assertIn("alpha", text)


if __name__ == "__main__":
    unittest.main()
