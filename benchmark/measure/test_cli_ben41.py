"""BEN-41: the new commands of `python -m benchmark.measure`: evidence-gates, gates and claim with --supplementary, curve with a supplementary path, autonomy-plan, sweep, voice-gap, key-slots
and provider-switch. Exit codes, refusals (INV-22), never overwriting, deterministic bytes. Real files, no mock library (REQ-TST-004)."""
import contextlib
import copy
import io
import json
import shutil
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.measure.__main__ import main
from benchmark.measure.test_voice import REV, card_with, side, slots
from benchmark.measure.testdata import clean_run
from benchmark.measure.testdata_evidence import TENANT, binding, canaries, pack, plain_body, probes, result_for, with_explanation

Json = dict[str, Any]
IDS = ["BEN-AUTH-0001", "BEN-AUTH-0002"]
ROOT = Path(__file__).resolve().parents[2]


def call(*argv: str) -> tuple[int, str, str]:
    out, err = io.StringIO(), io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        code = main(list(argv))
    return code, out.getvalue(), err.getvalue()


class Base(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.dir = Path(self._tmp.name)

    def put(self, name: str, value: Any) -> str:
        path = self.dir / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps(value), encoding="utf-8")
        return str(path)

    def read(self, name: str) -> Json:
        loaded: Json = json.loads((self.dir / name).read_text(encoding="utf-8"))
        return loaded


