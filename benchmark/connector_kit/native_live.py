"""A1117: the kit's `Target` over the `gwsyn` connector (`services/core/adapters/gwsyn`) and the two synthetic targets it binds. The connector's operations go through the Go connector itself (its
`qualshim` build); the harness's controls and its own view of the truth go to each target's bench listener. It reads no target database. SYNTHETIC: every credential below is invented."""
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
from pathlib import Path
from typing import Any
from urllib.parse import urlsplit

from benchmark.connector_kit.kit import BENCH_WRITER, Unsupported

Json = dict[str, Any]

ROOT = Path(__file__).resolve().parents[2]
READ, WRITE, BENCH = "SYNTHETIC-read-credential", "SYNTHETIC-write-credential", "SYNTHETIC-bench-credential"
TENANT = "ten_synthetic01"
HOLD_MS = 8000  # the mocks' longest hold
IN_FLIGHT_SETTLE = 0.5  # seconds for a dispatched request to reach the mock before the probe reads; a read that comes too early fails the probe, never passes it
HOLD = "gwsyn.cap.place_hold"
# command -> (target, subject kind)
COMMANDS = {
    "gwsyn.cap.reverse_failed_entry": ("mock_ledger", "gwsyn.entry"),
    HOLD: ("mock_ledger", "gwsyn.entry"),
    "gwsyn.cap.update_channel": ("mock_customer", "gwsyn.record"),
}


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


def _call(base: str, method: str, path: str, token: str, body: Json | None = None) -> Json:
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(base + path, data=data, method=method, headers={"Authorization": f"Bearer {token}"})
    with urllib.request.urlopen(request, timeout=20) as response:
        answer: Json = json.load(response)
    return answer


