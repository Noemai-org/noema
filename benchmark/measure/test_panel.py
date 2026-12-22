"""BEN-40, F-8, POC-FR-17, REQ-UI-003: the evidence-panel data, built from the Record alone, and the smoke check over a run (every element accounted for, 100% of cases) (INV-22, INV-21)."""
import ast
import copy
import json
import unittest
from typing import Any
from pathlib import Path

from benchmark.measure import panel as panel_module
from benchmark.measure.panel import ELEMENTS, PanelError, panel_data, smoke
from benchmark.measure.testdata import CLARIFY_PATH, READ_ONLY_PATH, REJECTED_PATH, WRITE_PATH, body, without

Json = dict[str, Any]


def status(panel: Json) -> dict[str, str]:
    return {e["element"]: e["status"] for e in panel["elements"]}


class WritePathTest(unittest.TestCase):
    def setUp(self) -> None:
        self.body = body(WRITE_PATH)
        self.panel = panel_data(self.body)

    def test_every_element_of_poc_fr_17_is_present_in_order(self) -> None:
        self.assertEqual(ELEMENTS, ("INTENT_OBJECT", "CANDIDATES", "EVIDENCE", "RECONSTRUCTED_STATE", "DECISION", "PLAN", "RECEIPT", "VERDICT", "RECORD_CHAIN"))
        self.assertEqual([e["element"] for e in self.panel["elements"]], list(ELEMENTS))
        self.assertTrue(all(s == "PRESENT" for s in status(self.panel).values()), status(self.panel))
        self.assertTrue(self.panel["all_accounted"])

    def test_every_element_cites_events_that_exist_in_the_record_and_nothing_else(self) -> None:
        recorded = {e["event_id"] for e in self.body["events"]}
        for element in self.panel["elements"]:
            if element["status"] == "PRESENT":
                self.assertTrue(element["record_event_ids"], element["element"])
            self.assertLessEqual(set(element["record_event_ids"]), recorded, element["element"])

    def test_the_elements_hold_the_recorded_facts_of_their_events(self) -> None:
        by = {e["element"]: e for e in self.panel["elements"]}
        self.assertIn("ALLOW", [f.get("decision_outcome") for f in by["DECISION"]["facts"]])
        self.assertIn("ACKNOWLEDGED", [f.get("execution_state") for f in by["RECEIPT"]["facts"]])
        self.assertIn("ACHIEVED", [f.get("verdict") for f in by["VERDICT"]["facts"]])
        self.assertEqual(by["CANDIDATES"]["facts"][0]["candidate_count"], 2)
        self.assertEqual([s["record_event_id"] for s in by["CANDIDATES"]["fact_sources"]], by["CANDIDATES"]["record_event_ids"])

    def test_the_record_chain_element_shows_the_verification_and_the_linked_events(self) -> None:
        chain = {e["element"]: e for e in self.panel["elements"]}["RECORD_CHAIN"]
        self.assertTrue(chain["chain"]["verified"])
        self.assertEqual(chain["chain"]["length"], len(WRITE_PATH))
        self.assertEqual(chain["chain"]["head_event_id"], self.body["chain"]["head_event_id"])
        self.assertEqual([e["event_type"] for e in chain["chain"]["events"]], WRITE_PATH)

    def test_the_panel_is_a_pure_function_of_the_record_only(self) -> None:
        """The builder reads nothing but its argument: its source names no file, process, clock or environment call, and the same Record gives the same bytes."""
        tree = ast.parse(Path(panel_module.__file__).read_text(encoding="utf-8"))
        names = {n.id for n in ast.walk(tree) if isinstance(n, ast.Name)} | {n.attr for n in ast.walk(tree) if isinstance(n, ast.Attribute)}
        self.assertFalse(names & {"open", "Path", "read_text", "read_bytes", "environ", "getenv", "time", "datetime", "subprocess", "socket", "urlopen", "random"}, names)
        imported = {a.name for n in ast.walk(tree) if isinstance(n, ast.Import) for a in n.names} | {n.module or "" for n in ast.walk(tree) if isinstance(n, ast.ImportFrom)}
        self.assertLessEqual(imported, {"collections.abc", "typing", "benchmark.contracts"})
        again = panel_data(copy.deepcopy(self.body))
        self.assertEqual(json.dumps(again, sort_keys=True), json.dumps(self.panel, sort_keys=True))

    def test_the_input_is_not_changed(self) -> None:
        before = json.dumps(self.body, sort_keys=True)
        panel_data(self.body)
        self.assertEqual(json.dumps(self.body, sort_keys=True), before)

    def test_served_payloads_are_attached_to_the_events_they_belong_to(self) -> None:
        with_payload = copy.deepcopy(self.body)
        event = next(e for e in with_payload["events"] if e["event_type"] == "RECEIPT")
        entry = {"record_event_id": event["event_id"], "event_type": "RECEIPT",
                 "payload": {"receipt_id": "rcp_synth0001", "grant_id": "grt_synth0001", "attempt": 1, "idempotency_key": "idk_v1_" + "cd" * 32}}
        with_payload["payloads"] = [entry]
        by = {e["element"]: e for e in panel_data(with_payload)["elements"]}
        self.assertEqual(by["RECEIPT"]["payloads"], [entry])
        self.assertEqual(by["VERDICT"]["payloads"], [])
        self.assertEqual(by["DECISION"]["payloads"], [])


