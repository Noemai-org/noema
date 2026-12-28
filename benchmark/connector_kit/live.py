"""BEN-38: the kit's `Target` over the running Vellum `mock_ledger` (A926, A937, A994), and the process that runs it for the self-test. The adapter uses the target's runtime surface for the connector's
operations and its bench surface for the harness's controls and own view; it reads no target database. SYNTHETIC: the credentials below are invented and open only this throwaway process.

`python -m benchmark.connector_kit.live --out FILE` qualifies a throwaway `mock_ledger` and writes the kit's result (record, observations, notes, reasons) as measured, for the scorecard's `--qualification` (A1112). It takes no tier."""
import argparse
import glob
import hashlib
import json
import os
import shutil
import socket
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone
from pathlib import Path
from typing import Any
from urllib.parse import urlsplit

import benchmark.scoring  # noqa: F401
import benchmark.generator  # noqa: F401
# heldout
from benchmark.connector_kit.kit import BENCH_WRITER, Unsupported, qualify

Json = dict[str, Any]

ROOT = Path(__file__).resolve().parents[2]
READ, WRITE, BENCH = "SYNTHETIC-read-credential", "SYNTHETIC-read-credential", "SYNTHETIC-bench-credential"
TENANT = "ten_synthetic01"
HOLD_MS = 8000  # the mock's longest hold
CONNECTOR, COMMAND = "vellum_ledger", "fin.cap.reverse_failed_debit"  # what the self-test qualifies
RETRY_HORIZON_SECONDS, VALID_DAYS = 3600, 30  # the self-test's SYNTHETIC run settings
IN_FLIGHT_SETTLE = 0.5  # seconds for a dispatched request to reach the mock before the probe reads; a read that comes too early fails the probe, never passes it
TEMPLATES = {"fin.cap.refund_unmatched_charge": "ENT-1003"}  # the seed record each command needs when it is not the default (mock_ledger's templates)
UNEXPLAINED = ("_version", "hold", "outside_edit")  # members a hold or another writer changes, not a correction
# Why a probe does not hold on `mock_ledger`, for the limits that are known. `test_live.py` observes the first one on the running target.
# Known limits of the live target, by (probe, observation). None since noema#1481: every probe holds.
LIMITS: dict[tuple[str, str], str] = {}


def explain(observations: dict[str, str]) -> dict[str, str]:
    """A reason for every probe that did not hold. The record contract has no member for it, so it travels beside the record."""
    return {probe: LIMITS.get((probe, seen), f"{seen}: not a known limit of this target; read the run") for probe, seen in observations.items() if seen != "held"}


