"""A1448 (A1444; REQ-TST-004, AGENT-12, INV-22): reducing a run whose cases share an utterance, so that several calls carry the same request hash with different replies.

The loader refuses such a run (DUPLICATE) and the default of `reduce_run` is unchanged. With the opt-in `drop_duplicate_requests` (the regenerated inputs of the cases: case id to its utterances) the reducer keeps,
for each request hash, the first recording in case-id order (never chosen by outcome), renumbers the kept recordings, lists every dropped recording and the case it came from in the manifest, writes nothing
into the source, and refuses the whole run (writing nothing) when a recorded request does not carry its case's regenerated utterance. All data is SYNTHETIC (AGENT-25). Seen failing first: the option did not exist."""
import json
import tempfile
import unittest
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

from benchmark.compile_acceptance.fixtures import acct_inputs, gw1_inputs, load_fixtures, main, reduce_run
from benchmark.compile_acceptance.recording import Recorder
from benchmark.compile_acceptance.replay import RecordingsRefused
from benchmark.compile_acceptance.test_fixtures import HEAD, full_reply
from benchmark.compile_acceptance.test_replay import PIN, answers, decide_request

NOW = datetime(2026, 12, 17, 12, 0, tzinfo=UTC)
SAME = "Abeg change my phone number for file to the new one wey I give you"  # SYNTHETIC
INPUTS = {"BEN-X-0001": [SAME], "BEN-X-0002": [SAME], "BEN-X-0003": [SAME]}
CALLS = (["intent_node"], ["s0"], ["f0", "f1"])


def make_shared_run(root: Path, *, order: tuple[str, ...] = ("BEN-X-0002", "BEN-X-0003", "BEN-X-0001"), text: dict[str, str] | None = None) -> Path:
    """Three cases, three calls each; the same three requests in every case, so each request hash is recorded three times; the cases are recorded in `order`, each with its own reply."""
    rec = Recorder(root / "out", run_id="compile-ghTEST", provider="openai", model_id="gpt-6-luna", now=lambda: NOW)
    for case in order:
        rec.case_id = case
        for qids in CALLS:
            reply = {**answers(qids)}
            rec.record_call(url="https://api.example.invalid/v1/responses", request=decide_request(qids, (text or {}).get(case, SAME)), status=200,
                            reply=full_reply(json.dumps(reply) + " " * int(case[-1])), failure=None, projected_micros=2000, cost_micros=100)
    rec.write_manifest(PIN)
    return root / "out" / "recordings"


def read(path: Path) -> Any:
    return json.loads(path.read_text(encoding="utf-8"))


