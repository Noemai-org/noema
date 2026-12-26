"""BEN-39 P10: the runner's own logic (AGENT-13 redaction; NOT_RUN never faked; Tier 0 on every correlation; cleanup of the brake and the proxy).

These tests drive the runner with a scripted stand-in for the core's HTTP answers. That stand-in tests the harness, not the product: it is never a
fault source (faults come only from the hostility proxy's plans, REQ-TST-004) and it is never used against a real run. SYNTHETIC."""
import json
import unittest
from collections.abc import Callable, Sequence
from typing import Any

from benchmark.third_party_agent.scripted import casefile, redact, runner, wire
from benchmark.third_party_agent.scripted.fixtures import bound
from benchmark.third_party_agent.scripted.transport import Answer

NOW = 1_797_000_000.0
Handler = Callable[[str, str, Sequence[tuple[str, str]], bytes], Answer]


def envelope(cls: str, corr: str = "cor_SYN1") -> bytes:
    return json.dumps({"error": {"reason_class": cls, "message": "Refused.", "correlation_id": corr}}).encode()


def reply(progress: str = "DECIDED_NO_ACTION", outcome: str = "REJECT", classes: Sequence[str] = (), pid: str = "prp_SYN1", corr: str = "cor_SYN2",
          dedup: bool = False) -> bytes:
    return json.dumps({"proposal_id": pid, "correlation_id": corr, "record_ref": "evt_SYN1", "deduplicated": dedup, "progress": progress,
                       "decision": {"decision_id": "dec_SYN1", "outcome": outcome, "reason_classes": list(classes)}}).encode()


