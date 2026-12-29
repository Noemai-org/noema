"""BEN-36 (SEC-21, EXE-15): a throwaway REAL `cmd/ops` process for the tests of the gwsyn qualification post. It is built from this repository and runs on loopback over a throwaway PostgreSQL with the repository's own
bench steps: `deploy/compose/postgres/init.sh` (roles), `cmd/migrate` (every migration, 0050 included), `create-tenants.sh` and `provision-tenants.sh` (the tenant `ten_gwsynbench` and its admin emitter login) and
`deploy/compose/tls_local.sh` (the SYNTHETIC operator PKI). The qualification signing key is generated here, inside a temporary directory the ops process alone reads, and deleted with it: this module never
signs anything and only the ops process ever holds the key. Nothing is a stand-in of the signer or of the store. As root, PostgreSQL is run as the `postgres` user (it refuses root). SYNTHETIC: every value is invented."""
import os
import shutil
import ssl
import subprocess
import tempfile
import time
import urllib.request
from pathlib import Path

from benchmark.connector_kit import native_live
from benchmark.connector_kit.provision import tls_context

ROOT = native_live.ROOT
TENANT = "ten_gwsynbench"
KEY_ID = "qualification.ed25519.1"


def missing_tools() -> list[str]:
    needed = {"go": shutil.which("go"), "openssl": shutil.which("openssl"), "PostgreSQL server binaries": native_live._postgres_bin()}
    if os.geteuid() == 0:
        needed["the postgres user (PostgreSQL refuses root)"] = shutil.which("runuser") if shutil.which("runuser") else None
    return [name for name, found in needed.items() if not found]


