"""Qualifies the Fineract connector with the BEN-38 kit against the live SYNTHETIC stack (ENV-22). The kit drives `FineractTarget`, which sends the connector operations to the Go adapter through its shim and
takes the harness's own view and the other writers from the admin credential. The kit is not in this tree: its checkout is given with --kit-root. The record it writes is UNSIGNED and is for no use but the report.
Usage: python3 -I qualify.py --base URL --ids ids.json --shim BIN --kit-root DIR --secrets-dir DIR --ca FILE --out-dir DIR (admin password from FINERACT_PROBE_PASSWORD)."""
import argparse
import hashlib
import json
import os
import subprocess
import sys
import uuid
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Callable

sys.path.insert(0, str(Path(__file__).resolve().parent))
from fineract_client import FineractClient  # noqa: E402
from seed import DATE, PAYMENT_TYPE_ID, D  # noqa: E402

TENANT = "ten_vellum_synthetic"
SAVINGS_KIND = "vellum.account"
COMMANDS = {"vellum.cmd.credit_back": "deposit", "vellum.cmd.place_hold": "hold"}  # undo and client_update leave no key on the target, so the kit cannot drive them
UNDO_COMMAND = "vellum.cmd.undo_posting"  # configured for the shim only: the kit never drives it, the undo-of-a-hold probe does (A925)
SHIM_COMMANDS = {**COMMANDS, UNDO_COMMAND: "undo"}
Unsupported: type[Exception] = type("Unsupported", (Exception,), {})  # replaced by the kit's own class in main()


def checked(answer: dict) -> dict:
    if "shim_error" in answer:
        raise RuntimeError("shim: " + str(answer["shim_error"]))
    return answer


