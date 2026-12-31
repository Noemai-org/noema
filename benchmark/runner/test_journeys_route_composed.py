"""UI-01, CI-01 (A976, A2381, A2404): the routes the J1-J8 journeys call are composed in the stack the journeys mode runs, and the browser reaches them.

Why this exists. The only recorded run of the journeys ended "0 of 19 complete, 12 with 404 at POST /v1/conversations" (G2's table, status/G2.md, UI-01 row). The core answers 404 to a route
that is not mounted (edge: deny by default), and it mounts POST /v1/conversations only when the Input Gateway is built, which needs all of its settings (cmd/core/compose_surfaces_gateway.go:
`gatewaySettingNames`, "all or none, with a gap line in /readyz for the missing ones"). This test reads the Go source and the Compose files and fails when the stack the journeys step starts
leaves one of those settings out, or when the browser's proxy does not forward `/v1/` to the core. It reads files only: it runs no stack, no workflow and no container.

SYNTHETIC. REQ-API-001, REQ-INP-002, REQ-UI-001; INV-12.
"""
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CORE = ROOT / "services" / "core"
WORKFLOW = (ROOT / ".github" / "workflows" / "bench-g1-stack.yml").read_text(encoding="utf-8")
STACK = (ROOT / "deploy" / "compose" / "bench-stack.yml").read_text(encoding="utf-8")


def go_constants() -> dict[str, str]:
    """Every `Name = "VALUE"` string constant of the core's non-test Go files that names a setting."""
    found: dict[str, str] = {}
    for path in CORE.rglob("*.go"):
        if path.name.endswith("_test.go"):
            continue
        for name, value in re.findall(r'(?m)^\s*(Env\w+)\s*=\s*"(NOEMA_[A-Z0-9_]+)"', path.read_text(encoding="utf-8")):
            found[name] = value
    return found


def gateway_setting_names() -> list[str]:
    """The settings the Input Gateway and its workers need, as the core lists them (gatewaySettingNames), resolved to their environment variable names."""
    source = (CORE / "cmd" / "core" / "compose_surfaces_gateway.go").read_text(encoding="utf-8")
    body = re.search(r"var gatewaySettingNames = \[\]string\{(.*?)\}", source, re.S)
    assert body, "gatewaySettingNames is not found: this test needs updating with the core"
    consts = go_constants()
    names = []
    for item in (part.strip() for part in body.group(1).replace("\n", " ").split(",")):
        if not item:
            continue
        key = item.split(".")[-1]
        assert key in consts, f"{item} is not a setting constant this test can resolve"
        names.append(consts[key])
    assert len(names) >= 10, "the gateway's setting list is implausibly short"
    return names


def core_service(text: str) -> str:
    match = re.search(r"(?ms)^  core:\n(.*?)(?=^  [a-z][a-z0-9-]*:\n)", text)
    assert match, "the core service is not in bench-stack.yml"
    return match.group(1)


class JourneysRouteIsComposed(unittest.TestCase):
    def test_every_gateway_setting_is_given_to_the_bench_core(self) -> None:
        """A missing setting leaves the gateway unbuilt, /readyz names the gap, and POST /v1/conversations is not mounted: the edge answers 404 (deny by default)."""
        core = core_service(STACK)
        missing = [n for n in gateway_setting_names() if not re.search(rf"(?m)^\s+{n}:\s", core)]
        self.assertEqual(missing, [], "the bench core does not give these settings: POST /v1/conversations would answer 404")

    def test_the_route_the_journeys_call_is_the_one_the_core_mounts(self) -> None:
        gateway = (CORE / "inputgateway" / "handler.go").read_text(encoding="utf-8")
        self.assertRegex(gateway, r'const Route = "POST /v1/conversations"')
        events = (CORE / "edge" / "events" / "events.go").read_text(encoding="utf-8")
        self.assertRegex(events, r'const Route = "GET /v1/conversations/\{conversation_ref\}/events"')
        compose = (CORE / "cmd" / "core" / "compose.go").read_text(encoding="utf-8")
        self.assertRegex(compose, r"Pattern: inputgateway\.Route, Roles: rolesEndUser")
        self.assertRegex(compose, r"Pattern: events\.Route, Roles: rolesEndUser")

    def test_the_stack_the_journeys_mode_starts_has_the_proxy_overlay(self) -> None:
        overlay = re.search(r"(?m)^\s+BENCH_OVERLAY:\s*(.*)$", WORKFLOW)
        self.assertIsNotNone(overlay, "the workflow names no BENCH_OVERLAY")
        assert overlay is not None  # narrows the type for mypy
        files = re.findall(r"-f\s+(\S+)", overlay.group(1))
        proxied = [f for f in files if f.startswith("ui/browser-stack/compose.")]
        self.assertEqual(len(proxied), 1, "exactly one UI overlay is expected in the journeys stack")
        compose = (ROOT / proxied[0]).read_text(encoding="utf-8")
        conf = re.search(r"/etc/nginx/conf\.d/default\.conf", compose)
        self.assertIsNotNone(conf, "the overlay does not replace the UI's nginx configuration")
        mounted = re.search(r"-\s*\.\./\.\./(ui/browser-stack/\S+\.conf):/etc/nginx/conf\.d/default\.conf", compose)
        self.assertIsNotNone(mounted)
        assert mounted is not None
        nginx = (ROOT / mounted.group(1)).read_text(encoding="utf-8")
        block = re.search(r"location\s+\^~\s+/v1/\s*\{(.*?)\}", nginx, re.S)
        self.assertIsNotNone(block, "the UI proxy has no /v1/ location")
        assert block is not None
        self.assertRegex(block.group(1), r"proxy_pass\s+http://core:8080;")  # no URI part: the path reaches the core unchanged
        self.assertNotRegex(block.group(1), r"proxy_pass\s+http://core:8080/\S")
        self.assertRegex(block.group(1), r"proxy_buffering\s+off;")  # the SSE events stream


if __name__ == "__main__":
    unittest.main()
