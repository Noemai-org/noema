"""BEN-03, A667, A682, A758: the three webhook kinds `destination_credited`, `replayed` and `forged_signature` (REQ-API-008, REQ-TST-006, REQ-BEN-002; AGENT-12). SYNTHETIC.

- `destination_credited` is delivered through the sender like the other genuine kinds;
- `replayed` is one genuine delivery and then the sender's replay of the same id;
- `forged_signature` is signed in the harness with a key the receiver does not hold and posted to the relay itself. Only the relay's own refusal is the expected outcome; an acceptance is its own failure."""
import base64
import hashlib
import hmac
import json
import os
import shutil
import socket
import subprocess
import tempfile
import threading
import time
import unittest
import urllib.request
from contextlib import redirect_stdout
from email.utils import formatdate
from http.server import BaseHTTPRequestHandler, HTTPServer
from io import StringIO
from pathlib import Path
from typing import Any
from urllib.parse import quote

from benchmark.runner.__main__ import main
from benchmark.runner.control import WebhookSenderControl
from benchmark.runner.drivers import driven
from benchmark.runner.run import run_case
from benchmark.runner.test_event_drivers import Sender, with_sender
from benchmark.runner.test_run import Rig, plain_case, with_timeline
from benchmark.runner.test_suite import suite_dir
from benchmark.runner.test_webhooks import Fake
from benchmark.runner.webhooks import ForgeryAccepted, SignedWebhooks, WebhookNotDelivered, forge, read_payloads

PAYLOADS = {kind: {"synthetic_marker": kind} for kind in ("destination_credited", "replayed", "forged_signature")}
REFUSAL = {"error": "delivery_refused"}
ROOT = Path(__file__).resolve().parents[2]


class Relay:
    """A stand-in answer for the relay's `POST /webhooks`, for the answers a real relay cannot be made to give."""

    def __init__(self, status: int = 400, body: Any = None, skew_s: int = 0) -> None:
        self.seen: list[tuple[str, dict[str, str], bytes]] = []
        outer = self
        reply = REFUSAL if body is None else body

        class Handler(BaseHTTPRequestHandler):
            def do_POST(self) -> None:  # noqa: N802
                raw = self.rfile.read(int(self.headers.get("Content-Length") or 0))
                outer.seen.append((self.path, {k.lower(): v for k, v in self.headers.items()}, raw))
                data = json.dumps(reply).encode()
                self.send_response_only(status)
                self.send_header("Date", formatdate(time.time() + skew_s, usegmt=True))
                if 300 <= status < 400:
                    self.send_header("Location", "/elsewhere")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def do_GET(self) -> None:  # noqa: N802
                outer.seen.append((self.path, {}, b""))
                self.send_response(200)
                self.send_header("Content-Length", "0")
                self.end_headers()

            def log_message(self, *args: Any) -> None:
                return

        self.server = HTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self.server.server_port}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def close(self) -> None:
        self.server.shutdown()
        self.server.server_close()


class Base(unittest.TestCase):
    def genuine(self, status: int = 200, body: dict[str, Any] | None = None) -> Fake:
        fake = Fake(status, body)
        self.addCleanup(fake.close)
        return fake

    def relay(self, status: int = 400, body: Any = None, skew_s: int = 0) -> Relay:
        relay = Relay(status, body, skew_s)
        self.addCleanup(relay.close)
        return relay

    def sender(self, fake: Fake, relay_url: str | None = None, payloads: dict[str, Any] | None = None) -> SignedWebhooks:
        return SignedWebhooks(WebhookSenderControl(fake.url, "bench-secret"), PAYLOADS if payloads is None else payloads, "run-7", relay_url=relay_url)


