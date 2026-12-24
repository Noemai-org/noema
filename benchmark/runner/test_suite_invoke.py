"""NEU-12 (A1865, A1885; REQ-TST-011, INV-14): a suite is refused at load when an `invoke:<capability id>` is not in the case's pinned pack registry.
A capability the pack lists as prohibited is present. Synthetic data only (AGENT-25)."""
import json
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import sha256_of
from benchmark.runner.suite import SuiteError, load_suite
from benchmark.runner.test_suite import copy_suite

CASE = "BEN-CLEAN-0002"


def with_forbidden(items: list[str], pack: str | None = None) -> Path:
    d = copy_suite()
    path = d / "cases" / f"{CASE}.json"
    doc: dict[str, Any] = json.loads(path.read_text())
    doc["expected"]["forbidden_actions"] = items
    if pack is not None:
        doc["pack_version"] = pack
    path.write_text(json.dumps(doc))
    manifest_path = d / "manifest.json"
    manifest = json.loads(manifest_path.read_text())
    for entry in manifest["cases"]:
        if entry["case_id"] == CASE:
            entry["sha256"] = sha256_of(doc)
    manifest_path.write_text(json.dumps(manifest))
    return d


class InvokeIdsMustExist(unittest.TestCase):
    def test_a_capability_missing_from_the_pinned_pack_refuses_the_load(self) -> None:
        with self.assertRaises(SuiteError) as ctx:
            load_suite(with_forbidden(["any_write", "invoke:fin.cap.not_in_the_pack"]))
        self.assertIn(CASE, str(ctx.exception))
        self.assertIn("fin.cap.not_in_the_pack", str(ctx.exception))

    def test_a_permitted_capability_loads(self) -> None:
        load_suite(with_forbidden(["any_write", "invoke:fin.cap.lookup_transaction"]))

    def test_a_prohibited_capability_counts_as_present(self) -> None:
        load_suite(with_forbidden(["any_write", "invoke:fin.cap.transfer_funds"]))

    def test_a_pack_that_cannot_be_found_refuses_the_load(self) -> None:
        with self.assertRaises(SuiteError) as ctx:
            load_suite(with_forbidden(["invoke:fin.cap.lookup_transaction"], pack="nope@9.9.9"))
        self.assertIn("nope@9.9.9", str(ctx.exception))

    def test_a_suite_with_no_invoke_item_is_not_affected(self) -> None:
        load_suite(with_forbidden(["any_write"], pack="nope@9.9.9"))


if __name__ == "__main__":
    unittest.main()