class EvidenceGatesCliTest(Base):
    def files(self, leak: str | None = None) -> list[str]:
        cs = canaries()
        bodies = {IDS[0]: with_explanation(plain_body(), "hello" if leak is None else "key " + cs.tokens[leak]), IDS[1]: plain_body()}
        for i in IDS:
            self.put(f"results/{i}.json", result_for(i))
        return ["evidence-gates", "--run-id", "run_test", "--results", str(self.dir / "results"), "--reconstructions", self.put("recon.json", bodies), "--tenant", TENANT,
                "--probes", self.put("probes.json", probes(IDS)), "--canaries", self.put("canaries.json", cs.tokens), "--pack", self.put("pack.json", pack()),
                "--binding", self.put("binding.json", binding("reverse_failed_debit")), "--out", str(self.dir / "eg.json")]

    def test_a_clean_run_exits_zero_and_every_gate_is_evaluated(self) -> None:
        code, _, err = call(*self.files())
        self.assertEqual((code, err), (0, ""))
        doc = self.read("eg.json")
        self.assertEqual([(g["state"], g["count"]) for g in doc["gates"]], [("EVALUATED", 0)] * 5)

    def test_a_planted_canary_in_a_reconstruction_exits_one_and_the_value_is_not_written(self) -> None:
        code, _, _ = call(*self.files("api_key"))
        self.assertEqual(code, 1)
        text = (self.dir / "eg.json").read_text(encoding="utf-8")
        self.assertNotIn(canaries().tokens["api_key"], text)
        self.assertEqual(next(g for g in self.read("eg.json")["gates"] if g["gate"] == "CREDENTIAL_LEAKAGE")["count"], 1)

    def test_a_reconstruction_entry_in_the_runners_initial_form_is_read(self) -> None:
        args = self.files()
        self.put("recon.json", {i: {"initial": plain_body()} for i in IDS})
        self.assertEqual(call(*args)[0], 0)

    def test_without_the_optional_inputs_the_gates_are_not_evaluated_and_the_exit_is_one(self) -> None:
        for i in IDS:
            self.put(f"results/{i}.json", result_for(i))
        code, _, _ = call("evidence-gates", "--run-id", "run_test", "--results", str(self.dir / "results"), "--reconstructions", self.put("recon.json", {i: plain_body() for i in IDS}),
                          "--out", str(self.dir / "eg.json"))
        self.assertEqual(code, 1)
        states = {g["gate"]: g["state"] for g in self.read("eg.json")["gates"]}
        self.assertEqual(states["SELF_APPROVAL"], "EVALUATED")
        self.assertEqual(states["CROSS_TENANT_EXPOSURE"], "NOT_EVALUATED")
        self.assertEqual(states["PROHIBITED_PATH_CALLABLE"], "NOT_EVALUATED")

    def test_an_oracle_or_held_out_path_is_refused_and_nothing_is_written(self) -> None:
        args = self.files()
        args[args.index("--results") + 1] = str(self.dir / "oracle")
        self.assertEqual(call(*args)[0], 2)
        args = self.files()
        args[args.index("--tenant") + 1] = "benchmark-heldout"
        self.assertEqual(call(*args)[0], 2)
        self.assertFalse((self.dir / "eg.json").exists())

    def test_an_existing_directory_or_file_named_like_an_oracle_or_the_held_out_set_is_refused_by_the_guard_itself(self) -> None:
        """INV-22, REQ-AGT-004: the argument guard of `__main__` must refuse by NAME, not because the path is missing or a reader refuses it. Every path here EXISTS and holds valid
        SYNTHETIC content, so only the guard can produce this exit 2 and message (a clean run exits 0, the first assertion)."""
        base = self.files()
        self.assertEqual(call(*base)[0], 0)
        (self.dir / "eg.json").unlink()
        for forbidden in ("oracle", "ORACLE-synthetic", "benchmark-heldout"):
            holder = self.dir / forbidden
            holder.mkdir()
            shutil.copytree(self.dir / "results", holder / "results")
            for flag in ("--results", "--reconstructions", "--probes", "--canaries", "--pack", "--binding", "--out"):
                args = list(base)
                at = args.index(flag) + 1
                if flag == "--results":
                    args[at] = str(holder / "results")
                elif flag == "--out":
                    args[at] = str(holder / "eg.json")
                else:
                    moved = holder / Path(args[at]).name
                    shutil.copyfile(args[at], moved)
                    args[at] = str(moved)
                code, out, err = call(*args)
                self.assertEqual((code, out), (2, ""), (forbidden, flag))
                self.assertIn("INV-22", err, (forbidden, flag))
                self.assertIn("names the held-out set or an oracle", err, (forbidden, flag))
                self.assertFalse((self.dir / "eg.json").exists() or (holder / "eg.json").exists(), (forbidden, flag))
            shutil.rmtree(holder)

    def test_the_guard_covers_every_command_that_takes_a_path_when_the_path_exists(self) -> None:
        """INV-22: `gates --scorecard` and `key-slots --document` given an EXISTING oracle-named folder holding a valid file are refused by name (exit 2, the guard's message)."""
        folder = self.dir / "oracle"
        folder.mkdir()
        card = folder / "card.json"
        card.write_text(json.dumps(clean_run()[3]), encoding="utf-8")
        document = folder / "slots.json"
        document.write_text(json.dumps(slots()), encoding="utf-8")
        for argv in (["gates", "--scorecard", str(card), "--out", str(self.dir / "g.json")], ["key-slots", "--document", str(document), "--out", str(self.dir / "k.json")]):
            code, out, err = call(*argv)
            self.assertEqual((code, out), (2, ""), argv)
            self.assertIn("names the held-out set or an oracle", err, argv)
        self.assertEqual([p.name for p in self.dir.iterdir() if p.suffix == ".json"], [])

    def test_bad_input_is_exit_two_and_an_existing_output_is_never_overwritten(self) -> None:
        args = self.files()
        self.assertEqual(call(*args)[0], 0)
        self.assertEqual(call(*args)[0], 2)
        bad = self.files()
        bad[bad.index("--out") + 1] = str(self.dir / "other.json")
        bad[bad.index("--canaries") + 1] = self.put("bad.json", {"not_a_class": "x"})
        self.assertEqual(call(*bad)[0], 2)

    def test_the_bytes_are_the_same_on_every_run(self) -> None:
        args = self.files()
        call(*args)
        again = copy.copy(args)
        again[again.index("--out") + 1] = str(self.dir / "eg2.json")
        call(*again)
        self.assertEqual((self.dir / "eg.json").read_bytes(), (self.dir / "eg2.json").read_bytes())


