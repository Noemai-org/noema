"""ENV-23 / REQ-ENV-009, REQ-CAP-007: what the running Vellum Bank reference build says (mock_ledger, mock_customer) is a valid
action-connector.v1 message, for every operation and result it gives in these runs. Builds both binaries, starts a throwaway
PostgreSQL (or uses VELLUM_TEST_DATABASE_URL, a server URL whose user may create databases), runs each service on its own database with its own
SYNTHETIC credential files, and checks each live response against contracts/schemas/action-connector.v1.json.
Run: python3 -I synthetic/test_vellum_conformance.py (needs go, PostgreSQL server binaries and jsonschema, as the contracts tests do)."""
import glob
import json
import os
import socket
import subprocess
import sys
import tempfile
import time
import unittest
import urllib.request
from pathlib import Path
from urllib.parse import urlsplit

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
sys.path.insert(0, str(ROOT / "tools" / "contracts"))
from validate import load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
READ, WRITE, BENCH = "SYNTHETIC-read-credential", "SYNTHETIC-write-credential", "SYNTHETIC-bench-credential"
TENANT = "ten_synthetic01"
K = [f"idk_v1_{i:064x}" for i in range(1, 8)]


_taken: set[int] = set()


def port():
    """A free port not handed out before in this run: the system may offer the same one again once it is closed."""
    while True:
        with socket.socket() as s:
            s.bind(("127.0.0.1", 0))
            number = s.getsockname()[1]
        if number not in _taken:
            _taken.add(number)
            return number


def with_database(url, db):
    """The same server URL naming another database, with or without a query."""
    return urlsplit(url)._replace(path=f"/{db}").geturl()


def create_database(url, db):
    """CREATE DATABASE through psql when it is on the path, else through the container named by VELLUM_TEST_PG_CONTAINER (a developer machine with Docker and no PostgreSQL client)."""
    container = os.environ.get("VELLUM_TEST_PG_CONTAINER")
    cmd = ["docker", "exec", container, "psql", "-U", "postgres", "-qc", f"CREATE DATABASE {db}"] if container else ["psql", url, "-qc", f"CREATE DATABASE {db}"]
    subprocess.run(cmd, check=True)


def pg_server(tmp):
    url = os.environ.get("VELLUM_TEST_DATABASE_URL")
    if url:
        return url, None
    bins = sorted(glob.glob("/usr/lib/postgresql/*/bin"))
    if not bins:
        raise RuntimeError("no PostgreSQL server binaries; set VELLUM_TEST_DATABASE_URL")
    b, p, d = bins[-1], port(), Path(tmp) / "pg"
    pre = ["runuser", "-u", "postgres", "--"] if hasattr(os, "getuid") and os.getuid() == 0 else []
    d.mkdir()
    if pre:
        subprocess.run(["chown", "-R", "postgres", tmp], check=True)
    subprocess.run(pre + [f"{b}/initdb", "-D", str(d / "data"), "-A", "trust", "-U", "postgres"], check=True, stdout=subprocess.DEVNULL)
    subprocess.run(pre + [f"{b}/pg_ctl", "-D", str(d / "data"), "-o", f"-p {p} -k {d} -c listen_addresses=127.0.0.1 -c fsync=off", "-l", str(d / "log"), "-w", "start"], check=True, stdout=subprocess.DEVNULL)
    return f"postgres://postgres@127.0.0.1:{p}/postgres?sslmode=disable", (pre, b, d)


class DatabaseUrl(unittest.TestCase):
    """Codex P2 on noema#1199: each service gets its own database whatever the shape of the server URL."""

    def test_the_database_is_replaced_with_or_without_a_query(self):
        self.assertEqual(with_database("postgres://postgres@localhost/postgres", "svc_a"), "postgres://postgres@localhost/svc_a")
        self.assertEqual(with_database("postgres://u:p@127.0.0.1:5432/postgres?sslmode=disable", "svc_a"), "postgres://u:p@127.0.0.1:5432/svc_a?sslmode=disable")
        self.assertEqual(with_database("postgres://postgres@localhost", "svc_a"), "postgres://postgres@localhost/svc_a")


