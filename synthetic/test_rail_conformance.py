"""ENV-24 / REQ-ENV-012: what the running Vellum Bank payment rail (mock_switch, mock_destination) says to the runtime is a valid
read_state message of action-connector.v1, the rail serves no write route, and a late settlement driven from the bench control shows
on the runtime read only once the SYNTHETIC clock reaches it. Builds both binaries, runs each on its own database with its own SYNTHETIC
credential files. Run: python3 -I synthetic/test_rail_conformance.py (needs go, PostgreSQL server binaries and jsonschema)."""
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
sys.path.insert(0, str(HERE))
from test_vellum_conformance import SCHEMAS, REGISTRY, pg_server, port, validator_for  # noqa: E402

READ, BENCH = "SYNTHETIC-read-credential", "SYNTHETIC-bench-credential"
RAIL = {"mock_switch": ("mock-switch", "SETTLED"), "mock_destination": ("mock-destination", "RECEIVED")}


class RailConformance(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        t = Path(cls.tmp.name)
        os.chmod(t, 0o755)
        url, cls.pg = pg_server(str(t))
        cls.procs, cls.ports = [], {}
        for svc, (cmd, _) in RAIL.items():
            exe = t / cmd
            subprocess.run(["go", "build", "-o", str(exe), f"./cmd/{cmd}"], cwd=HERE / svc, check=True)
            db = f"{svc}_conf"
            subprocess.run(["psql", url, "-qc", f"CREATE DATABASE {db}"], check=True)
            dsn = url.replace("/postgres?", f"/{db}?")
            name = svc.upper()
            env = {"PATH": os.environ["PATH"]}
            for k, v in {"READ_CREDENTIAL_FILE": READ, "BENCH_CREDENTIAL_FILE": BENCH, "DSN_FILE": dsn}.items():
                f = t / f"{svc}.{k}"
                f.write_text(v)
                env[f"{name}_{k}"] = str(f)
            p, bp = port(), port()
            cls.ports[svc] = (p, bp)
            env[f"{name}_ADDR"], env[f"{name}_BENCH_ADDR"] = f"127.0.0.1:{p}", f"127.0.0.1:{bp}"
            cls.procs.append(subprocess.Popen([str(exe)], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL))
        for svc, (p, _) in cls.ports.items():
            for _ in range(100):
                try:
                    urllib.request.urlopen(f"http://127.0.0.1:{p}/healthz", timeout=1)
                    break
                except OSError:
                    time.sleep(0.1)
            else:
                raise RuntimeError(f"{svc} did not start")

    @classmethod
    def tearDownClass(cls):
        for p in cls.procs:
            p.terminate()
            p.wait(5)
        if cls.pg:
            pre, b, d = cls.pg
            subprocess.run(pre + [f"{b}/pg_ctl", "-D", str(d / "data"), "-m", "immediate", "stop"], stdout=subprocess.DEVNULL)
        cls.tmp.cleanup()

    def call(self, svc, bench, method, path, cred, body=None):
        port_ = self.ports[svc][1 if bench else 0]
        req = urllib.request.Request(f"http://127.0.0.1:{port_}{path}", method=method, data=None if body is None else json.dumps(body).encode(), headers={"Authorization": f"Bearer {cred}"})
        try:
            with urllib.request.urlopen(req, timeout=5) as r:
                return r.status, json.loads(r.read())
        except urllib.error.HTTPError as e:
            return e.code, {}

    def test_each_rail_service_reads_in_the_contract_shape_and_serves_no_write(self):
        for svc, (_, final) in RAIL.items():
            with self.subTest(svc):
                code, doc = self.call(svc, False, "GET", "/v1/records/fin.transfer:TX-3002", READ)
                self.assertEqual(code, 200)
                self.assertEqual(list(validator_for("action-connector.v1", SCHEMAS, REGISTRY).iter_errors(doc)), [], doc)
                self.assertEqual(self.call(svc, False, "POST", "/v1/apply", READ, {})[0], 404)
                ev = {"ref": "TX-3002", "event_id": "ev-conf", "kind": "STATUS", "status": final, "effective_at": "2026-10-01T09:41:00Z", "visible_at": "2026-10-01T10:30:00Z"}
                self.assertEqual(self.call(svc, True, "POST", "/control/v1/events", BENCH, ev)[0], 200)
                self.assertNotEqual(self.call(svc, False, "GET", "/v1/records/fin.transfer:TX-3002", READ)[1]["facts"]["status"], final)
                self.assertEqual(self.call(svc, True, "POST", "/control/v1/clock", BENCH, {"advance_seconds": 3000})[0], 200)
                late = self.call(svc, False, "GET", "/v1/records/fin.transfer:TX-3002", READ)[1]
                self.assertEqual((late["facts"]["status"], late["facts"]["final"]), (final, True))
                self.assertEqual(list(validator_for("action-connector.v1", SCHEMAS, REGISTRY).iter_errors(late)), [], late)


if __name__ == "__main__":
    unittest.main()
