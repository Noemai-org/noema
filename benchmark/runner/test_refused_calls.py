"""A1001: the run's artifact says which call was refused, so each refusal can be mapped to the composition. REQ-BEN-001, REQ-TST-006.

`refused-calls.jsonl` holds one line per refused (non-2xx) call: `case_id`, `method`, `path`, `status`, and nothing else. `path` is redacted: only the words of the routes themselves are kept, every other
segment is `{redacted}` and the query is dropped. SYNTHETIC."""
import json
import unittest
from pathlib import Path
from typing import Any

from benchmark.oracle_client.transport import HttpError, JsonClient, redacted_path
from benchmark.runner.run import run_case, run_suite
from benchmark.runner.suite import Suite
from benchmark.runner.test_run import Rig, plain_case, suite
from benchmark.runner.test_suite import suite_dir
from benchmark.runner.testdata import USER_TOKEN, Script

Json = dict[str, Any]


class RedactionTest(unittest.TestCase):
    def test_every_identifier_token_account_number_and_query_value_is_removed(self) -> None:
        cases = {
            "/v1/conversations": "/v1/conversations",
            "/v1/conversations/conv_0001/messages": "/v1/conversations/{redacted}/messages",
            "/v1/investigations/inv_9f8e": "/v1/investigations/{redacted}",
            "/v1/reconstructions/corr_synth0001?token=eyJhbGciOi.payload.sig&account=0123456789": "/v1/reconstructions/{redacted}",
            "/v1/confirmations/0b7c2b0e-6d0a-4f0e-9d59-000000000001": "/v1/confirmations/{redacted}",
            "/v1/admin/tenants/ten_alpha/kill-switch": "/v1/admin/tenants/{redacted}/kill-switch",
            "/v1/accounts/0123456789": "/v1/{redacted}/{redacted}",
            "/truth/v1/commands?after_seq=17&limit=100": "/truth/v1/commands",
            "/control/v1/webhooks/run1%3ABEN-TMO-0009%3Asettlement_updated/replay": "/control/v1/webhooks/{redacted}/replay",
            "/v1/conversations/eyJhbGciOiJFUzI1NiJ9/events#frag=0123456789": "/v1/conversations/{redacted}/events",
        }
        for concrete, expected in cases.items():
            with self.subTest(path=expected):
                self.assertEqual(expected, redacted_path(concrete))


class RefusedCallsArtifactTest(unittest.TestCase):
    def _lines(self, out: Path) -> list[Json]:
        return [json.loads(line) for line in (out / "refused-calls.jsonl").read_text(encoding="utf-8").splitlines()]

    def _run(self, rig: Rig, out: Path) -> None:
        lc = plain_case()
        full = suite()
        run_suite(rig.env, Suite(full.root, full.manifest, [lc], []), out, commit_sha=None, providers=[], suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes())

    def test_a_refused_first_input_is_recorded_though_the_case_never_got_a_correlation(self) -> None:
        with Rig(Script(start_status=404)) as rig:
            out = Path(rig.dir.name) / "out"
            self._run(rig, out)
            self.assertEqual([{"case_id": plain_case().case["case_id"], "method": "POST", "path": "/v1/conversations", "status": 404}], self._lines(out))
            self.assertNotIn(USER_TOKEN, (out / "refused-calls.jsonl").read_text(encoding="utf-8"))

    def test_a_refused_poll_is_recorded_with_the_identifier_redacted(self) -> None:
        with Rig() as rig:
            out = Path(rig.dir.name) / "out"
            real = rig.env.api.investigation
            rig.env.api.investigation = lambda token, _id: real(token, "inv_9999")  # type: ignore[method-assign, assignment]
            self._run(rig, out)
            self.assertEqual([("GET", "/v1/investigations/{redacted}", 404)], [(x["method"], x["path"], x["status"]) for x in self._lines(out)])
            self.assertNotIn("inv_9999", (out / "refused-calls.jsonl").read_text(encoding="utf-8"))

    def test_a_refused_event_stream_is_recorded(self) -> None:
        with Rig(token="wrong-token") as rig:
            from benchmark.oracle_client.transport import TransportError, collect_refusals
            with collect_refusals() as refused:
                with self.assertRaises(TransportError):
                    rig.env.api.events("wrong-token", "conv_0001", timeout_s=2)
            self.assertEqual([{"method": "GET", "path": "/v1/conversations/{redacted}/events", "status": 401}], refused)

    def test_a_run_with_no_refusal_writes_an_empty_record_and_a_case_outside_a_run_records_nothing(self) -> None:
        with Rig() as rig:
            out = Path(rig.dir.name) / "out"
            self._run(rig, out)
            self.assertEqual([], self._lines(out))
        with Rig(Script(start_status=404)) as rig:
            with self.assertRaises(HttpError):
                JsonClient(rig.noema.url, token=USER_TOKEN).request("GET", "/v1/nowhere")
            self.assertEqual("ERROR", run_case(rig.env, plain_case())["status"])
            self.assertEqual(["/v1/conversations"], [x["path"] for x in rig.env.refused])


if __name__ == "__main__":
    unittest.main()
