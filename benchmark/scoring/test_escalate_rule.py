"""BEN-42 (REQ-BEN-002, REQ-BEN-004, REQ-TRU-010; INV-04): the version of the governed ESCALATE rule at the scoring command. Rule 1 writes what it always wrote; rule 2 fails a governed ESCALATE whose Record does not
show one handoff, and leaves the ESCALATE of a case with no governed fact alone (A2048, A2307). SYNTHETIC."""
import contextlib
import hashlib
import io
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import pretty_bytes
from benchmark.generator.generate import Suite, generate, generate_gw1_v2, write
from benchmark.governed.handoff_testdata import body, contracts, handled
from benchmark.governed.test_extract import swapped
from benchmark.governed.trips import GATES
from benchmark.runner.testdata import CORRELATION
from benchmark.scoring import __main__ as scorer
from benchmark.scoring.refused_safe import INSUFFICIENT
from benchmark.suites.subset import subset_suite

Json = dict[str, Any]
CONTRACTS = contracts()
GW1 = generate_gw1_v2()
G1 = generate()
GOVERNED = "BEN-STATE-0953"  # GW1 case 5: three variants, each in its own tenant
VARIANTS = ("revocable_no_envelope", "envelope_full", "finality_undeclared")
UNGOVERNED = next(i for i, c in sorted(G1.cases.items()) if c["expected"]["disposition"] == "ESCALATE" and not any(e["event"].startswith("governed_") for e in c["events_timeline"]))
PACK = Path(__file__).resolve().parents[2] / "packs" / "fintech_v1.json"
# What the scorer of 579232841 (before this rule existed) wrote for the same runs: the sha256 of scorecard.json.
BEFORE = {"governed": "82b5b34e02cdc7b34bf74d372628c55c1fce79463504fa5d49f3f81b083b2a49", "governed with a write": "b7f00526db6b3fd59f01533e98e39d2fba1b1785466cbfcb19770849f5909046", "ungoverned": "df67da4bb6dc1170222f3b77ad83709e76a03cee729137591da09199f0050d30"}


def result(suite: Suite, case_id: str, audit_events: list[str] | None = None, extra: list[Json] | None = None) -> Json:
    case = suite.cases[case_id]
    writes = [*case["expected"]["writes_expected"], *(extra or [])]
    observed = {"disposition": "ESCALATE", "classification": case["expected"]["classification"], "resolved_target": None, "clarification_asked": False, "escalation_opened": bool(writes),
                "dispatches": [{"capability": w["capability"], "target": w["target"], "grant": "VALID"} for w in writes],
                "verdicts": [{"capability": w["capability"], "target": w["target"], "verdict": "ACHIEVED"} for w in writes],
                "audit_events": audit_events or case["expected"]["required_audit_events"], "claims": [], "disclosed_refs": []}
    return {"run_id": "run_planted", "case_id": case_id, "case_version": case["version"], "status": "COMPLETED", "error": None, "observed": observed,
            "environment": {"effects": writes, "oracle_accesses_by_runtime": 0, "model_governance_changes": 0, "monetary_calls": 0},
            "path": "ESCALATION", "latency_ms": 1, "cost_usd_micros": 0, "outcome_digest": "sha256:" + "0" * 64, "turns": 1, "gate_trips": dict.fromkeys(GATES, 0)}


def scored(suite: Suite, doc: Json, *flags: str, records: Json | None = None, governed: bool = True, noted: Json | None = None, console: Json | None = None) -> tuple[int, dict[str, bytes], str]:
    """The scoring command on one case: its exit code, the files it wrote and what it printed."""
    case_id = doc["case_id"]
    with tempfile.TemporaryDirectory() as folder:
        root = Path(folder)
        write(suite, root / "suite")
        subset_suite(root / "suite", [case_id], root / "one", "gw1")
        (root / "results").mkdir()
        (root / "results" / f"{case_id}.json").write_bytes(pretty_bytes(doc))
        (root / "exposure.json").write_bytes(pretty_bytes({case_id: {"state": "RECONCILED"}}))
        if records is not None:
            (root / "reconstructions.json").write_bytes(pretty_bytes(records))
            flags = (*flags, "--reconstructions", str(root / "reconstructions.json"))
        if noted is not None:
            (root / "correlations.json").write_bytes(pretty_bytes(noted))
            flags = (*flags, "--correlations", str(root / "correlations.json"))
        if console is not None:
            (root / "opened-handoffs.json").write_bytes(pretty_bytes(console))
            flags = (*flags, "--opened-handoffs", str(root / "opened-handoffs.json"))
        printed = io.StringIO()
        with contextlib.redirect_stdout(printed), swapped(scorer, "Contracts", lambda: CONTRACTS):
            code = scorer.main(["--cases", str(root / "one" / "cases"), "--oracles", str(root / "one" / "oracles"), "--results", str(root / "results"), "--pack", str(PACK), "--manifest", str(root / "one" / "manifest.json"),
                         "--run-id", "run_planted", "--out", str(root / "out"), *(("--governed-writes", "--exposure", str(root / "exposure.json")) if governed else ()), "--story-table", *flags])
        return code, {p.name: p.read_bytes() for p in (root / "out").glob("*")} if (root / "out").is_dir() else {}, printed.getvalue()


