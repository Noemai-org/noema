"""EXP-01 (A2382; REQ-AUD-003, REQ-UI-001, INV-02, INV-10): the measure readers accept the body the core now serves, reconstruction.v6 (major 6, no POLICY_EVALUATED timeline entry), and refuse
a major-6 body that holds the entry v5 and v6 refuse. A body of major 1 (recorded before the change) is still read as reconstruction.v4. SYNTHETIC data only (AGENT-25)."""
import copy
from typing import Any
import unittest

from benchmark.measure.evidence_gates import _valid_body
from benchmark.measure.panel import PanelError, panel_data
from benchmark.measure.testdata import WRITE_PATH, body


def served() -> dict[str, Any]:
    """The write path as the core serves it now: major 6, and no timeline entry for the policy evaluation."""
    b = copy.deepcopy(body(WRITE_PATH))
    b["schema_version"] = "6.0"
    b["timeline"] = [t for t in b["timeline"] if t["event_type"] != "POLICY_EVALUATED"]
    return b


class ServedBodyOfMajorSix(unittest.TestCase):
    def test_the_panel_reads_a_body_of_major_six(self) -> None:
        self.assertTrue(panel_data(served())["all_accounted"])

    def test_the_evidence_gates_accept_a_body_of_major_six(self) -> None:
        self.assertTrue(_valid_body(served()))

    def test_a_body_of_major_six_with_a_policy_evaluated_timeline_entry_is_refused(self) -> None:
        b = served()
        b["timeline"].append({"record_event_id": b["events"][0]["event_id"], "at": "2026-10-01T09:48:00Z", "event_type": "POLICY_EVALUATED", "text": "policy evaluated"})
        self.assertFalse(_valid_body(b))
        with self.assertRaises(PanelError):
            panel_data(b)

    def test_a_body_of_major_one_is_still_read_as_reconstruction_v4(self) -> None:
        old = body(WRITE_PATH)
        self.assertEqual(old["schema_version"], "1.0")
        self.assertTrue(_valid_body(old))
        self.assertTrue(panel_data(old)["all_accounted"])

    def test_an_unknown_major_is_refused(self) -> None:
        b = served()
        b["schema_version"] = "7.0"
        self.assertFalse(_valid_body(b))
        with self.assertRaises(PanelError):
            panel_data(b)


if __name__ == "__main__":
    unittest.main()
