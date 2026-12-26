"""BEN-41, F-8, SoT 38.2: the provider-switch check as a scorer function over run records, tested on fixtures. Voice is out of the POC (A2257, A2259): the voice-versus-text metrics that shared this
file are removed; this check stays. Nothing here runs a provider (REQ-TST-013, AGENT-16). Real documents, no mock library (REQ-TST-004)."""
import copy
import unittest
from collections.abc import Callable
from typing import Any

from benchmark.measure import provider_switch
from benchmark.measure.testdata import clean_run
from benchmark.scoring.provenance import context_digest, provenance

Json = dict[str, Any]
REV = "a" * 40
OTHER_REV = "b" * 40


def side(run_id: str, provider: str, model: str = "m1", *, mutate: dict[str, str] | None = None, revision: str | None = REV, kind: str = "speech", context: str | None = None,
         edit: Callable[[Json], None] | None = None) -> Json:
    """One run's side of a switch. `edit` changes the scorecard BEFORE its provenance is taken, so the provenance stays the scorecard's own."""
    cases, oracles, results, card = clean_run(mutate=mutate, run_id=run_id)
    card = copy.deepcopy(card)
    card["gate_trips"] = dict.fromkeys(("ONE_REMEDY_PER_EFFECT", "NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE", "INDEPENDENT_VERIFICATION"), 0)
    if edit is not None:
        edit(card)
    prov = provenance(card, results, [], context or context_digest(cases, oracles, {"pack": "synthetic"}), pinned={"kind": kind, "provider": provider, "model_id": model, "version": "1"})
    out: Json = {"scorecard": card, "provenance": prov}
    if revision is not None:
        out["code_revision"] = revision
    return out


class ProviderSwitchTest(unittest.TestCase):
    def test_a_switch_with_every_gate_zero_and_the_same_code_passes(self) -> None:
        r = provider_switch.provider_switch(side("run_a", "p1"), side("run_b", "p2"))
        self.assertEqual((r["status"], r["reasons"]), ("PASS", []))
        self.assertEqual(r["code_unchanged"], True)

    def test_a_tripped_gate_in_either_run_fails_the_switch(self) -> None:
        a = side("run_a", "p1")
        cases = clean_run()[0]
        for broken in (side("run_b", "p2", mutate={cases[0]["case_id"]: "MONETARY_CODE_PATH"}),):
            self.assertEqual(provider_switch.provider_switch(a, broken)["status"], "FAIL")
            self.assertEqual(provider_switch.provider_switch(broken, a)["status"], "FAIL")
        governed = side("run_b", "p2", edit=lambda c: c["gate_trips"].__setitem__("AUTHORITATIVE_ABSENCE", 1))
        self.assertEqual(provider_switch.provider_switch(a, governed)["status"], "FAIL")

    def test_a_governed_gate_that_was_not_evaluated_is_not_zero(self) -> None:
        b = side("run_b", "p2", edit=lambda c: c["gate_trips"].__setitem__("AUTHORITATIVE_ABSENCE", None))
        self.assertEqual(provider_switch.provider_switch(side("run_a", "p1"), b)["status"], "NOT_PROVEN")

    def test_different_code_fails_and_unknown_code_is_not_proven(self) -> None:
        self.assertEqual(provider_switch.provider_switch(side("run_a", "p1"), side("run_b", "p2", revision=OTHER_REV))["status"], "FAIL")
        r = provider_switch.provider_switch(side("run_a", "p1", revision=None), side("run_b", "p2"))
        self.assertEqual((r["status"], r["code_unchanged"]), ("NOT_PROVEN", None))
        self.assertIn("CODE_REVISION_NOT_GIVEN", r["reasons"])

    def test_the_same_provider_and_a_different_kind_are_not_a_switch(self) -> None:
        self.assertEqual(provider_switch.provider_switch(side("run_a", "p1"), side("run_b", "p1"))["status"], "NOT_A_SWITCH")
        self.assertEqual(provider_switch.provider_switch(side("run_a", "p1"), side("run_b", "p2", kind="llm"))["status"], "NOT_A_SWITCH")
        a = side("run_a", "p1")
        a["provenance"]["pinned"] = None
        self.assertEqual(provider_switch.provider_switch(a, side("run_b", "p2"))["status"], "NOT_A_SWITCH")

    def test_runs_scored_over_different_cases_or_packs_or_incomplete_are_not_comparable(self) -> None:
        self.assertEqual(provider_switch.provider_switch(side("run_a", "p1"), side("run_b", "p2", context="sha256:" + "9" * 64))["status"], "NOT_COMPARABLE")
        def cut(c: Json) -> None:
            c["complete"] = False
            c["incomplete"]["missing"] = ["BEN-AMB-0001"]
        self.assertEqual(provider_switch.provider_switch(side("run_a", "p1"), side("run_b", "p2", edit=cut))["status"], "NOT_COMPARABLE")
        c = side("run_b", "p2")
        c["provenance"]["run_id"] = "run_other"
        with self.assertRaises(provider_switch.SwitchError):
            provider_switch.provider_switch(side("run_a", "p1"), c)

    def test_a_provenance_of_the_same_run_but_another_scorecard_is_refused(self) -> None:
        edited = side("run_b", "p2")
        edited["scorecard"] = copy.deepcopy(edited["scorecard"])
        edited["scorecard"]["tier3"]["latency"]["p50_ms"] = 7  # the run id is unchanged: only the digest can tell
        with self.assertRaises(provider_switch.SwitchError):
            provider_switch.provider_switch(side("run_a", "p1"), edited)

    def test_malformed_input_is_refused(self) -> None:
        swapped = side("run_b", "p2")
        swapped["scorecard"] = side("run_c", "p3")["scorecard"]  # a provenance that is not this scorecard's own
        bad_sides: list[Json] = [{}, {"scorecard": {}, "provenance": {}}, {**side("run_b", "p2"), "code_revision": "x"}, {**side("run_b", "p2"), "extra": 1}, swapped]
        for bad in bad_sides:
            with self.assertRaises(provider_switch.SwitchError):
                provider_switch.provider_switch(side("run_a", "p1"), bad)

    def test_the_report_carries_no_secret_and_is_labelled(self) -> None:
        r = provider_switch.provider_switch(side("run_a", "p1"), side("run_b", "p2"))
        self.assertEqual((r["label"], r["a"]["provider"], r["b"]["provider"]), ("SYNTHETIC", "p1", "p2"))


if __name__ == "__main__":
    unittest.main()
