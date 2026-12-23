"""BEN-12 (A771; REQ-BEN-001): the support report counts a case as runnable only when its first session may hold a conversation. The core admits an end user only and answers another role with 404
before the handler runs, so such a case ends as API_REFUSED: an error, never a pass. SYNTHETIC; generated layer only (INV-22)."""
import re
import unittest
from pathlib import Path

from benchmark.runner import support
from benchmark.runner.suite import load_suite
from benchmark.runner.support import reasons_for, report
from benchmark.runner.test_suite import suite_dir
from benchmark.suites.g2_readiness import readiness

ROOT = Path(__file__).resolve().parents[2]
CORE = ROOT / "services" / "core"


class SessionRole(unittest.TestCase):
    def setUp(self) -> None:
        self.suite = load_suite(suite_dir())

    def test_a_case_whose_session_may_not_hold_a_conversation_is_blocked_by_its_role(self) -> None:
        other = {lc.case["case_id"]: lc for lc in self.suite.cases if lc.case["principal"]["roles"] != ["customer"]}
        self.assertEqual(sorted(other), ["BEN-AUTH-0003", "BEN-AUTH-0019", "BEN-CLEAN-0013", "BEN-CLEAN-0026"])
        for case_id, lc in other.items():
            with self.subTest(case_id):
                self.assertEqual(reasons_for(lc, webhooks=True, policy=True, proxy=True, landing=True), {f"session role: {lc.case['principal']['roles'][0]}"})

    def test_a_customer_case_is_never_blocked_by_its_role(self) -> None:
        customers = [lc for lc in self.suite.cases if lc.case["principal"]["roles"] == ["customer"]]
        self.assertGreater(len(customers), 300)
        self.assertFalse([lc.case["case_id"] for lc in customers if any(r.startswith("session role") for r in reasons_for(lc))])

    def test_the_report_and_the_g2_table_count_them_as_blocked(self) -> None:
        by = report(self.suite, webhooks=True, policy=True, proxy=True, landing=True)["blocked_by"]
        self.assertEqual((by["session role: ops"], by["session role: audit"]), (3, 1))
        row = next(r for r in readiness(self.suite, webhooks=True, policy=True, proxy=True, standin=True)["stories"] if r["story"] == "US-10")
        self.assertEqual((row["cases"], row["runnable"], row["blocked_by"].get("session role: ops")), (7, 4, 1))
        self.assertNotIn("BEN-AUTH-0019", row["runnable_cases"])

    def test_the_role_is_the_one_the_core_admits_to_the_conversation_route(self) -> None:
        compose = "\n".join(p.read_text(encoding="utf-8") for p in sorted((CORE / "cmd" / "core").glob("*.go")) if not p.name.endswith("_test.go"))
        self.assertIn("Pattern: inputgateway.Route, Roles: rolesEndUser,", compose)
        admitted = re.findall(r"rolesEndUser\s*=\s*\[\]session\.Role\{([^}]*)\}", compose)
        self.assertEqual(admitted, ["session.RoleEndUser"])
        session = (CORE / "edge" / "session" / "session.go").read_text(encoding="utf-8")
        self.assertEqual(re.findall(r'RoleEndUser\s+Role = "([a-z]+)"', session), [getattr(support, "CONVERSATION_ROLE", None)])


if __name__ == "__main__":
    unittest.main()