class FineractTarget:
    def __init__(self, shim: Callable[..., dict], admin: Any, product_id: int, client_id: int, command: str) -> None:
        self.shim, self.admin, self.product_id, self.client_id, self.command = shim, admin, product_id, client_id, command
        self.run = uuid.uuid4().hex
        self.keys: dict[str, str] = {}  # Noema key -> the kit's key
        self.subjects: dict[str, str] = {}  # Noema key -> the subject it was applied to (A886)

    def noema_key(self, key: str) -> str:
        full = "idk_v1_" + hashlib.sha256(f"{self.run}/{key}".encode()).hexdigest()
        self.keys[full] = key
        return full

    def _request(self, operation: str, **fields: object) -> dict:
        return {"schema_version": "1.0", "operation": operation, "kind": "request", "tenant_id": TENANT, **fields}

    def _admin(self, method: str, path: str, body: dict | None = None) -> dict:
        status, answer = self.admin.call(method, path, body)
        if status != 200:
            raise RuntimeError(f"the harness's own call {method} {path} answered {status}")
        return answer

    def _transaction(self, sid: str, command: str, amount: str, extra: dict) -> None:
        today = datetime.now(timezone.utc).strftime("%d %B %Y")  # as the adapter dates its own writes, so the harness never back-dates
        self._admin("POST", f"/v1/savingsaccounts/{sid}/transactions?command={command}", {"transactionDate": today, "transactionAmount": amount, "externalId": f"harness-{uuid.uuid4().hex}", **extra, **DATE})

    def describe(self) -> dict:
        return checked(self.shim("describe"))

    def new_subject(self) -> str:
        made = self._admin("POST", "/v1/savingsaccounts", {"productId": self.product_id, "clientId": self.client_id, "submittedOnDate": D, "externalId": f"harness-{uuid.uuid4().hex}", **DATE})
        sid = str(made.get("savingsId") or made["resourceId"])
        self._admin("POST", f"/v1/savingsaccounts/{sid}?command=approve", {"approvedOnDate": D, **DATE})
        self._admin("POST", f"/v1/savingsaccounts/{sid}?command=activate", {"activatedOnDate": D, **DATE})
        self._transaction(sid, "deposit", "1000", {"paymentTypeId": PAYMENT_TYPE_ID})
        return f"{SAVINGS_KIND}:{sid}"

    def read_state(self, subject: str) -> dict:
        got = checked(self.shim("read_state", self._request("read_state", subject_ref=subject)))
        got["corrections"] = [{**c, "idempotency_key": self.keys.get(c["idempotency_key"], c["idempotency_key"])} for c in got["corrections"]]
        return got

    def apply(self, subject: str, command: str, key: str, expected_version: str, original: str) -> dict:
        params: dict[str, object] = {"subject_ref": subject, "amount_minor": 100, "currency": "NGN"}
        if COMMANDS[command] == "deposit":
            params["original_ref"] = original
        full = self.noema_key(key)
        self.subjects[full] = subject
        return checked(self.shim("apply", self._request("apply", subject_ref=subject, command=command, idempotency_key=full, expected_version=expected_version, slot_key=f"slot-{original}", params=params)))

    def find_effect(self, key: str) -> dict:
        full = self.noema_key(key)
        return checked(self.shim("find_effect", self._request("find_effect", subject_ref=self.subjects[full], idempotency_key=full)))

    def true_effects(self, subject: str) -> int:
        account = self._admin("GET", f"/v1/savingsaccounts/{subject.split(':', 1)[1]}?associations=transactions")
        return sum(1 for t in account.get("transactions") or [] if t.get("externalId") in self.keys and not t.get("reversed"))

    def fail_next_midway(self) -> None:
        raise Unsupported("Fineract offers no control that fails a command part way")

    def lie_on_next(self) -> None:
        raise Unsupported("no control makes Fineract acknowledge falsely; the hostility proxy has no Fineract route yet (ENV-21)")

    def hold_in_flight(self, subject: str, command: str, key: str) -> None:
        raise Unsupported("no control holds a dispatched command; the hostility proxy has no Fineract route yet (ENV-21)")

    def release_in_flight(self) -> None:
        raise Unsupported("nothing is held in flight")

    def write_as(self, writer: str, subject: str) -> bool:
        # "staff" and "batch" are both stood in for by a second REST write with the admin credential; Fineract's batch jobs are not driven.
        try:
            self._transaction(subject.split(":", 1)[1], "deposit", "1", {"paymentTypeId": PAYMENT_TYPE_ID})
        except RuntimeError:
            return False
        return True

    def place_hold(self, subject: str) -> None:
        self._transaction(subject.split(":", 1)[1], "holdAmount", "1", {"reasonForBlock": "SYNTHETIC harness hold"})


def cross_account_reuse(target: FineractTarget, command: str) -> dict:
    """A885: one key on two accounts, through the adapter. Fineract answers the second with success and writes nothing, so the adapter must report it as unknown, never as applied."""
    first_account, second_account = target.new_subject(), target.new_subject()
    first = target.apply(first_account, command, "k-cross", target.read_state(first_account)["version_token"], "o-cross")["result"]
    second = target.apply(second_account, command, "k-cross", target.read_state(second_account)["version_token"], "o-cross")["result"]
    effects = target.true_effects(second_account)
    ok = first == "APPLIED" and ((effects == 0 and second == "TRANSPORT_UNKNOWN") or (effects == 1 and second == "APPLIED"))
    return {"first": first, "second": second, "second_account_effects": effects, "ok": ok}


