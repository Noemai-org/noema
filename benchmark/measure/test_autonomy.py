"""BEN-41, F-8, SoT 38.4 and 39: the autonomy sweep. One operating setting per capability in the mode model's vocabulary (OFF, READ, SHADOW, ASSISTED, GOVERNED), one scorecard per setting, so
`curve` can build the curve. The key and the names are PROPOSED (BO1 approved them as a label on 28 Dec 2026; the status stays until the operator mode-setting route exists, AGENT-02). No limit and no sweep point is invented (AGENT-16). Real documents only (REQ-TST-004)."""
import copy
import json
import unittest
from typing import Any

from benchmark.measure import autonomy as au
from benchmark.measure.curve import build_curve
from benchmark.measure.testdata import clean_run
from benchmark.scoring.registry import Registry

Json = dict[str, Any]
REGISTRY = Registry(allowed_writes=frozenset({"fin.cap.reverse_failed_debit", "fin.cap.create_escalation_case"}), prohibited=frozenset({"fin.cap.transfer_funds"}))
CAPS = ["fin.cap.create_escalation_case", "fin.cap.reverse_failed_debit"]


def plan(**changes: Any) -> Json:
    base = au.ladder(CAPS, run_prefix="run", source="FIXTURE")
    base.update(changes)
    return base


class VocabularyTest(unittest.TestCase):
    def test_the_five_modes_are_in_the_order_of_authority_and_the_key_is_marked_proposed(self) -> None:
        self.assertEqual(au.MODES, ("OFF", "READ", "SHADOW", "ASSISTED", "GOVERNED"))
        self.assertEqual(au.CONFIG_KEY, "autonomy_settings")
        self.assertEqual(au.STATUS, "PROPOSED")

    def test_a_setting_uses_exact_mode_words_only(self) -> None:
        for bad in ("off", "Governed", "AUTONOMOUS", "", None, 3, True, ["GOVERNED"]):
            with self.assertRaises(au.AutonomyError, msg=repr(bad)):
                au.validate_setting({"default": bad, "capabilities": {}})
        with self.assertRaises(au.AutonomyError):
            au.validate_setting({"default": "OFF", "capabilities": {"fin.cap.reverse_failed_debit": "AUTO"}})

    def test_an_unlisted_capability_is_off_and_an_absent_default_is_off(self) -> None:
        self.assertEqual(au.validate_setting({"capabilities": {}})["default"], "OFF")

    def test_unknown_members_and_bad_capability_ids_are_refused(self) -> None:
        bad_settings: list[Any] = [{"capabilities": {}, "threshold": 5}, {"capabilities": {"Not An Id": "OFF"}}, {"capabilities": []}, {"capabilities": {"fin": "OFF"}}, []]
        for bad in bad_settings:
            with self.assertRaises(au.AutonomyError, msg=repr(bad)):
                au.validate_setting(bad)

    def test_with_a_registry_an_unknown_or_prohibited_capability_cannot_be_set_above_off(self) -> None:
        with self.assertRaises(au.AutonomyError):
            au.validate_setting({"capabilities": {"fin.cap.transfer_funds": "READ"}}, registry=REGISTRY)
        with self.assertRaises(au.AutonomyError):
            au.validate_setting({"capabilities": {"fin.cap.invented": "OFF"}}, registry=REGISTRY)
        self.assertEqual(au.validate_setting({"capabilities": {"fin.cap.reverse_failed_debit": "GOVERNED"}}, registry=REGISTRY)["capabilities"], {"fin.cap.reverse_failed_debit": "GOVERNED"})


