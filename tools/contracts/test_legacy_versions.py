"""NEU-06 (ruling A1384, A1398; AGENT-15; INV-14; A1383): every superseded schema version is marked legacy in contracts/legacy-versions.json, with its successor, a reason and a
note in contracts/LEGACY.md; the marker changes no schema; and no schema that is not itself legacy gains a new reference to a legacy version. The checks are tested here on synthetic
data (each defect seeded once) and on the committed tree. SYNTHETIC fixtures only (AGENT-25)."""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import legacy_versions as lv  # noqa: E402

FILES = ["contracts/schemas/a.v1.json", "contracts/schemas/a.v2.json", "contracts/schemas/a.v3.json", "contracts/schemas/b.v1.json", "contracts/schemas/c.v1.json", "contracts/schemas/c.v2.json"]
GOOD = {
    "legacy": {
        "contracts/schemas/a.v1.json": {"superseded_by": "contracts/schemas/a.v3.json", "reason": "r"},
        "contracts/schemas/a.v2.json": {"superseded_by": "contracts/schemas/a.v3.json", "reason": "r"},
        "contracts/schemas/c.v1.json": {"superseded_by": "contracts/schemas/c.v2.json", "reason": "r"},
    },
    "not_legacy": {},
    "allowed_references": {"contracts/schemas/b.v1.json": ["contracts/schemas/a.v1.json"]},
}
REFS = {"contracts/schemas/b.v1.json": {"a.v1.json"}, "contracts/schemas/a.v2.json": {"a.v1.json"}}
NOTE = "a.v1.json a.v2.json c.v1.json"


def copy(reg):
    return {k: ({a: dict(b) if isinstance(b, dict) else list(b) for a, b in v.items()} if isinstance(v, dict) else v) for k, v in reg.items()}


def check(reg=GOOD, files=FILES, refs=REFS, note=NOTE):
    return lv.problems(files, reg, refs, note)