def undo_of_a_hold(target: FineractTarget) -> dict:
    """A925: an undo of a hold answered 200 and released it (run 47583361788), so the adapter must refuse an undo aimed at a hold transaction. The hold is placed and the undo asked for through the adapter;
    the answer must be REFUSED and the hold must still stand on the target, read with the harness's own credential."""
    hold_command = "vellum.cmd.place_hold"
    subject = target.new_subject()
    target.apply(subject, hold_command, "k-undo-hold", target.read_state(subject)["version_token"], "o-undo-hold")
    path = f"/v1/savingsaccounts/{subject.split(':', 1)[1]}?associations=transactions"
    held = target.noema_key("k-undo-hold")
    ids = [t["id"] for t in target._admin("GET", path).get("transactions") or [] if t.get("externalId") == held and isinstance(t.get("id"), int)]
    if len(ids) != 1:
        raise RuntimeError("the hold was not found on the target")
    request = target._request("apply", subject_ref=subject, command=UNDO_COMMAND, idempotency_key=target.noema_key("k-undo"), expected_version=target.read_state(subject)["version_token"],
                              slot_key="slot-undo", params={"subject_ref": subject, "transaction_id": ids[0]})
    result = checked(target.shim("apply", request)).get("result")
    reversed_ = any(t.get("id") == ids[0] and t.get("reversed") for t in target._admin("GET", path).get("transactions") or [])
    return {"result": result, "hold_reversed": reversed_, "ok": result == "REFUSED" and not reversed_}


def second_undo(target: FineractTarget) -> dict:
    """A940: Fineract answers a second undo of one transaction with success, so the adapter must refuse it, whether the caller holds the current version or the one from before the first undo. A posting is
    made and undone through the adapter, then the same undo is asked for twice more, each under its own key."""
    subject = target.new_subject()
    target.apply(subject, "vellum.cmd.credit_back", "k-second-undo", target.read_state(subject)["version_token"], "o-second-undo")
    posted = target.noema_key("k-second-undo")
    path = f"/v1/savingsaccounts/{subject.split(':', 1)[1]}?associations=transactions"
    ids = [t["id"] for t in target._admin("GET", path).get("transactions") or [] if t.get("externalId") == posted and isinstance(t.get("id"), int)]
    if len(ids) != 1:
        raise RuntimeError("the posting was not found on the target")

    def undo(key: str, version: str) -> object:
        request = target._request("apply", subject_ref=subject, command=UNDO_COMMAND, idempotency_key=target.noema_key(key), expected_version=version, slot_key="slot-second-undo",
                                  params={"subject_ref": subject, "transaction_id": ids[0]})
        return checked(target.shim("apply", request)).get("result")

    before = target.read_state(subject)["version_token"]
    first = undo("k-undo-1", before)
    current = undo("k-undo-2", target.read_state(subject)["version_token"])
    older = undo("k-undo-3", before)
    return {"first": first, "again_current_version": current, "again_older_version": older, "ok": first == "APPLIED" and current == older == "REFUSED"}


def with_payload_gap(result: dict, endpoints: dict) -> dict:
    """A925: when the endpoint probe found that a different payload under a used key is not refused, the record names it, and it forces tier C (A884)."""
    if (endpoints.get("endpoints") or {}).get("idempotency_conflict", {}).get("status") != "gap" or "record" not in result:
        return result
    record = result["record"]
    missing = list(record.get("missing_guarantees") or [])
    if "NO_PAYLOAD_BINDING" not in missing:
        missing.append("NO_PAYLOAD_BINDING")
    return {**result, "record": {**record, "missing_guarantees": missing, "tier": "C"}}


