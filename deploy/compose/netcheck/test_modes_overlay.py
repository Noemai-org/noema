#!/usr/bin/env python3
"""TRU-22, EXE-18 (REQ-TRU-017, REQ-SEC-004; INV-12): the bench overlay that gives a bench tenant its initial capability modes (bench-modes.yml). `findings` reads the RESOLVED Compose configuration of the bench stack with the ops and
modes overlays and says what the one-shot `mode-init` must not be: a root user, a service with a capability, a writable root, a published port, a second network, a Compose secret, a writable mount of a login or a key, a
mount of anything the provisioning command does not read, an entrypoint other than the command, a seed file other than the bench's, or an evidence directory that is not an empty tmpfs. Each rule has a mutant that must fire.
SYNTHETIC. Run: python3 -I deploy/compose/netcheck/test_modes_overlay.py (needs `docker compose`; skipped without it)."""
import copy
import importlib.util
import json
import os
import pathlib
import shutil
import subprocess
import sys
import unittest

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
spec = importlib.util.spec_from_file_location("profiles", HERE / "profiles.py")
profiles = importlib.util.module_from_spec(spec)
spec.loader.exec_module(profiles)

SERVICE = "mode-init"
# The operator settings have no default (AGENT-16, OD-P-321): these are the test's own, and the composition refuses to resolve without them.
OPERATOR_ENV = {"NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS": "71", "NOEMA_OPS_OPERATOR_SKEW_SECONDS": "7", "NOEMA_OPS_OPERATOR_STEPUP_MAX_AGE_SECONDS": "72", "NOEMA_OPS_OPERATOR_STEPUP_ALLOWED_AMR": "x-factor", "NOEMA_OPS_OPERATOR_STEPUP_POSSESSION_AMR": "x-factor"}
ALLOWED_MOUNTS = {"/run/operator-keys": ("operator-keys", True), "/run/ops-dsn": ("ops_admin_emitter_dsns", True), "/run/ops-keys": ("ops_admin_keys", True), "/run/packs": ("packs", True), "/run/pack-set/fin@1": ("packs", True), "/run/pack-set/acct@1": ("packs", True), "/run/modes": ("modes", True)}


def resolved(env=OPERATOR_ENV, modes_file="x_modes.json"):
    files = [str(profiles.COMPOSE_FILE)] + [str(profiles.COMPOSE_FILE.parent / f) for f in profiles.BENCH_OVERLAYS] + [str(profiles.COMPOSE_FILE.parent / profiles.OPS_OVERLAY), str(profiles.COMPOSE_FILE.parent / "bench-modes.yml")]
    cmd = ["docker", "compose"] + [a for f in files for a in ("-f", f)] + ["--profile", "bench", "--profile", "modes-seed", "config", "--format", "json"]
    out = subprocess.run(cmd, capture_output=True, text=True, env={**os.environ, **profiles.BENCH_ENV, **env, "NOEMA_BENCH_MODE_TENANT": "ten_alpha", "NOEMA_BENCH_MODES_FILE": modes_file})
    if out.returncode != 0:
        raise RuntimeError(out.stderr.strip()[:300])
    return json.loads(out.stdout)


