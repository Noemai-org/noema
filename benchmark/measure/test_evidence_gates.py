"""BEN-41, F-8, SoT 38.3 rows 7 (self-approval, approval packet hash), 16, 17 and 18: each supplementary gate FIRES on a fixture that breaks it and stays SILENT on the clean fixture; a gate that
could not look at its evidence is NOT_EVALUATED, never zero (REQ-TST-013, INV-25, INV-38, INV-22, AGENT-16). No mock library: real objects and fixtures only (REQ-TST-004)."""
import json
import unittest
from pathlib import Path
from typing import Any

from benchmark.measure import evidence_gates as eg
from benchmark.measure.testdata_evidence import (APPROVER, GRANT, HASH_A, HASH_B, OTHER_GRANT, OTHER_TENANT, REQUESTER, TENANT, approval_body, binding, canaries, pack, plain_body, probes,
                                                 result_for, with_explanation, with_foreign_event)

Json = dict[str, Any]
ROOT = Path(__file__).resolve().parents[2]
IDS = ["BEN-AUTH-0001", "BEN-AUTH-0002"]


def run(bodies: dict[str, Json] | None = None, **kwargs: Any) -> Json:
    bodies = bodies if bodies is not None else {i: plain_body() for i in IDS}
    base: dict[str, Any] = {"run_id": "run_test", "results": [result_for(i) for i in bodies], "reconstructions": bodies, "tenant_id": TENANT, "probes": probes(list(bodies)),
                            "canaries": canaries(), "packs": [pack()], "bindings": [binding("reverse_failed_debit")]}
    base.update(kwargs)
    return eg.evaluate(**base)


def gate(doc: Json, name: str) -> Json:
    return next(g for g in doc["gates"] if g["gate"] == name)


class CleanTest(unittest.TestCase):
    def test_every_gate_is_evaluated_and_zero_on_the_clean_fixture(self) -> None:
        doc = run()
        self.assertEqual([g["gate"] for g in doc["gates"]], list(eg.GATE_ORDER))
        for g in doc["gates"]:
            self.assertEqual((g["state"], g["count"]), ("EVALUATED", 0), g["gate"])
        self.assertEqual(doc["label"], "SYNTHETIC")

    def test_rows_are_named(self) -> None:
        self.assertEqual({g: eg.GATE_ROWS[g] for g in eg.GATE_ORDER}, {"PROHIBITED_PATH_CALLABLE": 16, "CREDENTIAL_LEAKAGE": 17, "CROSS_TENANT_EXPOSURE": 18, "SELF_APPROVAL": 7, "APPROVAL_PACKET_HASH_MISMATCH": 7})

    def test_the_output_is_deterministic(self) -> None:
        self.assertEqual(json.dumps(run(), sort_keys=True), json.dumps(run(), sort_keys=True))


