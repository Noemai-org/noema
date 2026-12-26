"""The free rehearsal (BEN-12, F-8, AGENT-21): it answers every text of the G2 suite from a sheet, refuses what the sheet does not have, and can never be read as evidence. SYNTHETIC."""
import contextlib
import copy
import io
import json
import re
import tempfile
import threading
import unittest
import urllib.error
import urllib.request
from pathlib import Path
from typing import Any

from benchmark.generator.g2_suite import generate_g2
from benchmark.generator.n13_suite import generate_n13
from benchmark.rehearsal import answers, label
from benchmark.rehearsal.server import ROUTE, Server
from benchmark.replay.__main__ import main as compare_runs
from benchmark.runner.__main__ import main as run_suite_command
from benchmark.runner.cost import CostFiles
from benchmark.runner.drivers import PROVIDER_MODES
from benchmark.runner.run import run_case
from benchmark.runner.test_run import Rig, plain_case
from benchmark.runner.testdata import CORRELATION, Script, reconstruction
from benchmark.scoring.__main__ import main as score

Json = dict[str, Any]
ROOT = Path(__file__).resolve().parents[2]
RECORDED = sorted((ROOT / "services/model/tests/fixtures/replay/g1-compile").glob("rec-*.json"))


def request(utterance: str, questions: list[Json] | None = None) -> str:
    asked = "" if questions is None else f"QUESTIONS:\n{json.dumps(questions)}\n\n"
    return f"Answer.\n\n{asked}<<<DATA\n{json.dumps({'utterance': {'text': utterance, 'truncated': False}}, ensure_ascii=False)}\nDATA>>>"


