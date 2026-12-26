"""BEN-39 (A965, A1015): what the third-party agent's network declares. Whether a container on it can reach anything is the real-container check (noema#1387); this only keeps
the two declarations that check needs from being lost. Standard library only. Usage: python3 deploy/compose/netcheck/test_bench_agent.py"""
import json
import re
import subprocess
import sys
import unittest
from pathlib import Path

COMPOSE = Path(__file__).resolve().parents[1]
ROOT = COMPOSE.parents[1]


class AgentNetwork(unittest.TestCase):
    def setUp(self) -> None:
        text = (COMPOSE / "bench-agent.yml").read_text(encoding="utf-8")
        self.lines = [line for line in text.splitlines() if line.strip() and not line.lstrip().startswith("#")]
        start, end = self.lines.index("networks:"), self.lines.index("services:")
        self.network = "\n".join(self.lines[start:end])

    def test_the_network_has_no_route_out_and_no_host_address_on_it(self) -> None:
        self.assertRegex(self.network, r"(?m)^    internal: true$")
        # internal: true removes the route out, not the host's own address on the bridge (run 47838560639: REACHES_MORE).
        self.assertRegex(self.network, r"(?m)^    driver_opts:\n      com\.docker\.network\.bridge\.gateway_mode_ipv4: isolated$")

    def test_the_proxy_is_the_only_service_the_overlay_puts_on_it(self) -> None:
        services = self.lines[self.lines.index("services:") + 1:]
        self.assertEqual(["hostility-proxy"], [m.group(1) for line in services if (m := re.match(r"^  ([A-Za-z0-9_-]+):\s*$", line))])

    def test_the_proxy_is_told_which_network_gets_reads_only(self) -> None:
        # A1032: without this the agent reaches the data listener as the core does, write routes included.
        self.assertIn("      HOSTILITY_PROXY_AGENT_BIND_VIA: agent-model", self.lines)
        self.assertIn("        aliases: [agent-model]", self.lines)


HOSTILE = COMPOSE / "bench-agent-hostile.yml"
REPO = COMPOSE.parents[1]


