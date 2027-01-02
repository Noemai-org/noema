"""BEN-39 P10, A1730 (with A1684, A1718, A1731, A1518; INV-22, AGENT-16): the bench overlay that turns Mode 2 on in the bench stack and nowhere else.

It gives the core exactly the two Mode 2 settings `cmd/core` reads (the agent-ingress-settings.v1 document and the key-list directory), as read-only binds that
never create a missing host path; it gives the bench runner the same settings file, so the harness signs with the window and skew the core checks; the core sees
only the key-list directory of the bench output (never the suite or its oracle documents); it restates no number: the routes' body limit and timeout are the
intake's, the hourly rates the packs'. The settings file is the contract, labelled SYNTHETIC, and holds A1518's invariants. These tests read the real files; the
stack run itself is not here. SYNTHETIC."""
import json
import re
import unittest
from pathlib import Path

from benchmark.contracts import Contracts

ROOT = Path(__file__).resolve().parents[3]
COMPOSE = ROOT / "deploy" / "compose"
OVERLAY = COMPOSE / "bench-agent-ingress.yml"
SETTINGS_DIR = COMPOSE / "agent-ingress"
SETTINGS = SETTINGS_DIR / "settings.bench.json"
LIMITS = SETTINGS_DIR / "edge-limits.bench.json"
BINDING = ROOT / "benchmark" / "third_party_agent" / "scripted" / "testdata" / "binding.example.json"
MOUNT_GO = ROOT / "services" / "core" / "cmd" / "core" / "wire_proposals_mount.go"
SETTINGS_TARGET, KEYS_TARGET, LIMITS_TARGET = "/run/agent-ingress/settings.json", "/run/agent-keys", "/run/agent-ingress/edge-limits.json"


def _text(path: Path) -> str:
    if not path.is_file():
        raise AssertionError(f"{path.relative_to(ROOT)} does not exist")
    return path.read_text(encoding="utf-8")


def _service(text: str, name: str) -> str:
    """The block of one service in a Compose file written two spaces in under `services:` (the repository's style)."""
    m = re.search(rf"(?ms)^  {re.escape(name)}:\n(.*?)(?=^  \S|\Z)", text)
    if not m:
        raise AssertionError(f"no service {name} in the overlay")
    return m.group(1)


def _binds(block: str) -> list[dict[str, str]]:
    out = []
    for m in re.finditer(r"(?ms)^\s*- type: bind\n(.*?)(?=^\s*- |\Z)", block):
        fields = dict(re.findall(r"(?m)^\s*(source|target|read_only|create_host_path):\s*(.+?)\s*$", m.group(1)))
        out.append(fields)
    return out


class TheSettingsFile(unittest.TestCase):
    def test_it_is_the_contract_labelled_synthetic_with_a1518_s_invariants(self) -> None:
        doc = json.loads(_text(SETTINGS))
        self.assertEqual(Contracts().errors("agent-ingress-settings.v1", doc), [])
        self.assertEqual(doc["label"], "SYNTHETIC")
        skew, window, life = doc["proposal_signature_skew_s"], doc["proposal_signature_freshness_window_s"], doc["agent_token_lifetime_max_s"]
        self.assertTrue(0 < skew < window < life, "A1518 (b)")
        self.assertGreater(doc["replay_retention_s"], window + 2 * skew, "A1518 (c)")
        self.assertEqual(doc["max_delegation_depth"], 1, "A1518 (d)")

    def test_its_folder_holds_the_settings_and_no_key(self) -> None:
        _text(SETTINGS)
        self.assertEqual(sorted(p.name for p in SETTINGS_DIR.iterdir()), ["edge-limits.bench.json", "settings.bench.json"])