class OpsStack:
    def __init__(self) -> None:
        self.dir = Path(tempfile.mkdtemp(prefix="gwsyn-ops-"))
        self.pg_dir = Path(tempfile.mkdtemp(prefix="gwsyn-pg-"))
        self.pg_port, self.ops_port = native_live._port(), native_live._port()
        self.url = f"https://127.0.0.1:{self.ops_port}"
        self._pg_bin = str(native_live._postgres_bin())
        self._ops: "subprocess.Popen[bytes] | None" = None
        self._as_pg = ["runuser", "-u", "postgres", "--"] if os.geteuid() == 0 else []

    def _env(self, **extra: str) -> dict[str, str]:
        base = {k: v for k, v in os.environ.items() if not k.startswith("PG")}
        return {**base, "PATH": f"{self._pg_bin}:{os.environ['PATH']}", "PGHOST": "127.0.0.1", "PGPORT": str(self.pg_port), **extra}

    def _run(self, *argv: str, env: dict[str, str] | None = None, cwd: Path | None = None, as_pg: bool = False) -> None:
        done = subprocess.run([*(self._as_pg if as_pg else []), *argv], env=env or self._env(), cwd=cwd, capture_output=True, text=True, check=False)
        if done.returncode != 0:
            raise RuntimeError(f"{argv[0]} failed ({done.returncode}): {done.stderr[-600:]}")

    def _secret(self, path: Path, value: str) -> Path:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(value + "\n")
        path.chmod(0o400)
        return path

    def start(self) -> None:
        os.chmod(self.dir, 0o700)
        if self._as_pg:
            shutil.chown(self.pg_dir, user="postgres")
        os.chmod(self.pg_dir, 0o755)
        data = self.pg_dir / "data"
        self._run(f"{self._pg_bin}/initdb", "-D", str(data), "-A", "trust", "-U", "postgres", as_pg=True)
        self._run(f"{self._pg_bin}/pg_ctl", "-D", str(data), "-o", f"-p {self.pg_port} -k {self.pg_dir} -c listen_addresses=127.0.0.1 -c fsync=off", "-l", str(self.pg_dir / "log"), "-w", "start", as_pg=True)
        secrets = self.dir / "secrets"
        for name in ("noema_core_password", "temporal_password", "noema_migrator_password", "noema_verify_password", "evidence_verify_password", "noema_tenant_login_password"):
            self._secret(secrets / name, f"SYNTHETIC-{name}")
        self._secret(secrets / "emitter_logins" / f"{TENANT}__admin", "SYNTHETIC-admin-login")
        bench = {"NOEMA_TENANTS": TENANT, "NOEMA_EMITTERS": "admin", "NOEMA_ENV_FILE": str(self.dir / "no.env")}
        self._run("sh", str(ROOT / "deploy/compose/postgres/init.sh"), env=self._env(POSTGRES_USER="postgres", NOEMA_SECRETS_DIR=str(secrets), **bench))
        core = ROOT / "services" / "core"
        for name in ("migrate", "ops"):
            self._run("go", "build", "-o", str(self.dir / name), f"./cmd/{name}", cwd=core)
        password = self._secret(self.dir / "migration_password", "SYNTHETIC-noema_migrator_password")
        self._run(str(self.dir / "migrate"), "--host", "127.0.0.1", "--port", str(self.pg_port), "--database", "noema", "--user", "noema_migration_login", "--password-file", str(password), "--sslmode", "disable",
                  "--migrations-dir", str(core / "migrations"))
        self._run("sh", str(ROOT / "deploy/compose/postgres/create-tenants.sh"), env=self._env(PGUSER="postgres", PGDATABASE="noema", **bench))
        self._run("sh", str(ROOT / "deploy/compose/postgres/provision-tenants.sh"), env=self._env(PGUSER="noema_migration_login", PGDATABASE="noema", **bench))
        self._run("sh", str(ROOT / "deploy/compose/tls_local.sh"), str(self.dir / "tls"))
        self._secret(self.dir / "ops_tls.key", (self.dir / "tls" / "ops.key").read_text().rstrip("\n"))
        self._secret(self.dir / "dsn" / TENANT, f"postgres://record_emitter__{TENANT}__admin:SYNTHETIC-admin-login@127.0.0.1:{self.pg_port}/noema?sslmode=disable")
        self._secret(self.dir / "admin_keys" / "admin.ed25519.1.key", "a1" * 32)
        self._secret(self.dir / "qualification_keys" / f"{KEY_ID}.key", os.urandom(32).hex())  # the test-only qualification key: only the ops process reads it
        (self.dir / "qualification_public").mkdir()
        env = {"PATH": os.environ["PATH"], "NOEMA_OPS_LISTEN_ADDR": f"127.0.0.1:{self.ops_port}", "NOEMA_OPS_DSN_DIR": str(self.dir / "dsn"), "NOEMA_OPS_KEY_DIR": str(self.dir / "admin_keys"), "NOEMA_OPS_KEY_MAX_ACTIVE": "1",
               "NOEMA_QUALIFICATION_KEY_DIR": str(self.dir / "qualification_keys"), "NOEMA_QUALIFICATION_PUBLIC_KEY_DIR": str(self.dir / "qualification_public"), "NOEMA_QUALIFICATION_KEY_MAX_ACTIVE": "1",
               "NOEMA_OPS_TLS_CERT_FILE": str(self.dir / "tls" / "ops.crt"), "NOEMA_OPS_TLS_KEY_FILE": str(self.dir / "ops_tls.key"), "NOEMA_OPS_CLIENT_CA_FILE": str(self.dir / "tls" / "operator-ca.crt"),
               "NOEMA_OPS_SWITCH_TIMEOUT_MS": "5000", "NOEMA_OPS_HEADER_TIMEOUT_MS": "5000", "NOEMA_OPS_READ_TIMEOUT_MS": "5000", "NOEMA_OPS_IDLE_TIMEOUT_MS": "5000", "NOEMA_OPS_MAX_HEADER_BYTES": "16384",
               "NOEMA_OPS_WRITE_TIMEOUT_MS": "5000", "NOEMA_OPS_MAX_CERT_VALIDITY_HOURS": "24"}
        with open(self.dir / "ops.log", "wb") as log:
            self._ops = subprocess.Popen([str(self.dir / "ops")], env=env, stdout=log, stderr=subprocess.STDOUT)
        self._await()

    def _await(self) -> None:
        context = self.context()
        for _ in range(100):
            if self._ops is not None and self._ops.poll() is not None:
                break
            try:
                urllib.request.urlopen(urllib.request.Request(self.url + "/v1/ops/none", method="GET"), timeout=1, context=context).close()
                return
            except urllib.error.HTTPError:
                return  # the listener answered (any status): it is up
            except OSError:
                time.sleep(0.1)
        raise RuntimeError(f"ops did not start: {(self.dir / 'ops.log').read_bytes()[-600:]!r}")

    def context(self) -> ssl.SSLContext:
        """The SYNTHETIC operator's side of the mutual TLS (CN op_synthetic)."""
        return tls_context(str(self.dir / "tls" / "operator-ca.crt"), str(self.dir / "tls" / "operator-client.crt"), str(self.dir / "tls" / "operator-client.key"))

    def files(self) -> dict[str, str]:
        """The arguments the driver's command line takes for the operator's side."""
        return {"ops_ca": str(self.dir / "tls" / "operator-ca.crt"), "operator_cert": str(self.dir / "tls" / "operator-client.crt"), "operator_key": str(self.dir / "tls" / "operator-client.key")}

    def public_key_hex(self, key_id: str = KEY_ID) -> str:
        """The PUBLIC half the ops process published for the core to read."""
        return (self.dir / "qualification_public" / f"{key_id}.pub").read_text().strip()

    def sql(self, statement: str) -> list[list[str]]:
        done = subprocess.run([f"{self._pg_bin}/psql", "-X", "-At", "-F", "\t", "-U", "postgres", "-d", "noema", "-c", statement], env=self._env(), capture_output=True, text=True, check=False)
        if done.returncode != 0:
            raise RuntimeError(done.stderr[-400:])
        return [line.split("\t") for line in done.stdout.splitlines()]

    def stop(self) -> None:
        if self._ops is not None and self._ops.poll() is None:
            self._ops.terminate()
            self._ops.wait(30)
        subprocess.run([*self._as_pg, f"{self._pg_bin}/pg_ctl", "-D", str(self.pg_dir / "data"), "-m", "immediate", "stop"], check=False, capture_output=True)
        shutil.rmtree(self.dir, ignore_errors=True)
        shutil.rmtree(self.pg_dir, ignore_errors=True)