class Conformance(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        t = Path(cls.tmp.name)
        os.chmod(t, 0o755)
        url, cls.pg = pg_server(str(t))
        cls.procs, cls.ports, cls.logs = [], {}, {}
        cls.addClassCleanup(lambda: [p.kill() for p in cls.procs if p.poll() is None])  # a failed set-up leaves nothing running
        for svc, cmd in (("mock_ledger", "mock-ledger"), ("mock_customer", "mock-customer")):
            exe = t / (cmd + (".exe" if os.name == "nt" else ""))
            subprocess.run(["go", "build", "-o", str(exe), f"./cmd/{cmd}"], cwd=HERE / svc, check=True)
            db = f"{svc}_conf_{os.getpid()}"  # a server given by URL outlives a run
            create_database(url, db)
            dsn = with_database(url, db)
            env_name = svc.upper()
            files = {"READ_CREDENTIAL_FILE": READ, "WRITE_CREDENTIAL_FILE": WRITE, "BENCH_CREDENTIAL_FILE": BENCH, "DSN_FILE": dsn}
            env = {k: v for k, v in os.environ.items() if k in ("PATH", "SYSTEMROOT", "TEMP", "TMP")}
            for k, v in files.items():
                f = t / f"{svc}.{k}"
                f.write_text(v)
                env[f"{env_name}_{k}"] = str(f)
            p, bp = port(), port()
            cls.ports[svc] = p
            env[f"{env_name}_TENANT_ID"] = TENANT
            env[f"{env_name}_ADDR"], env[f"{env_name}_BENCH_ADDR"] = f"127.0.0.1:{p}", f"127.0.0.1:{bp}"
            cls.logs[svc] = open(t / f"{svc}.log", "w+b")  # noqa: SIM115 - read back if the service does not start
            cls.procs.append(subprocess.Popen([str(exe)], env=env, stdout=cls.logs[svc], stderr=subprocess.STDOUT))
        for svc, p in cls.ports.items():
            for _ in range(100):
                try:
                    urllib.request.urlopen(f"http://127.0.0.1:{p}/healthz", timeout=1)
                    break
                except OSError:
                    time.sleep(0.1)
            else:
                cls.logs[svc].seek(0)
                raise RuntimeError(f"{svc} did not start: {cls.logs[svc].read()[-600:]!r}")

    @classmethod
    def tearDownClass(cls):
        for p in cls.procs:
            p.terminate()
            p.wait(30)
        if cls.pg:
            pre, b, d = cls.pg
            subprocess.run(pre + [f"{b}/pg_ctl", "-D", str(d / "data"), "-m", "immediate", "stop"], stdout=subprocess.DEVNULL)
        for log in cls.logs.values():
            log.close()
        cls.tmp.cleanup()

    def call(self, svc, method, path, cred, body=None):
        req = urllib.request.Request(f"http://127.0.0.1:{self.ports[svc]}{path}", method=method, data=None if body is None else json.dumps(body).encode(), headers={"Authorization": f"Bearer {cred}"})
        with urllib.request.urlopen(req, timeout=5) as r:
            return json.loads(r.read())

    def valid(self, doc):
        self.assertEqual(list(validator_for("action-connector.v1", SCHEMAS, REGISTRY).iter_errors(doc)), [], doc)
        return doc

    @staticmethod
    def apply(cmd, params, key, version, slot):
        return {"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": TENANT, "subject_ref": f"fin.record:{params['subject']}", "command": cmd, "params": params, "idempotency_key": key, "expected_version": version, "slot_key": slot}

    def response(self, doc, operation):
        self.valid(doc)
        self.assertEqual((doc["operation"], doc["kind"]), (operation, "response"))
        return doc

    def test_the_ledger_speaks_the_contract(self):
        s = "mock_ledger"
        described = self.response(self.call(s, "GET", "/v1/describe", READ), "describe")
        self.assertEqual(sorted(c["command"] for c in described["commands"]), ["fin.cap.place_dispute_hold", "fin.cap.refund_unmatched_charge", "fin.cap.reverse_failed_debit"])
        self.assertEqual((described["status_read"]["consistency"], described["time_semantics"]["clock"]), ("READ_YOUR_WRITES", "SYNTHETIC"))
        state = self.response(self.call(s, "GET", f"/v1/records/fin.transaction:ENT-1005?tenant_id={TENANT}", READ), "read_state")
        self.assertEqual(state["corrections"], [])
        self.assertEqual(self.response(self.call(s, "GET", f"/v1/effects/{K[0]}?tenant_id={TENANT}&subject_ref=fin.transaction:ENT-1005", READ), "find_effect")["result"], "ABSENT_AUTHORITATIVE")
        body = self.apply("fin.cap.reverse_failed_debit", {"subject": "ENT-1005", "amount_minor": 20000}, K[0], state["version_token"], "fin.debit:ENT-1005")
        self.valid(body)  # the request this suite sends is itself a contract message
        applied = self.response(self.call(s, "POST", "/v1/apply", WRITE, body), "apply")
        self.assertEqual((applied["result"], applied["effect"]["command"]), ("APPLIED", "fin.cap.reverse_failed_debit"))
        found = self.response(self.call(s, "GET", f"/v1/effects/{K[0]}?tenant_id={TENANT}&subject_ref=fin.transaction:ENT-1005", READ), "find_effect")
        self.assertEqual((found["result"], found["effect"]), ("FOUND", applied["effect"]))
        after = self.response(self.call(s, "GET", f"/v1/records/fin.transaction:ENT-1005?tenant_id={TENANT}", READ), "read_state")
        self.assertEqual([c["idempotency_key"] for c in after["corrections"]], [K[0]])
        duplicate = self.response(self.call(s, "POST", "/v1/apply", WRITE, body), "apply")
        self.assertEqual((duplicate["result"], duplicate["existing"]), ("DUPLICATE", applied["effect"]))
        late = self.apply("fin.cap.place_dispute_hold", {"subject": "ENT-1005"}, K[1], "v1", "fin.hold:ENT-1005")
        conflict = self.response(self.call(s, "POST", "/v1/apply", WRITE, late), "apply")
        self.assertEqual((conflict["result"], conflict["current_version"]), ("VERSION_CONFLICT", after["version_token"]))
        again = self.apply("fin.cap.reverse_failed_debit", {"subject": "ENT-1001", "amount_minor": 125001}, K[2], "v1", "fin.debit:ENT-1001")
        refused = self.response(self.call(s, "POST", "/v1/apply", WRITE, again), "apply")
        self.assertEqual((refused["result"], refused["code"]), ("REFUSED", "MAGNITUDE_EXCEEDS_BOUND"))

    def test_the_customer_service_speaks_the_contract(self):
        s = "mock_customer"
        self.response(self.call(s, "GET", "/v1/describe", READ), "describe")
        state = self.response(self.call(s, "GET", f"/v1/records/acct.customer:CUS-2002?tenant_id={TENANT}", READ), "read_state")
        refused = self.response(self.call(s, "POST", "/v1/apply", WRITE, self.apply("acct.cap.update_contact_channel", {"subject": "CUS-2002", "channel": "email", "value": "synthetic@example.invalid"}, K[3], state["version_token"], "acct.contact:CUS-2002")), "apply")
        self.assertEqual((refused["result"], refused["code"]), ("REFUSED", "CONTACT_OWNERSHIP_UNVERIFIED"))


if __name__ == "__main__":
    unittest.main()
