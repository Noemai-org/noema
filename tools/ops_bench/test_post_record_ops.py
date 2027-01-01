"""BEN-36 (SEC-21, EXE-15; REQ-CAP-002, REQ-OPS-006, INV-05, INV-07, INV-29, AGENT-08, AGENT-21): the gwsyn qualification post against the REAL ops process on this branch, over a real PostgreSQL with every migration
(0050 included) and the repository's own bench steps (`tools/ops_bench/ops_bench_stack.py`). The ops process holds the test-only Ed25519 qualification key; this file holds none. A stored record is checked here under the PUBLIC key the
ops process published, by `openssl` (a verifier that shares no code with the signer). No signer and no store is a stand-in. Needs go, openssl, the PostgreSQL server binaries and, as root, the `runuser` command; where
they are missing the tests are SKIPPED with the reason, never faked. SYNTHETIC."""
import json
import re
import ssl
import subprocess
import tempfile
import unittest
import urllib.error
import urllib.request
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Any

from benchmark.connector_kit import post_gwsyn, qualify_gwsyn
from tools.ops_bench import ops_bench_stack
from tools.ops_bench.ops_bench_stack import KEY_ID, TENANT, OpsStack
from benchmark.connector_kit.provision import post_record

Json = dict[str, Any]
TAG = b"noema/connector-qualification/v2\n"
ED25519_SPKI_PREFIX = bytes.fromhex("302a300506032b6570032100")
MISSING = ops_bench_stack.missing_tools()
STACK: OpsStack | None = None
WRITES = {w["capability"]: w for w in qualify_gwsyn.gwsyn_writes()}


def setUpModule() -> None:
    global STACK
    if MISSING:
        raise unittest.SkipTest(f"not run: no {', '.join(MISSING)} here")
    STACK = OpsStack()
    try:
        STACK.start()
    except BaseException:
        STACK.stop()
        raise


def tearDownModule() -> None:
    if STACK is not None:
        STACK.stop()


