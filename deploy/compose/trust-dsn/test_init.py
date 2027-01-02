"""The Trust login DSN init step (deploy/compose/trust-dsn/init.py; A356, INV-29, AGENT-16; noema#730 follow-up).

The core reads NOEMA_TRUST_DSN_DIR: one regular file per tenant, named by the tenant ID, holding that tenant's `trust_rw__<tenant>` login as a DSN. A DSN holds a password, so the files are
secrets: this one-shot step builds them from each login's own file secret (`power_logins/<group>__<tenant>`, SEC-15, DEBT-13) and the tenant list, at mode 0400 owned by the core's user, and checks that it did.
These tests run the real script on real files (the target user is the current user, so no privilege is needed) and check that it fails closed and never prints a password. SYNTHETIC values."""
import os
import stat
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / "init.py"
PASSWORD = "c0ffee" * 8  # SYNTHETIC
POWER_GROUPS = ("trust_rw", "orchestrator_rw", "record_read", "execution_rw", "outcome_rw", "evidence_rw")


def pw(group: str, tenant: str) -> str:
    """The synthetic own secret of one power login (SEC-15): different for every group and tenant, and containing PASSWORD so a leak into output is caught by the existing assertNotIn."""
    return f"{PASSWORD}.{group}.{tenant}"


def run(src: Path, out: Path, **extra: str) -> subprocess.CompletedProcess[str]:
    env = {"PATH": os.environ.get("PATH", ""), "TRUST_DSN_SRC": str(src), "TRUST_DSN_POWER": str(src.parent / "power"), "TRUST_DSN_OUT": str(out), "TRUST_DSN_UID": str(os.getuid()), "TRUST_DSN_GID": str(os.getgid()), "TRUST_DSN_TENANTS": "ten_aa ten_bb"}
    env.update(extra)
    return subprocess.run([sys.executable, "-I", str(SCRIPT)], env=env, capture_output=True, text=True, check=False)