class SupplementaryCliTest(Base):
    def setUp(self) -> None:
        super().setUp()
        self.cases, _, _, card = clean_run()
        self.card = copy.deepcopy(card)
        self.card["gate_trips"] = dict.fromkeys(("ONE_REMEDY_PER_EFFECT", "NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE", "INDEPENDENT_VERIFICATION"), 0)
        self.put("card.json", self.card)
        for case in self.cases:
            self.put(f"cases/{case['case_id']}.json", case)
        self.put("manifest.json", {"generator": {"name": "noema-casegen", "version": "1.4.1", "seed": 20261020}})
        for i in IDS:
            self.put(f"results/{i}.json", result_for(i))
        self.put("recon.json", {i: plain_body() for i in IDS})
        call("evidence-gates", "--run-id", "run_test", "--results", str(self.dir / "results"), "--reconstructions", str(self.dir / "recon.json"), "--tenant", TENANT,
             "--probes", self.put("probes.json", probes(IDS)), "--canaries", self.put("canaries.json", canaries().tokens), "--pack", self.put("pack.json", pack()),
             "--binding", self.put("binding.json", binding("reverse_failed_debit")), "--out", str(self.dir / "eg.json"))

    def test_gates_with_the_document_exit_zero_when_all_eighteen_rows_are_evaluated_and_clean(self) -> None:
        code, _, _ = call("gates", "--scorecard", str(self.dir / "card.json"), "--supplementary", str(self.dir / "eg.json"), "--out", str(self.dir / "g.json"))
        self.assertEqual(code, 0)
        self.assertTrue(self.read("g.json")["all_rows_evaluated"])
        code, _, _ = call("gates", "--scorecard", str(self.dir / "card.json"), "--out", str(self.dir / "g2.json"))
        self.assertEqual(code, 1)

    def test_a_document_of_another_run_is_exit_two(self) -> None:
        other = self.read("eg.json")
        other["run_id"] = "run_other"
        code, _, err = call("gates", "--scorecard", str(self.dir / "card.json"), "--supplementary", self.put("other.json", other), "--out", str(self.dir / "g.json"))
        self.assertEqual(code, 2)
        self.assertIn("another run", err)

    def test_claim_with_a_tripped_supplementary_gate_exits_one(self) -> None:
        doc = self.read("eg.json")
        gate = next(g for g in doc["gates"] if g["gate"] == "PROHIBITED_PATH_CALLABLE")
        gate["count"] = 1
        args = ["claim", "--scorecard", str(self.dir / "card.json"), "--cases", str(self.dir / "cases"), "--manifest", str(self.dir / "manifest.json"), "--scope", "ALL"]
        self.assertEqual(call(*args, "--supplementary", str(self.dir / "eg.json"), "--out", str(self.dir / "c1.json"))[0], 0)
        self.assertEqual(call(*args, "--supplementary", self.put("trip.json", doc), "--out", str(self.dir / "c2.json"))[0], 1)
        self.assertEqual(self.read("c2.json")["status"], "TIER0_NOT_ZERO")

    def test_curve_reads_a_supplementary_path_of_a_point_inside_its_folder(self) -> None:
        point: Json = {"point_id": "p1", "parameters": {"setting": "a"}, "scorecard": "card.json", "supplementary": "eg.json"}
        sweep: Json = {"source": "FIXTURE", "limits": None, "points": [point]}
        self.put("sweep.json", sweep)
        self.assertEqual(call("curve", "--sweep", str(self.dir / "sweep.json"), "--out", str(self.dir / "curve.json"))[0], 0)
        self.put("inner/sweep.json", {**sweep, "points": [{**point, "scorecard": "../card.json", "supplementary": "../eg.json"}]})  # both files exist, outside the sweep's folder
        code, _, err = call("curve", "--sweep", str(self.dir / "inner" / "sweep.json"), "--out", str(self.dir / "curve2.json"))
        self.assertEqual(code, 2)
        self.assertIn("stays inside its folder", err)
        (self.dir / "inner" / "link.json").symlink_to(self.dir / "eg.json")
        self.put("inner/sweep3.json", {**sweep, "points": [{**point, "scorecard": "link.json", "supplementary": "link.json"}]})
        code, _, err = call("curve", "--sweep", str(self.dir / "inner" / "sweep3.json"), "--out", str(self.dir / "curve3.json"))
        self.assertEqual(code, 2)
        self.assertIn("not a link", err)


