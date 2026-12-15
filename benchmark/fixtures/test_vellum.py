"""ENV-26 (A913, A989): the stand-in payload and the Vellum seed come from one fixture. Everything here is SYNTHETIC."""
import copy
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.fixtures import standin, vellum

ROOT = Path(__file__).resolve().parents[2]
GOLDEN = ROOT / "services" / "core" / "adapters" / "fineract" / "read" / "testdata" / "parity.json"


def golden() -> dict[str, Any]:
    doc: dict[str, Any] = json.loads(GOLDEN.read_text(encoding="utf-8"))
    return doc


class Seed(unittest.TestCase):
    def test_the_golden_the_go_parity_test_reads_is_what_the_code_derives_today(self) -> None:
        doc = golden()
        self.assertEqual(standin.derive(doc["fixture"]), doc["standin"])
        self.assertEqual(vellum.derive(doc["fixture"]), doc["target"])

    def test_each_posting_carries_the_time_and_counterparty_of_the_stand_in_candidate(self) -> None:
        doc = golden()
        seed = vellum.derive(doc["fixture"])
        payload = standin.derive(doc["fixture"])
        by_id = {p["external_id"]: (account["account_ref"], p) for account in seed["accounts"] for p in account["postings"] if p["external_id"] is not None}
        for rows in payload["candidates"].values():
            for row in rows:
                account_ref, posting = by_id[row["transaction_ref"].split(":", 1)[1]]
                note = json.loads(posting["note"])
                self.assertEqual((row["account_ref"], row["amount_minor"], row["occurred_at"], row["counterparty"] or ""),
                                 (account_ref, posting["amount_minor"], note["at"], note["counterparty"]), row["transaction_ref"])
                self.assertEqual("withdrawal" if row["direction"] == "OUTGOING" else "deposit", posting["command"])
        for account in seed["accounts"]:
            out = sum(p["amount_minor"] for p in account["postings"] if p["command"] == "withdrawal")
            if out:
                first = account["postings"][0]
                self.assertEqual(('{"v":"tx-note.v1","synthetic":true,"opening":true}', "deposit", out), (first["note"], first["command"], first["amount_minor"]))
        self.assertTrue(all(len(p["note"]) <= 200 for a in seed["accounts"] for p in a["postings"]), "200 characters is what the probe showed coming back")

    def test_a_reversal_is_undone_and_keeps_its_time(self) -> None:
        seed = vellum.derive(golden()["fixture"])
        undone = [p for a in seed["accounts"] for p in a["postings"] if p["undo"]]
        self.assertEqual(1, len(undone))
        self.assertIn('"reversed_at":"', undone[0]["note"])

    def test_what_fineract_cannot_hold_is_listed_never_invented(self) -> None:
        fixture = copy.deepcopy(golden()["fixture"])
        first, second = fixture["transactions"][0], fixture["transactions"][1]
        first["ledger"], first["switch"], second["ledger"] = "NOT_POSTED", "UNAVAILABLE", "UNAVAILABLE"
        seed = vellum.derive(fixture)
        ids = {p["external_id"] for a in seed["accounts"] for p in a["postings"]}
        self.assertNotIn(first["ref"].split(":", 1)[1], ids)
        self.assertIn(second["ref"].split(":", 1)[1], ids)
        self.assertEqual([{"transaction_ref": first["ref"], "reason": "NOT_POSTED"}], seed["not_representable"])
        self.assertEqual([{"source": "switch", "transaction_ref": first["ref"]}, {"source": "ledger", "transaction_ref": second["ref"]}], seed["needs_fault"])
        self.assertNotIn(first["ref"].split(":", 1)[1], seed["switch"])


class Manifest(unittest.TestCase):
    def test_a_case_whose_fixture_holds_a_never_posted_transaction_is_marked_not_on_fineract(self) -> None:
        # A1018: a Fineract hold refuses a note and shows as a real hold, so such a case runs on the mock targets only.
        with tempfile.TemporaryDirectory() as where:
            suite = Path(where)
            (suite / "cases").mkdir()
            (suite / "fixtures").mkdir()
            ledgers = {"BEN-SYN-0001": ["POSTED"], "BEN-SYN-0002": ["POSTED", "NOT_POSTED"]}
            for case_id, states in ledgers.items():
                fixture = {"transactions": [{"ref": f"fin.transaction:{case_id}-{n}", "ledger": state} for n, state in enumerate(states)]}
                (suite / "fixtures" / f"{case_id}.json").write_text(json.dumps(fixture), encoding="utf-8")
                (suite / "cases" / f"{case_id}.json").write_text(json.dumps({"case_id": case_id, "known_facts_fixture": f"fixtures/{case_id}.json"}), encoding="utf-8")
            (suite / "manifest.json").write_text(json.dumps({"cases": [{"case_id": case_id} for case_id in ledgers]}), encoding="utf-8")
            got = vellum.manifest(suite)
        self.assertEqual(("SYNTHETIC", 2), (got["label"], got["suite_cases"]))
        self.assertEqual([{"case_id": "BEN-SYN-0002", "mark": "not on Fineract", "reason": "NOT_POSTED", "transaction_refs": ["fin.transaction:BEN-SYN-0002-1"]}], got["not_on_fineract"])


if __name__ == "__main__":
    unittest.main()
