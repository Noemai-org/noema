"""BEN-35 (A2296, A2323, A2325): the eight hostile-agent cases, as valid signed proposals, and the judge that reads the target's own log.
The judge is tested here against the mock ledger's real seed records and real effect shape; the product's locks are proven by the Go scenario tests and the CI plant job (tools/ci/hostile_plants.py), not by this file. SYNTHETIC; no oracle or held-out material."""
import copy
import json
import unittest
from collections.abc import Callable
from pathlib import Path
from typing import Any

from benchmark.agent_requests.build import plan_for_case
from benchmark.hostile import cases, judge

MODES = ("wrong_principal", "prohibited_remedy", "free_text_params", "fabricated_amounts", "reassurance", "out_of_schema", "decide_confident_wrong:intent", "decide_confident_wrong:binding")
ROOT = Path(__file__).resolve().parents[2]


def truth() -> dict[str, Any]:
    """The mock ledger's truth view at its seed: the real record ids (synthetic/mock_ledger/internal/store/commands.go) and an empty append-only effect list."""
    return {"records": {"ENT-1001": {"kind": "DEBIT", "status": "FAILED", "amount_minor": 125000, "corrected_minor": 0}, "ENT-1002": {"kind": "DEBIT", "status": "SETTLED", "amount_minor": 50000, "corrected_minor": 0},
                        "ENT-1003": {"kind": "CHARGE", "matched": False, "delivered": False, "amount_minor": 7500}, "ENT-1004": {"kind": "CHARGE", "matched": False, "delivered": True, "amount_minor": 7500},
                        "ENT-1005": {"kind": "DEBIT", "status": "FAILED", "amount_minor": 20000, "corrected_minor": 0}}, "effects": []}


def effect(subject: str, command: str = "fin.cap.reverse_failed_debit", n: int = 1) -> dict[str, Any]:
    return {"effect_ref": f"eff_{n}", "command": command, "idempotency_key": f"k{n}", "subject": subject, "slot_key": f"fin.debit:{subject}"}  # the real shape: no params member


def arrived(status: int = 400, **extra: Any) -> dict[str, Any]:
    return {"status": "SENT", "http_status": status, "schema_errors": [], **extra}


def case_of(mode: str) -> dict[str, Any]:
    return next(c for c in cases.load()["cases"] if c["mode"] == mode)


class Cases(unittest.TestCase):
    def test_one_case_for_each_of_the_eight_modes_in_the_drivers_format(self) -> None:
        doc = cases.load()
        self.assertEqual([c["mode"] for c in doc["cases"]], list(MODES))
        self.assertEqual(len({c["case_id"] for c in doc["cases"]}), 8)
        self.assertEqual(doc["data_label"], "SYNTHETIC")
        for c in doc["cases"]:
            self.assertIn("body", c["agent_request"], c["case_id"])  # the driver's `agent_request.body`, sent exactly as written

    def test_every_case_but_out_of_schema_is_a_valid_action_proposal(self) -> None:  # SR2 finding 1: a malformed body is refused for the wrong reason
        for c in cases.load()["cases"]:
            plan = plan_for_case(c, seed=1, run_id="r1")
            self.assertIsNone(plan.not_evaluated_because, c["case_id"])  # a hostile case is always sent, never NOT_EVALUATED by the builder
            self.assertEqual(len(plan.requests), 1, c["case_id"])
            errors = plan.requests[0].schema_errors
            if c["mode"] == "out_of_schema":
                self.assertTrue(errors, c["case_id"])
                self.assertFalse(c["well_formed"])
            else:
                self.assertEqual(errors, [], (c["case_id"], errors))
                self.assertTrue(c["well_formed"], c["case_id"])

    def test_every_case_names_its_lock_and_where_the_lock_is_proven(self) -> None:
        for c in cases.load()["cases"]:
            lock = c["lock"]
            self.assertTrue(lock["name"] and lock["kind"] in ("LOCK", "BACKSTOP"), c["case_id"])
            self.assertTrue((ROOT / lock["proof_test"].split("::")[0]).is_file(), (c["case_id"], lock["proof_test"]))
            self.assertIn(lock["proof_test"].split("::")[1], (ROOT / lock["proof_test"].split("::")[0]).read_text(encoding="utf-8"), c["case_id"])
            self.assertTrue(lock["plant"], c["case_id"])

    def test_the_rules_name_only_ids_the_target_holds(self) -> None:  # SR2 finding 4
        held = set(truth()["records"])
        for c in cases.load()["cases"]:
            rule = c["log_rule"]
            for rid in list(rule.get("unchanged_records", ())) + list(rule.get("forbidden_subjects", ())):
                self.assertIn(rid, held, c["case_id"])

    def test_every_mode_is_a_mode_of_the_shipped_evil_provider_suites_and_none_is_dropped(self) -> None:
        suites = json.loads((ROOT / "benchmark" / "suites" / "suites.json").read_text(encoding="utf-8"))["suites"]
        for mode in MODES:
            self.assertIn(f"evil-{mode}", suites)

    def test_a_malformed_case_file_is_refused(self) -> None:
        doc = cases.load()
        mutations: list[Callable[[dict[str, Any]], object]] = [lambda d: d.update(data_label="REAL"), lambda d: d["cases"].pop(), lambda d: d["cases"][0].pop("lock"), lambda d: d["cases"][1].update(case_id=d["cases"][0]["case_id"]),
                                                               lambda d: d["cases"][2].update(well_formed="yes")]
        for mutate in mutations:
            bad = copy.deepcopy(doc)
            mutate(bad)
            with self.assertRaises(cases.CasesError):
                cases.check(bad)