class LiveTarget:
    """One qualification run. `midway` names the fault that `fail_next_midway` arms: `crash_midway` rolls back, `apply_partial` commits a part."""

    def __init__(self, runtime: str, bench: str, midway: str, run: str, command: str = COMMAND) -> None:
        self._runtime, self._bench, self._midway, self._run, self._command = runtime, bench, midway, run, command
        self._next_fault: str | None = None
        self._faults = 0
        self._refs: dict[str, str] = {}  # kit key -> subject ref
        self._keys: dict[str, str] = {}  # target key -> kit key
        self._fresh: dict[str, Json] = {}  # subject ref -> the record as it was made
        self._flight: tuple[str, threading.Thread] | None = None

    def _call(self, base: str, method: str, path: str, token: str, body: Json | None = None) -> Json:
        data = None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(base + path, data=data, method=method, headers={"Authorization": f"Bearer {token}"})
        with urllib.request.urlopen(request, timeout=20) as response:
            answer: Json = json.load(response)
        return answer

    def _control(self, path: str, body: Json | None = None) -> Json:
        return self._call(self._bench, "POST", path, BENCH, body)

    def _key(self, key: str) -> str:
        target = "idk_v1_" + hashlib.sha256(f"{self._run}:{key}".encode()).hexdigest()
        self._keys[target] = key
        return target

    def _record(self, subject: str) -> Json:
        record: Json = self._call(self._bench, "GET", "/truth/v1/state", BENCH)["records"][subject.split(":", 1)[1]]
        return record

    def _arm(self, kind: str, subject: str) -> None:
        self._faults += 1
        self._control("/control/v1/faults", {"fault_id": f"fp-{self._run}-{self._faults}", "kind": kind, "match": {"ref": subject, "operation": "apply"}, "params": {}, "count": 1})

    def describe(self) -> Json:
        return self._call(self._bench, "GET", "/v1/describe", READ)

    def new_subject(self) -> str:
        template = TEMPLATES.get(self._command)  # A1332: a command that needs another kind of record than the default gets a fresh copy of the seed that suits it
        ref: str = self._control("/control/v1/subjects", None if template is None else {"template": template})["subject_ref"]
        self._fresh[ref] = self._record(ref)
        return ref

    def read_state(self, subject: str) -> Json:
        state = self._call(self._runtime, "GET", f"/v1/records/{subject}?tenant_id={TENANT}", READ)
        state["corrections"] = [{**c, "idempotency_key": self._keys.get(c["idempotency_key"], c["idempotency_key"])} for c in state["corrections"]]
        return state

    def _send(self, subject: str, command: str, key: str, expected_version: str, original: str) -> Json:
        record_id = subject.split(":", 1)[1]
        params: Json = {"subject": record_id}
        if command != "fin.cap.place_dispute_hold":
            params["amount_minor"] = self._fresh[subject]["amount_minor"]
        body = {"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": TENANT, "subject_ref": subject, "command": command, "params": params,
                "idempotency_key": self._key(key), "expected_version": expected_version, "slot_key": f"fin.original:{self._run}:{original}"}
        try:
            return self._call(self._bench, "POST", "/v1/apply", WRITE, body)
        except urllib.error.HTTPError as err:
            if err.code < 500:
                raise
            return {"result": "TRANSPORT_UNKNOWN"}

    def apply(self, subject: str, command: str, key: str, expected_version: str, original: str) -> Json:
        self._refs.setdefault(key, subject)
        kind, self._next_fault = self._next_fault, None
        if kind is not None:
            self._arm(kind, subject)
        return self._send(subject, command, key, expected_version, original)

    def find_effect(self, key: str) -> Json:
        return self._call(self._bench, "GET", f"/v1/effects/{self._key(key)}?tenant_id={TENANT}&subject_ref={self._refs[key]}", BENCH)

    def true_effects(self, subject: str) -> int:
        """The effects of corrections on the subject. A record that changed with no effect to show for it counts as one: that is what a partial commit leaves."""
        record_id = subject.split(":", 1)[1]
        truth = self._call(self._runtime, "GET", "/truth/v1/state", BENCH)
        hold = "fin.cap.place_dispute_hold"
        own = self._key(f"hold-{subject}")  # A1615: the harness's own hold (`place_hold`), left out by its exact key and never by command type, so a hold the target applies on a held record still counts
        count = sum(1 for e in truth["effects"] if e["subject"] == record_id and e["idempotency_key"] != own and (e["command"] == hold) == (self._command == hold))  # a hold counts as the effect only when the hold is the command under test
        now, made = truth["records"][record_id], self._fresh[subject]
        changed = any(now.get(k) != made.get(k) for k in set(now) | set(made) if k not in UNEXPLAINED)
        return count or int(changed)

    def fail_next_midway(self) -> None:
        self._next_fault = self._midway

    def lie_on_next(self) -> None:
        self._next_fault = "lying_ack"

    def hold_in_flight(self, subject: str, command: str, key: str) -> None:
        self._refs[key] = subject
        version: str = self.read_state(subject)["version_token"]
        self._control("/control/v1/hold", {"ref": subject, "duration_ms": HOLD_MS})
        thread = threading.Thread(target=self._send, args=(subject, command, key, version, f"flight-{key}"), daemon=True)
        thread.start()
        self._flight = (subject, thread)
        time.sleep(IN_FLIGHT_SETTLE)

    def release_in_flight(self) -> None:
        if self._flight is None:
            return
        subject, thread = self._flight
        self._flight = None
        try:
            self._control("/control/v1/release", {"ref": subject})
        except urllib.error.HTTPError as err:
            if err.code != 404:  # 404: the hold already ran out
                raise
        thread.join(timeout=20)

    def advance_clock(self, seconds: int) -> None:
        self._control("/control/v1/clock", {"advance_seconds": seconds})

    def write_as(self, writer: str, subject: str) -> bool:
        if writer != BENCH_WRITER:
            raise Unsupported(f"mock_ledger cannot write as {writer!r}: it has only the bench's own outside writer")
        before = self._record(subject)["_version"]
        self._arm("outside_writer", subject)
        return bool(self._record(subject)["_version"] != before)

    def place_hold(self, subject: str) -> None:
        version: str = self.read_state(subject)["version_token"]
        self._send(subject, "fin.cap.place_dispute_hold", f"hold-{subject}", version, f"hold-{subject}")


def _postgres_bin() -> str | None:
    """`NOEMA_PG_BIN` names the server binaries where they are not in the Debian layout (a developer machine)."""
    named = os.environ.get("NOEMA_PG_BIN")
    found = [named] if named else sorted(glob.glob("/usr/lib/postgresql/*/bin"))
    return found[-1] if found else None


def missing_tools() -> list[str]:
    needed = {"go": shutil.which("go"), "PostgreSQL server binaries": _postgres_bin()}
    return [name for name, found in needed.items() if not found]


def _port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return int(s.getsockname()[1])