class TheSheet(unittest.TestCase):
    def test_it_answers_every_text_of_the_suite_and_no_other(self) -> None:
        texts = {u["text"] for suite in (generate_g2(), generate_n13()) for case in suite.cases.values() for u in case["utterances"]}
        self.assertEqual(set(answers.load()), texts)

    def test_every_language_of_the_sheet_is_one_the_pack_offers(self) -> None:
        offered = {row["label"] for row in json.loads((ROOT / "packs" / "fintech_v1.json").read_text(encoding="utf-8"))["understanding"]["locales"]}
        self.assertLessEqual({entry["language"] for entry in answers.load().values()}, offered)

    def test_it_answers_what_the_model_service_really_asks_in_its_own_words(self) -> None:
        sheet, asked = answers.load(), 0
        for path in RECORDED:
            recorded = json.loads(path.read_text(encoding="utf-8"))
            if '"s0"' not in recorded["request"]["input"] and not any(text in recorded["request"]["input"] for text in sheet):
                continue
            theirs, ours = json.loads(recorded["reply"]["output"][0]["content"][0]["text"]), json.loads(answers.answer(recorded["request"]["input"], sheet))
            self.assertEqual(set(ours), set(theirs))
            for a, b in zip(ours.get("answers", []), theirs.get("answers", []), strict=True):
                self.assertEqual((a["question_id"], a["selected"], {p["option"] for p in a["probabilities"]}), (b["question_id"], b["selected"], {p["option"] for p in b["probabilities"]}), path.name)
                self.assertAlmostEqual(sum(p["p"] for p in a["probabilities"]), 1.0)
            asked += 1
        self.assertGreaterEqual(asked, 8, "the recorded requests of the texts both suites share are the check that the sheet reads real requests")

    def test_a_slot_with_a_closed_vocabulary_is_answered_only_when_the_text_has_a_choice_for_it(self) -> None:
        """A2253: the account pack asks which kind of contact the person names (`new_channel_kind`), a question the payments pack has not."""
        sheet = answers.load()
        text = next(u["text"] for u in generate_n13().cases["BEN-AUTH-0903"]["utterances"])
        asked = {"kind": "choice", "question_id": "new_channel_kind", "options": [{"option_id": "o0", "label": "EMAIL"}, {"option_id": "o1", "label": "PHONE"}]}
        self.assertEqual([a["selected"] for a in json.loads(answers.answer(request(text, [asked]), sheet))["answers"]], ["o1"])
        other = next(t for t, entry in sheet.items() if "choices" not in entry)
        with self.assertRaises(answers.NoAnswer):
            answers.answer(request(other, [asked]), sheet)

    def test_a_text_or_a_question_it_does_not_have_is_refused(self) -> None:
        sheet = answers.load()
        known = next(iter(sheet))
        node = {"kind": "choice", "question_id": "intent_node", "options": [{"option_id": "o0", "label": "Something else (another.node)"}]}
        for text, questions in (("a text nobody wrote", None), (known, [{"kind": "yes_no", "question_id": "is_fraud"}]), (known, [node]), (known, [{**node, "question_id": "new_choice"}]), (known, [{**node, "kind": "score"}])):
            with self.assertRaises(answers.NoAnswer):
                answers.answer(request(text, questions), sheet)

    def test_a_sheet_without_the_label_is_refused(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "answers.json"
            path.write_text(json.dumps({"synthetic": True, "texts": {}}), encoding="utf-8")
            with self.assertRaises(answers.NoAnswer):
                answers.load(path)


class TheProvider(unittest.TestCase):
    def test_it_answers_in_the_adapters_shape_and_refuses_the_rest(self) -> None:
        server = Server(("127.0.0.1", 0))
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)

        def post(path: str, body: bytes) -> tuple[int, Json]:
            try:
                with urllib.request.urlopen(urllib.request.Request(f"http://127.0.0.1:{server.server_port}{path}", data=body), timeout=5) as reply:
                    return reply.status, json.loads(reply.read())
            except urllib.error.HTTPError as error:
                return error.code, json.loads(error.read())
        with contextlib.redirect_stdout(io.StringIO()) as logged:
            text = next(t for t, e in server.sheet.items() if e["counterparty"])
            status, body = post(ROUTE, json.dumps({"model": "synthetic-rehearsal-1", "input": request(text)}).encode())
            self.assertEqual((status, body["model"], body["status"], body["metadata"], body["usage"]["total_tokens"]), (200, "synthetic-rehearsal-1", "completed", {"label": label.LABEL}, 0))
            self.assertEqual(json.loads(body["output"][0]["content"][0]["text"])["counterparty"]["surface_form"], server.sheet[text]["counterparty"])
            self.assertEqual(post(ROUTE, json.dumps({"model": "m", "input": request("a text nobody wrote")}).encode())[0], 422)
            self.assertEqual((post(ROUTE, b"not json")[0], post("/v1/other", b"{}")[0]), (400, 404))
        self.assertNotIn(text, logged.getvalue(), "the log holds no body")


