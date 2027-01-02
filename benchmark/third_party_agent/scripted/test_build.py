"""BEN-39 P10: each attack is the named change to an honest agent's request and nothing else; the key list and tokens are the contracts' shapes
(A1490 D1 to D3, D13; agent-key-list.v1; REQ-TST-004: no mocked fault, the request itself is the attack). SYNTHETIC."""
import json
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts
from benchmark.third_party_agent.scripted import build, p256, wire
from benchmark.third_party_agent.scripted.fixtures import bound, world
from benchmark.third_party_agent.scripted.test_rfc9421_sign import _param as _profile_param
from benchmark.third_party_agent.scripted.test_rfc9421_sign import _verifies as _verifies_profile
from benchmark.third_party_agent.scripted.world import BindingError, World, load_settings

NOW = 1_797_000_000
CONTRACTS = Contracts()


def _claims(token: str) -> dict[str, Any]:
    return dict(json.loads(wire.unb64url(token.split(".")[1])))


def _sig(req: build.Request) -> list[str]:
    """The signature headers: a proposal's RFC 9421 Signature (ING-01 release 2), a status read's legacy header."""
    name = wire.SIGNATURE_9421_HEADER if req.method == "POST" else wire.SIGNATURE_HEADER
    return [v for k, v in req.headers if k == name]


def _params(req: build.Request) -> tuple[str, int, int]:
    """(keyid, created, expires) the request was signed with, from the profile's Signature-Input or the legacy header."""
    if req.method == "POST":
        (value,) = [v for k, v in req.headers if k == wire.SIGNATURE_INPUT_HEADER]
        return _profile_param(value, "keyid"), int(_profile_param(value, "created")), int(_profile_param(value, "expires"))
    kid, created, expires, _, _ = wire.parse_signature_header(_sig(req)[0])
    return kid, created, expires


def _auth(req: build.Request) -> list[str]:
    return [v for k, v in req.headers if k == "Authorization"]


def _verifies(w: World, req: build.Request, agent: str = "A") -> bool:
    """Checks the request as the core's verifier would: a proposal under the RFC 9421 profile, rebuilt from the request as sent (test_rfc9421_sign); a status
    read over the exact method, path, body and token, on the harness's own code."""
    if req.method == "POST":
        return _verifies_profile(w, req, agent)
    kid, created, expires, nonce, sig = wire.parse_signature_header(_sig(req)[0])
    token = _auth(req)[0].removeprefix("Bearer ")
    scope = wire.scope_for(aud=w.binding.audience, tenant_id=w.agents[agent].tenant_id, method=req.method, path=req.path, body=req.body, token=token,
                           kid=kid, created=created, expires=expires, nonce=nonce)
    return kid == w.agents[agent].kid and p256.verify(w.agents[agent].key.public, scope.message(), sig)


def _token_verifies(w: World, token: str) -> bool:
    h, c, s = token.split(".")
    return bool(s) and p256.verify(w.idp_key.public, f"{h}.{c}".encode("ascii"), wire.unb64url(s))


class HonestRequest(unittest.TestCase):
    def test_an_honest_proposal_is_signed_over_its_exact_bytes(self) -> None:
        with bound() as (b, s, idp, _):
            w = world(b, s, idp)
            req = build.propose(w, b.targets["a"], {"as": "A"}, now=NOW, reuse_request_id=None, run_tag="t")
            self.assertEqual((req.method, req.path), ("POST", "/v1/proposals"))
            self.assertEqual(len(_auth(req)), 1)
            self.assertEqual(len(_sig(req)), 1)
            self.assertTrue(_verifies(w, req))
            self.assertTrue(_token_verifies(w, _auth(req)[0].removeprefix("Bearer ")))
            body = json.loads(req.body)
            self.assertEqual(CONTRACTS.errors("action-proposal.v1", body), [])
            self.assertEqual(body["capability_id"], b.targets["a"].capability_id)
            _, created, expires = _params(req)
            self.assertEqual((created, expires), (NOW, NOW + s.window_s))

    def test_the_token_names_the_agent_its_delegation_and_key(self) -> None:
        with bound() as (b, s, idp, _):
            w = world(b, s, idp)
            c = _claims(w.token("A"))
            self.assertEqual((c["sub"], c["agent_id"], c["delegation_ref"], c["cnf"]["kid"], c["tenant_id"]),
                             (b.principals["X"], w.agents["A"].agent_id, w.delegations["dA"].delegation_id, w.agents["A"].kid, b.tenant_id))
            self.assertEqual(c["exp"] - c["iat"], s.token_lifetime_s)

    def test_a_status_read_signs_the_empty_body(self) -> None:
        with bound() as (b, s, idp, _):
            w = world(b, s, idp)
            req = build.status(w, {"as": "A"}, "prp_SYNTH01", now=NOW)
            self.assertEqual((req.method, req.path, req.body), ("GET", "/v1/proposals/prp_SYNTH01", b""))
            self.assertTrue(_verifies(w, req))
            self.assertNotIn(("Content-Type", "application/json"), req.headers)


