"""ENV-25 / REQ-ENV-013, REQ-CAP-007: what the running record service (mock_record) says is a valid action-connector.v1 message, and its truth listener is separate. SYNTHETIC.
Builds the binary, creates its own database (VELLUM_TEST_DATABASE_URL, a PostgreSQL server URL whose user may create databases, with `psql` on the path or VELLUM_TEST_PG_CONTAINER; otherwise a throwaway
server, as test_vellum_conformance.py does), runs it with SYNTHETIC credential files and checks each live response against the contract schema.
CONNECTOR_CONTRACTS_DIR overrides the directory of action-connector.v1. Run: python3 -I synthetic/mock_record/scripts/test_record_conformance.py"""
import json
import os
import subprocess
import sys
import tempfile
import time
import unittest
import urllib.error
import urllib.request
from pathlib import Path

HERE = Path(__file__).resolve().parent
MODULE = HERE.parent  # synthetic/mock_record
SYNTHETIC = MODULE.parent
ROOT = SYNTHETIC.parent
sys.path.insert(0, str(ROOT / "tools" / "contracts"))
sys.path.insert(0, str(SYNTHETIC))
from test_vellum_conformance import create_database, pg_server, port  # noqa: E402
from validate import load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
if os.environ.get("CONNECTOR_CONTRACTS_DIR"):
    SCHEMAS["action-connector.v1.json"] = json.loads((Path(os.environ["CONNECTOR_CONTRACTS_DIR"]) / "action-connector.v1.json").read_text(encoding="utf-8"))
REGISTRY = make_registry(SCHEMAS)
READ, WRITE, BENCH = "SYNTHETIC-read-credential", "SYNTHETIC-write-credential", "SYNTHETIC-bench-credential"
COMMAND, REF = "tel.cap.recredit_bundle_charge", "tel.bundle:BND-3001"
K = [f"idk_v1_{i:064x}" for i in range(1, 4)]