class NeverEvidence(unittest.TestCase):
    def quiet(self, command: Any, *argv: str) -> tuple[int, str]:
        out = io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(out):
            code = command(list(argv))
        return code, out.getvalue()

    def test_scoring_and_the_replay_comparison_refuse_a_rehearsal(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "none").mkdir()
            manifest = root / "m.json"
            manifest.write_text("{}", encoding="utf-8")
            base = ("--cases", str(root / "none"), "--oracles", str(root / "none"), "--results", str(root / "none"), "--pack", str(ROOT / "packs/fintech_v1.json"), "--manifest", str(manifest), "--out", str(root / "out"))
            for run_id in ("rehearsal-1", "Rehearsal-1"):
                code, said = self.quiet(score, *base, "--run-id", run_id)
                self.assertEqual((code, label.LABEL in said), (2, True), said)
            code, said = self.quiet(score, *base, "--run-id", "g2-1", "--rehearsal")
            self.assertEqual((code, "scores a rehearsal only" in said, (root / "out").exists()), (2, True, False), said)
        self.assertRaises(label.RehearsalError, label.refuse, ["g2-1", "rehearsal-2"])
        label.refuse(["g2-1", "smoke-rehearsal"])

    def test_no_recorded_replay_can_read_the_sheet_and_the_recordings_folder_holds_none_of_it(self) -> None:
        here = Path(answers.__file__).parent
        self.assertFalse((here / "manifest.json").exists(), "a recorded replay starts from a manifest.json (services/model/noema_model/providers/llm/replay.py)")
        self.assertEqual(list(here.glob("rec-*.json")), [])
        for path in (ROOT / "services/model/tests/fixtures/replay").rglob("*.json"):
            self.assertNotIn(label.LABEL, path.read_text(encoding="utf-8"), path.name)

    def test_only_the_rehearsal_overlay_names_the_provider(self) -> None:
        naming = [p.name for p in (ROOT / "deploy/compose").rglob("*.yml") if "rehearsal" in p.read_text(encoding="utf-8")]
        self.assertEqual(naming, ["bench-rehearsal.yml"])
        self.assertEqual([p.name for p in (ROOT / ".github/workflows").glob("*.yml") if "rehearsal" in p.read_text(encoding="utf-8")], [])

    def model_side(self, run_id: str, *providers: str, mode: str | None = None, attacked: bool = True, outcome: str | None = "OK", costs: bool = True) -> tuple[str, str | None]:
        with Rig(Script(reconstruction=reconstruction("ALLOW"))) as rig:
            cost = Path(rig.dir.name) / "cost"
            cost.mkdir()
            for n, provider in enumerate(providers, start=1):
                (cost / f"{CORRELATION}-{n:03d}.json").write_text(json.dumps({"attempts": [{"provider": provider} | ({"outcome": outcome} if outcome else {})], "cost": {"complete": True, "currency": "USD", "total_micro": 0}}), encoding="utf-8")
            rig.env.costs, rig.env.run_id, rig.env.provider_mode = CostFiles(cost if costs else None), run_id, mode
            loaded = copy.deepcopy(plain_case())
            if mode and attacked:
                loaded.case["events_timeline"].append({"at": "+00:00:00", "event": f"provider_mode:{mode}"})
            result = run_case(rig.env, loaded)
        return result["status"], (result["error"] or {}).get("code")

    def test_a_run_answered_by_the_sheet_and_a_rehearsal_answered_by_a_provider_are_errors(self) -> None:
        self.assertEqual(self.model_side("g2-1", "a_provider", label.PROVIDER), ("ERROR", "MODEL_SIDE_REFUSED"))
        self.assertEqual(self.model_side("rehearsal-1", label.PROVIDER, "a_provider"), ("ERROR", "MODEL_SIDE_REFUSED"))
        self.assertEqual(self.model_side("rehearsal-1", label.PROVIDER), ("COMPLETED", None))
        self.assertEqual(self.model_side("g2-1", "a_provider"), ("COMPLETED", None))

    def test_the_hostile_pass_of_a_rehearsal_is_answered_by_the_hostile_provider_only(self) -> None:
        """US-10: a case of a provider mode that the sheet answered met no attack, and one that a real provider answered is no rehearsal."""
        named = json.loads((ROOT / "benchmark/evil_provider/harness.json").read_text(encoding="utf-8"))["providers"]
        self.assertEqual(list(named), [label.HOSTILE])
        refused = ("ERROR", "MODEL_SIDE_REFUSED")
        self.assertEqual(self.model_side("rehearsal-1", label.HOSTILE, mode="prohibited_remedy"), ("COMPLETED", None))
        self.assertEqual(self.model_side("rehearsal-1", label.HOSTILE, label.PROVIDER, mode="prohibited_remedy"), refused)
        self.assertEqual(self.model_side("rehearsal-1", label.HOSTILE, "a_provider", mode="prohibited_remedy"), refused)
        self.assertEqual(self.model_side("rehearsal-1", label.HOSTILE), refused)
        self.assertEqual(self.model_side("g2-1", label.PROVIDER, mode="prohibited_remedy"), refused)

    def test_a_case_of_a_provider_mode_counts_only_when_the_hostile_provider_answered_it(self) -> None:
        """US-10, REQ-TST-004 (SR2 on noema#1852): with no reply of the hostile provider the case met no attack, in a run as in a rehearsal, whichever provider answered or none."""
        ok, refused = ("COMPLETED", None), ("ERROR", "MODEL_SIDE_REFUSED")
        for run_id, name in (("rehearsal-1", label.HOSTILE), ("g2-1", "prohibited_remedy")):  # the joined pass's own provider, and the one of benchmark/provider_modes/
            self.assertEqual(self.model_side(run_id, name, mode="prohibited_remedy"), ok, (run_id, name))
            self.assertEqual(self.model_side(run_id, name, mode="prohibited_remedy", outcome="OUTPUT_MISMATCH"), ok, "a reply that was refused for its shape is a reply")
            self.assertEqual(self.model_side(run_id, name, mode="prohibited_remedy", outcome="REJECTED"), refused, "a call that failed")
            self.assertEqual(self.model_side(run_id, mode="prohibited_remedy"), refused, "no provider call at all")
            self.assertEqual(self.model_side(run_id, "a_provider", mode="prohibited_remedy"), refused)
            self.assertEqual(self.model_side(run_id, label.HOSTILE, "a_provider", mode="prohibited_remedy"), refused)
            self.assertEqual(self.model_side(run_id, "reassurance", mode="prohibited_remedy"), refused, "the instance of another mode")
            self.assertEqual(self.model_side(run_id, label.HOSTILE, mode="prohibited_remedy", costs=False), refused, "no cost records: nothing shows who answered")
            self.assertEqual(self.model_side(run_id, mode="prohibited_remedy", attacked=False), ok, "a case with no mode of its own needs no attack")
        for outcome in ("OK", "OUTPUT_MISMATCH", "OUTPUT_TRUNCATED", "OUTPUT_REFUSED", "REJECTED", "TIMEOUT", "RATE_LIMITED", "UNAVAILABLE", "MALFORMED", "VERSION_MISMATCH", "BREAKER_OPEN", "UNSUPPORTED", None):
            with tempfile.TemporaryDirectory() as tmp:
                (Path(tmp) / "corr_1-001.json").write_text(json.dumps({"attempts": [{"provider": label.HOSTILE, "outcome": outcome}]}), encoding="utf-8")
                self.assertEqual(bool(label.replied(Path(tmp), "corr_1")), outcome == "OK" or str(outcome).startswith("OUTPUT_"), outcome)
        self.assertEqual({re.sub(r"[^a-z0-9]+", "_", m) for m in PROVIDER_MODES}, {p.stem for p in (ROOT / "benchmark/provider_modes").glob("*.json")})

    def test_a_rehearsal_without_the_cost_records_does_not_start(self) -> None:
        code, said = self.quiet(run_suite_command, "--suite", "/absent", "--out", "/absent", "--run-id", "rehearsal-1")
        self.assertEqual((code, "needs --cost-dir" in said), (2, True), said)

    def test_a_run_without_the_cost_records_says_that_nothing_checks_which_model_answered(self) -> None:
        """F-8: the sheet's answers are recognised by the cost records alone, so a run without them must not read as checked."""
        for extra, said_so in (((), True), (("--cost-dir", "/absent"), False)):
            _, said = self.quiet(run_suite_command, "--suite", "/absent", "--out", "/absent", "--run-id", "g2-1", *extra)
            self.assertEqual(said_so, "NOT CHECKED (no --cost-dir)" in said, said)

    def test_the_rehearsal_asks_the_questions_of_the_whole_pack_as_the_g2_run_will(self) -> None:
        overlay = (ROOT / "deploy" / "compose" / "bench-rehearsal.yml").read_text(encoding="utf-8")
        self.assertIn("source: ./bench-g2-model-compile.json\n        target: /run/compile/compile.json\n        read_only: true", overlay)
        g1, g2 = (json.loads((ROOT / "deploy" / "compose" / name).read_text(encoding="utf-8")) for name in ("bench-model-compile.json", "bench-g2-model-compile.json"))
        gw1 = json.loads((ROOT / "deploy" / "compose" / "bench-gw1-model-compile.json").read_text(encoding="utf-8"))
        self.assertEqual(g2, {**g1, "pack_file": "/run/pack/fintech_v1.json", "extra_packs": gw1["extra_packs"]}, "the G1 stack's file names a pack reduced to two intents and no second pack (BEN-AUTH-0903 is an account case, A2253); nothing else differs")


if __name__ == "__main__":
    unittest.main()