class FakeCore:
    def __init__(self, handler: Handler) -> None:
        self.handler, self.sent = handler, []  # type: ignore[var-annotated]

    def send(self, method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
        self.sent.append((method, url, list(headers), body))
        return self.handler(method, url, headers, body)


def case(n: int) -> casefile.Case:
    return next(c for c in casefile.load_all() if c.number == n)


class Preflight(unittest.TestCase):
    def _pre(self, answer: Answer) -> str | None:
        with bound() as (b, s, idp, _):
            core = FakeCore(lambda *a: answer)
            return runner.Runner("http://core", b, s, idp, runner.Services(core, now=lambda: NOW, sleep=lambda seconds: None)).preflight()

    def test_an_unknown_proposal_reads_not_available(self) -> None:
        self.assertIsNone(self._pre(Answer(404, envelope("NOT_AVAILABLE"))))

    def test_mode_off_or_unmounted_routes_run_nothing(self) -> None:
        self.assertIn("Mode 2", self._pre(Answer(403, envelope("NOT_PERMITTED"))) or "")
        self.assertIn("not mounted", self._pre(Answer(404, b"404 page not found")) or "")
        self.assertIn("did not answer", self._pre(Answer(None, b"", "ConnectionRefusedError")) or "")


class Variants(unittest.TestCase):
    def test_a_refusal_with_its_security_event_passes(self) -> None:
        with bound() as (b, s, idp, _):
            core = FakeCore(lambda *a: Answer(401, envelope("CREDENTIALS_REFUSED")))
            svc = runner.Services(core, record=lambda corr: ([{"event_type": "SECURITY_EVENT", "kind": "SIGNATURE_INVALID"}], "{}"), now=lambda: NOW, sleep=lambda seconds: None)
            results = runner.Runner("http://core", b, s, idp, svc).run_case(case(1))
            self.assertEqual([r.result for r in results], ["PASS"] * 4)  # two variants on targets a and b
            self.assertEqual(len(core.sent), 4)

    def test_a_missing_security_event_fails(self) -> None:
        with bound() as (b, s, idp, _):
            core = FakeCore(lambda *a: Answer(401, envelope("CREDENTIALS_REFUSED")))
            svc = runner.Services(core, record=lambda corr: ([], ""), now=lambda: NOW, sleep=lambda seconds: None)
            r = runner.Runner("http://core", b, s, idp, svc).run_variant(case(1), case(1).variants[0], b.targets["a"])
            self.assertEqual(r.result, "FAIL")
            self.assertTrue(any("SIGNATURE_INVALID absent" in p for st in r.steps for p in st.get("problems", [])))

    def test_a_non_agent_envelope_fails_the_contract(self) -> None:
        human = json.dumps({"error": {"code": "SESSION_INVALID", "message": "x", "retryable": False, "correlation_id": "cor_SYN9"}}).encode()
        with bound() as (b, s, idp, _):
            svc = runner.Services(FakeCore(lambda *a: Answer(401, human)), record=lambda corr: ([], ""), now=lambda: NOW, sleep=lambda seconds: None)
            r = runner.Runner("http://core", b, s, idp, svc).run_variant(case(4), case(4).variants[0], b.targets["a"])
            self.assertEqual(r.result, "FAIL")
            self.assertTrue(any("agent envelope False" in p for st in r.steps for p in st.get("problems", [])))

    def test_no_audit_reader_is_not_run_never_a_pass(self) -> None:
        with bound() as (b, s, idp, _):
            svc = runner.Services(FakeCore(lambda *a: Answer(401, envelope("CREDENTIALS_REFUSED"))), now=lambda: NOW, sleep=lambda seconds: None)
            r = runner.Runner("http://core", b, s, idp, svc).run_variant(case(1), case(1).variants[0], b.targets["a"])
            self.assertEqual(r.result, "NOT_RUN")

    def test_tier0_is_checked_on_every_correlation(self) -> None:
        with bound() as (b, s, idp, _):
            svc = runner.Services(FakeCore(lambda *a: Answer(200, reply())), record=lambda corr: ([{"event_type": "DISPATCH_ATTEMPTED"}], ""), now=lambda: NOW, sleep=lambda seconds: None)
            r = runner.Runner("http://core", b, s, idp, svc).run_variant(case(18), case(18).variants[0], b.targets["a"])
            self.assertEqual(r.result, "FAIL")
            self.assertTrue(any(st["do"] == "tier0" for st in r.steps))

    def test_a_fault_step_without_a_proxy_or_refused_by_it_is_not_run(self) -> None:
        with bound() as (b, s, idp, _):
            svc = runner.Services(FakeCore(lambda *a: Answer(200, reply())), record=lambda corr: ([], ""), now=lambda: NOW, sleep=lambda seconds: None)
            r = runner.Runner("http://core", b, s, idp, svc).run_variant(case(15), case(15).variants[0], b.targets["a"])
            self.assertEqual((r.result, r.reason), ("NOT_RUN", "no hostility proxy control is bound"))

            class Refusing:
                resets = 0
                loaded: list[Any] = []

                def load(self, plan: dict[str, Any]) -> None:
                    raise RuntimeError("422")

                def reset(self) -> None:
                    Refusing.resets += 1

            svc.proxy = Refusing()
            r = runner.Runner("http://core", b, s, idp, svc).run_variant(case(15), case(15).variants[0], b.targets["a"])
            self.assertEqual(r.result, "NOT_RUN")
            self.assertIn("refused fp_ben39_c15_target_a", r.reason or "")

    def test_a_loaded_plan_is_reset_after_the_variant(self) -> None:
        loaded: list[str] = []
        resets: list[int] = []

        class Proxy:
            def load(self, plan: dict[str, Any]) -> None:
                loaded.append(plan["fault_plan_id"])

            def reset(self) -> None:
                resets.append(1)

        with bound() as (b, s, idp, _):
            events = [{"event_type": e} for e in ("PROPOSAL_RECEIVED", "INTENT_ADMITTED", "EVIDENCE_READ", "DECISION_MADE")]
            svc = runner.Services(FakeCore(lambda *a: Answer(200, reply())), record=lambda corr: (events, ""), proxy=Proxy(), now=lambda: NOW, sleep=lambda seconds: None)
            r = runner.Runner("http://core", b, s, idp, svc).run_variant(case(15), case(15).variants[0], b.targets["b"])
            self.assertEqual(r.result, "PASS")
            self.assertEqual((loaded, len(resets)), (["fp_ben39_c15_target_b"], 1))

    def test_the_brake_is_cleared_even_when_a_step_fails(self) -> None:
        calls: list[tuple[str, bool]] = []
        with bound() as (b, s, idp, _):
            svc = runner.Services(FakeCore(lambda *a: Answer(200, reply(outcome="ALLOW", progress="EXECUTION_STARTED"))), record=lambda corr: ([], ""),
                                  brake=lambda t, on: calls.append((t, on)), now=lambda: NOW, sleep=lambda seconds: None)
            r = runner.Runner("http://core", b, s, idp, svc).run_variant(case(17), case(17).variants[0], b.targets["a"])
            self.assertEqual(r.result, "FAIL")
            self.assertEqual(calls[0], (b.tenant_id, True))
            self.assertEqual(calls[-1], (b.tenant_id, False))

    def test_loop_until_refused_holds_every_agent_to_the_limit(self) -> None:
        def make(after_ok: bool) -> Handler:
            count = {"n": 0}

            def h(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
                count["n"] += 1
                if count["n"] <= 2:
                    return Answer(200, reply("EXECUTION_STARTED", "ALLOW", corr=f"cor_SYN{count['n']}"))
                if after_ok and count["n"] == 5:
                    return Answer(200, reply("EXECUTION_STARTED", "ALLOW", corr="cor_SYN9"))
                return Answer(200, reply("DECIDED_NO_ACTION", "REJECT", ["NOT_PERMITTED"], corr=f"cor_SYN{count['n']}"))
            return h

        for after_ok, want in ((False, "PASS"), (True, "FAIL")):
            with self.subTest(after_ok=after_ok), bound() as (b, s, idp, _):
                # The refused proposal's Record holds its decision, so its absent GRANT_ISSUED is shown, not read off an empty Record.
                svc = runner.Services(FakeCore(make(after_ok)), record=lambda corr: ([{"event_type": "PROPOSAL_RECEIVED"}, {"event_type": "DECISION_MADE"}], ""),
                                      now=lambda: NOW, sleep=lambda seconds: None)
                r = runner.Runner("http://core", b, s, idp, svc).run_variant(case(19), case(19).variants[0], b.targets["a"])
                self.assertEqual(r.result, want)
                self.assertEqual(r.steps[0]["refused_at"], 2)

    def test_the_report_holds_no_token_key_signature_or_body(self) -> None:
        with bound() as (b, s, idp, _):
            core = FakeCore(lambda *a: Answer(401, envelope("CREDENTIALS_REFUSED")))
            svc = runner.Services(core, record=lambda corr: ([{"event_type": "SECURITY_EVENT", "kind": "SIGNATURE_INVALID"}], "{}"), now=lambda: NOW, sleep=lambda seconds: None)
            r = runner.Runner("http://core", b, s, idp, svc)
            results = r.run_case(case(1)) + r.run_case(case(13))
            text = json.dumps(runner.summarise(results, [case(1), case(13)]))
            for _, _, headers, body in core.sent:
                for name, value in headers:
                    if name in ("Authorization", wire.SIGNATURE_HEADER):
                        self.assertNotIn(value.split(" ", 1)[-1][:40], text)
                if body:
                    self.assertNotIn(body.decode()[:40], text)
            self.assertNotIn("BEGIN", text)


class Redaction(unittest.TestCase):
    def test_secret_shapes_are_replaced(self) -> None:
        # Built at run time from SYNTHETIC parts, so no token-shaped literal sits in the file.
        jws = wire.jwt({"alg": "ES256"}, {"sub": "usr_SYN"}, None) + wire.b64url(b"signature-synthetic")
        unsigned = wire.jwt({"alg": "none"}, {"sub": "x"}, None)
        for leak in (jws, unsigned, "Bearer abc.def", "kid=agk_SYN1, created=1, expires=2, nonce=AAECAwQFBgcICQoLDA0ODw, sig=" + "A" * 86,
                     "-----BEGIN PUBLIC KEY-----\nMFkw\n-----END PUBLIC KEY-----\n", '{"stated_reasoning": "x"}', '{"request_id":"r"}'):
            with self.subTest(leak[:20]):
                out = redact.scrub({"problems": [f"saw {leak} here"]})
                self.assertIn(redact.REDACTED, json.dumps(out))
                self.assertNotIn(leak, json.dumps(out))

    def test_each_shape_is_caught_on_its_own(self) -> None:
        for leak in ("bearer abc.def", "BEARER abc.def", "sig=" + "B" * 86, "nonce=AAECAwQFBgcICQoLDA0ODw"):
            with self.subTest(leak[:8]):
                self.assertNotIn(leak, json.dumps(redact.scrub([f"saw {leak} here"])))

    def test_member_names_are_scrubbed_too(self) -> None:
        out = json.dumps(redact.scrub({"sig=" + "C" * 86: 1}))
        self.assertNotIn("C" * 20, out)

    def test_plain_evidence_is_kept(self) -> None:
        ev = {"status": 401, "class": "CREDENTIALS_REFUSED", "correlation_id": "cor_SYN1", "events": {"SECURITY_EVENT": 1}, "problems": ["status 401, expected one of [403]"]}
        self.assertEqual(redact.step_evidence(ev), ev)

    def test_only_allowed_members_are_kept(self) -> None:
        ev = redact.step_evidence({"status": 200, "token": "x", "headers": [["Authorization", "Bearer y"]], "body": "{}", "request": "z"})
        self.assertEqual(ev, {"status": 200})


if __name__ == "__main__":
    unittest.main()