def findings(cfg):
    bad = []
    svc = cfg.get("services", {}).get(SERVICE)
    if svc is None:
        return [f"{SERVICE} is missing"]
    if str(svc.get("user", "")) != "65532:65532":
        bad.append("it must run as the core's unprivileged user, never root")
    if [str(c).upper() for c in (svc.get("cap_drop") or [])] != ["ALL"] or svc.get("cap_add"):
        bad.append("it must drop ALL capabilities and add none")
    if not svc.get("read_only"):
        bad.append("it must have a read-only root filesystem")
    if svc.get("ports"):
        bad.append("it must publish no port")
    nets = svc.get("networks") or {}
    if set(nets.keys() if isinstance(nets, dict) else nets) != {"data_net"} or svc.get("network_mode"):
        bad.append("it must be on data_net only")
    if svc.get("secrets"):
        bad.append("it must hold no Compose secret: its login is a file of the ops volume")
    if "no-new-privileges:true" not in (svc.get("security_opt") or []):
        bad.append("it must set no-new-privileges")
    if svc.get("entrypoint") != ["/usr/local/bin/modeinit"] or svc.get("image") != "noema-core:dev":
        bad.append("it must run the provisioning command from the core image")
    if (svc.get("profiles") or []) != ["modes-seed"]:
        bad.append("it must be in its own profile, so `up` never starts it")
    if svc.get("restart") != "no":
        bad.append("it is a one-shot: restart no")
    seen = {}
    for v in svc.get("volumes") or []:
        seen[str(v.get("target"))] = v
    if set(seen) != set(ALLOWED_MOUNTS):
        bad.append(f"it must mount exactly {sorted(ALLOWED_MOUNTS)}")
    for target, (_, ro) in ALLOWED_MOUNTS.items():
        v = seen.get(target)
        if v is not None and bool(v.get("read_only")) != ro:
            bad.append(f"{target} must be mounted read-only")
    for target, name in (("/run/ops-dsn", "ops_admin_emitter_dsns"), ("/run/ops-keys", "ops_admin_keys")):
        v = seen.get(target)
        if v is not None and (v.get("type") != "volume" or not str(v.get("source", "")).endswith(name)):
            bad.append(f"{target} must be the volume {name}")
    for target in ("/run/packs", "/run/pack-set/fin@1", "/run/pack-set/acct@1"):
        if target in seen and not str(seen[target].get("source", "")).endswith("/packs"):
            bad.append(f"{target} must be the repository's packs")
    if "/run/operator-keys" in seen and not str(seen["/run/operator-keys"].get("source", "")).endswith("/idp/operator-keys"):
        bad.append("the operator keys must be the public ones the stack's synthetic operator was made with")
    modes = seen.get("/run/modes")
    if modes is not None and not str(modes.get("source", "")).endswith("synthetic/modes"):
        bad.append("the seed directory must be the repository's synthetic/modes")
    tmp = [t for t in (svc.get("tmpfs") or []) if str(t).startswith("/run/mode-evidence")]
    if len(tmp) != 1 or any(str(v.get("target")) == "/run/mode-evidence" for v in seen.values()):
        bad.append("the evidence directory must be an empty tmpfs: the repository's default is no capability evidence record")
    cmd = [str(c) for c in svc.get("command") or []]
    want = {"--tenant": "ten_alpha", "--dsn-file": "/run/ops-dsn/ten_alpha", "--key-dir": "/run/ops-keys", "--pack-dir": "/run/packs", "--pack-set-root": "/run/pack-set", "--pack-set-manifests": "fin@1=fintech/manifest.v3.json acct@1=acct/manifest.v3.json",
            "--profile": "bench", "--evidence-dir": "/run/mode-evidence", "--modes-file": "/run/modes/x_modes.json",
            "--operator-key-dir": "/run/operator-keys", "--operator-issuer": "bench-operator-idp", "--operator-max-lifetime-seconds": "71", "--operator-skew-seconds": "7",
            "--operator-stepup-max-age-seconds": "72", "--operator-stepup-allowed-amr": "x-factor", "--operator-stepup-possession-amr": "x-factor"}
    for flag, value in want.items():
        if cmd.count(flag) != 1 or cmd[cmd.index(flag) + 1:cmd.index(flag) + 2] != [value]:
            bad.append(f"{flag} must be {value}")
    for forbidden in ("--mode", "--default-mode", "--dsn", "--password", "--operator", "--operator-token"):
        if forbidden in cmd:
            bad.append(f"{forbidden} is not an argument of the command")
    deps = svc.get("depends_on") or {}
    for dep, cond in (("postgres", "service_healthy"), ("tenants-provision", "service_completed_successfully"), ("ops-dsn-init", "service_completed_successfully"), ("ops-keys-init", "service_completed_successfully"), ("tenant-init-admin", "service_completed_successfully")):
        if deps.get(dep, {}).get("condition") != cond:
            bad.append(f"it must wait for {dep} ({cond})")
    for other, o in cfg["services"].items():
        if other != SERVICE and any(str(v.get("target")) == "/run/modes" for v in (o.get("volumes") or [])):
            bad.append(f"{other} mounts the seed directory")
    return bad