class AgentHostileOverlay(unittest.TestCase):
    """A2173 (SYNTHETIC): in agent-positive mode only, ten_alpha's ledger is reached through the existing hostility proxy, so cases 14 and 15 load their FaultPlans
    there (AGENT-12). The overlay changes two services, adds no service and no profile, and leaves GW1's own files as they are: the core reads a copy of GW1's
    targets in which only ten_alpha's ledger address differs."""

    def setUp(self) -> None:
        self.text = HOSTILE.read_text(encoding="utf-8")
        self.lines = [line for line in self.text.splitlines() if line.strip() and not line.lstrip().startswith("#")]

    def test_it_changes_the_proxy_and_the_core_and_nothing_else(self) -> None:
        self.assertEqual("services:", self.lines[0])
        self.assertEqual(["hostility-proxy", "core"], [m.group(1) for line in self.lines if (m := re.match(r"^  ([A-Za-z0-9_-]+):\s*$", line))])
        self.assertNotIn("profiles:", self.text, "the overlay must never move a service into another profile")
        self.assertFalse([line for line in self.lines if re.match(r"^[a-z]", line) and line != "services:"], "no network, volume or secret of its own")

    def test_the_proxy_fronts_the_ledger_at_the_address_gw1_gives_the_core(self) -> None:
        gw1 = json.loads((COMPOSE / "gw1" / "targets.json").read_text(encoding="utf-8"))
        self.assertIn("      HOSTILITY_PROXY_ROUTES_FILE: /etc/hostility-proxy/config/routes.agent-hostile.json", self.lines)
        self.assertIn("      HOSTILITY_PROXY_ENVIRONMENT_FILE: /etc/hostility-proxy/config/environment.agent-hostile.json", self.lines)
        self.assertIn(f"      HOSTILITY_PROXY_UPSTREAM_LEDGER: {gw1['ledger']['base_url']}", self.lines)

    def test_the_core_reads_gw1s_targets_with_only_ten_alphas_ledger_moved_to_the_proxy(self) -> None:
        self.assertIn("      - ./agent-hostile/targets.json:/run/gw1/targets.json:ro", self.lines)
        gw1 = json.loads((COMPOSE / "gw1" / "targets.json").read_text(encoding="utf-8"))
        moved = json.loads((COMPOSE / "agent-hostile" / "targets.json").read_text(encoding="utf-8"))
        self.assertEqual("http://hostility-proxy:8080/ledger", moved["ledger"]["base_url"])
        moved["ledger"]["base_url"] = gw1["ledger"]["base_url"]
        self.assertEqual(gw1, moved, "every other target, token file and tenant stays GW1's")

    def test_every_call_the_cores_native_connector_makes_has_a_ledger_route(self) -> None:
        """Found on 25 Dec 2026 by a hostile read of the overlay: the native connector also reads GET /v1/principals/{principal} (Owned). With no route the proxy
        answers its own 404, with no -Synthetic header, where GW1's core gets the ledger's own answer, so the overlay would change what the core reads. Every
        call the connector makes must reach the ledger unchanged when no fault is loaded."""
        src = (ROOT / "services" / "core" / "adapters" / "native" / "native.go").read_text(encoding="utf-8")
        calls = {(m.group(1).upper(), m.group(2)) for m in re.finditer(r'c\.call\(ctx, t, http\.Method(\w+), "(/v1/[a-z]+/?)', src)}
        self.assertGreaterEqual(len(calls), 5, "the connector's calls could not be read from native.go")
        routes = json.loads((ROOT / "benchmark" / "hostility_proxy" / "config" / "routes.agent-hostile.json").read_text(encoding="utf-8"))["routes"]
        ledger = {(r["method"], r["path"][len("/ledger"):]) for r in routes if r.get("upstream") == "ledger"}
        for method, prefix in sorted(calls):
            with self.subTest(call=f"{method} {prefix}"):
                self.assertTrue(any(m == method and (p == prefix or (prefix.endswith("/") and p.startswith(prefix) and p.count("/") == prefix.count("/")
                                                                     and p.endswith("}"))) for m, p in ledger), f"no ledger route for {method} {prefix}")

    def test_the_gw1_mount_it_replaces_is_the_one_gw1_declares(self) -> None:
        self.assertIn("./gw1/targets.json:/run/gw1/targets.json:ro", (COMPOSE / "bench-gw1.yml").read_text(encoding="utf-8"))

    def test_only_the_agent_positive_job_uses_it(self) -> None:
        users = []
        for f in sorted((REPO / ".github" / "workflows").glob("*.yml")) + [REPO / "Makefile"]:
            for n, line in enumerate(f.read_text(encoding="utf-8").splitlines(), 1):
                if "bench-agent-hostile.yml" in line:
                    users.append((f.name, line.strip()))
        self.assertEqual([("bench-gw1-stack.yml", "BENCH_OVERLAY: -f deploy/compose/bench-gw1.yml -f deploy/compose/bench-gw1-ops.yml -f deploy/compose/bench-agent-ingress.yml -f deploy/compose/bench-agent-hostile.yml")], users)

    def test_the_agent_positive_job_sets_the_capability_modes_it_writes_under(self) -> None:
        # Case 35, run 52000049286: with no mode set, a capability is inactive (TRU-21), so Trust's recorder refused every ALLOW at the mode gate and the
        # decision was not recorded ("15 FAILED RECORD"). The job seeds the modes as the gw1-stack jobs do (TRU-22, bench-modes.yml). It gives every
        # setting the overlay requires with no default; the values are the GW1 jobs' own (A2101), never chosen here.
        lines = (REPO / ".github" / "workflows" / "bench-gw1-stack.yml").read_text(encoding="utf-8").splitlines()
        start = lines.index("  agent-positive:")
        end = next(i for i in range(start, len(lines)) if lines[i] == "    steps:")
        env = dict(m.groups() for m in (re.match(r"^      ([A-Z_]+): (.*)$", line) for line in lines[start:end]) if m)
        required = set(re.findall(r"\$\{([A-Z_]+):\?", (COMPOSE / "bench-modes.yml").read_text(encoding="utf-8")))
        bench_env = next(line for line in (REPO / "Makefile").read_text(encoding="utf-8").splitlines() if line.startswith("BENCH_ENV = "))
        required -= set(re.findall(r"([A-Z_]+)=", bench_env))  # what the Makefile's BENCH_ENV gives every bench command itself
        self.assertTrue(required)
        self.assertEqual(env.get("NOEMA_BENCH_MODES"), '"1"')
        self.assertEqual(sorted(k for k in required if not env.get(k)), [])

    def test_no_deployable_profile_gets_the_proxy_with_it(self) -> None:
        # A2173: the proxy is in the test and bench profiles only. With the overlay added, dev and demo still resolve no proxy service, and netcheck finds nothing.
        sys.path.insert(0, str(Path(__file__).resolve().parent))
        import profiles  # noqa: E402  (the netcheck module beside this file)
        for name in ("hostility-proxy", "hostility-proxy-anchor", "hostility-proxy-credentials"):
            self.assertLessEqual(profiles.ONLY_IN[name], {"ci", "bench"}, f"{name} is allowed in a deployable profile")
        for profile in ("dev", "demo"):
            out = subprocess.run(["docker", "compose", "-f", str(COMPOSE / "docker-compose.yml"), "-f", str(HOSTILE), "--profile", profile, "config", "--format", "json"],
                                 capture_output=True, text=True, check=False)
            self.assertEqual(0, out.returncode, out.stderr[:300])
            cfg = json.loads(out.stdout)
            self.assertFalse([s for s in cfg["services"] if s.startswith("hostility-proxy")], f"{profile} runs the proxy with the overlay")
            self.assertEqual([], profiles.check(cfg, profile))


if __name__ == "__main__":
    unittest.main()
