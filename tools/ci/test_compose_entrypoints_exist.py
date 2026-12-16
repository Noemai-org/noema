"""A1368: every binary a compose file runs from /usr/local/bin is copied into the core image or the bench-tools stage by services/core/Dockerfile.

The bench stack once started a one-shot whose entrypoint (`/usr/local/bin/ops`) the core image did not hold, and the whole stack failed at bench-up with `exec: no such file`. This test names that
class of failure before any container starts. It reads the Dockerfile's COPY lines and every compose file under deploy/compose; it runs nothing. SYNTHETIC."""
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
DOCKERFILE = ROOT / "services" / "core" / "Dockerfile"
COMPOSE = sorted((ROOT / "deploy" / "compose").glob("*.yml"))
BIN = re.compile(r"/usr/local/bin/([A-Za-z0-9_.-]+)")


def copied_binaries() -> set[str]:
    out: set[str] = set()
    for line in DOCKERFILE.read_text(encoding="utf-8").splitlines():
        if line.startswith("COPY --from=build"):
            out.update(Path(p).name for p in line.split()[2:-1])
    return out


def named_binaries() -> dict[str, set[str]]:
    named: dict[str, set[str]] = {}
    for f in COMPOSE:
        for line in f.read_text(encoding="utf-8").splitlines():
            if line.lstrip().startswith("#"):
                continue
            for m in BIN.findall(line):
                named.setdefault(m, set()).add(f.name)
    return named


class ComposeEntrypoints(unittest.TestCase):
    def test_every_binary_a_compose_file_runs_is_copied_into_a_core_image_stage(self) -> None:
        have = copied_binaries()
        self.assertIn("core", have)
        for binary, files in sorted(named_binaries().items()):
            self.assertIn(binary, have, f"/usr/local/bin/{binary} is run by {sorted(files)} and no COPY of services/core/Dockerfile holds it")

    def test_every_copied_binary_is_built(self) -> None:
        build = next(line for line in DOCKERFILE.read_text(encoding="utf-8").splitlines() if "go build -o /out/" in line)
        for binary in copied_binaries():
            self.assertIn(f"./cmd/{binary}", build, binary)


if __name__ == "__main__":
    unittest.main()