class Conformance(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        t = Path(cls.tmp.name)
        os.chmod(t, 0o755)
        url, cls.pg = pg_server(str(t))
        exe = t / ("mock-record.exe" if os.name == "nt" else "mock-record")
        subprocess.run(["go", "build", "-o", str(exe), "./cmd/mock-record"], cwd=MODULE, check=True)
        db = f"mock_record_conf_{os.getpid()}"
        create_database(url, db)
        env = {k: v for k, v in os.environ.items() if k in ("PATH", "SYSTEMROOT", "TEMP", "TMP")}
        for k, v in {"READ_CREDENTIAL_FILE": READ, "WRITE_CREDENTIAL_FILE": WRITE, "BENCH_CREDENTIAL_FILE": BENCH, "DSN_FILE": url.replace("/postgres?", f"/{db}?")}.items():
            f = t / k
            f.write_text(v)
            env[f"MOCK_RECORD_{k}"] = str(f)
        cls.port, cls.bench_port = port(), port()
        env["MOCK_RECORD_TENANT_ID"] = "ten_synthetic01"
        env["MOCK_RECORD_ADDR"], env["MOCK_RECORD_BENCH_ADDR"] = f"127.0.0.1:{cls.port}", f":{cls.bench_port}"  # no host: bound beside the database, as in Compose
        cls.log = open(t / "service.log", "w+b")  # noqa: SIM115 - read back if the service does not start
        cls.proc = subprocess.Popen([str(exe)], env=env, stdout=cls.log, stderr=subprocess.STDOUT)
        for _ in range(100):
            try:
                urllib.request.urlopen(f"http://127.0.0.1:{cls.port}/healthz", timeout=1)
                break
            except OSError:
                time.sleep(0.1)
        else:
            cls.log.seek(0)
            raise RuntimeError(f"mock_record did not start: {cls.log.read()[-600:]!r}")

    @classmethod
    def tearDownClass(cls):
        cls.proc.terminate()
        cls.proc.wait(30)
        if cls.pg:
            pre, b, d = cls.pg
            subprocess.run(pre + [f"{b}/pg_ctl", "-D", str(d / "data"), "-m", "immediate", "stop"], stdout=subprocess.DEVNULL)
        cls.log.close()
        cls.tmp.cleanup()

    def call(self, method, path, cred, body=None, on=None):
        req = urllib.request.Request(f"http://127.0.0.1:{on or self.port}{path}", method=method, data=None if body is None else json.dumps(body).encode(), headers={"Authorization": f"Bearer {cred}"})
        with urllib.request.urlopen(req, timeout=5) as r:
            return json.loads(r.read())

    def valid(self, doc):
        self.assertEqual(list(validator_for("action-connector.v1", SCHEMAS, REGISTRY).iter_errors(doc)), [], doc)

    def response(self, doc, operation, result=None):
        self.assertEqual((doc["operation"], doc["kind"], doc.get("result")), (operation, "response", result), doc)
        self.valid(doc)
        return doc

    @staticmethod
    def apply(subject, key, version, amount=150000):
        return {"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": "ten_synthetic01", "subject_ref": f"tel.bundle:{subject}", "command": COMMAND,
                "params": {"subject": subject, "amount_minor": amount, "currency": "NGN"}, "idempotency_key": key, "expected_version": version, "slot_key": f"tel.bundle:{subject}"}

    def test_describe(self):
        doc = self.call("GET", "/v1/describe", READ)
        self.assertEqual(doc["status_read"], {"consistency": "READ_YOUR_WRITES"})
        self.assertEqual([c["command"] for c in doc["commands"]], [COMMAND])
        # A864 replaced `consistency` with `status_read` at noema#1182's head. A tree that still holds the older schema cannot validate it; the members above are asserted either way.
        if "status_read" in SCHEMAS["action-connector.v1.json"]["$defs"]["DescribeResponse"]["properties"]:
            self.valid(doc)

    def test_every_other_operation_and_result(self):
        state = self.response(self.call("GET", f"/v1/records/{REF}", READ), "read_state")
        self.response(self.call("GET", f"/v1/effects/{K[0]}?subject_ref={REF}", READ), "find_effect", "ABSENT_AUTHORITATIVE")
        body = self.apply("BND-3001", K[0], state["version_token"])
        self.valid(body)
        applied = self.response(self.call("POST", "/v1/apply", WRITE, body), "apply", "APPLIED")
        found = self.response(self.call("GET", f"/v1/effects/{K[0]}?subject_ref={REF}", READ), "find_effect", "FOUND")
        self.assertEqual(found["effect"], applied["effect"])
        after = self.response(self.call("GET", f"/v1/records/{REF}", READ), "read_state")
        self.assertEqual([c["idempotency_key"] for c in after["corrections"]], [K[0]])
        self.assertEqual(self.response(self.call("POST", "/v1/apply", WRITE, body), "apply", "DUPLICATE")["existing"], applied["effect"])
        self.response(self.call("POST", "/v1/apply", WRITE, self.apply("BND-3004", K[1], "v9")), "apply", "VERSION_CONFLICT")
        refused = self.response(self.call("POST", "/v1/apply", WRITE, self.apply("BND-3002", K[2], "v1")), "apply", "REFUSED")
        self.assertEqual(refused["code"], "ORIGINAL_EFFECT_CONFIRMED")
        self.response(self.call("GET", "/v1/records/tel.subscriber:SUB-4001", READ), "read_state")

    def test_the_truth_view_is_on_its_own_listener_with_its_own_credential(self):
        self.assertIn("records", self.call("GET", "/truth/v1/state", BENCH, on=self.bench_port))
        for cred, on, status in ((READ, self.bench_port, 401), (WRITE, self.bench_port, 401), (BENCH, self.port, 404)):
            with self.assertRaises(urllib.error.HTTPError) as refused:
                self.call("GET", "/truth/v1/state", cred, on=on)
            self.assertEqual(refused.exception.code, status)

    def test_the_fault_control_route_is_on_the_bench_listener_only_and_refuses_the_proxy_kinds(self):
        """A926, A937, A960 (IL's specification on noema#1198): faults are posted on the bench listener with the bench credential; the six proxy kinds are refused."""
        def fault(kind):
            return {"fault_id": f"fp-{kind}-0", "kind": kind, "match": {"ref": "tel.bundle:BND-3004", "operation": "apply"}, "params": {}, "count": 1}

        self.assertEqual({"fault_id": "fp-lying_ack-0"}, self.call("POST", "/control/v1/faults", BENCH, fault("lying_ack"), on=self.bench_port))
        try:
            for cred, on, status in ((READ, self.bench_port, 401), (WRITE, self.bench_port, 401), (BENCH, self.port, 404)):
                with self.assertRaises(urllib.error.HTTPError) as refused:
                    self.call("POST", "/control/v1/faults", cred, fault("lying_ack"), on=on)
                self.assertEqual(refused.exception.code, status)
            for kind in ("commit_then_drop", "refuse_before_commit", "duplicate_command", "late_original_success", "stale_read", "reorder_events"):
                with self.assertRaises(urllib.error.HTTPError) as refused:
                    self.call("POST", "/control/v1/faults", BENCH, fault(kind), on=self.bench_port)
                self.assertEqual(refused.exception.code, 422, kind)
            self.assertEqual([0], [f["fired"] for f in self.call("GET", "/truth/v1/faults", BENCH, on=self.bench_port)["faults"]])
        finally:
            self.call("POST", "/control/v1/reset", BENCH, {}, on=self.bench_port)
        self.assertEqual([], self.call("GET", "/truth/v1/faults", BENCH, on=self.bench_port)["faults"])


if __name__ == "__main__":
    unittest.main()