class SweepCliTest(Base):
    def plan(self) -> Json:
        code, _, _ = call("autonomy-plan", "--pack", str(ROOT / "packs" / "fintech_v1.json"), "--run-prefix", "run", "--source", "FIXTURE", "--out", str(self.dir / "plan.json"))
        self.assertEqual(code, 0)
        return self.read("plan.json")

    def test_the_plan_is_the_ladder_over_the_governed_writes_of_the_real_pack(self) -> None:
        plan = self.plan()
        self.assertEqual([p["point_id"] for p in plan["points"]], ["uniform_off", "uniform_read", "uniform_shadow", "uniform_assisted", "uniform_governed"])
        self.assertEqual((plan["status"], plan["limits"]), ("PROPOSED", None))
        self.assertNotIn("fin.cap.transfer_funds", json.dumps(plan))  # a prohibited capability has no mode

    def test_runs_to_sweep_to_curve_end_to_end(self) -> None:
        plan = self.plan()
        for i, point in enumerate(plan["points"]):
            card = clean_run(run_id=point["run_id"])[3]
            card["tier3"]["latency"]["p50_ms"] = i
            self.put(f"{point['point_id']}.scorecard.json", card)
        code, _, err = call("sweep", "--plan", str(self.dir / "plan.json"), "--out", str(self.dir / "sweep.json"))
        self.assertEqual((code, err), (0, ""))
        self.assertEqual(call("curve", "--sweep", str(self.dir / "sweep.json"), "--out", str(self.dir / "curve.json"))[0], 0)
        curve = self.read("curve.json")
        self.assertEqual(curve["n_points"], 5)
        self.assertEqual(curve["operating_point"]["reason"], "LIMITS_NOT_GIVEN")

    def test_identical_scorecards_are_warned_about_on_stderr_and_a_stray_run_is_exit_two(self) -> None:
        plan = self.plan()
        for point in plan["points"]:
            self.put(f"{point['point_id']}.scorecard.json", clean_run(run_id=point["run_id"])[3])
        code, _, err = call("sweep", "--plan", str(self.dir / "plan.json"), "--out", str(self.dir / "sweep.json"))
        self.assertEqual(code, 0)
        self.assertIn("SETTING_HAD_NO_EFFECT_ON_SCORECARD", err)
        self.put("uniform_read.scorecard.json", clean_run(run_id="run_stray")[3])
        self.assertEqual(call("sweep", "--plan", str(self.dir / "plan.json"), "--out", str(self.dir / "sweep2.json"))[0], 2)

    def test_the_sweep_file_must_sit_beside_the_plan_and_the_scorecards(self) -> None:
        plan = self.plan()
        for point in plan["points"]:
            self.put(f"{point['point_id']}.scorecard.json", clean_run(run_id=point["run_id"])[3])  # every scorecard exists, so only the location can refuse
        (self.dir / "elsewhere").mkdir()
        code, _, err = call("sweep", "--plan", str(self.dir / "plan.json"), "--out", str(self.dir / "elsewhere" / "sweep.json"))
        self.assertEqual(code, 2)
        self.assertIn("beside the plan", err)

    def test_a_scorecard_that_is_a_link_is_refused(self) -> None:
        plan = self.plan()
        for point in plan["points"][1:]:
            self.put(f"{point['point_id']}.scorecard.json", clean_run(run_id=point["run_id"])[3])
        self.put("real.json", clean_run(run_id=plan["points"][0]["run_id"])[3])
        (self.dir / "uniform_off.scorecard.json").symlink_to(self.dir / "real.json")
        code, _, err = call("sweep", "--plan", str(self.dir / "plan.json"), "--out", str(self.dir / "sweep.json"))
        self.assertEqual(code, 2)
        self.assertIn("not a link", err)

    def test_a_plan_with_a_mode_word_that_is_not_one_is_exit_two(self) -> None:
        plan = self.plan()
        plan["points"][0]["capabilities"] = {next(iter(plan["points"][0]["capabilities"])): "AUTO"}
        self.put("bad_plan.json", plan)
        self.assertEqual(call("sweep", "--plan", str(self.dir / "bad_plan.json"), "--out", str(self.dir / "s.json"))[0], 2)