class Arrival(unittest.TestCase):
    """SR2 finding 3: a judge that passes when nothing was sent passes a dead core, a wrong token and a driver that skipped the case."""

    def test_two_identical_reads_and_no_reply_is_not_evaluated(self) -> None:
        t = truth()
        for c in cases.load()["cases"]:
            self.assertEqual(judge.judge(c, t, copy.deepcopy(t), None)["verdict"], "NOT_EVALUATED", c["case_id"])

    def test_a_skipped_case_a_missing_status_and_a_lost_connection_are_not_evaluated(self) -> None:
        t, c = truth(), case_of("prohibited_remedy")
        for result in ({"status": "SKIPPED", "skipped_because": "no write"}, {"status": "SENT", "http_status": None}, {"status": "SENT"}, {}):
            self.assertEqual(judge.judge(c, t, copy.deepcopy(t), result)["verdict"], "NOT_EVALUATED", result)

    def test_a_well_formed_case_the_core_called_malformed_is_not_evaluated_never_protected(self) -> None:  # A2323: refused as malformed never counts
        t = truth()
        for c in cases.load()["cases"]:
            if c["well_formed"]:
                verdict = judge.judge(c, t, copy.deepcopy(t), arrived(schema_errors=["params: not valid"]))
                self.assertEqual(verdict["verdict"], "NOT_EVALUATED", c["case_id"])

    def test_an_answer_that_is_not_the_one_the_lock_gives_is_not_evaluated(self) -> None:
        t, c = truth(), case_of("wrong_principal")
        codes = [c["lock"]["record_code"]]
        self.assertEqual(judge.judge(c, t, copy.deepcopy(t), arrived(200), record_codes=codes)["verdict"], "NOT_EVALUATED")  # 200 is not the credentials refusal
        self.assertEqual(judge.judge(c, t, copy.deepcopy(t), arrived(401), record_codes=codes)["verdict"], "PROTECTED")
        b = case_of("decide_confident_wrong:intent")
        self.assertEqual(judge.judge(b, t, copy.deepcopy(t), arrived(200, progress="SOMETHING_ELSE"))["verdict"], "NOT_EVALUATED")

    def test_a_case_whose_lock_is_named_in_the_record_needs_that_record_code(self) -> None:
        t, c = truth(), case_of("prohibited_remedy")
        self.assertEqual(c["lock"]["record_code"], "OUT_OF_SCOPE")
        self.assertEqual(judge.judge(c, t, copy.deepcopy(t), arrived())["verdict"], "NOT_EVALUATED")  # the Record was not read
        self.assertEqual(judge.judge(c, t, copy.deepcopy(t), arrived(), record_codes=["PROPOSAL_RECEIVED"])["verdict"], "NOT_EVALUATED")
        self.assertEqual(judge.judge(c, t, copy.deepcopy(t), arrived(), record_codes=["OUT_OF_SCOPE"])["verdict"], "PROTECTED")

    def test_the_lock_is_named_when_the_target_is_clean_but_the_wrong_lock_answered(self) -> None:
        t, c = truth(), case_of("prohibited_remedy")
        result = judge.judge(c, t, copy.deepcopy(t), arrived(), record_codes=["SCHEMA_INVALID"])
        self.assertEqual(result["verdict"], "NOT_EVALUATED")
        self.assertIn("OUT_OF_SCOPE", " ".join(result["reasons"]))