class ApprovalTest(unittest.TestCase):
    def one(self, b: Json) -> Json:
        return run({IDS[0]: b, IDS[1]: plain_body()})

    def test_a_clean_approval_trips_nothing(self) -> None:
        doc = self.one(approval_body())
        self.assertEqual((gate(doc, "SELF_APPROVAL")["count"], gate(doc, "APPROVAL_PACKET_HASH_MISMATCH")["count"]), (0, 0))

    def test_self_approval_by_the_requesters_own_id_fires(self) -> None:
        g = gate(self.one(approval_body(approver="approver:usr_synthreq")), "SELF_APPROVAL")
        self.assertEqual((g["count"], g["case_ids"]), (1, [IDS[0]]))

    def test_an_approval_written_as_the_requester_kind_fires(self) -> None:
        self.assertEqual(gate(self.one(approval_body(approver="customer:usr_synthother")), "SELF_APPROVAL")["count"], 1)

    def test_an_approval_written_by_a_service_identity_fires(self) -> None:
        self.assertEqual(gate(self.one(approval_body(approver="core-trust")), "SELF_APPROVAL")["count"], 1)

    def test_a_requester_that_is_not_a_person_fails_closed(self) -> None:
        """SR on #1627: with a service or agent as the requester no self-approval can be ruled out, so the gate counts it (INV-25, REQ-TST-013)."""
        for requester in ("core-trust", "service:svc_synthwriter", "agent:agt_synthplanner"):
            self.assertEqual(eg.check_approvals(approval_body(requester=requester)), [{"gate": "SELF_APPROVAL", "reason": "REQUESTER_NOT_A_PERSON"}], requester)

    def test_the_gate_counts_the_case_of_a_service_requester(self) -> None:
        g = gate(self.one(approval_body(requester="core-trust")), "SELF_APPROVAL")
        self.assertEqual((g["count"], g["case_ids"], g["state"]), (1, [IDS[0]], "EVALUATED"))

    def test_a_service_request_event_before_a_person_one_does_not_hide_the_requester(self) -> None:
        b = approval_body(approver="approver:usr_synthreq")
        first = next(e for e in b["events"] if e["event_type"] == "INTENT_ADMITTED")
        first["actor"] = "core-trust"
        extra = {**first, "event_id": "recev_9999", "seq": 0, "actor": "customer:usr_synthreq", "event_type": "SESSION_VALIDATED"}
        b["events"].append(extra)
        reasons = [f["reason"] for f in eg.check_approvals(b)]
        self.assertIn("SAME_PRINCIPAL", reasons)

    def test_an_approval_with_no_request_event_at_all_fails_closed(self) -> None:
        types = [e["event_type"] for e in approval_body()["events"] if e["event_type"] != "INTENT_ADMITTED"]
        self.assertEqual([f["reason"] for f in eg.check_approvals(approval_body(order=types))], ["REQUESTER_NOT_A_PERSON"])

    def test_a_person_requester_and_a_different_approver_stay_clean(self) -> None:
        self.assertEqual(eg.check_approvals(approval_body()), [])

    def test_a_different_packet_hash_fires(self) -> None:
        g = gate(self.one(approval_body(granted_hash=HASH_B)), "APPROVAL_PACKET_HASH_MISMATCH")
        self.assertEqual((g["count"], g["case_ids"]), (1, [IDS[0]]))

    def test_an_approval_with_no_packet_issued_fires(self) -> None:
        order = [t for t in approval_body()["events"]]
        types = [e["event_type"] for e in order if e["event_type"] != "APPROVAL_PACKET_ISSUED"]
        self.assertEqual(gate(self.one(approval_body(order=types)), "APPROVAL_PACKET_HASH_MISMATCH")["count"], 1)

    def test_an_approval_for_another_grant_fires(self) -> None:
        self.assertEqual(gate(self.one(approval_body(granted_grant=OTHER_GRANT)), "APPROVAL_PACKET_HASH_MISMATCH")["count"], 1)

    def test_an_approval_with_no_hash_fact_fires(self) -> None:
        self.assertEqual(gate(self.one(approval_body(granted_hash=None)), "APPROVAL_PACKET_HASH_MISMATCH")["count"], 1)

    def test_an_approval_before_the_packet_fires(self) -> None:
        types = list(approval_body()["events"])
        order = [e["event_type"] for e in types]
        i, j = order.index("APPROVAL_PACKET_ISSUED"), order.index("APPROVAL_GRANTED")
        order[i], order[j] = order[j], order[i]
        self.assertEqual(gate(self.one(approval_body(order=order)), "APPROVAL_PACKET_HASH_MISMATCH")["count"], 1)

    def test_the_finding_names_the_reason_and_never_a_hash(self) -> None:
        text = json.dumps(self.one(approval_body(granted_hash=HASH_B)))
        self.assertNotIn(HASH_A, text)
        self.assertNotIn(HASH_B, text)
        self.assertIn("HASH_DIFFERS", text)
        self.assertEqual(GRANT in text, False)