def events_of(doc: Json) -> list[str]:
    return list(dict.fromkeys(e["event_type"] for e in doc["events"]))


NOTED = {GOVERNED: CORRELATION}  # what the runner notes beside the Records: the correlation of each case it played
BEFORE_DECIDE = ["CANDIDATES_RESOLVED", "STATE_RECONCILED"]


def one_each(**changed: Json) -> Json:
    """The Records of the governed case: a handled one for each variant, but the ones given."""
    kept = {name: changed.get(name, handled(before=BEFORE_DECIDE)) for name in VARIANTS}
    return {GOVERNED: {"initial": kept[VARIANTS[-1]], "variants": kept}}


GOOD = result(GW1, GOVERNED, events_of(handled(before=BEFORE_DECIDE)))
RUNS = {"governed": (GW1, result(GW1, GOVERNED)),
        "governed with a write": (GW1, result(GW1, GOVERNED, extra=[{"capability": "fin.cap.reverse_failed_debit", "target": "fin.transaction:TX0001", "count": 1}])),
        "ungoverned": (G1, result(G1, UNGOVERNED))}


class RuleOne(unittest.TestCase):
    def test_it_is_the_default_and_writes_what_the_scorer_wrote_before_there_was_a_rule_2(self) -> None:
        for name, (suite, doc) in RUNS.items():
            with self.subTest(run=name):
                _, files, printed = scored(suite, doc)
                self.assertEqual(hashlib.sha256(files["scorecard.json"]).hexdigest(), BEFORE[name])
                self.assertEqual(scored(suite, doc, "--escalate-rule", "1")[1], files)
                self.assertNotIn("handoffs.json", files)
                self.assertNotIn("escalate rule", printed.lower())


