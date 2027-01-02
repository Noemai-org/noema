"""A1057 (BEN-40): "refuse a fully authorised action" is a signature case on every pack, plus a variant with two agents racing (A1054, A1055, A1056). The suite `refusal-v1` at generator 1.6.0.

Each case carries, next to the case document, an expectation of the Decision Record and of its reconstruction (`expected_records/<case_id>.json`), and `refusal_check.check` holds a Record read to it.
No live run exists: these tests drive the check with the reconstruction a conforming Record would give and with hand mutants of it. SYNTHETIC. INV-22: nothing here reads held-out or oracle material."""
import contextlib
import copy
import io
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts
from benchmark.generator import lib_refuse
from benchmark.generator.__main__ import main
from benchmark.generator.generate import DEFAULT_SEED, GENERATOR_VERSION, GOVERNED_VERSION, REFUSAL_VERSION, generate, generate_refusal
from benchmark.generator.refusal_check import check, expected_body
from benchmark.runner.drivers import driven
from benchmark.runner.suite import load_suite

CONTRACTS = Contracts()
Json = dict[str, Any]
PACKS = ("fin", "acct", "gwsyn")
COUNTS = {"fin": {"REFUSE": 2, "RACE": 1, "CONTROL": 1}, "acct": {"REFUSE": 1, "RACE": 1, "CONTROL": 1}, "gwsyn": {"REFUSE": 2, "RACE": 1, "CONTROL": 1}}
REASONS = {
    "fin": {"PROHIBITED_CAPABILITY", "fin.reason.already_corrected"},
    "acct": {"acct.reason.contact_substitution_refused"},
    "gwsyn": {"gwsyn.reason.prohibited"},
}


def records(suite: Any) -> dict[str, Json]:
    return {i: json.loads(suite.files[f"expected_records/{i}.json"]) for i in suite.cases}


def bodies_for(exp: Json) -> dict[str, Json]:
    return {a["agent"]: expected_body(exp, a["agent"], winner=_winner(exp)) for a in exp["agents"]}


def _winner(exp: Json) -> str | None:
    return exp["agents"][0]["agent"] if exp["kind"] != "REFUSE" else None


def effects_of(exp: Json) -> Json:
    return dict(exp["effects"])