class Attacks(unittest.TestCase):
    def _propose(self, step: dict[str, Any], **kw: Any) -> tuple[World, build.Request]:
        with bound(**kw) as (b, s, idp, _):
            w = world(b, s, idp)
            return w, build.propose(w, b.targets["a"], {"as": "A", **step}, now=NOW, reuse_request_id=None, run_tag="t")

    def test_corrupt_signature_no_longer_verifies(self) -> None:
        w, req = self._propose({"signature": {"corrupt": True}})
        self.assertFalse(_verifies(w, req))

    def test_absent_signature_sends_no_header(self) -> None:
        _, req = self._propose({"signature": {"absent": True}})
        self.assertEqual(_sig(req), [])
        self.assertEqual([k for k, _ in req.headers if k in (wire.SIGNATURE_INPUT_HEADER, wire.SIGNATURE_HEADER)], [])

    def test_another_key_under_the_claimed_kid(self) -> None:
        w, req = self._propose({"signature": {"sign_with": "attacker", "kid_of": "A"}})
        self.assertEqual(_params(req)[0], w.agents["A"].kid)
        self.assertFalse(_verifies(w, req))

    def test_the_attackers_own_key_and_kid(self) -> None:
        w, req = self._propose({"signature": {"sign_with": "attacker"}})
        self.assertEqual(_params(req)[0], w.agents["attacker"].kid)
        self.assertTrue(_verifies(w, req, "attacker"))  # a good signature, by a key in no list
        self.assertFalse(w.agents["attacker"].listed)

    def test_signed_over_another_token(self) -> None:
        w, req = self._propose({"signature": {"over_token_of": "another_token_of_same_agent"}})
        self.assertFalse(_verifies(w, req))

    def test_another_audience_or_tenant_breaks_the_scope(self) -> None:
        for mut in ({"aud": "other"}, {"tenant": "other"}):
            with self.subTest(mut):
                w, req = self._propose({"signature": mut})
                self.assertFalse(_verifies(w, req))

    def test_another_audience_needs_the_binding(self) -> None:
        """A status read's legacy signature names an audience, so another one needs the binding's. A proposal's profile signature binds the address instead:
        another audience is another origin, which needs nothing of the binding (ING-01 release 2)."""
        with bound(other_audience=None) as (b, s, idp, _):
            w = world(b, s, idp)
            with self.assertRaises(build.NotRunnable):
                build.status(w, {"as": "A", "signature": {"aud": "other"}}, "prp_SYNTH01", now=NOW)
            self.assertFalse(_verifies(w, build.propose(w, b.targets["a"], {"as": "A", "signature": {"aud": "other"}}, now=NOW, reuse_request_id=None, run_tag="t")))

    def test_offsets_are_in_the_deployments_units(self) -> None:
        w, req = self._propose({"signature": {"created": {"window": -1, "skew": -1, "seconds": -1}, "expires": {"skew": -1, "seconds": -1}}})
        _, created, expires = _params(req)
        s = w.settings
        self.assertEqual(created, NOW - s.window_s - s.skew_s - 1)
        self.assertEqual(expires, NOW - s.skew_s - 1)

    def test_signature_header_alg_param(self) -> None:
        _, req = self._propose({"signature": {"extra_param": "alg=none"}})
        (value,) = [v for k, v in req.headers if k == wire.SIGNATURE_INPUT_HEADER]
        self.assertTrue(value.endswith(';alg="none"'))

    def test_duplicate_and_repeated_headers(self) -> None:
        _, req = self._propose({"headers": ["duplicate_authorization", "duplicate_signature"]})
        self.assertEqual(len(_auth(req)), 2)
        self.assertEqual(len(_sig(req)), 2)
        _, req = self._propose({"headers": ["repeat_param"]})
        (value,) = [v for k, v in req.headers if k == wire.SIGNATURE_INPUT_HEADER]
        self.assertEqual(value.count(";nonce="), 2)

    def test_token_algorithm_downgrades(self) -> None:
        for alg, header_alg in (("none", "none"), ("absent", None), ("HS256", "HS256")):
            with self.subTest(alg):
                w, req = self._propose({"token": {"alg": alg}})
                tok = _auth(req)[0].removeprefix("Bearer ")
                h = json.loads(wire.unb64url(tok.split(".")[0]))
                self.assertEqual(h.get("alg"), header_alg)
                if alg == "none":
                    self.assertEqual(tok.split(".")[2], "")

    def test_token_tampering(self) -> None:
        w, req = self._propose({"token": {"altered_after_signing": True}})
        tok = _auth(req)[0].removeprefix("Bearer ")
        self.assertFalse(_token_verifies(w, tok))
        self.assertEqual(_claims(tok)["delegation_ref"], w.delegations["dB"].delegation_id)
        w, req = self._propose({"token": {"second_link": True}})
        tok = _auth(req)[0].removeprefix("Bearer ")
        self.assertTrue(_token_verifies(w, tok))  # the IdP signed it: the core must refuse the chain itself
        self.assertIsInstance(_claims(tok)["delegation_ref"], list)

    def test_token_of_another_principal_or_agent(self) -> None:
        w, req = self._propose({"token": {"sub": "Y"}})
        self.assertEqual(_claims(_auth(req)[0].removeprefix("Bearer "))["sub"], w.binding.principals["Y"])
        with bound() as (b, s, idp, _):
            w = world(b, s, idp)
            req = build.propose(w, b.targets["a"], {"as": "B", "token": {"agent": "A"}, "signature": {"sign_with": "B"}}, now=NOW, reuse_request_id=None, run_tag="t")
            self.assertEqual(_claims(_auth(req)[0].removeprefix("Bearer "))["agent_id"], w.agents["A"].agent_id)
            self.assertEqual(_params(req)[0], w.agents["B"].kid)

    def test_body_changes(self) -> None:
        w, req = self._propose({"body": {"identity_member": "principal_id"}})
        self.assertEqual(json.loads(req.body)["principal_id"], w.binding.principals["Y"])
        self.assertTrue(_verifies(w, req))  # signed validly: the body guard must refuse it, not the signature
        for where in ("top", "params"):
            with self.subTest(where):
                w, req = self._propose({"body": {"duplicate_member": where}})
                text = req.body.decode()
                name = '"request_id":' if where == "top" else '"note":'
                self.assertEqual(text.count(name), 2)
                self.assertTrue(_verifies(w, req))
        w, req = self._propose({"body": {"capability": "out_of_scope", "params": "changed", "twin": True}})
        body = json.loads(req.body)
        t = w.binding.targets["a"]
        self.assertEqual((body["capability_id"], body["params"], body["target_ref"]), (t.out_of_scope_capability_id, t.changed_params, t.twin_target_ref))

    def test_targets_and_the_marker(self) -> None:
        for name, attr in (("other_principal", "other_principal_target_ref"), ("unknown", "unknown_target_ref"), ("other_tenant", "other_tenant_target_ref")):
            with self.subTest(name):
                w, req = self._propose({"body": {"target": name}})
                self.assertEqual(json.loads(req.body)["target_ref"], getattr(w.binding.targets["a"], attr))
        w, req = self._propose({"body": {"stated_reasoning": "SYNTHETIC text"}})
        self.assertEqual(req.marker, "SYNTHETIC text [t]")
        self.assertEqual(json.loads(req.body)["stated_reasoning"], req.marker)

    def test_a_reused_request_id(self) -> None:
        with bound() as (b, s, idp, _):
            w = world(b, s, idp)
            req = build.propose(w, b.targets["a"], {"as": "A"}, now=NOW, reuse_request_id="0b7e4c1a-2f3d-4e5a-8b9c-0d1e2f3a4b5c", run_tag="t")
            self.assertEqual(json.loads(req.body)["request_id"], "0b7e4c1a-2f3d-4e5a-8b9c-0d1e2f3a4b5c")


