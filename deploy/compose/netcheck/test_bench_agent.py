"""BEN-39 (A965, A1015): what the third-party agent's network declares. Whether a container on it can reach anything is the real-container check (noema#1387); this only keeps
the two declarations that check needs from being lost. Standard library only. Usage: python3 deploy/compose/netcheck/test_bench_agent.py"""
import re
import unittest
from pathlib import Path

COMPOSE = Path(__file__).resolve().parents[1]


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


if __name__ == "__main__":
    unittest.main()