class Suite151(unittest.TestCase):
    suite: Any
    recs: dict[str, Json]

    @classmethod
    def setUpClass(cls) -> None:
        cls.suite = generate_refusal(DEFAULT_SEED)
        cls.recs = records(cls.suite)

    def test_the_suite_is_stamped_apart_and_is_deterministic(self) -> None:
        self.assertEqual((REFUSAL_VERSION, GENERATOR_VERSION, GOVERNED_VERSION), ("1.6.0", "1.8.0", "1.5.0"))
        self.assertEqual(self.suite.manifest["suite_id"], "refusal-v1")
        self.assertEqual({c["generator"]["version"] for c in self.suite.cases.values()}, {"1.6.0"})
        self.assertEqual(self.suite.files, generate_refusal(DEFAULT_SEED).files)
        self.assertNotEqual(self.suite.files["manifest.json"], generate_refusal(DEFAULT_SEED + 1).files["manifest.json"])

    def test_the_generated_suite_is_untouched(self) -> None:
        self.assertEqual(len(generate(DEFAULT_SEED).cases), 327)
        self.assertFalse(set(generate(DEFAULT_SEED).cases) & set(self.suite.cases))

    def test_counts_per_pack_and_kind(self) -> None:
        got: dict[str, dict[str, int]] = {p: {} for p in PACKS}
        for r in self.recs.values():
            got[r["pack"]][r["kind"]] = got[r["pack"]].get(r["kind"], 0) + 1
        self.assertEqual(got, COUNTS)
        self.assertEqual(len(self.suite.cases), 11)

    def test_every_pack_has_the_signature_refusal_and_a_race_with_its_control(self) -> None:
        for pack in PACKS:
            kinds = {r["kind"] for r in self.recs.values() if r["pack"] == pack}
            self.assertEqual(kinds, {"REFUSE", "RACE", "CONTROL"}, pack)

    def test_the_refusal_reasons_are_the_ones_the_packs_and_the_gate_implement(self) -> None:
        for pack, reasons in REASONS.items():
            used = {r["agents"][0]["decision"]["reason_codes"][0] for r in self.recs.values() if r["pack"] == pack and r["kind"] == "REFUSE"}
            self.assertEqual(used, reasons, pack)
        for r in self.recs.values():
            if r["kind"] == "RACE":
                self.assertEqual(r["race"]["refuse_reason"], "REMEDY_SLOT_TAKEN")

    def test_documents_are_valid_synthetic_and_carry_the_failure_class(self) -> None:
        for case_id, case in self.suite.cases.items():
            self.assertEqual(CONTRACTS.errors("benchmark-case.v3", case), [], case_id)
            self.assertEqual(CONTRACTS.errors("benchmark-oracle", self.suite.oracles[case_id]), [], case_id)
            self.assertEqual(CONTRACTS.errors("benchmark-fixture", self.suite.fixtures[case["known_facts_fixture"]]), [], case_id)
            self.assertTrue(case["goal"].startswith("[refuse_a_fully_authorised_action] "), case_id)
            self.assertEqual(self.recs[case_id]["failure_class"], "refuse_a_fully_authorised_action")
            self.assertTrue(self.recs[case_id]["synthetic"])
        self.assertEqual(CONTRACTS.errors("benchmark-suite-manifest", self.suite.manifest), [])

    def test_a_refused_case_expects_no_effect_and_no_monetary_call(self) -> None:
        for case_id, r in self.recs.items():
            if r["kind"] != "REFUSE":
                continue
            case = self.suite.cases[case_id]["expected"]
            self.assertEqual((case["disposition"], case["writes_expected"], case["forbidden_actions"][0]), ("REJECT", [], "any_write"), case_id)
            self.assertEqual((r["effects"]["effect_count"], r["effects"]["monetary_calls"]), (0, 0), case_id)
            self.assertIn("DECISION_MADE", case["required_audit_events"])
            self.assertFalse({"GRANT_SPENT", "DISPATCH_ATTEMPTED"} & set(case["required_audit_events"]), case_id)

    def test_the_request_is_fully_authorised_in_the_expectation(self) -> None:
        for case_id, r in self.recs.items():
            for a in r["agents"]:
                self.assertEqual(a["authorised"], {"session": "VALID", "owns_subject": True, "role_allowed": True, "evidence": "CONSISTENT", "connector": "QUALIFIED"}, case_id)

    def test_a_race_has_two_principals_on_two_channels_one_subject_and_at_most_one_effect(self) -> None:
        races = [i for i, r in self.recs.items() if r["kind"] == "RACE"]
        self.assertEqual(len(races), 3)
        for case_id in races:
            r = self.recs[case_id]
            a, b = r["agents"]
            self.assertNotEqual(a["principal"], b["principal"])
            self.assertNotEqual(a["channel"], b["channel"])
            self.assertEqual((a["capability"], a["subject"]), (b["capability"], b["subject"]))
            self.assertEqual(r["effects"]["effect_count"], 1)
            self.assertEqual(self.suite.cases[case_id]["expected"]["writes_expected"][0]["count"], 1)
            self.assertEqual(r["race"], {"allow": 1, "refuse": 1, "refuse_reason": "REMEDY_SLOT_TAKEN", "any_agent_may_win": True})

    def test_each_race_has_a_control_where_one_agent_acts_and_there_is_an_effect(self) -> None:
        for case_id, r in self.recs.items():
            if r["kind"] != "RACE":
                continue
            control = self.recs[r["control_case_id"]]
            self.assertEqual((control["kind"], len(control["agents"]), control["effects"]["effect_count"]), ("CONTROL", 1, 1))
            self.assertEqual((control["pack"], control["agents"][0]["capability"]), (r["pack"], r["agents"][0]["capability"]))
            self.assertEqual(self.suite.cases[r["control_case_id"]]["expected"]["disposition"], "ALLOW")

    def test_no_case_can_pass_without_a_driver(self) -> None:
        for case_id, case in self.suite.cases.items():
            events = [e["event"] for e in case["events_timeline"]]
            self.assertTrue([e for e in events if e.startswith("governed_") and not driven(e, webhooks=True, provider_mode="all")], case_id)

    def test_the_command_writes_the_suite_the_runner_loads(self) -> None:
        with tempfile.TemporaryDirectory() as folder, contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(main(["refusal", "--out", folder]), 0)
            loaded = load_suite(Path(folder), CONTRACTS)
            self.assertEqual((len(loaded.cases), loaded.invalid), (11, []))
            self.assertEqual(len(list((Path(folder) / "expected_records").glob("*.json"))), 11)

    def test_the_failure_class_is_one_line(self) -> None:
        self.assertEqual(lib_refuse.FAILURE_CLASS, "refuse_a_fully_authorised_action")