def verifies(raw: str, tenant: str, public_hex: str) -> bool:
    """Whether the stored record's `sig` is an Ed25519 signature by `public_hex` over the qualification tag and the RFC 8785 form of the record without `sig` and with `tenant_id`. HMAC and every other key ID is no."""
    record = json.loads(raw)
    sig = record.pop("sig")
    if not re.fullmatch(r"qualification\.ed25519\.[1-9][0-9]*", sig["key_id"]) or not re.fullmatch(r"[0-9a-f]{128}", sig["value"]):
        return False
    record["tenant_id"] = tenant
    message = TAG + json.dumps(record, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode("utf-8")
    with tempfile.TemporaryDirectory() as d:
        (Path(d) / "pub.der").write_bytes(ED25519_SPKI_PREFIX + bytes.fromhex(public_hex))
        (Path(d) / "msg").write_bytes(message)
        (Path(d) / "sig").write_bytes(bytes.fromhex(sig["value"]))
        done = subprocess.run(["openssl", "pkeyutl", "-verify", "-pubin", "-inkey", str(Path(d) / "pub.der"), "-keyform", "DER", "-rawin", "-in", str(Path(d) / "msg"), "-sigfile", str(Path(d) / "sig")], capture_output=True)
    return done.returncode == 0


def stamp(t: datetime) -> str:
    return t.strftime("%Y-%m-%dT%H:%M:%SZ")


class Flow(unittest.TestCase):
    counter = 0

    def setUp(self) -> None:
        assert STACK is not None
        Flow.counter += 1
        self.stack = STACK
        self.when = stamp(datetime.now(timezone.utc) - timedelta(hours=1, minutes=Flow.counter))  # its own qualified_at, so a test counts only its own rows
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(lambda: __import__("shutil").rmtree(self.tmp, ignore_errors=True))

    def record(self, capability: str, **change: Any) -> Json:
        w = WRITES[capability]
        r: Json = {"schema_version": "1.0", "connector_id": w["connector_ref"], "command": w["command"], "tier": w["min_tier"], "qualified_at": self.when,
                   "valid_until": stamp(datetime.now(timezone.utc) + timedelta(days=30)),
                   "absence_conditions": {"in_flight_horizon_seconds": 30, "retry_horizon_seconds": 3600, "dedup_window_seconds": 86400, "read_your_writes": True, "lag_bound_seconds": 120},
                   "missing_guarantees": [], "kit_run_sha256": "sha256:" + "c" * 64}
        r.update(change)
        return r

    def doc(self, **change: Any) -> Json:
        return {"results": [{"capability": c, "record": self.record(c, **change)} for c in WRITES], "signed": False, "posted": [], "below_minimum": []}

    def run_driver(self, doc: Json, tenant: str = TENANT, url: str | None = None) -> tuple[int, Json]:
        records, out = self.tmp / "records.json", self.tmp / "out.json"
        records.write_text(json.dumps(doc), encoding="utf-8")
        f = self.stack.files()
        code = post_gwsyn.main(["--records", str(records), "--out", str(out), "--ops-url", url or self.stack.url, "--tenant", tenant, "--ops-ca", f["ops_ca"], "--operator-cert", f["operator_cert"], "--operator-key", f["operator_key"]])
        result: Json = json.loads(out.read_text(encoding="utf-8"))
        return code, result

    def rows(self) -> list[list[str]]:
        return self.stack.sql(f"SELECT tenant_id, command, tier, convert_from(record, 'UTF8') FROM connector_qualification WHERE qualified_at = '{self.when}' ORDER BY command")

    def test_the_three_records_are_signed_by_the_ring_and_stored_once_each(self) -> None:  # SEC-21, EXE-15
        code, out = self.run_driver(self.doc())
        self.assertEqual((0, ["PROVISIONED"] * 3), (code, [x["answer"] for x in out["posted"]]))
        rows = self.rows()
        self.assertEqual(sorted(w["command"] for w in WRITES.values()), [r[1] for r in rows])
        for tenant, _, _, raw in rows:
            self.assertEqual(TENANT, tenant)
            self.assertTrue(verifies(raw, TENANT, self.stack.public_key_hex()), "the stored record verifies under the Ring's public key")
            self.assertEqual(KEY_ID, json.loads(raw)["sig"]["key_id"])
            self.assertFalse(verifies(raw, "ten_other", self.stack.public_key_hex()), "the signature is for this tenant only")

    def test_a_second_post_of_the_same_records_stores_nothing_and_is_not_success(self) -> None:  # AGENT-08
        self.assertEqual(0, self.run_driver(self.doc())[0])
        code, out = self.run_driver(self.doc())
        self.assertEqual((3, ["ALREADY_PROVISIONED", "NOT_SENT", "NOT_SENT"]), (code, [x["answer"] for x in out["posted"]]))
        self.assertEqual(3, len(self.rows()), "the unique key refuses a second row; no row was added")

    def test_another_tenant_is_refused_by_the_driver_and_by_the_ops_route(self) -> None:
        code, out = self.run_driver(self.doc(), tenant="ten_other")
        self.assertEqual((3, []), (code, out["posted"]))
        self.assertIn(TENANT, out["refused"])
        self.assertEqual([], self.rows())
        # past the driver: the route itself finds no admin login for a tenant it holds none for, and stores nothing
        self.assertEqual("NO_SUCH_TENANT", post_record(self.stack.url, "ten_other", self.record("gwsyn.cap.place_hold"), self.stack.context()))
        self.assertEqual([], self.stack.sql("SELECT 1 FROM connector_qualification WHERE tenant_id <> 'ten_gwsynbench'"))

    def test_a_record_that_arrives_signed_is_no_qualification_whatever_the_key(self) -> None:  # INV-34
        ctx: ssl.SSLContext = self.stack.context()
        for sig in ({"key_id": "qualification.hmac.1", "value": "0" * 64}, {"key_id": KEY_ID, "value": "0" * 128}):
            body = json.dumps({**self.record("gwsyn.cap.place_hold"), "sig": sig}).encode()
            req = urllib.request.Request(f"{self.stack.url}/v1/ops/tenants/{TENANT}/connector-qualifications", data=body, headers={"Content-Type": "application/json"}, method="POST")
            with self.assertRaises(urllib.error.HTTPError) as err:
                urllib.request.urlopen(req, timeout=10, context=ctx)
            self.assertEqual(400, err.exception.code)
        self.assertEqual([], self.rows())
        self.assertEqual(0, self.run_driver(self.doc())[0])
        raw = next(r[3] for r in self.rows() if r[1] == "gwsyn.cap.place_hold")
        relabelled = json.loads(raw)
        relabelled["sig"]["key_id"] = "qualification.hmac.1"  # a valid Ed25519 signature under an HMAC label is still no qualification
        self.assertTrue(verifies(raw, TENANT, self.stack.public_key_hex()))
        self.assertFalse(verifies(json.dumps(relabelled), TENANT, self.stack.public_key_hex()), "the check here accepts no HMAC record")

    def test_a_record_altered_after_signing_does_not_verify_and_the_table_will_not_change_it(self) -> None:  # INV-34
        self.assertEqual(0, self.run_driver(self.doc())[0])
        raw = next(r[3] for r in self.rows() if r[1] == "gwsyn.cap.place_hold")
        self.assertTrue(verifies(raw, TENANT, self.stack.public_key_hex()))
        for field, value in (("tier", "A"), ("valid_until", "2099-01-01T00:00:00Z"), ("command", "gwsyn.cap.update_channel")):
            self.assertFalse(verifies(json.dumps({**json.loads(raw), field: value}), TENANT, self.stack.public_key_hex()), field)
        with self.assertRaises(RuntimeError):
            self.stack.sql(f"UPDATE connector_qualification SET tier = 'A' WHERE qualified_at = '{self.when}'")

    def test_a_record_the_evidence_does_not_support_is_refused_and_nothing_is_stored(self) -> None:  # INV-33
        d = self.doc()
        d["results"][0]["record"]["missing_guarantees"] = ["NO_PER_ORIGINAL_RULE"]  # a tier A record may miss none
        code, out = self.run_driver(d)
        self.assertEqual((3, ["REFUSED", "NOT_SENT", "NOT_SENT"]), (code, [x["answer"] for x in out["posted"]]))
        self.assertEqual([], self.rows())

    def test_a_route_that_is_not_there_is_unknown_never_success(self) -> None:  # INV-07
        code, out = self.run_driver(self.doc(), url="https://127.0.0.1:1")
        self.assertEqual((3, [post_gwsyn.OUTCOME_UNKNOWN, "NOT_SENT", "NOT_SENT"]), (code, [x["answer"] for x in out["posted"]]))

    def test_the_tier_gate_reads_the_posted_records_for_the_gwsyn_writes_and_no_other_capability(self) -> None:  # REQ-CAP-002, INV-05
        """The kit's own resolver (`qualifies`, the gate's lookup key and minimum tier) over the stored, signature-checked rows. The Go gate itself is `execution/connector` and its own tests."""
        self.assertEqual(0, self.run_driver(self.doc())[0])
        verified = [json.loads(r[3]) for r in self.rows() if verifies(r[3], TENANT, self.stack.public_key_hex())]
        self.assertEqual(3, len(verified))
        for cap, w in WRITES.items():
            hits = [r for r in verified if qualify_gwsyn.qualifies(w, r)]
            self.assertEqual([w["command"]], [r["command"] for r in hits], cap)
        other = {"capability": "fin.cap.place_dispute_hold", "connector_ref": "fin_core_ledger", "command": "place_dispute_hold", "min_tier": "A"}
        self.assertEqual([], [r for r in verified if qualify_gwsyn.qualifies(other, r)], "no posted gwsyn record qualifies another connector's capability")


if __name__ == "__main__":
    unittest.main()
