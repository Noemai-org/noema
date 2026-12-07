"""The field probe of ENV-26 (A989; SYNTHETIC). A savings transaction's `date` is a day, and no member of it names a counterparty, so the seed must write both into a member Fineract gives back. This posts
a deposit and a withdrawal that mark every free member a posting takes, then reads them back **with the read role**, in the account's transaction list (what the adapter reads) and one by one, and records
where each marked value came back unchanged. It decides nothing. Usage: python3 -I probe_fields.py --base URL --savings-id N --secrets-dir DIR --out out/fields.json (admin password from FINERACT_PROBE_PASSWORD)."""
import argparse
import json
import os
import sys
import uuid
from pathlib import Path
from typing import Any

sys.path.insert(0, str(Path(__file__).resolve().parent))
from fineract_client import FineractClient  # noqa: E402

CARRIERS = ("note", "receiptNumber", "bankNumber", "checkNumber", "routingCode", "accountNumber")
NOTE_LENGTH = 200


def find(value: Any, wanted: str, path: str = "") -> str | None:
    """The dotted path of the member that holds exactly `wanted`."""
    if value == wanted:
        return path
    items = value.items() if isinstance(value, dict) else enumerate(value) if isinstance(value, list) else ()
    for name, member in items:
        found = find(member, wanted, f"{path}.{name}" if path else str(name))
        if found is not None:
            return found
    return None


def listed_rows(reader: Any, savings_id: int) -> list[dict]:
    return reader.call("GET", f"/v1/savingsaccounts/{savings_id}?associations=transactions")[1].get("transactions") or []


def undo(admin: Any, reader: Any, savings_id: int, external: str) -> dict:
    """Undoes one probe posting and records what the list holds afterwards: the original, and every row that was not there before."""
    before = listed_rows(reader, savings_id)
    original = next((t for t in before if t.get("externalId") == external), None)
    if original is None:
        return {"status": None}
    known, note = {t.get("id") for t in before}, original.get("note")  # taken before the undo
    status, _ = admin.call("POST", f"/v1/savingsaccounts/{savings_id}/transactions/{original['id']}?command=undo", {})
    after = listed_rows(reader, savings_id)
    now = next((t for t in after if t.get("id") == original["id"]), {})
    return {"status": status, "original_reversed": now.get("reversed"), "original_note_kept": now.get("note") == note,
            "new_rows": [{"reversed": t.get("reversed"), "isReversal": t.get("isReversal"), "points_at_original": t.get("originalTransactionId") == original["id"],
                          "has_note": bool(t.get("note")), "has_external_id": bool(t.get("externalId"))} for t in after if t.get("id") not in known]}


def run(admin: Any, reader: Any, savings_id: int) -> dict:
    postings: dict[str, dict] = {}
    externals: dict[str, str] = {}
    for command in ("deposit", "withdrawal"):
        mark = uuid.uuid4().hex[:12]
        values = {name: f"syn-{mark}-{name}" for name in CARRIERS}
        values["note"] = values["note"].ljust(NOTE_LENGTH, "x")
        external = externals[command] = f"vellum-probe-fields-{mark}"
        status, answer = admin.call("POST", f"/v1/savingsaccounts/{savings_id}/transactions?command={command}",
                                    {"transactionDate": "01 December 2026", "dateFormat": "dd MMMM yyyy", "locale": "en", "transactionAmount": "1", "paymentTypeId": 1, "externalId": external, **values})
        found: dict = {"status": status, "carriers": {}}
        postings[command] = found
        if status != 200:
            found["refused_members"] = [e.get("parameterName") for e in answer.get("errors") or []]
            continue
        list_status, account = reader.call("GET", f"/v1/savingsaccounts/{savings_id}?associations=transactions")
        listed = next((t for t in account.get("transactions") or [] if t.get("externalId") == external), None)
        found["list_status"] = list_status
        if listed is None:
            continue
        alone_status, alone = reader.call("GET", f"/v1/savingsaccounts/{savings_id}/transactions/{listed['id']}")
        found["alone_status"] = alone_status
        found["members"] = sorted(listed)
        found["date"] = listed.get("date")
        found["submitted_on"] = listed.get("submittedOnDate")
        found["carriers"] = {name: {"in_list": find(listed, value), "alone": find(alone, value) if alone_status == 200 else None} for name, value in values.items()}
    return {"label": "SYNTHETIC", "note_length": NOTE_LENGTH, "postings": postings, "after_undo": undo(admin, reader, savings_id, externals["withdrawal"])}


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", required=True)
    ap.add_argument("--savings-id", type=int, required=True)
    ap.add_argument("--secrets-dir", required=True)
    ap.add_argument("--insecure-local-tls", action="store_true")
    ap.add_argument("--out", required=True)
    a = ap.parse_args()
    key_file = Path(a.secrets_dir) / "adapter-read.password"  # the read role's, written by roles.py
    verify = not a.insecure_local_tls
    admin = FineractClient(a.base, "vellum_bank", "mifos", os.environ["FINERACT_PROBE_PASSWORD"], verify_tls=verify)
    reader = FineractClient(a.base, "vellum_bank", "adapter-read", key_file.read_text(encoding="utf-8").strip(), verify_tls=verify)
    Path(a.out).write_text(json.dumps(run(admin, reader, a.savings_id), indent=2, sort_keys=True) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