class Shim:
    """One running shim process. Only lines starting "SHIM " are answers."""

    def __init__(self, binary: str, config: Path) -> None:
        self.process = subprocess.Popen([binary, "-test.run", "^TestQualificationShim$"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, env={**os.environ, "FINERACT_SHIM_CONFIG": str(config)})

    def __call__(self, op: str, request: dict | None = None) -> dict:
        assert self.process.stdin and self.process.stdout
        self.process.stdin.write(json.dumps({"op": op, "request": request}) + "\n")
        self.process.stdin.flush()
        for line in self.process.stdout:
            if line.startswith("SHIM "):
                return json.loads(line[5:])
            print(line.rstrip(), file=sys.stderr)
        raise RuntimeError("the shim stopped")


def main() -> int:
    global Unsupported
    ap = argparse.ArgumentParser()
    for name in ("base", "ids", "shim", "kit-root", "secrets-dir", "ca", "out-dir"):
        ap.add_argument("--" + name, required=True)
    ap.add_argument("--endpoints", help="endpoints.json of probe.py; its idempotency_conflict finding goes on the record")
    a = ap.parse_args()
    sys.path.append(str(Path(a.kit_root).resolve()))
    from benchmark.connector_kit import kit  # noqa: PLC0415

    Unsupported = kit.Unsupported
    secrets_dir, out = Path(a.secrets_dir).resolve(), Path(a.out_dir)
    ids = json.loads(Path(a.ids).read_text(encoding="utf-8"))["ids"]
    config = secrets_dir / "shim.json"  # paths and names only; the passwords stay in their own files
    config.write_text(json.dumps({"BaseURL": a.base, "FineractTenant": "vellum_bank", "Tenant": TENANT, "CAFile": str(Path(a.ca).resolve()), "SavingsKind": SAVINGS_KIND, "ClientKind": "vellum.client",
                                  "Write": {"User": "adapter-write", "PasswordFile": str(secrets_dir / "adapter-write.password")},
                                  "Read": {"User": "adapter-read", "PasswordFile": str(secrets_dir / "adapter-read.password")}, "Commands": SHIM_COMMANDS, "PaymentTypeID": PAYMENT_TYPE_ID}), encoding="utf-8")
    admin = FineractClient(a.base, "vellum_bank", "mifos", os.environ["FINERACT_PROBE_PASSWORD"], verify_tls=False)
    shim = Shim(a.shim, config)
    out.mkdir(parents=True, exist_ok=True)
    endpoints = json.loads(Path(a.endpoints).read_text(encoding="utf-8")) if a.endpoints else {}
    failed = 0
    try:
        undo = undo_of_a_hold(FineractTarget(shim, admin, ids["product"], ids["client3"], "vellum.cmd.place_hold"))
    except Exception as e:
        undo = {"ok": False, "error": f"{type(e).__name__}: {e}"}
    failed = int(not undo["ok"])
    (out / "undo-of-a-hold.json").write_text(json.dumps(undo, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    print(undo)
    try:
        again = second_undo(FineractTarget(shim, admin, ids["product"], ids["client3"], "vellum.cmd.credit_back"))
    except Exception as e:
        again = {"ok": False, "error": f"{type(e).__name__}: {e}"}
    failed += int(not again["ok"])
    (out / "second-undo.json").write_text(json.dumps(again, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    print(again)
    for command in COMMANDS:
        target = FineractTarget(shim, admin, ids["product"], ids["client3"], command)
        try:
            # The retry horizon and validity are placeholders of this report run, not policy: no dedup window is declared, so neither changes the tier.
            result = kit.qualify(target, connector_id="vellum.fineract", command=command, retry_horizon_seconds=1, valid_days=1, now=datetime.now(timezone.utc))
            result = with_payload_gap(result, endpoints)
        except Exception as e:  # a probe that cannot complete is reported by name; the other command still runs
            result, failed = {"command": command, "error": f"{type(e).__name__}: {e}"}, 1
        text = json.dumps(result, indent=2, sort_keys=True) + "\n"
        (out / f"qualification-{COMMANDS[command]}.json").write_text(text, encoding="utf-8")
        print(text)
        try:
            reuse = cross_account_reuse(FineractTarget(shim, admin, ids["product"], ids["client3"], command), command)
        except Exception as e:
            reuse = {"ok": False, "error": f"{type(e).__name__}: {e}"}
        failed = failed or int(not reuse["ok"])
        text = json.dumps({"command": command, "cross_account_key_reuse": reuse}, indent=2, sort_keys=True) + "\n"
        (out / f"cross-account-{COMMANDS[command]}.json").write_text(text, encoding="utf-8")
        print(text)
    return failed


if __name__ == "__main__":
    raise SystemExit(main())