class TheOverlay(unittest.TestCase):
    def test_the_core_gets_mode_2_s_two_settings_by_the_names_cmd_core_reads(self) -> None:
        names = dict(re.findall(r'(EnvAgent\w+)\s*=\s*"(NOEMA_[A-Z_]+)"', MOUNT_GO.read_text(encoding="utf-8")))
        core = _service(_text(OVERLAY), "core")
        self.assertIn(f"{names['EnvAgentIngressSettings']}: {SETTINGS_TARGET}", core)
        self.assertIn(f"{names['EnvAgentKeyListDir']}: {KEYS_TARGET}", core)
        self.assertIn(f"{names['EnvAgentEdgeLimits']}: {LIMITS_TARGET}", core)  # A2399: the six agent-edge limits, bench only
        self.assertEqual({b["target"] for b in _binds(core)}, {SETTINGS_TARGET, KEYS_TARGET, LIMITS_TARGET})

    def test_the_core_gets_its_public_address_the_one_the_harness_sends_to(self) -> None:
        """ING-01 release 2, A2214: Mode 2 needs Noema's public address, and the agent request signature binds it. On the bench it is the address the harness
        is given (--base-url in the bench workflow), so the harness signs for the address the core checks."""
        name = re.search(r'EnvPublicAddress\s*=\s*"(NOEMA_[A-Z_]+)"', MOUNT_GO.read_text(encoding="utf-8"))
        self.assertIsNotNone(name, "cmd/core names no public address setting")
        assert name is not None
        workflow = _text(ROOT / ".github" / "workflows" / "bench-gw1-stack.yml")
        bases = set(re.findall(r"scripted [^\n]*--base-url (\S+)", workflow))
        self.assertEqual(len(bases), 1, bases)
        self.assertIn(f"{name.group(1)}: {bases.pop()}", _service(_text(OVERLAY), "core"))

    def test_every_bind_is_read_only_and_never_creates_its_host_path(self) -> None:
        text = _text(OVERLAY)
        binds = _binds(_service(text, "core")) + _binds(_service(text, "bench-runner"))
        self.assertEqual(len(binds), 4)
        for b in binds:
            with self.subTest(b.get("target")):
                self.assertEqual((b.get("read_only"), b.get("create_host_path")), ("true", "false"))

    def test_the_core_sees_only_the_key_list_directory_of_the_bench_output(self) -> None:
        sources = [b["source"] for b in _binds(_service(_text(OVERLAY), "core")) if "NOEMA_BENCH_OUT" in b["source"]]
        self.assertEqual(len(sources), 1)
        self.assertTrue(sources[0].endswith("}/agent-keys"), sources[0])

    def test_the_bench_runner_reads_the_same_settings_file_at_the_same_path(self) -> None:
        text = _text(OVERLAY)
        core = {b["target"]: b["source"] for b in _binds(_service(text, "core"))}
        runner = {b["target"]: b["source"] for b in _binds(_service(text, "bench-runner"))}
        self.assertEqual(runner, {SETTINGS_TARGET: core[SETTINGS_TARGET]})

    def test_it_restates_no_number(self) -> None:
        text = "\n".join(line for line in _text(OVERLAY).splitlines() if not line.lstrip().startswith("#"))
        self.assertEqual(re.findall(r'(?m)^\s*[A-Za-z_]+:\s*"?\d+"?\s*$', text), [])
        for name in ("NOEMA_MAX_BODY_BYTES", "NOEMA_INPUT_RECORD_TIMEOUT", "rate_per"):
            self.assertNotIn(name, text)


class TheLimitsFile(unittest.TestCase):
    """A2399 (29 Dec 2026): the six agent-edge limits for the bench are the Founder's, SYNTHETIC and bench only; the harness numbers follow from them."""

    def test_it_holds_the_six_approved_values_and_nothing_else(self) -> None:
        doc = json.loads(_text(LIMITS))
        self.assertEqual(doc, {"agent_requests": 12, "agent_window_s": 60, "target_denials": 8, "denial_window_s": 60, "security_events": 6, "security_window_s": 60})

    def test_the_core_alone_mounts_it_and_the_runner_does_not(self) -> None:
        text = _text(OVERLAY)
        self.assertEqual({b["source"] for b in _binds(_service(text, "core")) if b["target"] == LIMITS_TARGET}, {"./agent-ingress/edge-limits.bench.json"})
        self.assertNotIn(LIMITS_TARGET, {b["target"] for b in _binds(_service(text, "bench-runner"))})

    def test_the_binding_carries_the_approved_harness_numbers_for_both_targets(self) -> None:
        b = json.loads(_text(BINDING))
        self.assertEqual((b["flood_requests"], b["time_slice_s"]), (24, 5))
        limits = json.loads(_text(LIMITS))
        for name, target in b["targets"].items():
            with self.subTest(name):
                refs = target["rate_target_refs"]
                self.assertEqual(len(refs), 9)
                self.assertEqual(len(set(refs)), 9)
                self.assertGreater(len(refs), limits["target_denials"])  # one above the throttle: the 9th is the refused one
        self.assertGreater(b["flood_requests"], limits["agent_requests"])
        self.assertLess(len(b["targets"]["a"]["rate_target_refs"]) * b["time_slice_s"], limits["denial_window_s"])  # the sliced loop fits one window


class TheMakeTarget(unittest.TestCase):
    def test_it_makes_the_key_list_directory_then_brings_the_bench_stack_up_with_the_overlay(self) -> None:
        make = (ROOT / "Makefile").read_text(encoding="utf-8")
        m = re.search(r"(?ms)^bench-agent-ingress-up:\n(.*?)(?=^\S|\Z)", make)
        self.assertIsNotNone(m, "no bench-agent-ingress-up target")
        assert m is not None
        lines = [line.strip() for line in m.group(1).splitlines() if line.strip()]
        self.assertEqual(lines[0], "mkdir -p $(BENCH_OUT)/agent-keys")
        self.assertIn("bench-up", lines[1])
        self.assertIn("-f deploy/compose/bench-agent-ingress.yml", lines[1])


if __name__ == "__main__":
    unittest.main()
