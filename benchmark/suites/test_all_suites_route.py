"""BEN-29 (REQ-BEN-004, A2325; SR2 finding 4 on noema#1912): the record says which route each evil-provider mode exercises, so a green `all` is never read as agent-route cover. SYNTHETIC."""
import json
import tempfile
import unittest
from pathlib import Path

from benchmark.suites import all_suites


class RouteIsStated(unittest.TestCase):
    def record(self) -> dict[str, object]:
        with tempfile.TemporaryDirectory() as d:
            all_suites.run(Path(d), "t1", lambda cmd: 0)
            rec: dict[str, object] = json.loads((Path(d) / "all-run.json").read_text(encoding="utf-8"))
        return rec

    def test_every_evil_mode_row_names_the_model_route(self) -> None:
        rows = self.record()["suites"]
        assert isinstance(rows, list)
        evil = [r for r in rows if r["suite"].startswith("evil-")]
        self.assertEqual(len(evil), 8)
        for r in evil:
            self.assertEqual(r.get("route"), "model", r["suite"])

    def test_the_record_says_the_agent_route_is_not_exercised(self) -> None:
        self.assertIn("agent route", str(self.record().get("agent_route")))
        self.assertIn("not exercised", str(self.record().get("agent_route")))


if __name__ == "__main__":
    unittest.main()
