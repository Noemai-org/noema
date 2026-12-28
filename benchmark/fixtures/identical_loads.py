"""The whole state of a stand-in, for the proof that two loads of one seeded fixture set are identical (ENV-16, A1977, REQ-ENV-002). SYNTHETIC; benchmark only, never reachable from the core.

`StandInProcess` runs the real service (`synthetic/standin`) on this host with keys made for one run. `state_of` reads every route of both of its sides for a loaded world and keeps each answer's bytes; `differences` names what
two sets of such states do not share."""
import base64
import hashlib
import hmac
import os
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path
from typing import Any

Json = dict[str, Any]
ROOT = Path(__file__).resolve().parents[2]
CONTROL = "/control/v1/standin"
OF_A_PRINCIPAL = ("/standin/v1/principal", "/standin/v1/beneficiaries", "/standin/v1/transactions")
OF_A_TRANSACTION = ("ledger-entries", "switch-status", "destination-status")
ASSERTION_SECONDS = 60  # the lifetime of a read's identity assertion


def _free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return int(s.getsockname()[1])


class StandInProcess:
    """One new, empty stand-in on the loopback address, ended when the block ends."""

    tenant_id = "ten_alpha"

    @staticmethod
    def build(directory: Path) -> Path:
        binary = directory / "standin"
        subprocess.run(["go", "build", "-o", str(binary), "./cmd/standin"], cwd=ROOT / "synthetic" / "standin", check=True, timeout=600)
        return binary

    def __init__(self, binary: Path) -> None:
        self._binary, self._directory = binary, tempfile.TemporaryDirectory()
        self._keys = {name: os.urandom(20).hex() for name in ("bench", "runtime", "principal")}
        for name, key in self._keys.items():
            self.credential(name).write_text(key, encoding="utf-8")

    def credential(self, name: str) -> Path:
        return Path(self._directory.name) / name

    def __enter__(self) -> "StandInProcess":
        data, control = _free_port(), _free_port()
        self.data, self.control = f"http://127.0.0.1:{data}", f"http://127.0.0.1:{control}"
        self._process = subprocess.Popen([str(self._binary)], stderr=subprocess.DEVNULL, env={
            "STANDIN_DATA_LISTEN": f"127.0.0.1:{data}", "STANDIN_CONTROL_LISTEN": f"127.0.0.1:{control}", "STANDIN_TENANT_ID": self.tenant_id,
            "STANDIN_BENCH_TOKEN_FILE": str(self.credential("bench")), "STANDIN_RUNTIME_TOKEN_FILE": str(self.credential("runtime")), "STANDIN_PRINCIPAL_KEY_FILE": str(self.credential("principal"))})
        try:
            for port in (data, control):
                self._wait_for(port)
        except BaseException:
            self.__exit__()
            raise
        return self

    def __exit__(self, *_: Any) -> None:
        self._process.terminate()
        self._process.wait(10)
        self._directory.cleanup()

    def _wait_for(self, port: int) -> None:
        deadline = time.monotonic() + 30
        while True:
            try:
                socket.create_connection(("127.0.0.1", port), timeout=1).close()
                return
            except OSError:
                if time.monotonic() > deadline or self._process.poll() is not None:
                    raise RuntimeError("the stand-in did not start") from None
                time.sleep(0.05)

    def read(self, path: str, who: str | None = None) -> bytes:
        """The status and the body of one read: of the data side as the core's adapter makes it for `who`, else of the control side."""
        headers = {"Authorization": "Bearer " + self._keys["runtime" if who else "bench"]}
        if who:
            headers["X-Principal-Assertion"] = self._assertion(who)
        request = urllib.request.Request((self.data if who else self.control) + path, headers=headers)
        try:
            with urllib.request.urlopen(request, timeout=10) as response:
                return f"{response.status} ".encode() + bytes(response.read())
        except urllib.error.HTTPError as error:
            return str(error.code).encode() + b" " + error.read()

    def _assertion(self, who: str) -> str:
        expiry = int(time.time()) + ASSERTION_SECONDS
        text = f"noema-standin-principal-v2\nstandin\n{who}\n{self.tenant_id}\n{expiry}"
        name, tenant = (base64.urlsafe_b64encode(v.encode()).decode().rstrip("=") for v in (who, self.tenant_id))
        return f"v2.{name}.{tenant}.{expiry}." + hmac.new(self._keys["principal"].encode(), text.encode(), hashlib.sha256).hexdigest()


def state_of(service: StandInProcess, payload: Json) -> dict[str, bytes]:
    """Every answer of the service for the world `payload` describes: its own report of the load, and each principal's reads of themselves and of every transaction, another principal's included (which looks absent)."""
    refs = sorted(payload["ledger_entries"])
    state = {f"control {CONTROL}": service.read(CONTROL)}
    for who in sorted(payload["principals"]):
        for path in (*OF_A_PRINCIPAL, *(f"/standin/v1/transactions/{ref}/{what}" for ref in refs for what in OF_A_TRANSACTION)):
            state[f"{who} {path}"] = service.read(path, who)
    return state


def differences(first: dict[str, dict[str, bytes]], second: dict[str, dict[str, bytes]]) -> list[str]:
    """`<fixture>: <answer>` for every answer the two loads do not share, and every fixture only one of them holds."""
    found = [f"{name}: loaded once only" for name in sorted(set(first) ^ set(second))]
    for name in sorted(set(first) & set(second)):
        a, b = first[name], second[name]
        found += [f"{name}: {key}" for key in sorted(set(a) | set(b)) if a.get(key) != b.get(key)]
    return found