class Mutants(unittest.TestCase):
    """A1383: each defect is reported once; the good data reports none."""

    def test_good_data_has_no_problem(self):
        self.assertEqual(check(), [])

    def test_a_superseded_version_neither_marked_nor_excused(self):
        reg = copy(GOOD)
        del reg["legacy"]["contracts/schemas/a.v2.json"]
        self.assertEqual([p for p in check(reg) if "a.v2.json" in p and "neither" in p], ["contracts/schemas/a.v2.json: superseded by a later version, neither marked legacy nor excused in not_legacy"])

    def test_a_marker_for_a_file_that_does_not_exist(self):
        reg = copy(GOOD)
        reg["legacy"]["contracts/schemas/z.v1.json"] = {"superseded_by": "contracts/schemas/z.v2.json", "reason": "r"}
        self.assertTrue(any("z.v1.json: no such schema file" in p for p in check(reg)))

    def test_the_latest_version_cannot_be_marked(self):
        reg = copy(GOOD)
        reg["legacy"]["contracts/schemas/b.v1.json"] = {"superseded_by": "contracts/schemas/b.v1.json", "reason": "r"}
        self.assertTrue(any("b.v1.json: the latest version of its name cannot be legacy" in p for p in check(reg)))

    def test_the_successor_must_be_a_later_version_of_the_same_name(self):
        for bad in ("contracts/schemas/c.v2.json", "contracts/schemas/a.v1.json", "contracts/schemas/zz.v9.json"):
            reg = copy(GOOD)
            reg["legacy"]["contracts/schemas/a.v2.json"]["superseded_by"] = bad
            self.assertTrue(any("a.v2.json: superseded_by" in p for p in check(reg)), bad)

    def test_a_reason_is_required(self):
        reg = copy(GOOD)
        reg["legacy"]["contracts/schemas/c.v1.json"]["reason"] = " "
        self.assertTrue(any("c.v1.json: a reason is required" in p for p in check(reg)))

    def test_an_excuse_needs_a_reason_and_a_superseded_file(self):
        reg = copy(GOOD)
        del reg["legacy"]["contracts/schemas/a.v2.json"]
        reg["not_legacy"] = {"contracts/schemas/a.v2.json": ""}
        self.assertTrue(any("a.v2.json: not_legacy needs a reason" in p for p in check(reg)))
        reg["not_legacy"] = {"contracts/schemas/a.v3.json": "still the latest"}
        self.assertTrue(any("a.v3.json: not_legacy names a version that is not superseded" in p for p in check(reg)))
        reg["not_legacy"] = {"contracts/schemas/a.v1.json": "x"}
        self.assertTrue(any("a.v1.json: both legacy and not_legacy" in p for p in check(reg)))

    def test_an_excused_version_is_accepted_with_a_reason(self):
        reg = copy(GOOD)
        del reg["legacy"]["contracts/schemas/a.v2.json"]
        reg["not_legacy"] = {"contracts/schemas/a.v2.json": "the live request for time-bounded kinds"}
        self.assertEqual(check(reg, refs={"contracts/schemas/b.v1.json": {"a.v1.json"}}), [])
        # an excused version is not legacy, so a reference from it to a legacy version is a new reference
        self.assertEqual(check(reg), ["contracts/schemas/a.v2.json: new reference to legacy a.v1.json (A1383: no new schema may depend on a legacy version)"])

    def test_a_new_reference_to_a_legacy_version_is_refused(self):
        refs = {**REFS, "contracts/schemas/c.v2.json": {"c.v1.json"}}
        self.assertEqual(check(refs=refs), ["contracts/schemas/c.v2.json: new reference to legacy c.v1.json (A1383: no new schema may depend on a legacy version)"])

    def test_a_legacy_schema_may_reference_a_legacy_version(self):
        refs = {**REFS, "contracts/schemas/a.v1.json": {"a.v1.json"}, "contracts/schemas/c.v1.json": {"a.v2.json"}}
        self.assertEqual(check(refs=refs), [])

    def test_a_stale_allowed_reference_must_be_removed(self):
        reg = copy(GOOD)
        reg["allowed_references"]["contracts/schemas/b.v1.json"].append("contracts/schemas/c.v1.json")
        self.assertEqual(check(reg), ["contracts/schemas/b.v1.json: allowed_references lists c.v1.json but the schema no longer references it; remove the entry (the list only shrinks)"])

    def test_an_allowed_reference_to_a_version_that_is_not_legacy(self):
        reg = copy(GOOD)
        reg["allowed_references"]["contracts/schemas/b.v1.json"].append("contracts/schemas/a.v3.json")
        self.assertTrue(any("a.v3.json" in p and "not a legacy version" in p for p in check(reg)))

    def test_the_note_must_name_every_legacy_file(self):
        self.assertEqual(check(note="a.v1.json c.v1.json"), ["contracts/LEGACY.md does not name a.v2.json"])


class Committed(unittest.TestCase):
    """The committed registry, over the committed tree."""

    def test_the_registry_is_consistent(self):
        self.assertEqual(lv.problems(*lv.load()), [])

    def test_versioned_file_names_are_unique_across_the_schema_folders(self):
        """The check compares references by file name, so a name must mean one file."""
        files = lv.load()[0]
        bases = [f.rpartition("/")[2] for f in files]
        self.assertEqual(sorted(b for b in set(bases) if bases.count(b) > 1), [])

    def test_candidates_request_v2_is_not_legacy_while_a_time_bounded_kind_is_asked_with_it(self):
        """A1184, A1187 (3): candidates-request.v3 carries only the kinds the pack marks `time_bounded: false`; a time-bounded kind is still asked with version 2."""
        _, reg, _, _ = lv.load()
        self.assertNotIn("contracts/schemas/candidates-request.v2.json", reg["legacy"])
        self.assertIn("contracts/schemas/candidates-request.v2.json", reg["not_legacy"])
        for name in ("candidates-request.v1.json", "candidates-response.v1.json", "candidates-response.v2.json"):
            self.assertIn(f"contracts/schemas/{name}", reg["legacy"])

    def test_the_versions_the_programme_names_are_marked(self):
        """A1384 (NEU-06): the v1 and v2 of money, enums and fault-plan, and fault-plan v3, are legacy."""
        _, reg, _, _ = lv.load()
        for name in ("money.v1", "enums.v1", "enums.v2", "fault-plan.v1", "fault-plan.v2", "fault-plan.v3"):
            self.assertIn(f"contracts/schemas/{name}.json", reg["legacy"], name)


if __name__ == "__main__":
    unittest.main()