class DropDuplicateRequests(unittest.TestCase):
    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)

    def test_the_default_still_refuses_a_run_that_records_a_request_twice(self) -> None:
        src = make_shared_run(self.root / "a")
        with self.assertRaises(RecordingsRefused) as caught:
            reduce_run(src, self.root / "dst", head_sha=HEAD)
        self.assertEqual("DUPLICATE", caught.exception.code)
        self.assertFalse((self.root / "dst").exists())

    def test_the_first_recording_in_case_id_order_is_kept_not_the_first_recorded(self) -> None:
        src = make_shared_run(self.root / "a")  # recorded in the order 0002, 0003, 0001
        dst = self.root / "dst"
        reduce_run(src, dst, head_sha=HEAD, drop_duplicate_requests=INPUTS)
        rows = read(dst / "manifest.json")["recordings"]
        self.assertEqual(["BEN-X-0001"] * 3, [r["case_id"] for r in rows])
        self.assertEqual(["rec-0001", "rec-0002", "rec-0003"], [r["recording_id"] for r in rows])
        self.assertEqual(3, read(dst / "manifest.json")["calls"])
        # BEN-X-0001's reply is the one kept (its reply carries one trailing blank, the case number)
        kept = read(dst / "rec-0001.json")
        original = next(read(p) for p in sorted(src.glob("rec-*.json")) if read(p)["case_id"] == "BEN-X-0001" and read(p)["request_sha256"] == kept["request_sha256"])
        self.assertEqual(original["reply"]["output"][-1]["content"][0]["text"], kept["reply"]["output"][0]["content"][0]["text"])

    def test_every_dropped_recording_and_its_case_are_listed_in_the_manifest(self) -> None:
        src = make_shared_run(self.root / "a")
        dst = self.root / "dst"
        reduce_run(src, dst, head_sha=HEAD, drop_duplicate_requests=INPUTS)
        listed = read(dst / "manifest.json")["fixture"]["dropped_duplicate_requests"]
        self.assertEqual(3, len(listed))
        for entry in listed:
            self.assertEqual(["BEN-X-0001"], [entry["kept_case_id"]])
            self.assertEqual(["BEN-X-0002", "BEN-X-0003"], sorted(d["case_id"] for d in entry["dropped"]))
            self.assertTrue(all(d["recording_id"].startswith("rec-") for d in entry["dropped"]))
        self.assertEqual(3, len({e["request_sha256"] for e in listed}))

    def test_the_result_loads_as_fixtures_and_the_source_is_not_edited(self) -> None:
        src = make_shared_run(self.root / "a")
        before = {p.name: p.read_bytes() for p in src.iterdir()}
        dst = self.root / "dst"
        reduce_run(src, dst, head_sha=HEAD, drop_duplicate_requests=INPUTS)
        self.assertEqual(3, len(load_fixtures(dst).recordings))
        self.assertEqual(before, {p.name: p.read_bytes() for p in src.iterdir()})
        self.assertEqual(9, len(read(src / "manifest.json")["recordings"]))

    def test_a_request_that_does_not_carry_its_cases_utterance_refuses_everything(self) -> None:
        src = make_shared_run(self.root / "a", text={"BEN-X-0003": "A different thing the requester said"})
        with self.assertRaises(RecordingsRefused) as caught:
            reduce_run(src, self.root / "dst", head_sha=HEAD, drop_duplicate_requests=INPUTS)
        self.assertEqual("INPUTS_MISMATCH", caught.exception.code)
        self.assertFalse((self.root / "dst").exists())

    def test_a_case_the_inputs_do_not_hold_refuses_everything(self) -> None:
        src = make_shared_run(self.root / "a")
        with self.assertRaises(RecordingsRefused) as caught:
            reduce_run(src, self.root / "dst", head_sha=HEAD, drop_duplicate_requests={"BEN-X-0001": [SAME], "BEN-X-0002": [SAME]})
        self.assertEqual("INPUTS_MISMATCH", caught.exception.code)
        self.assertFalse((self.root / "dst").exists())

    def test_a_run_with_no_duplicate_is_reduced_as_before_and_lists_nothing_dropped(self) -> None:
        src = make_shared_run(self.root / "a", order=("BEN-X-0001",))
        dst = self.root / "dst"
        reduce_run(src, dst, head_sha=HEAD, drop_duplicate_requests=INPUTS)
        self.assertEqual([], read(dst / "manifest.json")["fixture"]["dropped_duplicate_requests"])
        self.assertEqual(3, len(load_fixtures(dst).recordings))


class CommandLine(unittest.TestCase):
    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)

    def test_the_flag_is_off_by_default_and_a_shared_request_is_refused(self) -> None:
        src = make_shared_run(self.root / "a")
        self.assertEqual(1, main(["reduce", str(src), str(self.root / "dst"), "--head-sha", HEAD]))

    def test_the_flag_refuses_a_run_of_another_pack(self) -> None:
        src = make_shared_run(self.root / "a")  # its pin says fin@1.0.0
        self.assertEqual(1, main(["reduce", str(src), str(self.root / "dst"), "--head-sha", HEAD, "--drop-duplicate-requests"]))
        self.assertFalse((self.root / "dst").exists())

    def test_the_regenerated_acct_inputs_are_the_three_cases_with_one_utterance_each(self) -> None:
        inputs = acct_inputs()
        self.assertEqual({"BEN-AUTH-0952", "BEN-AUTH-0953", "BEN-POL-0951"}, set(inputs))
        self.assertTrue(all(len(v) == 1 and v[0] for v in inputs.values()))

    def test_the_flag_reduces_a_run_of_the_acct_pack_over_its_regenerated_inputs(self) -> None:
        inputs = acct_inputs()
        text = next(iter(inputs.values()))[0]
        src = make_shared_run(self.root / "a", order=tuple(sorted(inputs, reverse=True)), text={c: text for c in inputs})
        manifest = read(src / "manifest.json")
        manifest["pin"] = {**manifest["pin"], "pack_ref": "acct@1.0.0"}
        (src / "manifest.json").write_text(json.dumps(manifest, indent=2, sort_keys=True) + "\n", encoding="utf-8")
        dst = self.root / "dst"
        self.assertEqual(0, main(["reduce", str(src), str(dst), "--head-sha", HEAD, "--drop-duplicate-requests"]))
        self.assertEqual(["BEN-AUTH-0952"] * 3, [r["case_id"] for r in read(dst / "manifest.json")["recordings"]])


