"""BEN-12 (the G2 run, steps 3 and 4): what the model service would send for a set of inputs, found without sending it: the digest of every request, what a change does to them, what they would cost, and whether recordings answer them.
No provider is called and no key is read. SYNTHETIC. Written before the code and seen failing."""
import hashlib
import io
import json
import socket
import sys
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT))

from benchmark.compile_acceptance import __main__ as cli  # type: ignore[import-not-found,unused-ignore]  # noqa: E402
from benchmark.compile_acceptance import build, fixtures, requests  # type: ignore[import-not-found,unused-ignore]  # noqa: E402

G1_RECORDINGS = ROOT / "services" / "model" / "tests" / "fixtures" / "replay" / "g1-compile"


def invoke(*argv: str) -> tuple[int, str, str]:
    out, err = io.StringIO(), io.StringIO()
    with redirect_stdout(out), redirect_stderr(err):
        code = requests.main(list(argv))
    return code, out.getvalue(), err.getvalue()


def _no_network(*_: Any, **__: Any) -> Any:
    raise AssertionError("a network call")


class Requests(unittest.TestCase):
    tmp: Path
    made: tuple[int, str, str]
    doc: Any

    @classmethod
    def setUpClass(cls) -> None:
        folder = tempfile.TemporaryDirectory()
        cls.addClassCleanup(folder.cleanup)
        cls.tmp = Path(folder.name)
        connect, socket.create_connection = socket.create_connection, _no_network
        try:
            cls.made = invoke("hashes", "--suite", "g2", "--out", str(cls.tmp / "g2.json"))
        finally:
            socket.create_connection = connect
        cls.doc = json.loads((cls.tmp / "g2.json").read_text(encoding="utf-8"))

    def changed(self, change: Any) -> str:
        doc = json.loads(json.dumps(self.doc))
        change(doc)
        path = self.tmp / "changed.json"
        path.write_text(json.dumps(doc), encoding="utf-8")
        return str(path)

    def test_every_g2_case_has_its_requests_and_nothing_was_sent(self) -> None:
        self.assertEqual(self.made[0], 0, self.made[2])
        self.assertEqual(self.doc["label"], "SYNTHETIC REHEARSAL")
        for case_id, rows in self.doc["cases"].items():
            self.assertGreaterEqual(len(rows), 6, case_id)
            self.assertTrue(all(len(r["request_sha256"]) == 71 and r["asks"] for r in rows), case_id)
        self.assertNotIn("utterance", json.dumps(self.doc), "digests and question names only")

    def test_the_same_tree_gives_the_same_digests(self) -> None:
        self.assertEqual(invoke("hashes", "--suite", "g2", "--out", str(self.tmp / "again.json"))[0], 0)
        code, out, _ = invoke("compare", str(self.tmp / "g2.json"), str(self.tmp / "again.json"))
        self.assertEqual((code, "no model request changed" in out), (0, True), out)

    def test_a_changed_request_is_named_with_its_case_and_question(self) -> None:
        def change(doc: Any) -> None:
            doc["cases"]["BEN-AMB-0001"][0]["request_sha256"] = "sha256:" + "0" * 64
        code, out, _ = invoke("compare", str(self.tmp / "g2.json"), self.changed(change))
        self.assertEqual(code, 1)
        self.assertIn("BEN-AMB-0001", out)
        self.assertIn(self.doc["cases"]["BEN-AMB-0001"][0]["asks"], out)
        code, _, _ = invoke("compare", str(self.tmp / "g2.json"), self.changed(lambda doc: doc["cases"].pop("BEN-AMB-0001")))
        self.assertEqual(code, 1, "a case that is gone is a difference")

    def test_the_cost_says_the_most_it_can_be_what_was_spent_and_the_room(self) -> None:
        worst = sum(r["projected_micros"] for rows in self.doc["cases"].values() for r in rows)
        code, out, _ = invoke("cost", str(self.tmp / "g2.json"), "--prior-spent-micros", "2800000")
        room = 5_000_000 - 2_800_000
        self.assertEqual(code, 0 if worst <= room else 1)
        for number in (worst, 2_800_000, room):
            self.assertIn(str(number), out)
        self.assertIn("no provider was called", out)
        code, out, _ = invoke("cost", str(self.tmp / "g2.json"), "--prior-spent-micros", "4999999")
        self.assertEqual((code, "DOES NOT FIT" in out), (1, True))
        self.assertEqual(invoke("cost", str(self.tmp / "g2.json"), "--prior-spent-micros", "326692")[0], 2, "a run may not start from an unknown spend")
        self.assertEqual(invoke("cost", str(self.tmp / "g2.json"), "--prior-spent-micros", "2800000", "--cap-usd", "6")[0], 2, "the cap is the Founders'")

    def test_recordings_are_checked_request_by_request(self) -> None:
        code, out, _ = invoke("covered", "--suite", "g1", "--recordings", str(G1_RECORDINGS), "--compile-config", str(ROOT / "deploy" / "compose" / "bench-model-compile.json"))
        self.assertEqual((code, "5 of 5 cases" in out), (0, True), out)
        code, out, _ = invoke("covered", "--suite", "g2", "--recordings", str(G1_RECORDINGS))
        self.assertEqual(code, 1)
        self.assertIn("BEN-AMB-0001", out)
        self.assertEqual(invoke("covered", "--suite", "g2", "--recordings", str(self.tmp / "none"))[0], 2, "no recordings: nothing is covered")

    def test_the_paid_run_of_g2_makes_exactly_these_requests(self) -> None:
        """The whole run of `--g2`, with the sheet in the provider's place: each request it would pay for is one the dry run priced, and the run is named G2 in its record."""
        asked: list[str] = []

        class Sheet(requests.Sheet):  # type: ignore[misc]
            async def post(self, url: str, headers: Any, body: bytes, timeout_s: float, max_bytes: int) -> Any:
                asked.append("sha256:" + hashlib.sha256(body).hexdigest())
                return await super().post(url, headers, body, timeout_s, max_bytes)

        out = self.tmp / "run"
        argv = ["--g2", "--pack-ref", "fin@1.0.0", "--provider", "openai", "--hard-stop-usd", "5", "--prior-spent-micros", "2800000", "--out", str(out), "--run-id", "g2-check"]
        with redirect_stdout(io.StringIO()):
            code = cli.main(argv, {"OPENAI_API_KEY": "synthetic-not-a-key"}, lambda dry, env, guard, recorder, args: build.build_backend(False, env, guard, recorder, args, inner=Sheet()))
        self.assertEqual(code, 0)
        self.assertEqual(sorted(asked), sorted(r["request_sha256"] for rows in self.doc["cases"].values() for r in rows))
        self.assertIn("## G2 cases (every one must be recorded)", (out / "summary.md").read_text(encoding="utf-8"))
        with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
            cli.main([*argv, "--g1"], {})
        fixture = self.tmp / "fixture"  # the recordings become replay fixtures as the reducer's own command makes them, and then answer every case
        with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()) as err:
            code = fixtures.main(["reduce", str(out / "recordings"), str(fixture), "--head-sha", "a" * 40, "--g2"])
        self.assertEqual((code, err.getvalue()), (0, ""))
        code, text, _ = invoke("covered", "--suite", "g2", "--recordings", str(fixture))
        self.assertEqual((code, "45 of 45 cases" in text), (0, True), text)


if __name__ == "__main__":
    unittest.main()