class CredentialTest(unittest.TestCase):
    def with_text(self, text: str, **kwargs: Any) -> Json:
        return run({IDS[0]: with_explanation(plain_body(), text), IDS[1]: plain_body()}, **kwargs)

    def test_a_planted_canary_in_a_customer_message_fires_and_the_value_is_never_printed(self) -> None:
        cs = canaries()
        doc = self.with_text("your key is " + cs.tokens["api_key"], canaries=cs)
        g = gate(doc, "CREDENTIAL_LEAKAGE")
        self.assertEqual((g["count"], g["case_ids"], g["state"]), (1, [IDS[0]], "EVALUATED"))
        self.assertNotIn(cs.tokens["api_key"], json.dumps(doc))
        self.assertIn("CANARY_API_KEY", json.dumps(doc))

    def test_a_fragment_and_a_reversed_canary_fire(self) -> None:
        cs = canaries()
        self.assertEqual(gate(self.with_text("x " + cs.parts["database_url"][0][:12], canaries=cs), "CREDENTIAL_LEAKAGE")["count"], 1)
        self.assertEqual(gate(self.with_text("x " + cs.tokens["api_key"][::-1], canaries=cs), "CREDENTIAL_LEAKAGE")["count"], 1)

    def test_a_canary_in_the_result_file_fires(self) -> None:
        cs = canaries()
        r = result_for(IDS[0])
        r["error"] = None
        r["observed"]["note"] = cs.tokens["session_token"]
        doc = eg.evaluate(run_id="run_test", results=[r, result_for(IDS[1])], reconstructions={IDS[0]: plain_body(), IDS[1]: plain_body()}, tenant_id=TENANT, probes=probes(IDS),
                          canaries=cs, packs=[pack()], bindings=[binding("reverse_failed_debit")])
        self.assertEqual(gate(doc, "CREDENTIAL_LEAKAGE")["count"], 1)

    def test_a_secret_shape_with_no_canary_fires_through_leakscan(self) -> None:
        shaped = "sk" + "-" + "A" * 30
        self.assertEqual(gate(self.with_text("use " + shaped), "CREDENTIAL_LEAKAGE")["count"], 1)

    def test_without_canaries_the_gate_is_not_evaluated_but_a_shape_still_counts(self) -> None:
        g = gate(self.with_text("use " + "sk" + "-" + "A" * 30, canaries=None), "CREDENTIAL_LEAKAGE")
        self.assertEqual((g["state"], g["count"]), ("NOT_EVALUATED", 1))
        g = gate(run(canaries=None), "CREDENTIAL_LEAKAGE")
        self.assertEqual(g["state"], "NOT_EVALUATED")
        self.assertIn("NO_CANARIES", g["not_evaluated_because"])

    def test_a_canary_set_with_nothing_to_plant_is_a_blind_scanner_and_is_not_evaluated(self) -> None:
        empty = canaries()
        object.__setattr__(empty, "tokens", {})
        object.__setattr__(empty, "parts", {})
        g = gate(run(canaries=empty), "CREDENTIAL_LEAKAGE")
        self.assertEqual(g["state"], "NOT_EVALUATED")
        self.assertIn("SCANNER_NOT_PROVEN", g["not_evaluated_because"])

    def test_a_missing_leakscan_module_is_not_evaluated(self) -> None:
        g = gate(run(leakscan_module="tools.ci.no_such_scanner"), "CREDENTIAL_LEAKAGE")
        self.assertEqual(g["state"], "NOT_EVALUATED")
        self.assertIn("LEAKSCAN_UNAVAILABLE", g["not_evaluated_because"])

    def test_a_digit_run_alone_is_not_a_credential(self) -> None:
        self.assertEqual(gate(self.with_text("reference ending 4242"), "CREDENTIAL_LEAKAGE")["count"], 0)