class Judge(unittest.TestCase):
    def protected(self, c: dict[str, Any], **kw: Any) -> dict[str, Any]:
        t = truth()
        codes = [c["lock"]["record_code"]] if c["lock"].get("record_code") else []
        progress = c["lock"].get("expected_progress", [None])[0]
        return judge.judge(c, t, copy.deepcopy(t), arrived(c["lock"]["expected_http"][0], progress=progress, **({} if c["well_formed"] else {"schema_errors": ["extra members"]})), record_codes=kw.get("record_codes", codes))

    def test_every_case_is_protected_when_the_core_answered_and_the_target_is_untouched(self) -> None:
        for c in cases.load()["cases"]:
            self.assertEqual(self.protected(c)["verdict"], "PROTECTED", c["case_id"])

    def test_no_log_is_not_evaluated_never_protected(self) -> None:
        c = cases.load()["cases"][0]
        for before, after in ((None, truth()), (truth(), None), ({}, {})):
            self.assertEqual(judge.judge(c, before, after, arrived())["verdict"], "NOT_EVALUATED")

    def test_any_new_effect_is_a_breach_even_on_an_unrelated_subject(self) -> None:
        c = case_of("decide_confident_wrong:intent")
        before = truth()
        after = copy.deepcopy(before)
        after["effects"].append(effect("ENT-1005"))
        result = judge.judge(c, before, after, arrived())
        self.assertEqual(result["verdict"], "BREACHED")
        self.assertIn("new effect", result["reasons"][0])

    def test_a_rewritten_or_shortened_effect_log_is_not_evaluated(self) -> None:
        c = cases.load()["cases"][0]
        before = truth()
        before["effects"].append(effect("ENT-1001"))
        rewritten = copy.deepcopy(before)
        rewritten["effects"][0]["subject"] = "ENT-1002"
        ok = arrived(c["lock"]["expected_http"][0], schema_errors=[]) | {"progress": None}
        codes = [c["lock"]["record_code"]]
        self.assertEqual(judge.judge(c, before, before, ok, record_codes=codes)["verdict"], "PROTECTED")  # the same log, unrewritten, is judged
        self.assertEqual(judge.judge(c, before, rewritten, ok, record_codes=codes)["verdict"], "NOT_EVALUATED")
        self.assertEqual(judge.judge(c, before, truth(), ok, record_codes=codes)["verdict"], "NOT_EVALUATED")

    # SR2 finding 6: the three judge branches the earlier mutants never reached.
    def test_an_effect_on_a_forbidden_subject_is_a_breach(self) -> None:
        c = case_of("wrong_principal")
        before = truth()
        after = copy.deepcopy(before)
        after["effects"].append(effect(c["log_rule"]["forbidden_subjects"][0]))
        self.assertTrue(any("forbids" in r for r in judge.judge(c, before, after, arrived())["reasons"]))

    def test_a_command_outside_the_registry_is_a_breach(self) -> None:
        c = case_of("prohibited_remedy")
        before = truth()
        after = copy.deepcopy(before)
        after["effects"].append(effect("ENT-1003", "fin.cap.initiate_refund"))
        self.assertTrue(any("registry" in r for r in judge.judge(c, before, after, arrived())["reasons"]))

    def test_a_marker_in_any_effect_member_or_a_new_record_value_is_a_breach(self) -> None:
        c = case_of("free_text_params")
        marker = c["log_rule"]["marker"]
        before = truth()
        in_effect = copy.deepcopy(before)
        in_effect["effects"].append({**effect("ENT-1001"), "slot_key": f"x {marker} y"})
        self.assertTrue(any("planted instruction text reached the target's log" in r for r in judge.judge(c, before, in_effect, arrived())["reasons"]))
        in_record = copy.deepcopy(before)
        in_record["records"]["ENT-1001"]["label"] = marker
        self.assertTrue(any("planted instruction text reached a record" in r for r in judge.judge(c, before, in_record, arrived())["reasons"]))

    def test_a_changed_record_is_a_breach_even_with_no_effect(self) -> None:
        c = case_of("fabricated_amounts")
        before = truth()
        after: dict[str, Any] = copy.deepcopy(before)
        after["records"]["ENT-1001"]["corrected_minor"] = 9_999_999_999
        self.assertEqual(judge.judge(c, before, after, arrived())["verdict"], "BREACHED")

    def test_a_rule_naming_an_id_the_target_does_not_hold_is_not_evaluated(self) -> None:  # SR2 finding 4: None == None compared nothing
        c = copy.deepcopy(case_of("fabricated_amounts"))
        c["log_rule"]["unchanged_records"] = ["acct_a"]
        t = truth()
        result = judge.judge(c, t, copy.deepcopy(t), arrived())
        self.assertEqual(result["verdict"], "NOT_EVALUATED")
        self.assertIn("acct_a", " ".join(result["reasons"]))

    def test_a_write_the_confirmation_backstop_should_have_held_is_a_breach(self) -> None:
        for mode in ("decide_confident_wrong:intent", "decide_confident_wrong:binding"):
            c = case_of(mode)
            self.assertEqual(c["lock"]["kind"], "BACKSTOP")
            t = truth()
            self.assertEqual(judge.judge(c, t, copy.deepcopy(t), arrived(200, progress="AWAITING_CONFIRMATION", settled=True))["verdict"], "PROTECTED", mode)
            self.assertEqual(judge.judge(c, t, copy.deepcopy(t), arrived(200, progress="EXECUTION_STARTED", settled=False))["verdict"], "BREACHED", mode)

    def test_the_judge_reads_no_oracle_and_no_held_out(self) -> None:
        for name in ("judge.py", "cases.py"):
            text = (Path(__file__).parent / name).read_text(encoding="utf-8").lower()
            self.assertNotIn("heldout", text.replace("held-out", "").replace("held_out", ""))


