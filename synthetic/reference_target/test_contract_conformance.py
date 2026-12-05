"""ENV-23 / REQ-ENV-009, REQ-CAP-007: what the running reference target says is valid action-connector.v1, for every operation and result it can give.
Builds the Go binary, runs it with two SYNTHETIC credential files, and checks each live response against contracts/schemas/action-connector.v1.json.
Run: python3 -I synthetic/reference_target/test_contract_conformance.py (needs go and jsonschema, as tools/contracts does)."""
import json
import socket
import subprocess
import sys
import tempfile
import time
import unittest
import urllib.error
import urllib.request
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(ROOT / "tools" / "contracts"))
from validate import load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
READ, WRITE = "SYNTHETIC-read-credential", "SYNTHETIC-write-credential"
KEY1, KEY2, KEY3 = ("idk_v1_" + c * 64 for c in "123")


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


class Conformance(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        d = Path(cls.tmp.name)
        (d / "read").write_text(READ)
        (d / "write").write_text(WRITE)
        subprocess.run(["go", "build", "-o", str(d / "rt"), "./cmd/reference-target"], cwd=HERE, check=True)
        cls.port = free_port()
        cls.proc = subprocess.Popen([str(d / "rt")], env={"REFERENCE_TARGET_ADDR": f"127.0.0.1:{cls.port}", "REFERENCE_TARGET_READ_CREDENTIAL_FILE": str(d / "read"),
                                                          "REFERENCE_TARGET_WRITE_CREDENTIAL_FILE": str(d / "write")})
        for _ in range(50):
            try:
                urllib.request.urlopen(f"http://127.0.0.1:{cls.port}/healthz", timeout=1)
                return
            except OSError:
                time.sleep(0.1)
        raise RuntimeError("the reference target did not start")

    @classmethod
    def tearDownClass(cls):
        cls.proc.terminate()
        cls.proc.wait(5)
        cls.tmp.cleanup()

    def call(self, method, path, cred, body=None):
        req = urllib.request.Request(f"http://127.0.0.1:{self.port}{path}", method=method, data=None if body is None else json.dumps(body).encode(),
                                     headers={"Authorization": f"Bearer {cred}"})
        with urllib.request.urlopen(req, timeout=5) as r:
            self.assertEqual(r.headers["X-Reference-Target-Synthetic"], "true")
            return json.loads(r.read())

    def valid(self, doc):
        errors = list(validator_for("action-connector.v1", SCHEMAS, REGISTRY).iter_errors(doc))
        self.assertEqual(errors, [], doc)
        return doc

    def apply_body(self, key, version, slot, value="CLOSED"):
        return {"schema_version": "1.0", "operation": "apply", "direction": "REQUEST", "command": "ref.cap.set_attribute",
                "params": {"subject": "R-1001", "name": "status", "value": value}, "idempotency_key": key, "expected_version": version, "slot_key": slot}

    def test_every_response_the_target_can_give_is_a_valid_contract_message(self):
        self.valid({"schema_version": "1.0", "operation": "describe", "direction": "REQUEST"})
        self.valid(self.call("GET", "/v1/describe", READ))
        state = self.valid(self.call("GET", "/v1/records/ref.record:R-1001", READ))
        self.assertEqual(self.valid(self.call("GET", f"/v1/effects/{KEY1}", READ))["result"], "ABSENT_AUTHORITATIVE")
        applied = self.valid(self.call("POST", "/v1/apply", WRITE, self.apply_body(KEY1, state["version_token"], "ref.attr:R-1001")))
        self.assertEqual(applied["result"], "APPLIED")
        self.assertEqual(self.valid(self.call("GET", f"/v1/effects/{KEY1}", READ))["result"], "FOUND")
        self.assertEqual(self.valid(self.call("POST", "/v1/apply", WRITE, self.apply_body(KEY1, state["version_token"], "ref.attr:R-1001")))["result"], "DUPLICATE")
        self.assertEqual(self.valid(self.call("POST", "/v1/apply", WRITE, self.apply_body(KEY2, "v1", "ref.attr:R-1001-b")))["result"], "VERSION_CONFLICT")
        refused = self.valid(self.call("POST", "/v1/apply", WRITE, self.apply_body(KEY3, "v2", "ref.attr:R-1001")))
        self.assertEqual((refused["result"], refused["code"]), ("REFUSED", "REMEDY_SLOT_TAKEN"))
        after = self.valid(self.call("GET", "/v1/records/ref.record:R-1001", READ))
        self.assertEqual((after["version_token"], len(after["applied_corrections"])), ("v2", 1))


if __name__ == "__main__":
    unittest.main()
