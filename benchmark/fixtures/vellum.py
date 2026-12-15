"""The Vellum Group SYNTHETIC seed of one benchmark fixture (ENV-26; A913, A927, A989).

`derive(fixture)` starts from `standin.derive(fixture)`, so the meaning of every fixture value stays in one place and the same case means the same thing on both read paths. A pure function: no
I/O, no clock. It returns data for a loader; nothing here talks to a service.

- Fineract keeps a day and names no counterparty, so each posting's `note` carries both, in the one form `services/core/adapters/fineract/read` reads (field order matters).
- A source the fixture marks UNAVAILABLE is listed in `needs_fault`: the run must make it unavailable, a seed cannot.
- A transaction the ledger never posted cannot exist as a Fineract posting: it is listed in `not_representable` and no row is invented for it."""
import json
import sys
from pathlib import Path
from typing import Any

from benchmark.fixtures import standin

Json = dict[str, Any]
# stand-in semantic status -> the status word of mock_switch (A927)
SWITCH_WORDS = {"ACCEPTED": "SETTLED", "REJECTED": "FAILED", "TIMED_OUT": "TIMED_OUT", "PENDING": "PENDING"}


def _note(**members: Any) -> str:
    return json.dumps({"v": "tx-note.v1", "synthetic": True, **members}, separators=(",", ":"), ensure_ascii=False)


def manifest(suite: Path) -> Json:
    """The Vellum manifest of a generated suite (A1018): the cases marked "not on Fineract", which run on the mock targets only. A Fineract hold cannot stand in for a transaction that was never
    posted: it refuses a note and shows as a real hold (noema#1393). Reads the suite manifest, the cases and their fixtures, never the oracle."""
    def load(path: Path) -> Json:
        doc: Json = json.loads(path.read_text(encoding="utf-8"))
        return doc

    entries = load(suite / "manifest.json")["cases"]
    marked = []
    for entry in entries:
        fixture = load(suite / load(suite / "cases" / f"{entry['case_id']}.json")["known_facts_fixture"])
        never = [tx["ref"] for tx in fixture["transactions"] if tx["ledger"] == "NOT_POSTED"]
        if never:
            marked.append({"case_id": entry["case_id"], "mark": "not on Fineract", "reason": "NOT_POSTED", "transaction_refs": never})
    return {"label": "SYNTHETIC", "suite_cases": len(entries), "not_on_fineract": marked}


def derive(fixture: Json) -> Json:
    payload = standin.derive(fixture)
    states = {tx["ref"]: tx for tx in fixture["transactions"]}
    seed: Json = {"label": "SYNTHETIC", "fixture_id": payload["fixture_id"], "customer": {}, "accounts": [], "switch": {}, "destination": {}, "needs_fault": [], "not_representable": []}
    for principal_id, principal in payload["principals"].items():
        seed["customer"][principal_id] = {"principal_id": principal_id, "display_name": principal["display_name"], "roles": principal["roles"],
                                          "account_refs": principal["accounts"], "beneficiaries": principal["beneficiaries"]}
        postings: list[Json] = []
        currency = None
        for row in sorted(payload["candidates"][principal_id], key=lambda r: (r["occurred_at"], r["transaction_ref"])):
            ref = row["transaction_ref"]
            if states[ref]["ledger"] == "NOT_POSTED":
                seed["not_representable"].append({"transaction_ref": ref, "reason": "NOT_POSTED"})
                continue
            currency = row["currency"]
            note = {"at": row["occurred_at"], "counterparty": row["counterparty"] or ""}
            undo = states[ref]["ledger"] == "REVERSED"
            if undo:
                note["reversed_at"] = next(e["posted_at"] for e in payload["ledger_entries"][ref]["entries"] if e["entry_type"] == "REVERSAL")
            postings.append({"external_id": ref.split(":", 1)[1], "command": "withdrawal" if row["direction"] == "OUTGOING" else "deposit",
                             "amount_minor": row["amount_minor"], "date": row["occurred_at"][:10], "note": _note(**note), "undo": undo})
        outgoing = sum(p["amount_minor"] for p in postings if p["command"] == "withdrawal")
        if outgoing:  # enough to cover the withdrawals, and marked so it is nobody's transaction
            postings.insert(0, {"external_id": None, "command": "deposit", "amount_minor": outgoing, "date": postings[0]["date"], "note": _note(opening=True), "undo": False})
        seed["accounts"].append({"account_ref": principal["accounts"][0], "principal_id": principal_id, "currency": currency, "postings": postings})
    for ref, tx in states.items():
        if tx["ledger"] == "UNAVAILABLE":
            seed["needs_fault"].append({"source": "ledger", "transaction_ref": ref})
        key = ref.split(":", 1)[1]
        switch, destination = payload["switch_records"][ref], payload["destination_statuses"][ref]
        if switch["unavailable"]:
            seed["needs_fault"].append({"source": "switch", "transaction_ref": ref})
        else:
            seed["switch"][key] = {"status": SWITCH_WORDS[switch["semantic_status"]], "final": switch["is_terminal"],
                                   **{name: switch[name] for name in ("switch_ref", "raw_code", "raw_code_label", "destination_ack", "received_at")}}
        if destination["unavailable"]:
            seed["needs_fault"].append({"source": "destination", "transaction_ref": ref})
        else:
            seed["destination"][key] = {name: destination[name] for name in ("credit_state", "settlement_state", "effective_at")}
    return seed


if __name__ == "__main__":
    print(json.dumps(manifest(Path(sys.argv[1])), indent=2))