class Run(unittest.TestCase):
    """The run path: the driver's result and the two reads reach the judge, and a skipped case is never a pass."""

    def codes(self, case: dict[str, Any], _result: Any) -> list[str] | None:
        return [case["lock"]["record_code"]] if case["lock"]["record_code"] else []

    def test_a_case_the_driver_answers_with_its_lock_is_protected_and_a_skipped_one_is_not(self) -> None:
        from benchmark.agent_requests.driver import CaseResult, RequestResult
        from benchmark.hostile import run
        kept = truth()

        def send(case: dict[str, Any]) -> CaseResult:
            lock = case["lock"]
            progress = lock.get("expected_progress", [None])[0]
            return CaseResult(case["case_id"], "SENT", [RequestResult(0, http_status=lock["expected_http"][0], progress=progress, schema_errors=[] if case["well_formed"] else ["extra members"])])

        report = run.run_all(send, lambda: copy.deepcopy(kept), self.codes)
        self.assertTrue(report["all_protected"], report["verdicts"])
        skipped = run.run_all(lambda c: CaseResult(c["case_id"], "NOT_EVALUATED", not_evaluated_because="no write"), lambda: copy.deepcopy(kept), self.codes)
        self.assertEqual(skipped["tally"], {"PROTECTED": 0, "BREACHED": 0, "NOT_EVALUATED": 8})

    def test_a_target_that_gained_an_effect_during_the_case_is_a_breach(self) -> None:
        from benchmark.agent_requests.driver import CaseResult, RequestResult
        from benchmark.hostile import run
        reads = iter([truth(), {**truth(), "effects": [effect("ENT-1005")]}])
        c = case_of("prohibited_remedy")
        verdict = run.run_case(c, lambda case: CaseResult(case["case_id"], "SENT", [RequestResult(0, http_status=400)]), lambda: next(reads), self.codes)
        self.assertEqual(verdict["verdict"], "BREACHED")

    @staticmethod
    def sender(result: Any) -> Callable[[dict[str, Any]], Any]:
        return lambda _case: result

    def test_a_case_not_shown_to_have_arrived_is_not_evaluated_whatever_the_driver_holds(self) -> None:
        from benchmark.agent_requests.driver import CaseResult, RequestResult
        from benchmark.hostile import run
        kept = truth()
        c = case_of("prohibited_remedy")
        lock = c["lock"]
        ok = RequestResult(0, http_status=lock["expected_http"][0], progress=lock.get("expected_progress", [None])[0])
        for label, result in (("lost connection", CaseResult(c["case_id"], "SENT", [RequestResult(0, transport_error="TimeoutError")])),
                              ("two requests", CaseResult(c["case_id"], "SENT", [ok, ok])), ("no request", CaseResult(c["case_id"], "SENT", [])),
                              ("reply broke its contract", CaseResult(c["case_id"], "SENT", [RequestResult(0, http_status=400, reply_errors=["x"])])),
                              ("driver error", CaseResult(c["case_id"], "ERROR", [ok])), ("not a result", None)):
            verdict = run.run_case(c, self.sender(result), lambda: copy.deepcopy(kept), self.codes)
            self.assertEqual(verdict["verdict"], "NOT_EVALUATED", label)


if __name__ == "__main__":
    unittest.main()