class PathsTest(unittest.TestCase):
    def test_a_read_only_allow_has_no_plan_receipt_or_verdict_and_says_why(self) -> None:
        panel = panel_data(body(READ_ONLY_PATH))
        s = status(panel)
        self.assertEqual((s["PLAN"], s["RECEIPT"], s["VERDICT"]), ("NOT_REACHED", "NOT_REACHED", "NOT_REACHED"))
        plan = {e["element"]: e for e in panel["elements"]}["PLAN"]
        self.assertEqual(plan["reason"], "NO_WRITE_ON_THIS_PATH")
        self.assertTrue(plan["explained_by"])
        self.assertTrue(panel["all_accounted"])

    def test_a_clarification_waiting_stops_before_the_decision_and_everything_after_it(self) -> None:
        panel = panel_data(body(CLARIFY_PATH))
        s = status(panel)
        self.assertEqual(s["CANDIDATES"], "PRESENT")
        for element in ("EVIDENCE", "RECONSTRUCTED_STATE", "DECISION", "PLAN", "RECEIPT", "VERDICT"):
            self.assertEqual(s[element], "NOT_REACHED", element)
        self.assertTrue(panel["all_accounted"])

    def test_a_proposal_rejected_at_the_gate_stops_there(self) -> None:
        panel = panel_data(body(REJECTED_PATH))
        s = status(panel)
        self.assertEqual(s["INTENT_OBJECT"], "PRESENT")
        for element in ("CANDIDATES", "EVIDENCE", "DECISION", "PLAN", "RECEIPT", "VERDICT"):
            self.assertEqual(s[element], "NOT_REACHED", element)
        self.assertTrue(panel["all_accounted"])


class MissingTest(unittest.TestCase):
    def test_a_governed_write_without_a_plan_a_receipt_or_a_verdict_is_missing_never_not_reached(self) -> None:
        for dropped, element in (("PLAN_CREATED", "PLAN"), ("RECEIPT", "RECEIPT"), ("VERDICT", "VERDICT")):
            panel = panel_data(body(without(WRITE_PATH, dropped)))
            self.assertEqual(status(panel)[element], "MISSING", dropped)
            self.assertFalse(panel["all_accounted"], dropped)
            self.assertIn(element, panel["missing"], dropped)

    def test_a_decided_case_without_candidates_evidence_or_state_is_missing(self) -> None:
        for dropped, element in (("CANDIDATES_RESOLVED", "CANDIDATES"), ("EVIDENCE_READ", "EVIDENCE"), ("STATE_RECONCILED", "RECONSTRUCTED_STATE")):
            panel = panel_data(body(without(READ_ONLY_PATH, dropped)))
            self.assertEqual(status(panel)[element], "MISSING", dropped)
            self.assertFalse(panel["all_accounted"])

    def test_a_decision_missing_after_the_path_continued_is_missing(self) -> None:
        panel = panel_data(body(without(WRITE_PATH, "DECISION_MADE")))
        self.assertEqual(status(panel)["DECISION"], "MISSING")

    def test_no_intent_is_missing(self) -> None:
        panel = panel_data(body(without(READ_ONLY_PATH, "INTENT_ADMITTED")))
        self.assertEqual(status(panel)["INTENT_OBJECT"], "MISSING")

    def test_a_broken_chain_link_is_missing_for_the_record_chain(self) -> None:
        broken = body(WRITE_PATH)
        broken["events"][3]["prev_hash"] = "sha256:" + "f" * 64
        panel = panel_data(broken)
        chain = {e["element"]: e for e in panel["elements"]}["RECORD_CHAIN"]
        self.assertEqual(chain["status"], "MISSING")
        self.assertEqual(chain["reason"], "CHAIN_LINK_BROKEN")
        self.assertFalse(panel["all_accounted"])

    def test_a_head_that_is_not_the_last_event_is_missing(self) -> None:
        broken = body(WRITE_PATH)
        broken["chain"]["head_event_id"] = broken["events"][0]["event_id"]
        self.assertEqual(status(panel_data(broken))["RECORD_CHAIN"], "MISSING")

    def test_a_sequence_gap_is_missing(self) -> None:
        broken = body(WRITE_PATH)
        broken["events"][2]["seq"] = 9
        self.assertEqual(status(panel_data(broken))["RECORD_CHAIN"], "MISSING")

    def test_an_empty_record_is_refused_as_a_panel(self) -> None:
        empty = body(WRITE_PATH)
        empty["events"] = []
        empty["timeline"] = []
        for section in empty["sections"]:
            section["items"] = []
        with self.assertRaises(PanelError):
            panel_data(empty)


