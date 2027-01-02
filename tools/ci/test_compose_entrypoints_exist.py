"""A1368: every binary a compose file runs from /usr/local/bin is copied into the core image or the bench-tools stage by services/core/Dockerfile.

The bench stack once started a one-shot whose entrypoint (`/usr/local/bin/ops`) the core image did not hold, and the whole stack failed at bench-up with `exec: no such file`. This test names that
class of failure before any container starts. It reads the Dockerfile's COPY lines and every compose file under deploy/compose; it runs nothing. SYNTHETIC."""
import json
import re
import unittest
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[2]
DOCKERFILE = ROOT / "services" / "core" / "Dockerfile"
COMPOSE = sorted((ROOT / "deploy" / "compose").glob("*.yml"))
CORE_IMAGES = ("noema-core", "noema-policy-publisher", "noema-synthetic-idp")  # the images services/core/Dockerfile builds (A2222: the bench-only login service)
BIN = re.compile(r"/usr/local/bin/([A-Za-z0-9_.-]+)")


def copied_binaries() -> set[str]:
    out: set[str] = set()
    for line in DOCKERFILE.read_text(encoding="utf-8").splitlines():
        if line.startswith("COPY --from=build"):
            out.update(Path(p).name for p in line.split()[2:-1])
    return out


def named_binaries() -> dict[str, set[str]]:
    """Every /usr/local/bin binary a service of the core image runs. A service whose own `image` is another image (the stand-in's, a mock's) runs that image's binaries, which services/core/Dockerfile does not
    build, so it is not read here (A1442: the stand-in's `-healthcheck` of the GW1 overlay is the same line as the one of services/standin.yml, which this glob never read). A service with no `image`
    key is an overlay of a base service and is read."""
    named: dict[str, set[str]] = {}
    for f in COMPOSE:
        doc = yaml.safe_load(f.read_text(encoding="utf-8")) or {}
        for svc in (doc.get("services") or {}).values():
            image = svc.get("image") if isinstance(svc, dict) else None
            if image is not None and not str(image).startswith(CORE_IMAGES):
                continue
            for m in BIN.findall(json.dumps(svc)):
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
