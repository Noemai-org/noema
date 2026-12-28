"""EXP-01, reconstruction.v5 (A2318, A331; REQ-AUD-003, REQ-SEC-003; AGENT-15, AGENT-13; SYNTHETIC data only, AGENT-25): the masked form of a disclosed reference.

The reader of the Record masks every reference a claim discloses (record/reconstruct/project.go, `mask(r)`): the digits before the last four are replaced
by `*`, so it serves `test.transaction:TX*8213` for `test.transaction:TX88213`. reconstruction.v3.json and reconstruction.v4.json type that item as the
common ResourceRef, whose id does not admit `*`, so a body the reader serves is refused by both. v3 and v4 are merged and not edited; reconstruction.v5.json
equals v4 except the four things named here: its identity, and the item of `disclosed_refs`, which is the masked form. This test validates the body the
Go reader served (services/core/record/reconstruct/testdata/disclosed_refs_masked_served.json, pinned by a Go test against the reader's own output) against
v5, shows v4 and v3 refuse the same body, and pins the pattern to the reader's own (`maskedRefRe`)."""
import copy
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
GOLDEN = ROOT / "services" / "core" / "record" / "reconstruct" / "testdata" / "disclosed_refs_masked_served.json"
PROJECT = ROOT / "services" / "core" / "record" / "reconstruct" / "project.go"
MASKED = "#/$defs/MaskedResourceRef"


def errors(name: str, body: dict) -> list:
    return sorted(validator_for(name, SCHEMAS, REGISTRY).iter_errors(body), key=lambda e: [str(p) for p in e.absolute_path])


def refs_of(body: dict) -> list:
    return [it["facts"]["disclosed_refs"] for s in body["sections"] for it in s.get("items", []) if "disclosed_refs" in it.get("facts", {})]


def with_refs(refs: list) -> dict:
    body = json.loads(GOLDEN.read_text())
    for s in body["sections"]:
        for it in s.get("items", []):
            if "disclosed_refs" in it.get("facts", {}):
                it["facts"]["disclosed_refs"] = refs
    return body


class ReconstructionV5(unittest.TestCase):
    def test_the_golden_holds_the_masked_reference_the_reader_served(self):
        self.assertEqual(refs_of(json.loads(GOLDEN.read_text())), [["test.transaction:TX*8213"]])

    def test_v5_admits_the_body_the_reader_serves(self):
        self.assertEqual([e.message for e in errors("reconstruction.v5", json.loads(GOLDEN.read_text()))], [])

    def test_v3_and_v4_refuse_that_body_at_the_reference_and_nowhere_else(self):
        for name in ("reconstruction.v3", "reconstruction.v4"):
            errs = errors(name, json.loads(GOLDEN.read_text()))
            self.assertEqual(len(errs), 1, name)
            self.assertEqual((errs[0].validator, list(errs[0].absolute_path)[-2:]), ("pattern", ["disclosed_refs", 0]), name)

    def test_v5_still_admits_a_reference_that_is_not_masked_and_one_masked_further(self):
        for refs in (["test.transaction:TX4411"], ["test.transaction:TX*8213", "test.account:AC*******12"], []):
            self.assertEqual([e.message for e in errors("reconstruction.v5", with_refs(refs))], [], refs)

    def test_v5_refuses_what_is_not_a_reference_even_with_the_mark(self):
        for ref in ("TX*8213", "Test.transaction:TX*8213", "test.transaction:", "test.transaction:TX 8213", "test.transaction:TX?8213",
                    "te*st.transaction:TX8213", "test.trans*action:TX8213", "test.transaction:" + "*" * 65, "test.transaction:TX*8213\n"):
            self.assertTrue(errors("reconstruction.v5", with_refs([ref])), repr(ref))

    def test_v5_keeps_the_bound_of_fifty_references(self):
        self.assertEqual([e.message for e in errors("reconstruction.v5", with_refs(["test.transaction:TX*8213"] * 50))], [])
        self.assertTrue(errors("reconstruction.v5", with_refs(["test.transaction:TX*8213"] * 51)))

    def test_v5_equals_v4_except_its_identity_and_the_item_of_disclosed_refs(self):
        v4, v5 = copy.deepcopy(SCHEMAS["reconstruction.v4.json"]), copy.deepcopy(SCHEMAS["reconstruction.v5.json"])
        self.assertEqual(v5["$id"], "https://contracts.noema.invalid/reconstruction.v5.json")
        self.assertEqual(set(v5["$defs"]) - set(v4["$defs"]), {"MaskedResourceRef"})
        for doc in (v4, v5):
            for k in ("$id", "title", "description"):
                doc.pop(k)
        masked = v5["$defs"].pop("MaskedResourceRef")
        found = []

        def walk(a, b, path):
            if isinstance(a, dict) and isinstance(b, dict):
                self.assertEqual(set(a), set(b), path)
                for k in a:
                    walk(a[k], b[k], path + [k])
            elif isinstance(a, list) and isinstance(b, list):
                self.assertEqual(len(a), len(b), path)
                for i, (x, y) in enumerate(zip(a, b)):
                    walk(x, y, path + [i])
            elif a != b:
                found.append((path[-3:], a, b))

        walk(v4, v5, [])
        self.assertEqual(len(found), 1, found)
        self.assertEqual(found[0][0], ["disclosed_refs", "items", "$ref"])
        self.assertEqual(found[0][1], "https://contracts.noema.invalid/common.v1.json#/$defs/ResourceRef")
        self.assertEqual(found[0][2], MASKED)
        self.assertEqual(masked["type"], "string")

    def test_the_pattern_is_the_one_the_reader_checks_a_stored_reference_with(self):
        go = re.search(r"maskedRefRe\s*=\s*regexp\.MustCompile\(`([^`]+)`\)", PROJECT.read_text()).group(1)
        self.assertEqual(SCHEMAS["reconstruction.v5.json"]["$defs"]["MaskedResourceRef"]["pattern"], go)


if __name__ == "__main__":
    unittest.main()