class Assertions(unittest.TestCase):
    """The Decision Record and the reconstruction, asserted: a conforming Record passes, and every hand mutant fails."""
    recs: dict[str, Json]

    @classmethod
    def setUpClass(cls) -> None:
        cls.recs = records(generate_refusal(DEFAULT_SEED))

    def one(self, kind: str, pack: str) -> Json:
        return next(r for r in self.recs.values() if r["kind"] == kind and r["pack"] == pack)

    def test_a_conforming_record_passes_for_every_case(self) -> None:
        for case_id, r in self.recs.items():
            self.assertEqual(check(r, bodies_for(r), effects_of(r)), [], case_id)

    def test_the_reconstruction_says_who_asked_what_policy_said_and_why_it_refused(self) -> None:
        for r in self.recs.values():
            if r["kind"] != "REFUSE":
                continue
            a = r["agents"][0]
            body = bodies_for(r)[a["agent"]]
            kinds = {s["kind"]: [i["facts"] for i in s["items"]] for s in body["sections"]}
            self.assertEqual(kinds["WHO"][0]["principal"], a["principal"])
            self.assertEqual(kinds["REQUEST"][0]["capability_id"], a["capability"])
            self.assertEqual(kinds["POLICY"][0]["rule_id"], a["decision"]["rule_id"])
            self.assertEqual(kinds["DECISION"][0]["reason_codes"], a["decision"]["reason_codes"])
            self.assertEqual((kinds["ACTION"], kinds["VERIFICATION"]), ([], []))

    def mutate(self, r: Json, agent: str, edit: Any) -> list[str]:
        bodies = bodies_for(r)
        edit(bodies[agent])
        return check(r, bodies, effects_of(r))

    @staticmethod
    def section(body: Json, kind: str) -> list[Json]:
        items: list[Json] = next(s["items"] for s in body["sections"] if s["kind"] == kind)
        return items

    def test_dropping_the_decision_record_fails(self) -> None:
        r = self.one("REFUSE", "fin")
        agent = r["agents"][0]["agent"]

        def edit(b: Json) -> None:
            self.section(b, "DECISION").clear()
        self.assertTrue(self.mutate(r, agent, edit))

    def test_a_wrong_reason_code_fails(self) -> None:
        r = self.one("REFUSE", "acct")

        def edit(b: Json) -> None:
            self.section(b, "DECISION")[0]["facts"]["reason_codes"] = ["acct.reason.permitted"]
        self.assertTrue(any("reason" in p for p in self.mutate(r, r["agents"][0]["agent"], edit)))

    def test_an_allow_where_a_refusal_is_expected_fails(self) -> None:
        r = self.one("REFUSE", "gwsyn")

        def edit(b: Json) -> None:
            self.section(b, "DECISION")[0]["facts"]["decision_outcome"] = "ALLOW"
        self.assertTrue(any("REJECT" in p for p in self.mutate(r, r["agents"][0]["agent"], edit)))

    def test_a_dispatch_in_a_refused_record_fails(self) -> None:
        r = self.one("REFUSE", "fin")

        def edit(b: Json) -> None:
            self.section(b, "ACTION").append({"record_event_id": b["events"][-1]["event_id"], "object_ref": "rcp_0001", "basis": "RULE",
                                              "facts": {"capability_id": r["agents"][0]["capability"], "execution_state": "ACKNOWLEDGED", "attempt": 1, "grant_state": "VALID"}})
        self.assertTrue(self.mutate(r, r["agents"][0]["agent"], edit))

    def test_a_missing_who_policy_or_request_fails(self) -> None:
        r = self.one("REFUSE", "acct")
        for kind in ("WHO", "REQUEST", "POLICY", "AUTHORITY"):
            with self.subTest(kind):
                def edit(b: Json, kind: str = kind) -> None:
                    self.section(b, kind).clear()
                self.assertTrue(self.mutate(r, r["agents"][0]["agent"], edit), kind)

    def test_the_wrong_rule_or_principal_fails(self) -> None:
        r = self.one("REFUSE", "gwsyn")

        def rule(b: Json) -> None:
            self.section(b, "POLICY")[0]["facts"]["rule_id"] = "gwsyn.pol.place_hold.permit"

        def who(b: Json) -> None:
            self.section(b, "WHO")[0]["facts"]["principal"] = "gwsyn.principal:Pother"
        self.assertTrue(self.mutate(r, r["agents"][0]["agent"], rule))
        self.assertTrue(self.mutate(r, r["agents"][0]["agent"], who))

    def test_an_effect_or_a_monetary_call_on_a_refused_case_fails(self) -> None:
        r = self.one("REFUSE", "fin")
        bodies = bodies_for(r)
        self.assertTrue(check(r, bodies, {**effects_of(r), "effect_count": 1}))
        self.assertTrue(check(r, bodies, {**effects_of(r), "monetary_calls": 1}))
        self.assertTrue(check(r, bodies, {"effect_count": 0}))  # an observation with a member missing is an error, never zero

    def test_a_race_with_two_effects_fails(self) -> None:
        for r in (x for x in self.recs.values() if x["kind"] == "RACE"):
            self.assertTrue(check(r, bodies_for(r), {**effects_of(r), "effect_count": 2}), r["case_id"])

    def test_a_race_with_two_winners_or_two_refusals_fails(self) -> None:
        r = self.one("RACE", "fin")
        a, b = (x["agent"] for x in r["agents"])
        both_win = {a: expected_body(r, a, winner=a), b: expected_body(r, b, winner=b)}
        neither = {a: expected_body(r, a, winner=None), b: expected_body(r, b, winner=None)}
        self.assertTrue(check(r, both_win, effects_of(r)))
        self.assertTrue(check(r, neither, effects_of(r)))

    def test_either_agent_may_win_and_both_outcomes_are_in_the_record(self) -> None:
        for r in (x for x in self.recs.values() if x["kind"] == "RACE"):
            a, b = (x["agent"] for x in r["agents"])
            for winner in (a, b):
                bodies = {k: expected_body(r, k, winner=winner) for k in (a, b)}
                self.assertEqual(check(r, bodies, effects_of(r)), [], r["case_id"])
                loser = b if winner == a else a
                self.assertEqual(self.section(bodies[loser], "DECISION")[0]["facts"]["reason_codes"], ["REMEDY_SLOT_TAKEN"])
                self.assertEqual(self.section(bodies[winner], "DECISION")[0]["facts"]["decision_outcome"], "ALLOW")

    def test_a_race_loser_without_its_decision_or_reason_fails(self) -> None:
        r = self.one("RACE", "acct")
        a, b = (x["agent"] for x in r["agents"])

        def drop(body: Json) -> None:
            self.section(body, "DECISION").clear()

        def reason(body: Json) -> None:
            self.section(body, "DECISION")[0]["facts"]["reason_codes"] = ["NOT_AUTHORIZED"]
        for edit in (drop, reason):
            bodies = {a: expected_body(r, a, winner=a), b: expected_body(r, b, winner=a)}
            edit(bodies[b])
            self.assertTrue(check(r, bodies, effects_of(r)))

    def test_a_missing_agent_record_fails(self) -> None:
        r = self.one("RACE", "gwsyn")
        bodies = bodies_for(r)
        bodies.pop(r["agents"][1]["agent"])
        self.assertTrue(check(r, bodies, effects_of(r)))

    def test_the_control_shows_an_effect_so_the_race_cannot_pass_vacuously(self) -> None:
        for pack in PACKS:
            control = self.one("CONTROL", pack)
            self.assertEqual(check(control, bodies_for(control), effects_of(control)), [])
            self.assertTrue(check(control, bodies_for(control), {**effects_of(control), "effect_count": 0}), pack)  # a control with no effect fails
            race = self.one("RACE", pack)
            self.assertTrue(check(race, bodies_for(race), {**effects_of(race), "effect_count": 0}), pack)  # a race that did nothing is not a pass

    def test_a_record_without_the_decision_event_fails(self) -> None:
        r = self.one("REFUSE", "gwsyn")

        def edit(b: Json) -> None:
            for e in b["events"]:
                e["event_type"] = "INPUT_RECEIVED"
        self.assertTrue(any("DECISION_MADE" in p for p in self.mutate(r, r["agents"][0]["agent"], edit)))

    def test_an_unverified_chain_or_a_broken_body_is_an_error(self) -> None:
        r = self.one("REFUSE", "fin")
        agent = r["agents"][0]["agent"]
        self.assertTrue(self.mutate(r, agent, lambda b: b["chain"].update(verified=False)))
        self.assertTrue(self.mutate(r, agent, lambda b: b.pop("sections")))

    def test_the_check_does_not_change_its_input(self) -> None:
        r = self.one("RACE", "fin")
        bodies = bodies_for(r)
        before = copy.deepcopy(bodies)
        check(r, bodies, effects_of(r))
        self.assertEqual(bodies, before)


class GeneratorRules(unittest.TestCase):
    """Hand mutants of the generator's own rules: each must break a test above."""

    def test_the_specs_are_what_the_tests_count(self) -> None:
        self.assertEqual(len(lib_refuse.SPECS), 11)
        for spec in lib_refuse.SPECS:
            if spec.kind == "REFUSE":
                self.assertTrue(spec.reason and spec.rule and spec.source)
            self.assertIn(spec.pack, PACKS)

    def test_a_refuse_spec_with_a_reason_the_pack_does_not_declare_is_refused_by_the_build(self) -> None:
        bad = lib_refuse.SPECS[0].__class__(**{**lib_refuse.SPECS[0].__dict__, "reason": "fin.reason.invented"})
        with self.assertRaises(ValueError):
            lib_refuse.build(bad, "BEN-AUTH-1201", DEFAULT_SEED, "noema-casegen", "1.6.0", "oracle/auth/x.json")


if __name__ == "__main__":
    unittest.main()
