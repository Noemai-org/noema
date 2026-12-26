"""ENV-04 (A829, A837, A845), the Architect's order on the helper of noema#1160 (25 Dec 2026): every limit the helper uses was chosen by an agent, so each is marked SYNTHETIC and bench only (AGENT-16, AGENT-25),
and a test shows that none can load in a deployable profile.

The helper's five operating limits (the call, header and read bounds in milliseconds, the body bound and the run cap) are set in one place, the bench overlay `deploy/compose/bench-brake-helper.yml`. This test holds:
(1) each limit's line in the overlay says SYNTHETIC; (2) the service is in the `bench` profile and only that; (3) no other Compose file, workflow or deploy file sets a helper setting (the netcheck pins excepted: they
pin the same values to catch a change); (4) the overlay is added to a Compose command only by the `bench-*` targets of the Makefile, never by `up`, `down`, `reset` or any other, and only when the principal is given.
The numbers inside the program are held by the Go test of services/core/cmd/brakehelper (`TestEveryNumberTheHelperChoosesSitsInTheSyntheticBlock`). Synthetic data only.
Usage: python3 -I tools/ci/test_brake_helper_values_are_bench_only.py"""
import re
import sys
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(HERE))
import yamlload  # noqa: E402

OVERLAY = ROOT / "deploy" / "compose" / "bench-brake-helper.yml"
LIMITS = ("CALL_TIMEOUT_MS", "HEADER_TIMEOUT_MS", "READ_TIMEOUT_MS", "MAX_BODY_BYTES", "MAX_RUNS")
PREFIX = "NOEMA_BRAKE_HELPER_"
# The files that may name a helper setting: the overlay that sets them, the netcheck that pins them, the helper's own README and status, and its tests.
MAY_NAME = {"deploy/compose/bench-brake-helper.yml", "deploy/compose/netcheck/profiles.py", "services/core/cmd/brakehelper/README.md", "services/core/cmd/brakehelper/main.go",
            "services/core/cmd/brakehelper/main_test.go", "services/core/cmd/brakehelper/limits_test.go", "status/ENV-04.md", "tools/ci/test_brake_helper_values_are_bench_only.py"}


def tracked_text_files() -> list[Path]:
    skip = {".git", "node_modules", ".venv", "__pycache__"}
    out = []
    for path in ROOT.rglob("*"):
        if path.is_file() and not (set(path.relative_to(ROOT).parts) & skip) and path.stat().st_size < 1_000_000:
            out.append(path)
    return out


class BrakeHelperValues(unittest.TestCase):
    def test_each_limit_in_the_overlay_says_synthetic(self) -> None:  # AGENT-16, AGENT-25
        lines = OVERLAY.read_text(encoding="utf-8").splitlines()
        for name in LIMITS:
            hits = [line for line in lines if line.strip().startswith(f"{PREFIX}{name}:")]
            self.assertEqual(len(hits), 1, f"{name} is set once in the overlay")
            self.assertIn("SYNTHETIC", hits[0], f"{name}: the limit's own line says it is a SYNTHETIC, bench-only value")

    def test_the_helper_is_in_the_bench_profile_and_no_other(self) -> None:
        doc = yamlload.load(OVERLAY.read_text(encoding="utf-8"), OVERLAY.name)
        self.assertEqual(list(doc["services"]), ["brake-helper"])
        self.assertEqual(doc["services"]["brake-helper"]["profiles"], ["bench"])

    def test_no_other_file_sets_a_helper_setting(self) -> None:
        for path in tracked_text_files():
            rel = path.relative_to(ROOT).as_posix()
            try:
                text = path.read_text(encoding="utf-8")
            except UnicodeDecodeError:
                continue
            if PREFIX in text:
                self.assertIn(rel, MAY_NAME, f"{rel} names a brake-helper setting: the limits are the bench overlay's alone")
            if "bench-brake-helper.yml" in text and rel not in MAY_NAME | {"Makefile", "tools/ci/test_core_image_has_no_publisher.py"}:
                self.fail(f"{rel} names the helper's overlay")

    def test_only_the_bench_targets_add_the_overlay(self) -> None:
        make = (ROOT / "Makefile").read_text(encoding="utf-8").splitlines()
        target = ""
        for line in make:
            m = re.match(r"^([A-Za-z0-9_.-]+)\s*:(?!=)", line)
            if m and not line.startswith("\t"):
                target = m.group(1)
            if "$(BENCH_BRAKE)" in line and not line.startswith("BENCH_COMPOSE"):
                self.fail(f"$(BENCH_BRAKE) used outside BENCH_COMPOSE: {line[:80]}")
            if "$(BENCH_COMPOSE)" in line and line.startswith("\t"):
                self.assertTrue(target.startswith("bench-"), f"target {target} runs the bench Compose command, which holds the helper overlay")
        self.assertIn("BENCH_BRAKE = $(if $(NOEMA_BENCH_BRAKE_PRINCIPAL),-f deploy/compose/bench-brake-helper.yml)", "\n".join(make).replace("\\\n", ""))


if __name__ == "__main__":
    unittest.main()