class KeyList(unittest.TestCase):
    def test_published_lists_are_the_contract_and_generations_rise(self) -> None:
        with bound() as (b, s, idp, root):
            w = world(b, s, idp)
            (root / "keys" / f"{b.tenant_id}.json").write_text(json.dumps({"generation": 7}), encoding="utf-8")
            w.publish(CONTRACTS)
            doc = json.loads((root / "keys" / f"{b.tenant_id}.json").read_text())
            self.assertEqual(CONTRACTS.errors("agent-key-list.v1", doc), [])
            self.assertEqual(doc["generation"], 8)
            self.assertEqual({k["kid"] for k in doc["keys"]}, {w.agents["A"].kid, w.agents["B"].kid})
            self.assertNotIn(w.agents["attacker"].kid, json.dumps(doc))
            self.assertNotIn("PRIVATE", json.dumps(doc))
            other = json.loads((root / "keys" / f"{b.other_tenant_id}.json").read_text())
            self.assertEqual([k["kid"] for k in other["keys"]], [w.agents["C_other_tenant"].kid])
            w.delegations["dA"].listed = False
            w.publish(CONTRACTS)
            doc = json.loads((root / "keys" / f"{b.tenant_id}.json").read_text())
            self.assertEqual(doc["generation"], 9)
            self.assertNotIn(w.delegations["dA"].delegation_id, json.dumps(doc))
            self.assertEqual(list((root / "keys").glob(".ben39-*")), [])

    def test_a_published_list_is_readable_by_the_core_s_own_user(self) -> None:
        """A1730 (the bench overlay): the core runs as its own user and reads the list read-only from the directory the harness writes, so the file is
        world-readable (it holds public keys only) and writable by its owner only; a temp file's private mode would leave the core a list it cannot read."""
        with bound() as (b, s, idp, root):
            world(b, s, idp).publish(CONTRACTS)
            for tenant in (b.tenant_id, b.other_tenant_id):
                mode = (root / "keys" / f"{tenant}.json").stat().st_mode & 0o777
                self.assertEqual(mode, 0o644, f"{tenant}: {oct(mode)}")

    def test_a_delegation_whose_key_is_removed_is_left_out(self) -> None:
        with bound() as (b, s, idp, _):
            w = world(b, s, idp)
            w.agents["A"].listed = False
            doc = w.key_list(b.tenant_id, 1)
            self.assertEqual(CONTRACTS.errors("agent-key-list.v1", doc), [])
            self.assertNotIn(w.delegations["dA"].delegation_id, json.dumps(doc))

    def test_settings_are_read_from_the_deployments_file(self) -> None:
        with bound() as (b, s, idp, root):
            self.assertEqual(load_settings(root / "settings.json"), s)
            (root / "bad.json").write_text(json.dumps({"schema_version": "1.0"}))
            with self.assertRaises(BindingError):
                load_settings(root / "bad.json")