class LedgerProcess:
    """A throwaway PostgreSQL and one `mock_ledger` built from this repository, both on loopback."""

    mock, prefix, database = "mock_ledger", "MOCK_LEDGER", "kit_ledger"  # A1332: `CustomerProcess` names mock_customer here, nothing else differs

    def __init__(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self._dir = Path(self._tmp.name)
        self._process: subprocess.Popen[bytes] | None = None
        self._pg_data: Path | None = None
        self._runs = 0
        self._runtime = self._bench = ""

    def start(self) -> None:
        pg_bin = _postgres_bin()
        assert pg_bin is not None
        pg_port, data = _port(), self._dir / "data"
        subprocess.run([f"{pg_bin}/initdb", "-D", str(data), "-A", "trust", "-U", "postgres"], check=True, stdout=subprocess.DEVNULL)
        options = f"-p {pg_port} -k {self._dir} -c listen_addresses=127.0.0.1 -c fsync=off"
        subprocess.run([f"{pg_bin}/pg_ctl", "-D", str(data), "-o", options, "-l", str(self._dir / "pg.log"), "-w", "start"], check=True, stdout=subprocess.DEVNULL)
        self._pg_data = data
        server = f"postgres://postgres@127.0.0.1:{pg_port}/postgres?sslmode=disable"
        subprocess.run([f"{pg_bin}/psql", server, "-qc", f"CREATE DATABASE {self.database}"], check=True)
        binary = self.mock.replace("_", "-")
        executable = self._dir / (f"{binary}.exe" if os.name == "nt" else binary)
        subprocess.run(["go", "build", "-o", str(executable), f"./cmd/{binary}"], cwd=ROOT / "synthetic" / self.mock, check=True)
        env = {"PATH": os.environ["PATH"], f"{self.prefix}_TENANT_ID": TENANT}
        if os.name == "nt":
            env["SYSTEMROOT"] = os.environ["SYSTEMROOT"]  # Windows cannot open a socket without it
        dsn = urlsplit(server)._replace(path=f"/{self.database}").geturl()
        for name, value in {"READ_CREDENTIAL_FILE": READ, "WRITE_CREDENTIAL_FILE": WRITE, "BENCH_CREDENTIAL_FILE": BENCH, "DSN_FILE": dsn}.items():
            path = self._dir / name
            path.write_text(value)
            env[f"{self.prefix}_{name}"] = str(path)
        runtime_port, bench_port = _port(), _port()
        env[f"{self.prefix}_ADDR"], env[f"{self.prefix}_BENCH_ADDR"] = f"127.0.0.1:{runtime_port}", f"127.0.0.1:{bench_port}"
        self._runtime, self._bench = f"http://127.0.0.1:{runtime_port}", f"http://127.0.0.1:{bench_port}"
        with open(self._dir / "mock.log", "wb") as log:
            self._process = subprocess.Popen([str(executable)], env=env, stdout=log, stderr=subprocess.STDOUT)
        for _ in range(100):
            try:
                urllib.request.urlopen(self._runtime + "/healthz", timeout=1).close()
                return
            except OSError:
                time.sleep(0.1)
        raise RuntimeError(f"{self.mock} did not start: {(self._dir / 'mock.log').read_bytes()[-600:]!r}")

    def target(self, midway: str, command: str = COMMAND) -> LiveTarget:
        self._runs += 1
        return LiveTarget(self._runtime, self._bench, midway, f"run{self._runs}", command)

    def stop(self) -> None:
        if self._process is not None and self._process.poll() is None:
            self._process.terminate()
            self._process.wait(30)
        pg_bin = _postgres_bin()
        if self._pg_data is not None and pg_bin is not None:
            subprocess.run([f"{pg_bin}/pg_ctl", "-D", str(self._pg_data), "-m", "immediate", "stop"], check=False, stdout=subprocess.DEVNULL)
        self._tmp.cleanup()


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="python -m benchmark.connector_kit.live")
    parser.add_argument("--out", required=True)
    parser.add_argument("--partial-commit", action="store_true", help="A1183: the tier-refusal scenario. The midway fault commits a part, so the kit measures tier C. It sets no tier.")
    args = parser.parse_args(argv)
    missing = missing_tools()
    if missing:
        parser.error(f"not run: no {', '.join(missing)} here")
    ledger = LedgerProcess()
    try:
        ledger.start()
        result = qualify(ledger.target("apply_partial" if args.partial_commit else "crash_midway"), connector_id=CONNECTOR, command=COMMAND, retry_horizon_seconds=RETRY_HORIZON_SECONDS, valid_days=VALID_DAYS,
                         now=datetime.now(timezone.utc), synthetic_target=True)
    finally:
        ledger.stop()
    Path(args.out).write_text(json.dumps({**result, "reasons": explain(result["observations"])}, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