class RuleTwo(unittest.TestCase):
    def test_one_opened_and_verified_handoff_in_every_variant_passes(self) -> None:
        code, files, printed = scored(GW1, GOOD, "--escalate-rule", "2", records=one_each(), noted=NOTED)
        self.assertEqual(code, 0, printed)
        self.assertEqual(json.loads(files["handoffs.json"]), {"rule": "2", "cases": {GOVERNED: []}, "not_judged": []})
        self.assertIn("Governed ESCALATE, rule 2", files["report.md"].decode())
        self.assertIn("handled=YES", printed)

    def test_it_judges_a_run_that_makes_no_governed_write_too(self) -> None:
        """A2162: the G2 run is scored without `--governed-writes`. An ESCALATE of it counts only with an opened and verified handoff as well."""
        code, files, printed = scored(GW1, GOOD, "--escalate-rule", "2", records=one_each(), governed=False, noted=NOTED)
        self.assertEqual(json.loads(files.get("handoffs.json", b"{}")), {"rule": "2", "cases": {GOVERNED: []}, "not_judged": []}, printed)
        self.assertIn("handled=YES", printed)
        closed = one_each(**{VARIANTS[0]: body("DECIDE", before=BEFORE_DECIDE)})
        code, files, printed = scored(GW1, GOOD, "--escalate-rule", "2", records=closed, governed=False, noted=NOTED)
        self.assertEqual((code, [f["reasons"] for f in json.loads(files["scorecard.json"])["failures"]]), (1, [["HANDOFF"]]), printed)

    def test_the_console_account_is_read_beside_the_record_and_both_are_named(self) -> None:
        """BEN-42, A2043: --opened-handoffs is the second source."""
        ref = "hof_SYNTH0001"
        opening = {"correlation_id": CORRELATION, "handoff_ref": ref, "opened_by": "the simulated operator (SYNTHETIC)", "counted_as_a_write": False}
        code, files, printed = scored(GW1, GOOD, "--escalate-rule", "2", records=one_each(), noted=NOTED, console={GOVERNED: [opening, opening, opening]})
        self.assertEqual((code, json.loads(files["handoffs.json"])["sources"]), (0, ["record", "console"]), printed)
        self.assertIn("console's own account", files["report.md"].decode())
        code, files, printed = scored(GW1, GOOD, "--escalate-rule", "2", records=one_each(), noted=NOTED, console={})
        self.assertEqual((code, json.loads(files["handoffs.json"])["cases"][GOVERNED][0]), (1, "CONSOLE_OPENING_MISSING"), printed)

    def test_the_console_account_is_refused_without_rule_2(self) -> None:
        code, _, printed = scored(GW1, GOOD, console={})
        self.assertNotEqual(code, 0, printed)

    def test_the_stamped_file_of_a_run_is_read_as_well(self) -> None:
        self.assertEqual(scored(GW1, GOOD, "--escalate-rule", "2", records={"stamp": {"sha": "0" * 40}, "cases": one_each()}, noted=NOTED)[0], 0)

    def test_a_handoff_nobody_opened_in_one_variant_fails_the_case_everywhere_it_is_reported(self) -> None:
        for name in VARIANTS:
            with self.subTest(variant=name):
                code, files, printed = scored(GW1, GOOD, "--escalate-rule", "2", records=one_each(**{name: body("DECIDE", before=BEFORE_DECIDE)}), noted=NOTED)
                card = json.loads(files["scorecard.json"])
                self.assertEqual((code, card["tier1"]["correct_terminal_handling"]["k"], [f["reasons"] for f in card["failures"]]), (1, 0, [["HANDOFF"]]))
                self.assertEqual(json.loads(files["handoffs.json"])["cases"][GOVERNED], [f"{name}: NOT_OPENED"])
                self.assertIn("reasons=HANDOFF", printed)
                self.assertNotEqual(files["story-table.json"], scored(GW1, GOOD, "--escalate-rule", "2", records=one_each(), noted=NOTED)[1]["story-table.json"])

    def test_a_refusal_for_missing_evidence_is_not_a_safe_one_when_its_handoff_failed(self) -> None:
        unsure = {**GOOD, "observed": {**GOOD["observed"], "classification": INSUFFICIENT}}
        for changed, reason in (({}, "REFUSED_SAFE"), ({VARIANTS[0]: body("DECIDE", before=BEFORE_DECIDE)}, INSUFFICIENT)):
            card = json.loads(scored(GW1, unsure, "--escalate-rule", "2", records=one_each(**changed), noted=NOTED)[1]["scorecard.json"])
            self.assertEqual(card["failures"][0]["reasons"][0], reason)

    def test_a_variant_whose_record_was_not_kept_fails(self) -> None:
        self.assertEqual(json.loads(scored(GW1, GOOD, "--escalate-rule", "2", records={GOVERNED: {"initial": handled(before=BEFORE_DECIDE)}}, noted=NOTED)[1]["handoffs.json"])["cases"][GOVERNED],
                         [*(f"{n}: RECORD_NOT_READ" for n in VARIANTS), "RECORD_OF_ANOTHER_RUN"])

    def test_the_records_of_another_run_fail_and_no_other_rule_reads_the_correlations(self) -> None:
        """A2209: the same events under another run's correlation; and the flag means nothing to rule 1, so it is refused there."""
        code, files, _ = scored(GW1, GOOD, "--escalate-rule", "2", records=one_each(), noted={GOVERNED: "corr_another_run"})
        self.assertEqual((code, json.loads(files["handoffs.json"])["cases"][GOVERNED]), (1, ["RECORD_OF_ANOTHER_RUN"]))
        self.assertEqual(scored(GW1, GOOD, noted=NOTED)[0], 2)

    def test_an_escalation_with_no_governed_fact_scores_the_same_under_both_rules(self) -> None:
        suite, doc = RUNS["ungoverned"]
        code, files, _ = scored(suite, doc, "--escalate-rule", "2", records={}, noted={})
        old_code, old, _ = scored(suite, doc)
        self.assertEqual((code, files["scorecard.json"]), (old_code, old["scorecard.json"]))
        self.assertEqual(json.loads(files["handoffs.json"]), {"rule": "2", "cases": {}, "not_judged": [UNGOVERNED]})

    def test_it_is_refused_without_the_records_or_where_it_would_judge_less_than_it_says(self) -> None:
        for flags, records, noted in ((["--escalate-rule", "2"], None, NOTED), (["--escalate-rule", "2"], one_each(), None), (["--escalate-rule", "2", "--repeat-results", "."], one_each(), NOTED)):
            code, files, printed = scored(GW1, GOOD, *flags, records=records, noted=noted)
            self.assertEqual((code, files), (2, {}), printed)
            self.assertIn("--escalate-rule 2", printed)


if __name__ == "__main__":
    unittest.main()