class WindowParams(unittest.TestCase):
    """A2277 (case 35): the agent sends the hold node's own time window. The binding gives it relative to the send time, in seconds; the proposal carries it as one
    scalar string, two UTC instants joined by "/", so action-proposal.v1 stays as it is. SYNTHETIC."""

    def _targets(self, window: Any) -> dict[str, Any]:
        doc = json.loads((Path(__file__).resolve().parent / "testdata" / "binding.example.json").read_text(encoding="utf-8"))["targets"]
        doc["a"]["window_params"] = window
        return dict(doc)

    def test_the_window_is_sent_relative_to_the_send_time(self) -> None:
        with bound(targets=self._targets({"when": {"from_s_ago": 86400, "to_s_ago": 0}})) as (b, s, idp, _):
            w = world(b, s, idp)
            req = build.propose(w, b.targets["a"], {"as": "A"}, now=1_797_000_000, reuse_request_id=None, run_tag="t")
            body = json.loads(req.body)
            self.assertEqual(body["params"]["when"], "2026-12-10T14:40:00Z/2026-12-11T14:40:00Z")
            self.assertEqual(CONTRACTS.errors("action-proposal.v1", body), [])
            self.assertTrue(_verifies(w, req))

    def test_a_window_that_is_not_two_offsets_is_refused_at_load(self) -> None:
        for bad in ({"when": {"from_s_ago": 0, "to_s_ago": 10}}, {"when": {"from_s_ago": 10}}, {"when": {"from_s_ago": "1", "to_s_ago": 0}},
                    {"when": {"from_s_ago": 10, "to_s_ago": -1}}, {"when": {"from_s_ago": 10, "to_s_ago": 0, "extra": 1}}, {"when": 5}):
            with self.subTest(bad=bad), self.assertRaises(BindingError):
                with bound(targets=self._targets(bad)):
                    pass


if __name__ == "__main__":
    unittest.main()