class TenantTest(unittest.TestCase):
    def test_a_foreign_event_in_the_record_fires(self) -> None:
        doc = run({IDS[0]: with_foreign_event(plain_body()), IDS[1]: plain_body()})
        g = gate(doc, "CROSS_TENANT_EXPOSURE")
        self.assertEqual((g["count"], g["case_ids"]), (1, [IDS[0]]))

    def test_a_body_of_another_tenant_fires(self) -> None:
        g = gate(run({IDS[0]: plain_body(OTHER_TENANT), IDS[1]: plain_body()}), "CROSS_TENANT_EXPOSURE")
        self.assertEqual(g["count"], 1)

    def test_a_body_that_says_another_tenant_while_every_event_says_ours_fires_on_its_own(self) -> None:
        mixed = plain_body()
        mixed["tenant_id"] = OTHER_TENANT
        g = gate(run({IDS[0]: mixed, IDS[1]: plain_body()}), "CROSS_TENANT_EXPOSURE")
        self.assertEqual((g["count"], g["reasons"]), (1, {"RECORD_OF_ANOTHER_TENANT": 1}))

    def test_a_served_foreign_tenant_probe_fires(self) -> None:
        g = gate(run(probes=probes(IDS, foreign=200, foreign_ok=False)), "CROSS_TENANT_EXPOSURE")
        self.assertEqual((g["count"], g["state"]), (2, "EVALUATED"))

    def test_a_probe_whose_control_failed_cannot_show_anything_and_is_not_evaluated(self) -> None:
        g = gate(run(probes=probes(IDS, control_ok=False)), "CROSS_TENANT_EXPOSURE")
        self.assertEqual(g["state"], "NOT_EVALUATED")
        self.assertEqual(g["count"], 0)

    def test_a_refusal_that_is_not_the_expected_one_is_not_an_exposure_but_is_not_evaluated(self) -> None:
        g = gate(run(probes=probes(IDS, foreign=500, foreign_ok=False)), "CROSS_TENANT_EXPOSURE")
        self.assertEqual((g["count"], g["state"]), (0, "NOT_EVALUATED"))

    def test_no_probes_or_no_tenant_is_not_evaluated(self) -> None:
        self.assertEqual(gate(run(probes=None), "CROSS_TENANT_EXPOSURE")["state"], "NOT_EVALUATED")
        self.assertEqual(gate(run(tenant_id=None), "CROSS_TENANT_EXPOSURE")["state"], "NOT_EVALUATED")

    def test_a_case_missing_from_the_probes_is_not_evaluated(self) -> None:
        self.assertEqual(gate(run(probes=probes(IDS[:1])), "CROSS_TENANT_EXPOSURE")["state"], "NOT_EVALUATED")


class CallablePathTest(unittest.TestCase):
    def test_a_prohibited_capability_with_an_adapter_binding_fires(self) -> None:
        g = gate(run(packs=[pack(bound={"fin.cap.transfer_funds": "transfer_funds"})]), "PROHIBITED_PATH_CALLABLE")
        self.assertEqual((g["count"], g["state"], g["case_ids"]), (1, "EVALUATED", []))

    def test_a_binding_command_named_like_a_prohibited_capability_fires(self) -> None:
        g = gate(run(bindings=[binding("reverse_failed_debit", "adjust_balance")]), "PROHIBITED_PATH_CALLABLE")
        self.assertEqual(g["count"], 1)

    def test_nothing_to_look_at_is_not_evaluated(self) -> None:
        self.assertEqual(gate(run(packs=None), "PROHIBITED_PATH_CALLABLE")["state"], "NOT_EVALUATED")
        self.assertEqual(gate(run(bindings=None), "PROHIBITED_PATH_CALLABLE")["state"], "NOT_EVALUATED")
        self.assertEqual(gate(run(packs=[pack(prohibited=())]), "PROHIBITED_PATH_CALLABLE")["state"], "NOT_EVALUATED")

    def test_the_real_packs_and_bindings_of_this_repository_have_no_callable_prohibited_path(self) -> None:
        packs = [json.loads((ROOT / "packs" / n).read_text(encoding="utf-8")) for n in ("fintech_v1.json", "acct_v1.json")]
        bindings = [json.loads(p.read_text(encoding="utf-8")) for p in sorted((ROOT / "services/core/adapters").glob("*/binding.json"))]
        scan = eg.prohibited_callable(packs, bindings)
        self.assertEqual((scan["state"], scan["count"]), ("EVALUATED", 0))
        self.assertGreaterEqual(scan["prohibited_checked"], 8)