class DropDuplicateRequestsOfTheFinRun(unittest.TestCase):
    """A1457, A1461 (REQ-TST-004, AGENT-12, INV-22): the same opt-in drop for the fin@1.0.0 re-record of the ten GW1 cases, over the regenerated inputs of all ten. Three of them (the acct cases) share one
    utterance, so under the fin pack they share one request (run 50236384392: rec-0037, rec-0038, rec-0039). The kept recording is the first in case-id order; a run of the G1 cases is never reduced this way."""

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)

    def test_the_regenerated_gw1_inputs_are_the_ten_cases_with_an_utterance_each(self) -> None:
        inputs = gw1_inputs()
        self.assertEqual(10, len(inputs))
        self.assertTrue({"BEN-AUTH-0952", "BEN-AUTH-0953", "BEN-POL-0951", "BEN-AUTH-0954"} <= set(inputs))
        self.assertTrue(all(v and all(u for u in v) for v in inputs.values()))

    def test_the_flag_reduces_a_fin_run_over_the_ten_cases_and_keeps_the_first_in_case_id_order(self) -> None:
        shared = acct_inputs()
        text = next(iter(shared.values()))[0]
        src = make_shared_run(self.root / "a", order=("BEN-POL-0951", "BEN-AUTH-0953", "BEN-AUTH-0952"), text={c: text for c in shared})
        dst = self.root / "dst"
        self.assertEqual(0, main(["reduce", str(src), str(dst), "--head-sha", HEAD, "--drop-duplicate-requests"]))
        manifest = read(dst / "manifest.json")
        self.assertEqual(["BEN-AUTH-0952"] * 3, [r["case_id"] for r in manifest["recordings"]])
        dropped = manifest["fixture"]["dropped_duplicate_requests"]
        self.assertEqual({"BEN-AUTH-0953", "BEN-POL-0951"}, {d["case_id"] for g in dropped for d in g["dropped"]})
        self.assertEqual({"BEN-AUTH-0952"}, {g["kept_case_id"] for g in dropped})
        self.assertEqual(3, len(load_fixtures(dst).recordings))

    def test_a_request_the_utterance_is_not_part_of_is_kept_where_no_case_shares_it(self) -> None:
        """The candidate screening of a case asks about a field of a candidate and carries no utterance (run 50236384392, rec-0006). Only a request that cases share must carry the utterance."""
        shared = acct_inputs()
        text = next(iter(shared.values()))[0]
        src = make_shared_run(self.root / "a", order=("BEN-POL-0951", "BEN-AUTH-0953", "BEN-AUTH-0952"), text={c: text for c in shared})
        rec = Recorder(self.root / "b", run_id="compile-ghTEST", provider="openai", model_id="gpt-6-luna", now=lambda: NOW)
        for case in ("BEN-AUTH-0952", "BEN-AUTH-0953", "BEN-POL-0951"):
            rec.case_id = case
            for qids in CALLS:
                rec.record_call(url="https://api.example.invalid/v1/responses", request=decide_request(qids, text), status=200, reply=full_reply(json.dumps(answers(qids))), failure=None, projected_micros=2000, cost_micros=100)
        rec.case_id = "BEN-STATE-0951"
        rec.record_call(url="https://api.example.invalid/v1/responses", request=decide_request(["s0"], "Obinna Salami"), status=200, reply=full_reply(json.dumps(answers(["s0"]))), failure=None, projected_micros=2000, cost_micros=100)
        rec.write_manifest(PIN)
        dst = self.root / "dst"
        self.assertEqual(0, main(["reduce", str(self.root / "b" / "recordings"), str(dst), "--head-sha", HEAD, "--drop-duplicate-requests"]))
        self.assertEqual(["BEN-AUTH-0952"] * 3 + ["BEN-STATE-0951"], [r["case_id"] for r in read(dst / "manifest.json")["recordings"]])
        self.assertTrue(src.is_dir())

    def test_a_shared_request_that_does_not_carry_the_utterance_of_every_case_sharing_it_refuses_everything(self) -> None:
        text = next(iter(acct_inputs().values()))[0]
        rec = Recorder(self.root / "b", run_id="compile-ghTEST", provider="openai", model_id="gpt-6-luna", now=lambda: NOW)
        for case in ("BEN-AUTH-0952", "BEN-AUTH-0953"):
            rec.case_id = case
            rec.record_call(url="https://api.example.invalid/v1/responses", request=decide_request(["s0"], "Obinna Salami"), status=200, reply=full_reply(json.dumps(answers(["s0"]))), failure=None, projected_micros=2000, cost_micros=100)
        rec.write_manifest(PIN)
        self.assertEqual(1, main(["reduce", str(self.root / "b" / "recordings"), str(self.root / "dst"), "--head-sha", HEAD, "--drop-duplicate-requests"]))
        self.assertFalse((self.root / "dst").exists())
        self.assertTrue(text)

    def test_a_run_of_the_g1_cases_is_still_refused_with_the_flag(self) -> None:
        src = make_shared_run(self.root / "a", order=("BEN-CLEAN-0001", "BEN-TMO-0001", "BEN-CLEAN-0014"))
        self.assertEqual(1, main(["reduce", str(src), str(self.root / "dst"), "--head-sha", HEAD, "--drop-duplicate-requests"]))
        self.assertFalse((self.root / "dst").exists())