class InitTrustDsn(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.src, self.out = Path(self.tmp.name) / "src", Path(self.tmp.name) / "out"
        self.src.mkdir()
        self.out.mkdir()
        self.power = Path(self.tmp.name) / "power"
        self.power.mkdir()
        for g in POWER_GROUPS:
            for t in ("ten_aa", "ten_bb"):
                self.put(g, t, pw(g, t))

    def put(self, group: str, tenant: str, value: str) -> None:
        (self.power / f"{group}__{tenant}").write_text(value + "\n", encoding="utf-8")

    def clear(self) -> None:
        for f in self.out.iterdir():
            f.chmod(0o600)
            f.unlink()

    def test_one_file_per_tenant_named_by_the_tenant_holding_that_tenants_trust_login_at_0400(self) -> None:
        r = run(self.src, self.out)
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertEqual(sorted(p.name for p in self.out.iterdir()), ["ten_aa", "ten_bb"])
        for tenant in ("ten_aa", "ten_bb"):
            f = self.out / tenant
            st = f.stat()
            self.assertEqual(stat.S_IMODE(st.st_mode), 0o400, tenant)
            self.assertEqual(st.st_uid, os.getuid(), tenant)
            self.assertEqual(f.read_text(encoding="utf-8").strip(), f"postgres://trust_rw__{tenant}:{pw('trust_rw', tenant)}@postgres:5432/noema", tenant)

    def test_each_file_names_its_own_tenants_login_and_no_other(self) -> None:
        run(self.src, self.out)
        a, b = (self.out / "ten_aa").read_text(encoding="utf-8"), (self.out / "ten_bb").read_text(encoding="utf-8")
        self.assertIn("trust_rw__ten_aa", a)
        self.assertNotIn("ten_bb", a)
        self.assertIn("trust_rw__ten_bb", b)
        self.assertNotIn("ten_aa", b)

    def test_it_never_prints_the_password_and_names_the_files(self) -> None:
        r = run(self.src, self.out)
        self.assertNotIn(PASSWORD, r.stdout + r.stderr)
        self.assertIn("ten_aa", r.stdout)

    def test_a_second_run_replaces_the_files_and_stays_at_0400(self) -> None:
        self.assertEqual(run(self.src, self.out).returncode, 0)
        self.put("trust_rw", "ten_aa", "f00dfeed" * 6)
        r = run(self.src, self.out)
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertEqual(stat.S_IMODE((self.out / "ten_aa").stat().st_mode), 0o400)
        self.assertIn("f00dfeed" * 6, (self.out / "ten_aa").read_text(encoding="utf-8"))

    def test_it_fails_closed_and_leaves_nothing_behind(self) -> None:
        cases = {
            "no tenant": {"TRUST_DSN_TENANTS": ""},
            "a tenant that is not a tenant ID": {"TRUST_DSN_TENANTS": "ten_aa bad"},
            "a tenant ID that is too short": {"TRUST_DSN_TENANTS": "ten_a"},
            "a tenant with a path in it": {"TRUST_DSN_TENANTS": "ten_aa ../ten_bb"},
            "the same tenant twice": {"TRUST_DSN_TENANTS": "ten_aa ten_aa"},
            "a bad target user": {"TRUST_DSN_UID": "0"},
            "a target user that is not a number": {"TRUST_DSN_UID": "root"},
        }
        for name, extra in cases.items():
            with self.subTest(name):
                self.clear()
                r = run(self.src, self.out, **extra)
                self.assertNotEqual(r.returncode, 0, name)
                self.assertEqual(list(self.out.iterdir()), [], f"{name}: a file was left behind")
                self.assertNotIn(PASSWORD, r.stdout + r.stderr)

    def test_a_tenant_dropped_from_the_list_leaves_no_file_behind(self) -> None:
        # C1 on noema#790 (P3): the volume is persistent and the core builds a pool for every file in it, so a tenant removed from the list must not keep its DSN file.
        self.assertEqual(run(self.src, self.out).returncode, 0)
        self.assertEqual(sorted(p.name for p in self.out.iterdir()), ["ten_aa", "ten_bb"])
        r = run(self.src, self.out, TRUST_DSN_TENANTS="ten_aa")
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertEqual(sorted(p.name for p in self.out.iterdir()), ["ten_aa"], "ten_bb's DSN file was kept")
        self.assertNotIn("ten_bb", r.stdout + r.stderr)

    def test_an_entry_that_is_not_a_tenant_file_stops_the_step(self) -> None:
        for make in (lambda: (self.out / "stray.txt").write_text("x", encoding="utf-8"), lambda: (self.out / "ten_a").write_text("x", encoding="utf-8"), lambda: (self.out / "sub").mkdir()):
            with self.subTest():
                self.clear()
                make()
                r = run(self.src, self.out)
                self.assertNotEqual(r.returncode, 0, "the volume holds an entry that is not a tenant file")
                self.assertNotIn(PASSWORD, r.stdout + r.stderr)
                for p in list(self.out.iterdir()):
                    if p.is_dir():
                        p.rmdir()

    # A506 (interim, from the code): four DSN directories, one file per tenant named by the tenant id, each holding a different login: `trust_rw__<t>`, `orchestrator_rw__<t>` and `record_read__<t>`
    # (the shared tenant login password) and `record_emitter__<t>__core-edge` (its own per-login secret, emitter_logins/<t>__core-edge). One job per output directory.
    EDGE_PASSWORD = "synthetic-edge-login-secret"  # SYNTHETIC: readable, so no scanner reads it as a credential

    def jobs_env(self) -> dict[str, str]:
        emitters = Path(self.tmp.name) / "emitters"
        emitters.mkdir(exist_ok=True)
        for t in ("ten_aa", "ten_bb"):
            (emitters / f"{t}__core-edge").write_text(self.EDGE_PASSWORD + "\n", encoding="utf-8")
        dirs = {n: Path(self.tmp.name) / n for n in ("trust", "orch", "rr", "edge", "exec", "out", "evid")}
        for d in dirs.values():
            d.mkdir(exist_ok=True)
        self.dirs = dirs
        return {"TRUST_DSN_EMITTERS": str(emitters), "TRUST_DSN_JOBS": f"trust_rw:{dirs['trust']} orchestrator_rw:{dirs['orch']} record_read:{dirs['rr']} edge:{dirs['edge']} execution_rw:{dirs['exec']} outcome_rw:{dirs['out']} evidence_rw:{dirs['evid']}"}

    def test_seven_directories_each_with_its_own_login_and_password(self) -> None:
        env = self.jobs_env()
        r = run(self.src, self.out, **env)
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        want = {"trust": "trust_rw__{t}:" + PASSWORD + ".trust_rw.{t}", "orch": "orchestrator_rw__{t}:" + PASSWORD + ".orchestrator_rw.{t}", "rr": "record_read__{t}:" + PASSWORD + ".record_read.{t}", "edge": "record_emitter__{t}__core-edge:" + self.EDGE_PASSWORD,
                "exec": "execution_rw__{t}:" + PASSWORD + ".execution_rw.{t}", "out": "outcome_rw__{t}:" + PASSWORD + ".outcome_rw.{t}", "evid": "evidence_rw__{t}:" + PASSWORD + ".evidence_rw.{t}"}  # A554 (lane 5): the Execution side's two logins, the per-tenant execution_rw and outcome_rw
        for key, login in want.items():
            self.assertEqual(sorted(p.name for p in self.dirs[key].iterdir()), ["ten_aa", "ten_bb"], key)
            for t in ("ten_aa", "ten_bb"):
                f = self.dirs[key] / t
                self.assertEqual(stat.S_IMODE(f.stat().st_mode), 0o400, (key, t))
                self.assertEqual(f.read_text(encoding="utf-8").strip(), "postgres://" + login.format(t=t) + "@postgres:5432/noema", (key, t))
        self.assertNotIn(PASSWORD, r.stdout + r.stderr)
        self.assertNotIn(self.EDGE_PASSWORD, r.stdout + r.stderr)

    def test_each_tenants_file_names_only_that_tenant_in_every_directory(self) -> None:
        env = self.jobs_env()
        self.assertEqual(run(self.src, self.out, **env).returncode, 0)
        for key, d in self.dirs.items():
            self.assertNotIn("ten_bb", (d / "ten_aa").read_text(encoding="utf-8"), key)

    # A775 and A699: the tenant's admin emitter login. Its own job writes `record_emitter__<t>__admin` from the per-login secret `<t>__admin` into one directory, with no shared tenant password and
    # without touching any other group; a job that does not name `admin` never reads that secret.
    ADMIN_PASSWORD = "synthetic-admin-login-secret"  # SYNTHETIC

    def test_the_admin_group_writes_only_the_admin_emitter_login_from_its_own_secret(self) -> None:
        emitters = Path(self.tmp.name) / "adm_emitters"
        emitters.mkdir(exist_ok=True)
        for t in ("ten_aa", "ten_bb"):
            (emitters / f"{t}__admin").write_text(self.ADMIN_PASSWORD + "\n", encoding="utf-8")
        d = Path(self.tmp.name) / "adm"
        d.mkdir(exist_ok=True)
        r = run(self.src, self.out, TRUST_DSN_EMITTERS=str(emitters), TRUST_DSN_JOBS=f"admin:{d}")
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertEqual(sorted(p.name for p in d.iterdir()), ["ten_aa", "ten_bb"])
        for t in ("ten_aa", "ten_bb"):
            f = d / t
            self.assertEqual(stat.S_IMODE(f.stat().st_mode), 0o400)
            self.assertEqual(f.read_text(encoding="utf-8").strip(), f"postgres://record_emitter__{t}__admin:{self.ADMIN_PASSWORD}@postgres:5432/noema")
        self.assertNotIn(self.ADMIN_PASSWORD, r.stdout + r.stderr)

    def test_a_job_that_does_not_name_admin_never_reads_the_admin_secret(self) -> None:
        env = self.jobs_env()
        for t in ("ten_aa", "ten_bb"):
            (Path(env["TRUST_DSN_EMITTERS"]) / f"{t}__admin").write_text(self.ADMIN_PASSWORD + "\n", encoding="utf-8")
        r = run(self.src, self.out, **env)
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        for key, d in self.dirs.items():
            for f in d.iterdir():
                self.assertNotIn(self.ADMIN_PASSWORD, f.read_text(encoding="utf-8"), key)
                self.assertNotIn("__admin", f.read_text(encoding="utf-8"), key)

    def test_a_missing_admin_secret_stops_the_admin_job_and_leaves_nothing(self) -> None:
        emitters = Path(self.tmp.name) / "adm_emitters2"
        emitters.mkdir(exist_ok=True)
        (emitters / "ten_aa__admin").write_text(self.ADMIN_PASSWORD + "\n", encoding="utf-8")  # ten_bb has none
        d = Path(self.tmp.name) / "adm2"
        d.mkdir(exist_ok=True)
        r = run(self.src, self.out, TRUST_DSN_EMITTERS=str(emitters), TRUST_DSN_JOBS=f"admin:{d}")
        self.assertNotEqual(r.returncode, 0)
        self.assertEqual(list(d.iterdir()), [])
        self.assertNotIn(self.ADMIN_PASSWORD, r.stdout + r.stderr)

    def test_a_missing_per_login_secret_stops_everything_and_leaves_no_file_in_any_directory(self) -> None:
        env = self.jobs_env()
        (Path(env["TRUST_DSN_EMITTERS"]) / "ten_bb__core-edge").unlink()
        r = run(self.src, self.out, **env)
        self.assertNotEqual(r.returncode, 0)
        for key, d in self.dirs.items():
            self.assertEqual(list(d.iterdir()), [], f"{key}: a file was left behind")
        self.assertNotIn(PASSWORD, r.stdout + r.stderr)

    PUBLISHER_PASSWORD = "synthetic-publisher-login-secret"  # SYNTHETIC

    def publisher_env(self) -> dict[str, str]:
        pubs = Path(self.tmp.name) / "publishers"
        pubs.mkdir(exist_ok=True)
        for t in ("ten_aa", "ten_bb"):
            (pubs / t).write_text(self.PUBLISHER_PASSWORD + "\n", encoding="utf-8")
        out = Path(self.tmp.name) / "pub"
        out.mkdir(exist_ok=True)
        self.pub_out = out
        return {"TRUST_DSN_PUBLISHERS": str(pubs), "TRUST_DSN_JOBS": f"policy_publisher:{out}"}

    # A799: the publisher's own login, its own secret, and nothing of the shared tenant password in its file.
    def test_the_policy_publisher_group_writes_its_own_login_with_its_own_secret(self) -> None:
        env = self.publisher_env()
        r = run(self.src, self.out, **env)
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        for t in ("ten_aa", "ten_bb"):
            f = self.pub_out / t
            self.assertEqual(stat.S_IMODE(f.stat().st_mode), 0o400)
            self.assertEqual(f.read_text(encoding="utf-8").strip(), f"postgres://policy_publisher__{t}:{self.PUBLISHER_PASSWORD}@postgres:5432/noema")
        self.assertNotIn(self.PUBLISHER_PASSWORD, r.stdout + r.stderr)

    def test_a_job_without_the_publisher_never_reads_its_secrets(self) -> None:
        env = self.jobs_env()
        env["TRUST_DSN_PUBLISHERS"] = str(Path(self.tmp.name) / "does-not-exist")
        self.assertEqual(run(self.src, self.out, **env).returncode, 0)

    def test_a_missing_or_weak_publisher_secret_stops_the_step_and_leaves_no_file(self) -> None:
        env = self.publisher_env()
        (Path(env["TRUST_DSN_PUBLISHERS"]) / "ten_bb").unlink()
        r = run(self.src, self.out, **env)
        self.assertNotEqual(r.returncode, 0)
        self.assertEqual(list(self.pub_out.iterdir()), [])
        (Path(env["TRUST_DSN_PUBLISHERS"]) / "ten_bb").write_text("short\n", encoding="utf-8")
        self.assertNotEqual(run(self.src, self.out, **env).returncode, 0)
        self.assertEqual(list(self.pub_out.iterdir()), [])

    EXPLAINER_PASSWORD = "synthetic-explainer-login-secret"  # SYNTHETIC

    def explainer_env(self) -> dict[str, str]:
        emitters = Path(self.tmp.name) / "expl_emitters"
        emitters.mkdir(exist_ok=True)
        for t in ("ten_aa", "ten_bb"):
            (emitters / f"{t}__core-explainer").write_text(self.EXPLAINER_PASSWORD + "\n", encoding="utf-8")
        out = Path(self.tmp.name) / "expl"
        out.mkdir(exist_ok=True)
        self.expl_out = out
        return {"TRUST_DSN_EMITTERS": str(emitters), "TRUST_DSN_JOBS": f"explainer:{out}"}

    # A787 (after EL's migration 0046): the explainer's emitter login, from its own per-login secret, one file per tenant.
    def test_the_explainer_group_writes_the_core_explainer_emitter_login(self) -> None:
        env = self.explainer_env()
        r = run(self.src, self.out, **env)
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        for t in ("ten_aa", "ten_bb"):
            f = self.expl_out / t
            self.assertEqual(stat.S_IMODE(f.stat().st_mode), 0o400)
            self.assertEqual(f.read_text(encoding="utf-8").strip(), f"postgres://record_emitter__{t}__core-explainer:{self.EXPLAINER_PASSWORD}@postgres:5432/noema")
        self.assertNotIn(self.EXPLAINER_PASSWORD, r.stdout + r.stderr)

    def test_a_missing_explainer_secret_stops_the_step_and_leaves_no_file(self) -> None:
        env = self.explainer_env()
        (Path(env["TRUST_DSN_EMITTERS"]) / "ten_bb__core-explainer").unlink()
        self.assertNotEqual(run(self.src, self.out, **env).returncode, 0)
        self.assertEqual(list(self.expl_out.iterdir()), [])

    def test_a_bad_job_is_refused_before_anything_is_written(self) -> None:
        env = self.jobs_env()
        good = env["TRUST_DSN_JOBS"]
        for bad in ("", "trust_rw", "root:/x", f"trust_rw:{self.dirs['trust']} trust_rw:{self.dirs['orch']}", f"trust_rw:{self.dirs['trust']} orchestrator_rw:{self.dirs['trust']}", "trust_rw:relative/dir", good + " extra"):
            with self.subTest(bad):
                r = run(self.src, self.out, **dict(env, TRUST_DSN_JOBS=bad))
                self.assertNotEqual(r.returncode, 0, bad)
                for d in self.dirs.values():
                    self.assertEqual(list(d.iterdir()), [])

    def test_a_per_login_secret_that_could_change_the_dsn_is_refused(self) -> None:
        env = self.jobs_env()
        for bad in ("short", "has space0000000000", "a/b" + "0" * 20, "p@ss" + "0" * 20):
            with self.subTest(bad):
                (Path(env["TRUST_DSN_EMITTERS"]) / "ten_aa__core-edge").write_text(bad + "\n", encoding="utf-8")
                r = run(self.src, self.out, **env)
                self.assertNotEqual(r.returncode, 0)
                for d in self.dirs.values():
                    self.assertEqual(list(d.iterdir()), [])

    def test_a_password_that_could_change_the_dsn_is_refused(self) -> None:
        # A DSN is a URL: a password with a separator would change what it means. The generated secrets are hexadecimal; anything outside letters, digits, dot, tilde, dash and underscore is refused.
        for bad in ("", "short", "has space0000000000", "a/b" + "0" * 20, "p@ss" + "0" * 20, "a:b" + "0" * 20, "a?b" + "0" * 20, "a%b" + "0" * 20, "a#b" + "0" * 20):
            with self.subTest(bad):
                self.clear()
                self.put("trust_rw", "ten_aa", bad)
                r = run(self.src, self.out)
                self.assertNotEqual(r.returncode, 0)
                self.assertEqual(list(self.out.iterdir()), [])
                self.assertNotIn(bad.strip() or "\0", (r.stdout + r.stderr).replace("\n", ""))

    def test_a_missing_power_login_secret_is_refused_and_leaves_nothing(self) -> None:
        (self.power / "trust_rw__ten_bb").unlink()
        r = run(self.src, self.out)
        self.assertNotEqual(r.returncode, 0)
        self.assertEqual(list(self.out.iterdir()), [])

    # SEC-15 (DEBT-13): the shared tenant-login password is gone from this step. No file of any group carries it, and a stale copy of it in the secrets folder changes nothing.
    def test_no_login_uses_the_retired_shared_tenant_password_and_no_two_logins_share_a_secret(self) -> None:
        (self.src / "noema_tenant_login_password").write_text("retired-shared-tenant-password-0000\n", encoding="utf-8")
        env = self.jobs_env()
        r = run(self.src, self.out, **env)
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        seen: set[str] = set()
        for key in ("trust", "orch", "rr", "exec", "out", "evid"):
            for t in ("ten_aa", "ten_bb"):
                dsn = (self.dirs[key] / t).read_text(encoding="utf-8").strip()
                self.assertNotIn("retired-shared-tenant-password", dsn, (key, t))
                secret = dsn.split(":", 2)[2].split("@")[0]
                self.assertNotIn(secret, seen, f"two logins share a secret: {key} {t}")
                seen.add(secret)
        self.assertEqual(len(seen), 12)

    def test_two_power_logins_with_one_secret_stop_the_step(self) -> None:
        self.put("execution_rw", "ten_aa", pw("trust_rw", "ten_aa"))
        env = self.jobs_env()
        r = run(self.src, self.out, **env)
        self.assertNotEqual(r.returncode, 0)
        for key, d in self.dirs.items():
            self.assertEqual(list(d.iterdir()), [], f"{key}: a file was left behind")


if __name__ == "__main__":
    unittest.main()