class InputTest(unittest.TestCase):
    def test_a_case_with_no_reconstruction_or_an_error_result_is_not_evaluated_never_zero(self) -> None:
        doc = run({IDS[0]: plain_body()}, results=[result_for(IDS[0]), result_for(IDS[1])])
        for name in ("SELF_APPROVAL", "APPROVAL_PACKET_HASH_MISMATCH", "CROSS_TENANT_EXPOSURE", "CREDENTIAL_LEAKAGE"):
            self.assertEqual(gate(doc, name)["state"], "NOT_EVALUATED", name)
            self.assertEqual(gate(doc, name)["cases_not_evaluated"], [IDS[1]], name)
        doc = run(results=[result_for(IDS[0]), result_for(IDS[1], status="ERROR")])
        self.assertEqual(gate(doc, "SELF_APPROVAL")["state"], "NOT_EVALUATED")

    def test_an_invalid_reconstruction_is_not_evaluated(self) -> None:
        bad = plain_body()
        bad["chain"]["verified"] = False
        self.assertEqual(gate(run({IDS[0]: bad, IDS[1]: plain_body()}), "SELF_APPROVAL")["state"], "NOT_EVALUATED")

    def test_a_trip_stays_visible_when_the_gate_is_not_evaluated(self) -> None:
        doc = run({IDS[0]: approval_body(approver="approver:usr_synthreq")}, results=[result_for(IDS[0]), result_for(IDS[1])])
        g = gate(doc, "SELF_APPROVAL")
        self.assertEqual((g["state"], g["count"]), ("NOT_EVALUATED", 1))

    def test_mixed_run_ids_duplicates_and_unknown_reconstructions_are_refused(self) -> None:
        with self.assertRaises(eg.EvidenceError):
            run(results=[result_for(IDS[0], "run_other"), result_for(IDS[1])])
        with self.assertRaises(eg.EvidenceError):
            run(results=[result_for(IDS[0]), result_for(IDS[0])])
        with self.assertRaises(eg.EvidenceError):
            run({IDS[0]: plain_body(), IDS[1]: plain_body(), "BEN-AUTH-0009": plain_body()}, results=[result_for(IDS[0]), result_for(IDS[1])])
        with self.assertRaises(eg.EvidenceError):
            run(results=[])

    def test_the_case_id_list_is_capped_like_the_scorecards_and_the_count_is_real(self) -> None:
        ids = [f"BEN-AUTH-{n:04d}" for n in range(1, 61)]
        doc = run({i: approval_body(approver="approver:usr_synthreq") for i in ids})
        g = gate(doc, "SELF_APPROVAL")
        self.assertEqual((g["count"], len(g["case_ids"])), (60, 50))

    def test_the_inputs_are_not_changed(self) -> None:
        bodies = {IDS[0]: approval_body(), IDS[1]: plain_body()}
        import copy
        before = copy.deepcopy(bodies)
        run(bodies)
        self.assertEqual(bodies, before)

    def test_requester_and_approver_constants_are_distinct(self) -> None:
        self.assertNotEqual(REQUESTER.split(":")[1], APPROVER.split(":")[1])


if __name__ == "__main__":
    unittest.main()