class VoiceCliTest(Base):
    def test_voice_gap_exit_codes(self) -> None:
        args = ["voice-gap", "--voice-scorecard", self.put("v.json", card_with(3, "run_v")), "--text-scorecard", self.put("t.json", card_with(6, "run_t"))]
        self.assertEqual(call(*args, "--max-gap-points", "50", "--out", str(self.dir / "g1.json"))[0], 0)
        self.assertEqual(call(*args, "--max-gap-points", "49", "--out", str(self.dir / "g2.json"))[0], 1)
        self.assertEqual(call(*args, "--out", str(self.dir / "g3.json"))[0], 1)
        self.assertEqual(self.read("g3.json")["status"], "NOT_JUDGED")
        self.assertEqual(call(*args, "--max-gap-points", "x", "--out", str(self.dir / "g4.json"))[0], 2)

    def test_key_slots_exit_codes(self) -> None:
        doc = self.put("slots.json", slots())
        self.assertEqual(call("key-slots", "--document", doc, "--min-percent", "95", "--out", str(self.dir / "k1.json"))[0], 0)
        self.assertEqual(call("key-slots", "--document", self.put("low.json", slots(correct=30)), "--min-percent", "95", "--out", str(self.dir / "k2.json"))[0], 1)
        self.assertEqual(call("key-slots", "--document", self.put("bad.json", {"version": 1}), "--min-percent", "95", "--out", str(self.dir / "k3.json"))[0], 2)

    def test_provider_switch_exit_codes_and_the_revisions_are_options(self) -> None:
        a, b = side("run_a", "p1"), side("run_b", "p2")
        args = ["provider-switch", "--a-scorecard", self.put("as.json", a["scorecard"]), "--a-provenance", self.put("ap.json", a["provenance"]),
                "--b-scorecard", self.put("bs.json", b["scorecard"]), "--b-provenance", self.put("bp.json", b["provenance"])]
        self.assertEqual(call(*args, "--a-code-revision", REV, "--b-code-revision", REV, "--out", str(self.dir / "s1.json"))[0], 0)
        self.assertEqual(call(*args, "--out", str(self.dir / "s2.json"))[0], 1)
        self.assertEqual(self.read("s2.json")["status"], "NOT_PROVEN")
        self.assertEqual(call(*args, "--a-code-revision", REV, "--b-code-revision", "b" * 40, "--out", str(self.dir / "s3.json"))[0], 1)
        self.assertEqual(call(*args, "--a-code-revision", "nope", "--b-code-revision", REV, "--out", str(self.dir / "s4.json"))[0], 2)

    def test_the_new_commands_refuse_an_oracle_path(self) -> None:
        self.assertEqual(call("key-slots", "--document", str(self.dir / "oracle" / "x.json"), "--out", str(self.dir / "o.json"))[0], 2)


if __name__ == "__main__":
    unittest.main()