class Stack:
    """A throwaway PostgreSQL, `mock_ledger`, `mock_customer` and the connector's shim, all built from this repository and all on loopback."""

    def __init__(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self._dir = Path(self._tmp.name)
        self._processes: list[subprocess.Popen[bytes]] = []
        self._shims: list["Shim"] = []
        self._pg_data: Path | None = None
        self.urls: dict[str, tuple[str, str]] = {}  # target -> (runtime, bench)
        self._env: dict[str, str] = {}

    def _file(self, name: str, value: str) -> str:
        path = self._dir / name
        path.write_text(value)
        path.chmod(0o600)
        return str(path)

    def start(self) -> None:
        pg_bin = _postgres_bin()
        assert pg_bin is not None
        pg_port, data = _port(), self._dir / "data"
        subprocess.run([f"{pg_bin}/initdb", "-D", str(data), "-A", "trust", "-U", "postgres"], check=True, stdout=subprocess.DEVNULL)
        options = f"-p {pg_port} -k {self._dir} -c listen_addresses=127.0.0.1 -c fsync=off"
        subprocess.run([f"{pg_bin}/pg_ctl", "-D", str(data), "-o", options, "-l", str(self._dir / "pg.log"), "-w", "start"], check=True, stdout=subprocess.DEVNULL)
        self._pg_data = data
        server = f"postgres://postgres@127.0.0.1:{pg_port}/postgres?sslmode=disable"
        read, write, bench = self._file("read", READ), self._file("write", WRITE), self._file("bench", BENCH)
        for name, prefix in (("mock_ledger", "MOCK_LEDGER"), ("mock_customer", "MOCK_CUSTOMER")):
            subprocess.run([f"{pg_bin}/psql", server, "-qc", f"CREATE DATABASE kit_{name}"], check=True)
            command = name.replace("_", "-")
            executable = self._dir / command
            subprocess.run(["go", "build", "-o", str(executable), f"./cmd/{command}"], cwd=ROOT / "synthetic" / name, check=True)
            runtime_port, bench_port = _port(), _port()
            dsn = self._file(f"{name}.dsn", urlsplit(server)._replace(path=f"/kit_{name}").geturl())
            env = {"PATH": os.environ["PATH"], f"{prefix}_TENANT_ID": TENANT, f"{prefix}_DSN_FILE": dsn, f"{prefix}_READ_CREDENTIAL_FILE": read, f"{prefix}_WRITE_CREDENTIAL_FILE": write,
                   f"{prefix}_BENCH_CREDENTIAL_FILE": bench, f"{prefix}_ADDR": f"127.0.0.1:{runtime_port}", f"{prefix}_BENCH_ADDR": f"127.0.0.1:{bench_port}"}
            with open(self._dir / f"{name}.log", "wb") as log:
                self._processes.append(subprocess.Popen([str(executable)], env=env, stdout=log, stderr=subprocess.STDOUT))
            self.urls[name] = (f"http://127.0.0.1:{runtime_port}", f"http://127.0.0.1:{bench_port}")
            self._await(name)
        self._shim = self._dir / "gwsyn.test"
        subprocess.run(["go", "test", "-c", "-tags", "qualshim", "-o", str(self._shim), "./adapters/gwsyn"], cwd=ROOT / "services" / "core", check=True)
        self._env = {"PATH": os.environ["PATH"], "SHIM_TENANT": TENANT}
        for prefix, name in (("SHIM_LEDGER", "mock_ledger"), ("SHIM_RECORDS", "mock_customer")):
            self._env.update({f"{prefix}_URL": self.urls[name][0], f"{prefix}_READ_FILE": read, f"{prefix}_WRITE_FILE": write})

    def _await(self, name: str) -> None:
        for _ in range(100):
            try:
                urllib.request.urlopen(self.urls[name][0] + "/healthz", timeout=1).close()
                return
            except OSError:
                time.sleep(0.1)
        raise RuntimeError(f"{name} did not start: {(self._dir / f'{name}.log').read_bytes()[-600:]!r}")

    def shim(self) -> "Shim":
        shim = Shim(subprocess.Popen([str(self._shim), "-test.run", "^TestQualShim$"], env=self._env, stdin=subprocess.PIPE, stdout=subprocess.PIPE))
        self._shims.append(shim)
        return shim

    def stop(self) -> None:
        for shim in self._shims:
            shim.close()
        for process in self._processes:
            if process.poll() is None:
                process.terminate()
                process.wait(30)
        pg_bin = _postgres_bin()
        if self._pg_data is not None and pg_bin is not None:
            subprocess.run([f"{pg_bin}/pg_ctl", "-D", str(self._pg_data), "-m", "immediate", "stop"], check=False, stdout=subprocess.DEVNULL)
        self._tmp.cleanup()


class Shim:
    """One running copy of the Go connector. One request at a time; a held dispatch gets its own copy."""

    def __init__(self, process: "subprocess.Popen[bytes]") -> None:
        self._process = process

    def ask(self, op: str, request: Json | None = None) -> Json:
        assert self._process.stdin is not None and self._process.stdout is not None
        self._process.stdin.write((json.dumps({"op": op, "request": request}) + "\n").encode())
        self._process.stdin.flush()
        seen: list[bytes] = []
        while line := self._process.stdout.readline():
            if line.startswith(b"SHIM "):
                answer: Json = json.loads(line[5:])
                return answer
            seen.append(line)
        raise RuntimeError(f"the connector shim stopped: {b''.join(seen)[-600:]!r}")

    def close(self) -> None:
        if self._process.stdin is not None and not self._process.stdin.closed:
            self._process.stdin.close()
        try:
            self._process.wait(30)
        except subprocess.TimeoutExpired:
            self._process.kill()


class GwsynTarget:
    """One qualification run of one command."""

    def __init__(self, stack: Stack, command: str, run: str) -> None:
        self._command, self._run = command, run
        self._name, self._kind = COMMANDS[command]
        self._runtime, self._bench = stack.urls[self._name]
        self._shim, self._flight_shim = stack.shim(), stack.shim()
        self._next_fault: str | None = None
        self._faults = 0
        self._refs: dict[str, str] = {}  # kit key -> subject ref
        self._keys: dict[str, str] = {}  # target key -> kit key
        self._fresh: dict[str, Json] = {}  # subject ref -> the record as it was made
        self._harness_keys: set[str] = set()  # the harness's own holds, which are not effects of the command under test
        self._held: set[str] = set()
        self._flight: tuple[str, threading.Thread] | None = None

    def _control(self, path: str, body: Json | None = None) -> Json:
        return _call(self._bench, "POST", path, BENCH, body)

    def _truth(self) -> Json:
        return _call(self._bench, "GET", "/truth/v1/state", BENCH)

    def _key(self, key: str) -> str:
        target = "idk_v1_" + hashlib.sha256(f"{self._run}:{key}".encode()).hexdigest()
        self._keys[target] = key
        return target

    def _arm(self, kind: str, subject: str) -> None:
        self._faults += 1
        self._control("/control/v1/faults", {"fault_id": f"fp-{self._run}-{self._faults}", "kind": kind, "match": {"ref": subject, "operation": "apply"}, "params": {}, "count": 1})

    def describe(self) -> Json:
        return self._shim.ask("describe")

    def new_subject(self) -> str:
        record_id = str(self._control("/control/v1/subjects")["subject_ref"]).split(":", 1)[1]
        ref = f"{self._kind}:{record_id}"
        self._fresh[ref] = self._truth()["records"][record_id]
        return ref

    def read_state(self, subject: str) -> Json:
        state = self._shim.ask("read_state", {"schema_version": "1.0", "operation": "read_state", "kind": "request", "tenant_id": TENANT, "subject_ref": subject})
        state["corrections"] = [{**c, "idempotency_key": self._keys.get(c["idempotency_key"], c["idempotency_key"])} for c in state["corrections"]]
        return state

    def _params(self, subject: str, command: str) -> Json:
        record_id = subject.split(":", 1)[1]
        if command == HOLD:
            return {"original_ref": record_id}
        if command == "gwsyn.cap.update_channel":
            return {"record_ref": record_id, "value_ref": "email", "expected_version": 1}
        return {"original_ref": record_id, "quantity": self._fresh[subject]["amount_minor"]}

    def _send(self, shim: Shim, subject: str, command: str, key: str, expected_version: str, original: str) -> Json:
        return shim.ask("apply", {"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": TENANT, "subject_ref": subject, "command": command,
                                  "params": self._params(subject, command), "idempotency_key": self._key(key), "expected_version": expected_version, "slot_key": f"gwsyn.original:{self._run}:{original}"})

    def apply(self, subject: str, command: str, key: str, expected_version: str, original: str) -> Json:
        self._refs.setdefault(key, subject)
        kind, self._next_fault = self._next_fault, None
        if kind is not None:
            self._arm(kind, subject)
        return self._send(self._shim, subject, command, key, expected_version, original)

    def find_effect(self, key: str) -> Json:
        return self._shim.ask("find_effect", {"schema_version": "1.0", "operation": "find_effect", "kind": "request", "tenant_id": TENANT, "subject_ref": self._refs[key], "idempotency_key": self._key(key)})

    def true_effects(self, subject: str) -> int:
        """The effects of the command under test on the subject. A record that changed with no effect to show for it counts as one: that is what a partial commit leaves."""
        record_id = subject.split(":", 1)[1]
        truth = self._truth()
        count = sum(1 for e in truth["effects"] if e["subject"] == record_id and e["idempotency_key"] not in self._harness_keys)
        now, made = truth["records"][record_id], self._fresh[subject]
        ignored = {"_version", "outside_edit"} | ({"hold"} if subject in self._held else set())
        changed = any(now.get(k) != made.get(k) for k in set(now) | set(made) if k not in ignored)
        return count or int(changed)

    def fail_next_midway(self) -> None:
        self._next_fault = "crash_midway"

    def lie_on_next(self) -> None:
        self._next_fault = "lying_ack"

    def hold_in_flight(self, subject: str, command: str, key: str) -> None:
        self._refs[key] = subject
        version: str = self.read_state(subject)["version_token"]
        self._control("/control/v1/hold", {"ref": subject, "duration_ms": HOLD_MS})
        thread = threading.Thread(target=self._send, args=(self._flight_shim, subject, command, key, version, f"flight-{key}"), daemon=True)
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
        try:
            self._control("/control/v1/clock", {"advance_seconds": seconds})
        except urllib.error.HTTPError as err:
            if err.code != 404:
                raise
            raise Unsupported(f"{self._name} has no clock control") from err

    def write_as(self, writer: str, subject: str) -> bool:
        if writer != BENCH_WRITER:
            raise Unsupported(f"{self._name} cannot write as {writer!r}: it has only the bench's own outside writer")
        record_id = subject.split(":", 1)[1]
        before = self._truth()["records"][record_id]["_version"]
        self._arm("outside_writer", subject)
        return bool(self._truth()["records"][record_id]["_version"] != before)

    def place_hold(self, subject: str) -> None:
        if self._name != "mock_ledger":
            raise Unsupported(f"{self._name} has no hold")
        key = f"harness-hold-{subject}"
        self._harness_keys.add(self._key(key))
        self._held.add(subject)
        self._send(self._shim, subject, HOLD, key, self.read_state(subject)["version_token"], key)
