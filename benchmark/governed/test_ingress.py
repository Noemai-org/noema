"""BEN-36: the soak's ingress calls. Each write goes through the normal ingress (POST /v1/conversations, A1014) as the bench tenant's customer, with a UUID request id derived from the seed and the write; the Record
is read with an audit session; what the target shows comes from an observer, and with no observer the command refuses (exit 3) before it sends anything. SYNTHETIC. REQ-TST-012; A1014, A1015, A1046."""
import contextlib
import io
import tempfile
import unittest
import uuid
from pathlib import Path
from typing import Any

from benchmark.governed.ingress import BENCH_PRINCIPAL, IngressDriver, missing_pieces
from benchmark.governed.soak import utterance, writes, main
from benchmark.runner.api import Conversation, NotSettled

Json = dict[str, Any]
SEED = 20261207


class FakeApi:
    def __init__(self, state: str = "COMPLETED", confirmation: str | None = None) -> None:
        self.calls: list[tuple[str, ...]] = []
        self.state, self.confirmation = state, confirmation

    def start(self, token: str, request_id: str, text: str, locale_hint: str | None = None) -> Conversation:
        self.calls.append(("start", token, request_id, text))
        return Conversation("inv_1", "conv_1", "RECEIVED", "corr_1")

    def wait_settled(self, token: str, investigation_id: str, **_: Any) -> str:
        self.calls.append(("settle", token, investigation_id))
        if self.state == "NEVER":
            raise NotSettled("still EXECUTING")
        return self.state

    def events(self, token: str, conversation_ref: str, *, timeout_s: float) -> list[tuple[str, Json]]:
        return [("confirmation", {"confirmation_request_id": self.confirmation})] if self.confirmation else []

    def confirmation_id(self, events: list[tuple[str, Json]]) -> str | None:
        return str(events[0][1]["confirmation_request_id"]) if events else None

    def confirm(self, token: str, confirmation_request_id: str, request_id: str, response: str) -> str:
        self.calls.append(("confirm", token, confirmation_request_id, request_id, response))
        return "COMPLETED"

    def reconstruction(self, token: str, correlation_id: str) -> Json:
        self.calls.append(("reconstruction", token, correlation_id))
        return {"events": []}


class Sessions:
    def token_for(self, principal_id: str, roles: list[str]) -> str:
        return f"tok:{principal_id}:{','.join(roles)}"


def observer(write: Any, conversation: Conversation, reconstruction: Json) -> Json:
    return {"seen": write.write_id, "correlation": conversation.correlation_id}


class Driver(unittest.TestCase):
    write = writes(SEED, 5)[3]

    def drive(self, api: FakeApi, seed: int = SEED) -> Json:
        return IngressDriver(api, Sessions(), observer, seed=seed, timeout_s=5, poll_s=0)(self.write)

    def test_the_write_goes_through_the_normal_ingress_as_the_bench_customer_with_a_uuid_request_id(self) -> None:
        api = FakeApi()
        self.drive(api)
        start = api.calls[0]
        self.assertEqual(start[:2], ("start", f"tok:{BENCH_PRINCIPAL}:customer"))
        self.assertEqual(str(uuid.UUID(start[2])), start[2])
        self.assertEqual(start[3], utterance(self.write))

    def test_the_request_id_is_the_same_for_the_same_seed_and_write_and_differs_otherwise(self) -> None:
        a, b, c = FakeApi(), FakeApi(), FakeApi()
        self.drive(a)
        self.drive(b)
        self.drive(c, seed=SEED + 1)
        self.assertEqual(a.calls[0][2], b.calls[0][2])
        self.assertNotEqual(a.calls[0][2], c.calls[0][2])

    def test_the_record_is_read_with_an_audit_session_and_the_observer_decides_what_was_seen(self) -> None:
        api = FakeApi()
        found = self.drive(api)
        record = [c for c in api.calls if c[0] == "reconstruction"][0]
        self.assertTrue(record[1].endswith(":audit"))
        self.assertNotIn(BENCH_PRINCIPAL, record[1])
        self.assertEqual(found, {"seen": self.write.write_id, "correlation": "corr_1"})

    def test_a_confirmation_the_write_asks_for_is_accepted_once_with_its_own_request_id(self) -> None:
        api = FakeApi(state="AWAITING_CONFIRMATION", confirmation="cfr_1")
        self.drive(api)
        confirms = [c for c in api.calls if c[0] == "confirm"]
        self.assertEqual(len(confirms), 1)
        self.assertEqual(confirms[0][2], "cfr_1")
        self.assertEqual(confirms[0][4], "ACCEPT")
        self.assertNotEqual(confirms[0][3], api.calls[0][2])

    def test_a_write_that_never_settles_raises_and_is_never_read_as_done(self) -> None:
        api = FakeApi(state="NEVER")
        with self.assertRaises(NotSettled):
            self.drive(api)
        self.assertFalse([c for c in api.calls if c[0] == "reconstruction"])


class Refusal(unittest.TestCase):
    def test_the_missing_pieces_are_named_with_route_file_owner_and_pr(self) -> None:
        text = "\n".join(missing_pieces(None))
        for needle in ("EXE-15", "OUT-06", "gwsyn.cap", "manifest", "#1166", "#1186"):
            self.assertIn(needle, text)

    def test_the_loader_is_named_as_missing_and_gwsyns_manifest_as_present(self) -> None:  # A1141
        text = "\n".join(missing_pieces(None))
        self.assertIn("gwsyn/manifest.v1.json", text)
        self.assertIn("NOEMA_PACK_SET_ROOT", text)
        self.assertNotIn("gwsyn has none", text)
        self.assertTrue((Path(__file__).resolve().parents[2] / "packs/benchmark/gwsyn/manifest.v1.json").is_file())

    def test_with_an_observer_that_exists_nothing_about_the_observer_is_missing(self) -> None:
        self.assertFalse([m for m in missing_pieces(observer) if "observer" in m])

    def test_the_command_without_an_observer_exits_3_sends_nothing_and_writes_no_report(self) -> None:
        with tempfile.TemporaryDirectory() as folder, contextlib.redirect_stdout(io.StringIO()) as out:
            report = Path(folder) / "report.md"
            code = main(["--seed", "1", "--n", "3000", "--readyz-url", "http://synthetic.invalid/readyz", "--ready-timeout-s", "1", "--api-url", "http://synthetic.invalid",
                         "--session-dir", folder, "--out", str(report)], status=lambda: 200)
            self.assertEqual(code, 3)
            self.assertFalse(report.exists())
            self.assertIn("refused", out.getvalue())


if __name__ == "__main__":
    unittest.main()
