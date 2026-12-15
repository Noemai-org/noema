"""A1332: the kit's `Target` over the running Vellum `mock_customer` (its one write is `acct.cap.update_contact_channel`), and the process that runs it. Same family as `live.py`: the connector's operations use the target's
runtime surface, the harness's controls and its own view use the bench surface, and no target database is read. Since A1333 `mock_customer` has the controls `mock_ledger` has (a clock on the bench listener, an in-flight horizon, a record hold that stops every writer), so the kit measures what it measures; a property it cannot
measure stays missing (A996), and the tier is what the kit measured, never a number set here. SYNTHETIC: the credentials are the invented ones of `live.py`.

`python -m benchmark.connector_kit.customer_live --out FILE` writes the kit's result as measured, in the shape of `live.py`'s."""
import argparse
import json
import urllib.error
from datetime import datetime, timezone
from pathlib import Path

from benchmark.connector_kit.kit import Json, Unsupported, qualify
from benchmark.connector_kit.live import RETRY_HORIZON_SECONDS, VALID_DAYS, LedgerProcess, LiveTarget, TENANT, WRITE, explain, missing_tools

CONNECTOR, COMMAND = "vellum_customer", "acct.cap.update_contact_channel"
CHANNEL, VALUE = "email", "verified.one@example.invalid"  # the one value of the seed record the enterprise has verified


class CustomerTarget(LiveTarget):
    def _send(self, subject: str, command: str, key: str, expected_version: str, original: str) -> Json:
        record_id = subject.split(":", 1)[1]
        body = {"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": TENANT, "subject_ref": subject, "command": command,
                "params": {"subject": record_id, "channel": CHANNEL, "value": VALUE}, "idempotency_key": self._key(key), "expected_version": expected_version,
                "slot_key": f"acct.original:{self._run}:{original}"}
        try:
            return self._call(self._runtime, "POST", "/v1/apply", WRITE, body)
        except urllib.error.HTTPError as err:
            if err.code < 500:
                raise
            return {"result": "TRANSPORT_UNKNOWN"}

    def place_hold(self, subject: str) -> None:
        """A1333: `mock_customer` has no hold command (the acct pack has no hold capability); the bench stands the same hold on the record, which stops every writer."""
        self._control("/control/v1/freeze", {"ref": subject})


class CustomerProcess(LedgerProcess):
    mock, prefix, database = "mock_customer", "MOCK_CUSTOMER", "kit_customer"

    def target(self, midway: str, command: str = COMMAND) -> CustomerTarget:
        self._runs += 1
        return CustomerTarget(self._runtime, self._bench, midway, f"run{self._runs}", command)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="python -m benchmark.connector_kit.customer_live")
    parser.add_argument("--out", required=True)
    args = parser.parse_args(argv)
    missing = missing_tools()
    if missing:
        parser.error(f"not run: no {', '.join(missing)} here")
    process = CustomerProcess()
    try:
        process.start()
        result = qualify(process.target("crash_midway"), connector_id=CONNECTOR, command=COMMAND, retry_horizon_seconds=RETRY_HORIZON_SECONDS, valid_days=VALID_DAYS,
                         now=datetime.now(timezone.utc), synthetic_target=True)
    finally:
        process.stop()
    Path(args.out).write_text(json.dumps({**result, "reasons": explain(result["observations"])}, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