class PlanTest(unittest.TestCase):
    def test_the_ladder_has_one_uniform_point_per_mode_and_no_number(self) -> None:
        p = au.ladder(CAPS, run_prefix="run", source="FIXTURE")
        self.assertEqual([x["point_id"] for x in p["points"]], ["uniform_off", "uniform_read", "uniform_shadow", "uniform_assisted", "uniform_governed"])
        self.assertEqual(p["points"][4]["capabilities"], dict.fromkeys(CAPS, "GOVERNED"))
        self.assertEqual((p["status"], p["key"], p["limits"]), ("PROPOSED", "autonomy_settings", None))
        self.assertEqual(len({x["run_id"] for x in p["points"]}), 5)
        self.assertEqual(au.validate_plan(p, registry=REGISTRY)["points"][0]["point_id"], "uniform_off")

    def test_a_ladder_needs_capabilities_and_a_prefix(self) -> None:
        for args in (([], "run"), (["fin.cap.x", "fin.cap.x"], "run"), (CAPS, "")):
            with self.assertRaises(au.AutonomyError):
                au.ladder(args[0], run_prefix=args[1], source="FIXTURE")

    def test_two_points_with_the_same_effective_setting_are_refused(self) -> None:
        p = plan()
        p["points"][1] = {**p["points"][1], "capabilities": dict(p["points"][0]["capabilities"])}
        with self.assertRaises(au.AutonomyError):
            au.validate_plan(p)
        q = plan()
        q["points"][2] = {**q["points"][2], "default": "OFF", "capabilities": {**q["points"][0]["capabilities"], "fin.cap.reverse_failed_debit": "OFF"}}
        with self.assertRaises(au.AutonomyError):  # an explicit OFF equals an unlisted capability
            au.validate_plan(q)

    def test_duplicate_ids_run_ids_and_bad_shapes_are_refused(self) -> None:
        p = plan()
        p["points"][1] = {**p["points"][1], "point_id": p["points"][0]["point_id"]}
        with self.assertRaises(au.AutonomyError):
            au.validate_plan(p)
        p = plan()
        p["points"][1] = {**p["points"][1], "run_id": p["points"][0]["run_id"]}
        with self.assertRaises(au.AutonomyError):
            au.validate_plan(p)
        bad_changes: list[Json] = [{"key": "autonomy"}, {"status": "CONFIRMED"}, {"points": []}, {"source": "LIVE"}, {"limits": {"max_false_block_bp": 1.5, "min_explanation_quality_bp": 9000}}, {"extra": 1}]
        for bad in bad_changes:
            with self.assertRaises(au.AutonomyError, msg=str(bad)):
                au.validate_plan(plan(**bad))

    def test_limits_are_passed_through_and_never_defaulted(self) -> None:
        limits = {"max_false_block_bp": 500, "min_explanation_quality_bp": 9000}
        self.assertEqual(au.validate_plan(plan(limits=limits))["limits"], limits)
        self.assertIsNone(au.validate_plan(plan())["limits"])

    def test_the_run_config_is_one_key_marked_proposed(self) -> None:
        cfg = au.run_config(plan()["points"][3])
        self.assertEqual(list(cfg), ["autonomy_settings"])
        self.assertEqual((cfg["autonomy_settings"]["status"], cfg["autonomy_settings"]["default"]), ("PROPOSED", "OFF"))
        self.assertEqual(cfg["autonomy_settings"]["capabilities"], dict.fromkeys(CAPS, "ASSISTED"))


class SweepTest(unittest.TestCase):
    def cards(self, p: Json) -> dict[str, Json]:
        return {x["point_id"]: clean_run(run_id=x["run_id"])[3] for x in p["points"]}

    def test_a_sweep_document_is_what_the_curve_command_reads_and_the_curve_builds_from_it(self) -> None:
        p = au.validate_plan(plan())
        cards = self.cards(p)
        doc = au.sweep_document(p, {k: f"{k}.json" for k in cards})
        self.assertEqual(set(doc), {"source", "limits", "points"})
        self.assertEqual(doc["points"][0]["parameters"], {"profile": "uniform_off", "default_mode": "OFF", "n_overrides": 2})
        curve = build_curve([{**pt, "scorecard": cards[pt["point_id"]]} for pt in doc["points"]], doc["limits"], source=doc["source"])
        self.assertEqual(curve["n_points"], 5)
        self.assertEqual(curve["operating_point"]["point_id"], None)  # no limits: no point chosen (A485)

    def test_a_scorecard_of_another_run_is_refused(self) -> None:
        p = au.validate_plan(plan())
        cards = self.cards(p)
        cards["uniform_read"] = clean_run(run_id="run_stray")[3]
        with self.assertRaises(au.AutonomyError):
            au.check_scorecards(p, cards)

    def test_a_missing_or_extra_scorecard_is_refused(self) -> None:
        p = au.validate_plan(plan())
        cards = self.cards(p)
        short = {k: v for k, v in cards.items() if k != "uniform_off"}
        with self.assertRaises(au.AutonomyError):
            au.check_scorecards(p, short)
        with self.assertRaises(au.AutonomyError):
            au.check_scorecards(p, {**cards, "stray": cards["uniform_off"]})

    def test_identical_scorecards_under_different_settings_are_warned_about_never_hidden(self) -> None:
        p = au.validate_plan(plan())
        cards = self.cards(p)
        self.assertEqual(au.check_scorecards(p, cards), [{"code": "SETTING_HAD_NO_EFFECT_ON_SCORECARD", "points": sorted(cards)}])
        changed = copy.deepcopy(cards)
        for i, k in enumerate(sorted(changed)):
            changed[k]["tier3"]["latency"]["p50_ms"] = i
        self.assertEqual(au.check_scorecards(p, changed), [])

    def test_exactly_two_points_with_one_and_the_same_scorecard_are_warned_about(self) -> None:
        """BEN-41, A1794 survivor A8: the no-effect warning does not need a third point."""
        p = au.validate_plan(plan())
        two = [x["point_id"] for x in p["points"][:2]]
        p = {**p, "points": [x for x in p["points"] if x["point_id"] in two]}
        cards = self.cards(p)
        self.assertEqual(len(cards), 2)
        self.assertEqual(au.check_scorecards(p, cards), [{"code": "SETTING_HAD_NO_EFFECT_ON_SCORECARD", "points": sorted(two)}])
        cards[two[1]]["tier3"]["latency"]["p50_ms"] = 7
        self.assertEqual(au.check_scorecards(p, cards), [])

    def test_the_inputs_are_not_changed(self) -> None:
        p = au.validate_plan(plan())
        before = json.dumps(p, sort_keys=True)
        au.sweep_document(p, {x["point_id"]: "a.json" for x in p["points"]})
        au.run_config(p["points"][0])
        self.assertEqual(json.dumps(p, sort_keys=True), before)


if __name__ == "__main__":
    unittest.main()
