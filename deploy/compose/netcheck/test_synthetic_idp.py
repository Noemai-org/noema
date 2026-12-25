#!/usr/bin/env python3
"""A2222 (REQ-SEC-001, REQ-OPS-001, INV-12; A2029, A2022, A2113): the one synthetic login service in the bench stack. `profiles.idp_problems` reads the RESOLVED Compose configuration of a profile and the
core image's Dockerfile and requires that:

  1. `synthetic-idp` exists in the bench profile and in no other profile, and nothing else in any profile runs the command (there is never a second login service);
  2. the core carries all twelve NOEMA_IDP_* settings and none of the synthetic session settings beside them (one sign-in source per deployment), and the only NOEMA_SESSION_* it keeps is the
     session-limits file (the clock difference);
  3. the values are the SYNTHETIC bench values and nothing else, and the directory is a loopback address in the core's own network namespace (plain http is for loopback only);
  4. the credential, the key set and the group-role file are read-only FILE mounts of the service's directory, no environment value or command word holds a secret, and the private key and the client
     secret are mounted by the service and the runner alone;
  5. a console service, when one exists, signs in with this same service (same issuer, same key set, its secret a file) and with no session settings;
  6. the service's shape: the bench user, a read-only root, no capability, no port, `serve` in the bench profile with a loopback directory listener;
  7. the Dockerfile builds it into a stage of its own that is not the last, and the core image's last stage copies none of it.

Each rule has a mutant that must fire, defined in profiles.IDP_MUTANTS and tried here. SYNTHETIC. Run: python3 -I deploy/compose/netcheck/test_synthetic_idp.py (needs `docker compose`; no daemon)."""
import copy
import importlib.util
import json
import pathlib
import shutil
import sys
import unittest

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
spec = importlib.util.spec_from_file_location("profiles", HERE / "profiles.py")
profiles = importlib.util.module_from_spec(spec)
spec.loader.exec_module(profiles)

DOCKERFILE = HERE.parents[2] / "services" / "core" / "Dockerfile"
SERVICE = "synthetic-idp"
TWELVE = ["NOEMA_IDP_ISSUER", "NOEMA_IDP_AUDIENCE", "NOEMA_IDP_ALG", "NOEMA_IDP_TENANTS", "NOEMA_IDP_KEYS_FILE", "NOEMA_IDP_DIRECTORY_URL", "NOEMA_IDP_CREDENTIAL_FILE", "NOEMA_IDP_TENANT_CLAIM",
          "NOEMA_IDP_GROUPS_CLAIM", "NOEMA_IDP_GROUP_ROLES_FILE", "NOEMA_IDP_ANSWER_TIMEOUT", "NOEMA_IDP_MAX_ANSWER_AGE"]