class Kinds(Base):
    def test_the_two_genuine_kinds_are_driven_with_a_sender_and_forgery_only_when_named(self) -> None:
        for name in ("destination_credited", "replayed"):
            self.assertTrue(driven(f"webhook:{name}", webhooks=True), name)
            self.assertFalse(driven(f"webhook:{name}"), name)
        self.assertFalse(driven("webhook:forged_signature", webhooks=True))
        self.assertTrue(driven("webhook:forged_signature", webhooks=frozenset({"forged_signature"})))
        self.assertFalse(driven("webhook:replayed", webhooks=frozenset({"forged_signature"})))
        self.assertFalse(driven("webhook:invented", webhooks=frozenset({"invented"})))

    def test_a_sender_names_only_the_kinds_it_can_drive(self) -> None:
        fake = self.genuine()
        self.assertEqual(self.sender(fake).kinds, {"destination_credited", "replayed"})
        self.assertEqual(self.sender(fake, "http://127.0.0.1:1").kinds, set(PAYLOADS))
        self.assertEqual(self.sender(fake, "http://127.0.0.1:1", {"replayed": {"a": 1}}).kinds, {"replayed"})

    def test_with_no_sender_only_a_forgery_can_be_sent(self) -> None:
        alone = SignedWebhooks(None, PAYLOADS, "run-7", relay_url="http://127.0.0.1:1")
        self.assertEqual(alone.kinds, {"forged_signature"})
        with self.assertRaises(WebhookNotDelivered):
            alone.deliver("BEN-A-0001", "destination_credited")

    def test_the_payload_file_takes_all_five_kinds(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            path = Path(d) / "p.json"
            everything = {**PAYLOADS, "settlement_updated": {"a": 1}, "reversal_posted": {"a": 1}}
            path.write_text(json.dumps(everything), encoding="utf-8")
            self.assertEqual(read_payloads(path), everything)


class Genuine(Base):
    def test_destination_credited_is_one_delivery_of_the_given_object(self) -> None:
        fake = self.genuine()
        self.sender(fake).deliver("BEN-A-0001", "destination_credited")
        self.assertEqual([(s[1], s[2]) for s in fake.seen], [("/control/v1/webhooks/deliver", {"message_id": "run-7:BEN-A-0001:destination_credited", "payload": PAYLOADS["destination_credited"]})])

    def test_replayed_is_a_delivery_and_then_a_replay_of_the_same_id(self) -> None:
        fake = self.genuine()
        self.sender(fake).deliver("BEN-A-0001", "replayed")
        message_id = "run-7:BEN-A-0001:replayed"
        self.assertEqual([s[1] for s in fake.seen], ["/control/v1/webhooks/deliver", f"/control/v1/webhooks/{quote(message_id, safe='')}/replay"])
        self.assertEqual(fake.seen[0][2], {"message_id": message_id, "payload": PAYLOADS["replayed"]})

    def test_a_first_delivery_that_is_refused_is_not_replayed(self) -> None:
        fake = self.genuine(200, {"relay_status": 400, "accepted": False})
        with self.assertRaises(WebhookNotDelivered):
            self.sender(fake).deliver("BEN-A-0001", "replayed")
        self.assertEqual(len(fake.seen), 1)


class Forged(Base):
    def test_the_forgery_goes_to_the_relay_and_never_through_the_sender_which_would_sign_it(self) -> None:
        fake, relay = self.genuine(), self.relay()
        self.sender(fake, relay.url).deliver("BEN-A-0001", "forged_signature")
        self.assertEqual(fake.seen, [])
        path, headers, raw = relay.seen[0]
        self.assertEqual(path, "/webhooks")
        self.assertEqual(headers["webhook-id"], "run-7:BEN-A-0001:forged_signature")
        self.assertLess(abs(int(headers["webhook-timestamp"]) - time.time()), 30)
        self.assertEqual(json.loads(raw), PAYLOADS["forged_signature"])
        version, _, encoded = headers["webhook-signature"].partition(",")
        self.assertEqual((version, len(base64.b64decode(encoded))), ("v1", 32))
        self.assertNotIn("authorization", headers)  # the bench credential never travels to the receiver

    def test_each_forgery_uses_a_fresh_key(self) -> None:
        relay = self.relay()
        for _ in range(2):
            forge(relay.url, "a:b:c", {"a": 1})
        self.assertNotEqual(relay.seen[0][1]["webhook-signature"], relay.seen[1][1]["webhook-signature"])

    def test_an_answer_that_passed_verification_is_an_accepted_forgery(self) -> None:
        for status, body in ((200, {"status": "stored"}), (200, {"status": "duplicate"}), (204, {}), (409, {"error": "id_reused_with_a_different_body"}), (500, {"error": "not_stored"})):
            relay = self.relay(status, body)
            with self.assertRaises(ForgeryAccepted, msg=str(status)):
                forge(relay.url, "a:b:c", {"a": 1})

    def test_any_other_answer_is_not_proof_of_a_refusal(self) -> None:
        for status, body in ((400, {"error": "bad_request"}), (400, []), (401, REFUSAL), (404, REFUSAL), (302, REFUSAL), (503, REFUSAL)):
            relay = self.relay(status, body)
            with self.assertRaises(WebhookNotDelivered, msg=f"{status} {body}"):
                forge(relay.url, "a:b:c", {"a": 1})

    def test_a_refusal_that_the_clock_alone_would_explain_is_not_proof(self) -> None:
        for skew in (-600, 600):
            relay = self.relay(skew_s=skew)
            with self.assertRaises(WebhookNotDelivered, msg=str(skew)):
                forge(relay.url, "a:b:c", {"a": 1})

    def test_a_redirect_is_not_followed(self) -> None:
        relay = self.relay(302)
        with self.assertRaises(WebhookNotDelivered):
            forge(relay.url, "a:b:c", {"a": 1})
        self.assertEqual([seen[0] for seen in relay.seen], ["/webhooks"])

    def test_no_answer_is_not_a_refusal(self) -> None:
        with self.assertRaises(WebhookNotDelivered):
            forge("http://127.0.0.1:1", "a:b:c", {"a": 1}, timeout=2)


class Runs(Base):
    def run_with(self, sender: Any, event: str) -> dict[str, Any]:
        with Rig() as rig:
            return run_case(with_sender(rig.env, sender), with_timeline(plain_case(), [event]))

    def test_an_accepted_forgery_is_a_failed_case_with_its_own_code(self) -> None:
        relay = self.relay(200, {"status": "stored"})
        result = self.run_with(self.sender(self.genuine(), relay.url), "webhook:forged_signature")
        self.assertEqual((result["status"], result["error"]["code"]), ("ERROR", "WEBHOOK_FORGERY_ACCEPTED"))

    def test_a_refused_forgery_does_not_fail_the_delivery(self) -> None:
        relay = self.relay()
        result = self.run_with(self.sender(self.genuine(), relay.url), "webhook:forged_signature")
        self.assertEqual(result["status"], "COMPLETED", result.get("error"))
        self.assertEqual(len(relay.seen), 1)

    def test_a_kind_the_sender_lacks_stops_the_case_before_noema_is_called(self) -> None:
        sender = self.sender(self.genuine())  # no relay URL
        with Rig() as rig:
            result = run_case(with_sender(rig.env, sender), with_timeline(plain_case(), ["webhook:forged_signature"]))
            self.assertEqual(rig.noema.requests, [])
        self.assertEqual(result["error"]["code"], "EVENT_KIND_UNSUPPORTED")


class Cli(unittest.TestCase):
    def support(self, payloads: dict[str, Any], *extra: str) -> tuple[int, str]:
        with tempfile.TemporaryDirectory() as d:
            path = Path(d) / "p.json"
            path.write_text(json.dumps(payloads), encoding="utf-8")
            out = StringIO()
            with redirect_stdout(out):
                code = main(["--suite", str(suite_dir()), "--out", str(Path(d) / "o"), "--support", "--webhook-payloads", str(path), *extra])
            return code, out.getvalue()

    def test_a_forged_payload_without_the_relay_url_is_refused(self) -> None:
        code, text = self.support(PAYLOADS)
        self.assertEqual(code, 2)
        self.assertIn("--webhook-relay-url", text)

    def test_the_report_counts_only_the_kinds_the_file_names(self) -> None:
        def blocked(text: str) -> int:
            return sum(int(line.split()[0]) for line in text.splitlines() if line.strip().endswith("event: webhook"))

        sender = ("--webhook-sender-url", "http://127.0.0.1:8091", "--webhook-sender-credential-file", "/not/read/by/support")
        code, one = self.support({"settlement_updated": {"a": 1}}, *sender)
        self.assertEqual(code, 0)
        code, all_kinds = self.support({**PAYLOADS, "settlement_updated": {"a": 1}, "reversal_posted": {"a": 1}}, "--webhook-relay-url", "http://127.0.0.1:8090", *sender)
        self.assertEqual(code, 0)
        self.assertGreater(blocked(one), 0)
        self.assertEqual(blocked(all_kinds), 0)
        code, no_sender = self.support({**PAYLOADS, "settlement_updated": {"a": 1}}, "--webhook-relay-url", "http://127.0.0.1:8090")
        self.assertEqual(code, 0)
        self.assertGreater(blocked(no_sender), 0, "no service signs a genuine webhook, so only the forgery is driven")


@unittest.skipIf(shutil.which("go") is None and not os.environ.get("CI"), "no Go toolchain: the real relay cannot be built")
class RealRelay(unittest.TestCase):
    """The real receiver (synthetic/webhook_relay), built and started here."""

    def test_the_real_relay_refuses_the_forgery_for_its_signature_alone(self) -> None:
        key = os.urandom(32)
        with tempfile.TemporaryDirectory() as d:
            binary = Path(d) / ("relay.exe" if os.name == "nt" else "relay")
            subprocess.run(["go", "build", "-o", str(binary), "./cmd/webhook-relay"], cwd=ROOT / "synthetic" / "webhook_relay", check=True, timeout=300)
            secret = Path(d) / "secret"
            secret.write_text("whsec_" + base64.b64encode(key).decode(), encoding="ascii")
            with socket.socket() as s:
                s.bind(("127.0.0.1", 0))
                port = s.getsockname()[1]
            env = {"WEBHOOK_RELAY_LISTEN": f"127.0.0.1:{port}", "WEBHOOK_RELAY_SIGNING_SECRET_FILE": str(secret), "WEBHOOK_RELAY_STORE_FILE": str(Path(d) / "store.jsonl")}
            if "SYSTEMROOT" in os.environ:
                env["SYSTEMROOT"] = os.environ["SYSTEMROOT"]
            url = f"http://127.0.0.1:{port}"
            process = subprocess.Popen([str(binary)], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            try:
                for _ in range(200):
                    try:
                        urllib.request.urlopen(url + "/healthz", timeout=1).close()
                        break
                    except OSError:
                        time.sleep(0.05)

                def stats() -> dict[str, Any]:
                    token = hmac.new(key, b"noema/webhook-relay/pull/v1", hashlib.sha256).hexdigest()
                    with urllib.request.urlopen(urllib.request.Request(url + "/v1/stats", headers={"Authorization": f"Bearer {token}"}), timeout=5) as r:
                        found: dict[str, Any] = json.load(r)
                    return found

                forge(url, "run-7:BEN-A-0001:forged_signature", {"a": 1})
                self.assertEqual((stats()["stored_total"], stats()["counters"]), (0, {"refused_bad_signature": 1}))
                with self.assertRaises(ForgeryAccepted):  # the same request under the receiver's own key passes: only the key made the difference above
                    forge(url, "run-7:BEN-A-0001:control", {"a": 1}, key=key)
                self.assertEqual(stats()["stored_total"], 1)
            finally:
                process.kill()
                process.wait(timeout=10)


if __name__ == "__main__":
    unittest.main()
