"""The core's production image carries no policy publisher and no memory recorder (A813, SR on noema#1121; MEM-01; AGENT-14, INV-29).

`services/core/Dockerfile` builds both into a separate `bench-tools` stage that is not the last one, so `docker build services/core` (the core image) never holds them. The last stage must
copy no `policypublisher` and no `memoryrecorder`, the `bench-tools` stage must come before it, and nothing may use `--from=bench-tools` in the last stage. Usage: python3 -I tools/ci/test_core_image_has_no_publisher.py"""
import re
import unittest
from pathlib import Path

DOCKERFILE = Path(__file__).resolve().parents[2] / "services" / "core" / "Dockerfile"


def stages(text: str) -> list[tuple[str, str]]:
    """(name, body) of each stage, in order. Continuation lines are joined; comments are dropped."""
    out: list[tuple[str, str]] = []
    for chunk in re.split(r"(?m)^(?=FROM )", text):
        if not chunk.startswith("FROM "):
            continue
        lines = [ln for ln in chunk.replace("\\\n", " ").splitlines() if ln.strip() and not ln.lstrip().startswith("#")]
        m = re.search(r"\sAS\s+(\S+)", lines[0], re.I)
        out.append((m.group(1) if m else "", "\n".join(lines)))
    return out


class CoreImage(unittest.TestCase):
    def test_the_last_stage_holds_no_publisher_and_the_bench_stage_is_not_last(self) -> None:
        st = stages(DOCKERFILE.read_text(encoding="utf-8"))
        names = [n for n, _ in st]
        self.assertIn("bench-tools", names)
        self.assertNotEqual(names[-1], "bench-tools", "a plain docker build would produce the bench image")
        self.assertLess(names.index("bench-tools"), len(st) - 1)
        last = st[-1][1]
        self.assertNotIn("policypublisher", last)
        self.assertNotIn("memoryrecorder", last)
        self.assertNotIn("bench-tools", last)
        self.assertIn("bench-brake", names, "the brake helper has its own bench-only stage (A837)")
        self.assertLess(names.index("bench-brake"), len(st) - 1)
        self.assertNotIn("brakehelper", last)
        self.assertNotIn("bench-brake", last)

    def test_the_brake_stage_holds_the_helper_only(self) -> None:
        body = dict(stages(DOCKERFILE.read_text(encoding="utf-8")))["bench-brake"]
        self.assertIn("/out/brakehelper", body)
        self.assertNotIn("/out/core ", body)
        self.assertNotIn("policypublish", body)
        self.assertRegex(body, r'ENTRYPOINT \["/usr/local/bin/brakehelper"\]')
        self.assertIn("USER nonroot:nonroot", body)

    def test_the_bench_stage_holds_the_publisher_and_its_command_only(self) -> None:
        body = dict(stages(DOCKERFILE.read_text(encoding="utf-8")))["bench-tools"]
        self.assertIn("/out/policypublisher", body)
        self.assertNotIn("/out/core ", body)
        self.assertRegex(body, r'ENTRYPOINT \["/usr/local/bin/policypublisher"\]')
        self.assertIn("USER nonroot:nonroot", body)


if __name__ == "__main__":
    unittest.main()