@unittest.skipUnless(shutil.which("docker"), "needs `docker compose config` (no daemon)")
class TheOneSyntheticLoginService(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.cfgs = {p: profiles.resolved(p) for p in profiles.PROFILES}
        cls.dockerfile = DOCKERFILE.read_text(encoding="utf-8")

    def test_the_service_is_in_the_bench_profile_and_in_no_other(self):
        self.assertIn(SERVICE, self.cfgs["bench"]["services"])
        for p in ("dev", "ci", "demo"):
            self.assertNotIn(SERVICE, self.cfgs[p]["services"], p)
        self.assertEqual(profiles.ONLY_IN.get(SERVICE), {"bench"})
        self.assertIn(SERVICE, profiles.EXPECTED_SERVICES["bench"])
        for p in ("dev", "ci", "demo"):
            self.assertNotIn(SERVICE, profiles.EXPECTED_SERVICES[p])

    def test_it_is_the_only_login_service_and_the_core_the_only_reader_of_the_twelve(self):
        svcs = self.cfgs["bench"]["services"]
        runs = [n for n, s in svcs.items() if SERVICE in json.dumps({k: s.get(k) for k in ("entrypoint", "command", "image")})]
        self.assertEqual(runs, [SERVICE])
        for n, s in svcs.items():
            if n != "core":
                self.assertFalse([k for k in (s.get("environment") or {}) if k.startswith("NOEMA_IDP_")], n)

    def test_the_core_has_all_twelve_and_no_session_setting_but_the_limits_file(self):
        env = self.cfgs["bench"]["services"]["core"]["environment"]
        self.assertEqual([k for k in TWELVE if not env.get(k)], [])
        self.assertEqual(sorted(k for k in env if k.startswith("NOEMA_SESSION_")), ["NOEMA_SESSION_LIMITS_FILE"])
        for p in ("dev", "ci", "demo"):
            self.assertFalse([k for k in self.cfgs[p]["services"]["core"].get("environment", {}) if k.startswith("NOEMA_IDP_")], p)

    def test_the_values_are_the_synthetic_bench_values(self):
        env = self.cfgs["bench"]["services"]["core"]["environment"]
        self.assertEqual((env["NOEMA_IDP_ANSWER_TIMEOUT"], env["NOEMA_IDP_MAX_ANSWER_AGE"], env["NOEMA_IDP_ALG"]), ("2s", "5s", "ES256"))
        self.assertTrue(env["NOEMA_IDP_DIRECTORY_URL"].startswith("http://127.0.0.1:"))

    def test_the_service_is_shaped_as_the_rules_say(self):
        s = self.cfgs["bench"]["services"][SERVICE]
        self.assertEqual(s.get("network_mode"), "service:core")
        self.assertFalse(s.get("networks") or s.get("ports") or s.get("cap_add") or s.get("privileged"))
        self.assertEqual(s.get("cap_drop"), ["ALL"])
        self.assertTrue(s.get("read_only"))
        self.assertEqual(s.get("entrypoint"), ["/usr/local/bin/synthetic-idp"])
        self.assertEqual(s["command"][0], "serve")

    def test_the_unmutated_stack_and_dockerfile_are_clean(self):
        self.assertEqual(profiles.idp_problems(self.cfgs["bench"], "bench"), [])
        for p in ("dev", "ci", "demo"):
            self.assertEqual(profiles.idp_problems(self.cfgs[p], p), [], p)
        self.assertEqual(profiles.idp_dockerfile_problems(self.dockerfile), [])
        self.assertEqual(profiles.check(self.cfgs["bench"], "bench"), [])

    def test_every_rule_fires_on_its_mutant(self):
        self.assertGreaterEqual(len(profiles.IDP_MUTANTS), 30)
        for label, (profile, mutate, expect) in profiles.IDP_MUTANTS.items():
            cfg = copy.deepcopy(self.cfgs[profile])
            mutate(cfg)
            found = profiles.idp_problems(cfg, profile)
            self.assertTrue(any(expect in f for f in found), f"{label}: no finding with {expect!r}; got {found}")

    def test_every_dockerfile_rule_fires_on_its_mutant(self):
        for label, mutate, expect in profiles.IDP_DOCKERFILE_MUTANTS(self.dockerfile):
            found = profiles.idp_dockerfile_problems(mutate)
            self.assertTrue(any(expect in f for f in found), f"{label}: no finding with {expect!r}; got {found}")

    def test_a_console_on_the_same_service_is_clean(self):  # the positive control of the console rules: a rule that refused the right console would make the service unusable
        cfg = copy.deepcopy(self.cfgs["bench"])
        cfg["services"]["console"] = profiles.idp_console_service(cfg)
        self.assertEqual(profiles.idp_problems(cfg, "bench"), [])

    def test_a_console_listener_with_a_tls_pair_is_clean_and_without_one_is_not(self):
        cfg = copy.deepcopy(self.cfgs["bench"])
        cfg["services"][SERVICE]["command"] += ["-listen", "0.0.0.0:8446", "-tls-cert-file", "/run/idp-service/tls.crt", "-tls-key-file", "/run/idp-service/tls.key"]
        self.assertEqual(profiles.idp_problems(cfg, "bench"), [])
        cfg["services"][SERVICE]["command"] = [a for a in cfg["services"][SERVICE]["command"] if a not in ("-tls-cert-file", "/run/idp-service/tls.crt", "-tls-key-file", "/run/idp-service/tls.key")]
        self.assertTrue(profiles.idp_problems(cfg, "bench"))

    def test_the_token_script_writes_what_the_compose_file_sets(self):  # the two cannot drift: one set of values, written once in each place
        script = (HERE.parent / "bench_tokens.sh").read_text(encoding="utf-8")
        written = dict(line.split("=", 1) for line in script.splitlines() if line.startswith("NOEMA_IDP_"))
        self.assertEqual(sorted(written), sorted(TWELVE))
        env = self.cfgs["bench"]["services"]["core"]["environment"]
        for k in ("NOEMA_IDP_ALG", "NOEMA_IDP_TENANT_CLAIM", "NOEMA_IDP_GROUPS_CLAIM", "NOEMA_IDP_ANSWER_TIMEOUT", "NOEMA_IDP_MAX_ANSWER_AGE", "NOEMA_IDP_DIRECTORY_URL"):
            self.assertEqual(written[k], env[k], k)

    def test_no_secret_value_is_in_the_compose_files_of_the_bench_stack(self):
        for name in profiles.BENCH_OVERLAYS:
            text = (HERE.parent / name).read_text(encoding="utf-8")
            for line in text.splitlines():
                code = line.split(" #", 1)[0]
                if "idp" in code.lower():
                    self.assertFalse(profiles.re.search(r"(?<![A-Za-z0-9_/.:${}-])[A-Za-z0-9_-]{40,}(?![A-Za-z0-9_/.:${}-])", code), f"{name}: {line.strip()[:80]}")

    def test_the_composed_checks_see_a_bad_service_too(self):  # the rules are part of check(), which CI runs
        cfg = copy.deepcopy(self.cfgs["bench"])
        cfg["services"][SERVICE]["network_mode"] = "host"
        self.assertTrue(profiles.check(cfg, "bench"))


if __name__ == "__main__":
    unittest.main()