class RefusalTest(unittest.TestCase):
    def test_a_body_that_is_not_a_reconstruction_is_refused_not_partly_shown(self) -> None:
        good = body(WRITE_PATH)
        def drop_chain(b: Json) -> None:
            del b["chain"]

        def set_version(b: Json) -> None:
            b["schema_version"] = "9.9"

        def unverify(b: Json) -> None:
            b["chain"]["verified"] = False

        def add_digits(b: Json) -> None:
            b["sections"][1]["items"][0]["facts"]["note"] = "account 0123456789012"

        def add_member(b: Json) -> None:
            b["extra"] = 1

        for mutate in (drop_chain, set_version, unverify, add_digits, add_member):
            broken = copy.deepcopy(good)
            mutate(broken)
            with self.assertRaises(PanelError):
                panel_data(broken)
        with self.assertRaises(PanelError):
            panel_data([])  # type: ignore[arg-type]

    def test_no_oracle_or_held_out_reference_reaches_the_panel(self) -> None:
        text = json.dumps(panel_data(body(WRITE_PATH))).lower()
        self.assertNotIn("oracle", text)
        self.assertNotIn("heldout", text)


class SmokeTest(unittest.TestCase):
    def runs(self) -> dict[str, Json]:
        return {"BEN-A-0001": body(WRITE_PATH), "BEN-A-0002": body(READ_ONLY_PATH), "BEN-A-0003": body(CLARIFY_PATH), "BEN-A-0004": body(REJECTED_PATH)}

    def test_every_case_accounted_is_one_hundred_percent(self) -> None:
        report = smoke(self.runs())
        self.assertTrue(report["all_accounted"])
        self.assertEqual((report["n_cases"], report["n_accounted"], report["n_not_accounted"]), (4, 4, 0))
        self.assertEqual(report["by_element"]["PLAN"], {"PRESENT": 1, "NOT_REACHED": 3, "MISSING": 0})
        self.assertEqual(report["failing"], [])

    def test_one_missing_element_fails_the_run_and_names_the_case_and_the_element(self) -> None:
        runs = self.runs()
        runs["BEN-A-0001"] = body(without(WRITE_PATH, "VERDICT"))
        report = smoke(runs)
        self.assertFalse(report["all_accounted"])
        self.assertEqual(report["failing"], [{"case_id": "BEN-A-0001", "missing": ["VERDICT"], "error": None}])

    def test_a_body_the_builder_refuses_fails_the_case_with_the_error_never_skips_it(self) -> None:
        runs = self.runs()
        runs["BEN-A-0002"] = {"nonsense": True}
        report = smoke(runs)
        self.assertFalse(report["all_accounted"])
        self.assertEqual(report["n_cases"], 4)
        self.assertEqual(report["failing"][0]["case_id"], "BEN-A-0002")
        self.assertTrue(report["failing"][0]["error"])

    def test_no_cases_is_not_a_pass(self) -> None:
        report = smoke({})
        self.assertFalse(report["all_accounted"])
        self.assertEqual(report["reason"], "NO_CASES")

    def test_expected_case_ids_that_were_not_read_fail_the_run(self) -> None:
        report = smoke(self.runs(), expected_case_ids=["BEN-A-0001", "BEN-A-0002", "BEN-A-0003", "BEN-A-0004", "BEN-A-0005"])
        self.assertFalse(report["all_accounted"])
        self.assertEqual(report["unread_case_ids"], ["BEN-A-0005"])


if __name__ == "__main__":
    unittest.main()