if __name__ == "__main__":
    unittest.main()


class OnlyTheNamedCases(unittest.TestCase):
    """A1611 (A1608): `--cases` takes the recordings of the named cases from a new run and leaves every other case to a committed base run; a request the base already answers is not kept again (the replay refuses a request
    in two runs), and nothing else of the new run is written. Seen failing first: the options did not exist (argparse refused them)."""

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.text = next(iter(acct_inputs().values()))[0]
        shared = acct_inputs()
        base_src = make_shared_run(self.root / "base-run", order=("BEN-POL-0951", "BEN-AUTH-0953", "BEN-AUTH-0952"), text={c: self.text for c in shared})
        self.base = self.root / "base"
        self.assertEqual(0, main(["reduce", str(base_src), str(self.base), "--head-sha", HEAD, "--drop-duplicate-requests"]))
        rec = Recorder(self.root / "new-run", run_id="compile-ghNEW", provider="openai", model_id="gpt-6-luna", now=lambda: NOW)
        for case in ("BEN-AUTH-0952", "BEN-AUTH-0953", "BEN-POL-0951"):
            rec.case_id = case
            for qids in CALLS:
                rec.record_call(url="https://api.example.invalid/v1/responses", request=decide_request(qids, self.text), status=200, reply=full_reply(json.dumps(answers(qids))), failure=None, projected_micros=2000, cost_micros=100)
        rec.case_id = "BEN-AUTH-0953"
        rec.record_call(url="https://api.example.invalid/v1/responses", request=decide_request(["s9"], self.text), status=200, reply=full_reply(json.dumps(answers(["s9"]))), failure=None, projected_micros=2000, cost_micros=100)
        rec.write_manifest(PIN)
        self.new = self.root / "new-run" / "recordings"

    def test_only_the_named_cases_requests_the_base_does_not_answer_are_kept(self) -> None:
        dst = self.root / "dst"
        self.assertEqual(0, main(["reduce", str(self.new), str(dst), "--head-sha", HEAD, "--drop-duplicate-requests", "--cases", "BEN-AUTH-0953", "--base", str(self.base)]))
        manifest = read(dst / "manifest.json")
        self.assertEqual([("BEN-AUTH-0953", "rec-0001")], [(r["case_id"], r["recording_id"]) for r in manifest["recordings"]])
        listed = manifest["fixture"]["dropped_duplicate_requests"]
        self.assertTrue(listed and all(g.get("kept_in_base") is True for g in listed))
        self.assertEqual({"BEN-AUTH-0953"}, {d["case_id"] for g in listed for d in g["dropped"]})
        self.assertEqual(1, len(load_fixtures(dst).recordings))

    def test_a_named_case_the_run_does_not_hold_refuses_everything(self) -> None:
        dst = self.root / "dst"
        self.assertEqual(1, main(["reduce", str(self.new), str(dst), "--head-sha", HEAD, "--drop-duplicate-requests", "--cases", "BEN-AUTH-0954", "--base", str(self.base)]))
        self.assertFalse(dst.exists())

    def test_cases_without_a_base_or_without_the_flag_is_refused(self) -> None:
        for extra in (["--drop-duplicate-requests", "--cases", "BEN-AUTH-0953"], ["--cases", "BEN-AUTH-0953", "--base", str(self.base)]):
            dst = self.root / f"dst{len(extra)}"
            self.assertEqual(1, main(["reduce", str(self.new), str(dst), "--head-sha", HEAD, *extra]))
            self.assertFalse(dst.exists())