MUTANTS = {
    "it runs as root": lambda s: s.update({"user": "0:0"}),
    "it keeps its capabilities": lambda s: s.pop("cap_drop"),
    "it adds a capability": lambda s: s.update({"cap_add": ["DAC_OVERRIDE"]}),
    "it writes its root": lambda s: s.update({"read_only": False}),
    "it publishes a port": lambda s: s.update({"ports": [{"target": 1, "published": "1"}]}),
    "it joins a second network": lambda s: s["networks"].update({"edge_net": None}),
    "it holds a Compose secret": lambda s: s.update({"secrets": [{"source": "noema_core_password"}]}),
    "it may gain privileges": lambda s: s.update({"security_opt": []}),
    "it runs another entrypoint": lambda s: s.update({"entrypoint": ["/bin/sh"]}),
    "it is in no profile": lambda s: s.pop("profiles"),
    "it restarts": lambda s: s.update({"restart": "always"}),
    "it mounts its logins writable": lambda s: [v.update({"read_only": False}) for v in s["volumes"] if v["target"] == "/run/ops-dsn"],
    "it mounts its keys writable": lambda s: [v.update({"read_only": False}) for v in s["volumes"] if v["target"] == "/run/ops-keys"],
    "it mounts the core's keys": lambda s: s["volumes"].append({"type": "volume", "source": "core_client_key", "target": "/run/x", "read_only": True}),
    "it mounts a host secret": lambda s: s["volumes"].append({"type": "bind", "source": "/h/secrets/tls/core-client.key", "target": "/run/y", "read_only": True}),
    "it reads a pack of the set from elsewhere": lambda s: [v.update({"source": "/h/elsewhere"}) for v in s["volumes"] if v["target"] == "/run/pack-set/acct@1"],
    "it does not know one of the packs": lambda s: s["command"].__setitem__(s["command"].index("--pack-set-manifests") + 1, "fin@1=fintech/manifest.v3.json"),
    "it mounts another seed directory": lambda s: [v.update({"source": "/h/elsewhere"}) for v in s["volumes"] if v["target"] == "/run/modes"],
    "its evidence directory is a mount": lambda s: [s["volumes"].append({"type": "bind", "source": "/h/evidence", "target": "/run/mode-evidence", "read_only": True}), s.update({"tmpfs": []})],
    "its evidence directory is gone": lambda s: s.update({"tmpfs": []}),
    "it names a default mode": lambda s: s["command"].extend(["--default-mode", "GOVERNED"]),
    "it takes a DSN as an argument": lambda s: s["command"].extend(["--dsn", "postgres://u:p@h/db"]),
    "it is told who the operator is": lambda s: s["command"].extend(["--operator", "bench_provisioner"]),
    "it takes a token as an argument": lambda s: s["command"].extend(["--operator-token", "x"]),
    "it trusts another key": lambda s: [v.update({"source": "/h/elsewhere"}) for v in s["volumes"] if v["target"] == "/run/operator-keys"],
    "it sees the operator's private key": lambda s: [v.update({"source": "/tmp/noema-bench-out/idp"}) for v in s["volumes"] if v["target"] == "/run/operator-keys"],
    "it does not say that it is the bench": lambda s: [s["command"].pop(s["command"].index("--profile") + 1), s["command"].remove("--profile")],
    "it seeds another tenant": lambda s: s["command"].__setitem__(s["command"].index("--tenant") + 1, "ten_other"),
    "it reads another seed file": lambda s: s["command"].__setitem__(s["command"].index("--modes-file") + 1, "/run/modes/other.json"),
    "it starts before the schema and the tenants": lambda s: s["depends_on"].pop("tenants-provision"),
    "it starts before its login is written": lambda s: s["depends_on"].pop("ops-dsn-init"),
    "it is dropped": lambda s: None,
}


@unittest.skipUnless(shutil.which("docker"), "docker compose is not installed here; CI has it")
class ModesOverlay(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.cfg = resolved()

    def test_the_overlay_as_written_has_no_finding(self):
        self.assertEqual(findings(self.cfg), [])

    def test_each_mutant_is_a_finding(self):
        for name, mutate in MUTANTS.items():
            cfg = copy.deepcopy(self.cfg)
            if name == "it is dropped":
                cfg["services"].pop(SERVICE)
            else:
                mutate(cfg["services"][SERVICE])
            self.assertTrue(findings(cfg), f"no finding for: {name}")

    def test_no_operator_setting_has_a_default(self):
        for name in OPERATOR_ENV:
            with self.subTest(name), self.assertRaisesRegex(RuntimeError, name):
                resolved({**OPERATOR_ENV, name: ""})

    def test_the_modes_file_has_no_default(self):
        with self.assertRaisesRegex(RuntimeError, "NOEMA_BENCH_MODES_FILE"):
            resolved(modes_file="")

    def test_another_service_that_mounts_the_seed_directory_is_a_finding(self):
        cfg = copy.deepcopy(self.cfg)
        cfg["services"]["core"].setdefault("volumes", []).append({"type": "bind", "source": "/h/synthetic/modes", "target": "/run/modes", "read_only": True})
        self.assertTrue(findings(cfg))

    def test_no_deployable_profile_is_told_it_is_the_bench_or_given_an_operator_setting(self):
        """A2236: outside the bench and the test profile the core refuses the synthetic login and the bench's values; no other profile of the stack may name either."""
        for profile in ("dev", "ci", "demo"):
            with self.subTest(profile):
                cmd = ["docker", "compose", "-f", str(profiles.COMPOSE_FILE), "--profile", profile, "config", "--format", "json"]
                out = subprocess.run(cmd, capture_output=True, text=True, env={**os.environ, **profiles.BENCH_ENV, **OPERATOR_ENV})
                self.assertEqual(out.returncode, 0, out.stderr[:300])
                services = json.loads(out.stdout)["services"]
                self.assertTrue(services)
                for name, svc in services.items():
                    env = svc.get("environment") or {}
                    self.assertNotIn(env.get("NOEMA_PROFILE"), ("bench", "test"), name)
                    self.assertEqual([k for k in env if k.startswith("NOEMA_OPS_OPERATOR_")], [], name)
                    self.assertNotIn("--profile", [str(c) for c in (svc.get("command") or [])], name)

    def test_the_default_bench_stack_has_no_modes_service(self):
        files = [str(profiles.COMPOSE_FILE)] + [str(profiles.COMPOSE_FILE.parent / f) for f in profiles.BENCH_OVERLAYS]
        cmd = ["docker", "compose"] + [a for f in files for a in ("-f", f)] + ["--profile", "bench", "config", "--format", "json"]
        out = subprocess.run(cmd, capture_output=True, text=True, env={**os.environ, **profiles.BENCH_ENV})
        self.assertEqual(out.returncode, 0, out.stderr[:300])
        self.assertNotIn(SERVICE, json.loads(out.stdout)["services"])


if __name__ == "__main__":
    unittest.main()
