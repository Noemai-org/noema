"""BEN-12 (A1554, REQ-BEN-002): the script that runs the G2 cases starts the stack the cases need. It is read, not run."""
import json
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = (ROOT / "benchmark" / "g2_run.sh").read_text(encoding="utf-8")


class TheStack(unittest.TestCase):
    def test_the_policy_publisher_is_asked_at_the_address_it_listens_on(self) -> None:
        """A wrong port is POLICY_NOT_PUBLISHED in every policy case (US-08, US-20)."""
        overlay = (ROOT / "deploy" / "compose" / "bench-policy-publisher.yml").read_text(encoding="utf-8")
        listens = re.search(r'LISTEN_ADDR: "0\.0\.0\.0:(\d+)"', overlay)
        asked = re.search(r"--policy-publisher-url http://policy-publisher:(\d+)", SCRIPT)
        assert listens is not None and asked is not None
        self.assertEqual(asked.group(1), listens.group(1))

    def test_the_capabilities_get_a_mode_before_a_case_runs(self) -> None:
        """A capability with no mode is inactive and the core plans no write for it, so every case that needs a write would fail."""
        settings = dict(re.findall(r'^(\w+)="(NOEMA_BENCH_\w+=1(?: NOEMA_BENCH_\w+=1)*)"$', SCRIPT, re.M))
        for target in ("bench-up", "bench-down"):
            line = next(line for line in SCRIPT.splitlines() if f"|| make {target}" in line)
            for name, value in settings.items():
                line = line.replace(f"${name}", value)
            for setting in ("NOEMA_BENCH_OPS=1", "NOEMA_BENCH_MODES=1", "NOEMA_BENCH_POLICY_PUBLISHER=1"):
                self.assertIn(setting, line, target)

    def test_the_core_is_told_where_the_notices_are_for_the_start_and_the_stop(self) -> None:
        """REQ-API-008: without the overlay the core pulls nothing and only the deadline has a waiting case evaluated again (US-13)."""
        for target in ("bench-up", "bench-down"):
            line = next(line for line in SCRIPT.splitlines() if f"make {target}" in line and "|| make" in line)
            overlays = re.search(r'BENCH_OVERLAY="([^"]*)"', line)
            assert overlays is not None
            self.assertEqual(overlays.group(1).split(), ["-f", "$overlay", "-f", "deploy/compose/bench-notices.yml"], target)

    def test_what_the_runner_sends_is_what_the_core_is_configured_to_read(self) -> None:
        """REQ-API-008, INV-12: the source, the member and the kind of the subject are the same on both sides, and the source has one tenant, the stack's."""
        given = ROOT / "benchmark" / "suites" / "g2-webhooks.v1.json"
        self.assertRegex(SCRIPT, r'cp benchmark/suites/g2-webhooks\.v1\.json "\$out/\$id-hooks\.json"')
        self.assertTrue(given.is_file(), given.name)
        sources = {s["source"]: s for s in json.loads((ROOT / "deploy" / "compose" / "bench-notice-sources.json").read_text(encoding="utf-8"))["sources"]}
        tenant = re.search(r"^BENCH_TENANT \?= (\w+)$", (ROOT / "Makefile").read_text(encoding="utf-8"), re.M)
        assert tenant is not None
        for kind, body in json.loads(given.read_text(encoding="utf-8")).items():
            event = body["inbound_event"]
            self.assertEqual(sources[event["source"]], {"source": event["source"], "tenant_id": tenant.group(1), "subject_member": event["subject_member"], "subject_kind": event["subject_kind"]}, kind)


if __name__ == "__main__":
    unittest.main()
