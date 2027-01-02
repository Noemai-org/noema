"""ING-01 release 2 (design v4.3 §5.3; A2068, A2214, A2215): the harness signs a proposal under Noema's RFC 9421 profile, and every attack is still the named
change to an honest agent's request. The check here is written from RFC 9421 itself (§2.5, §3.1, §3.3.4, §4.1, §4.2) and RFC 9530 (§2), independently of
the harness's signer: it rebuilds the signature base from the request as sent. A status read stays on the legacy header until the follow verb. SYNTHETIC."""
import base64
import hashlib
import re
import unittest

from benchmark.third_party_agent.scripted import build, p256, wire
from benchmark.third_party_agent.scripted.fixtures import bound, world
from benchmark.third_party_agent.scripted.world import World

NOW = 1_797_000_000
ADDRESS = "http://core.synthetic.invalid:8080"  # SYNTHETIC: the core's public address the harness is given
COMPONENTS = ["@method", "@target-uri", "content-digest", "content-type", "authorization"]


def _all(req: build.Request, name: str) -> list[str]:
    return [v for k, v in req.headers if k.lower() == name.lower()]


def _w(b, s, idp) -> World:  # type: ignore[no-untyped-def]
    w = world(b, s, idp, NOW)
    w.public_address = ADDRESS
    return w


def _member(sig_input: str) -> tuple[list[str], str, str]:
    m = re.fullmatch(r'noema=\(([^)]*)\)(.*)', sig_input)
    if not m:
        raise AssertionError(f"not one profile member: {sig_input}")
    return re.findall(r'"([^"]+)"', m.group(1)), m.group(2), "(" + m.group(1) + ")" + m.group(2)


def _param(params: str, name: str) -> str:
    m = re.search(rf';{name}=("?)([^;"]*)\1(?=;|$)', params)
    if not m:
        raise AssertionError(f"no {name} in {params}")
    return m.group(2)


def _verifies(w: World, req: build.Request, agent: str = "A") -> bool:
    """RFC 9421 §3.2 on the request as sent: the base over its own method, the public address and path, and its headers."""
    (sig_input,), (signature,) = _all(req, "Signature-Input"), _all(req, "Signature")
    components, params, inner = _member(sig_input)
    lines = []
    for c in components:
        if c == "@method":
            lines.append(f'"@method": {req.method}')
        elif c == "@target-uri":
            lines.append(f'"@target-uri": {ADDRESS}{req.path}')
        else:
            (value,) = _all(req, c)
            lines.append(f'"{c}": {value}')
    base = "\n".join(lines + [f'"@signature-params": {inner}']).encode("ascii")
    m = re.fullmatch(r"noema=:([A-Za-z0-9+/=]+):", signature)
    if not m or _param(params, "keyid") != w.agents[agent].kid:
        return False
    return p256.verify(w.agents[agent].key.public, base, base64.b64decode(m.group(1)))


def _propose(w: World, b, step=None):  # type: ignore[no-untyped-def]
    return build.propose(w, b.targets["a"], {"as": "A", **(step or {})}, now=NOW, reuse_request_id=None, run_tag="t")


class AnHonestProposal(unittest.TestCase):
    def test_it_is_signed_under_the_profile_and_carries_no_legacy_header(self) -> None:
        with bound() as (b, s, idp, _):
            w = _w(b, s, idp)
            req = _propose(w, b)
            self.assertEqual(_all(req, wire.SIGNATURE_HEADER), [])
            for name in ("Signature-Input", "Signature", "Content-Digest", "Content-Type", "Authorization"):
                self.assertEqual(len(_all(req, name)), 1, name)
            components, params, _ = _member(_all(req, "Signature-Input")[0])
            self.assertEqual(components, COMPONENTS)
            self.assertEqual(_param(params, "tag"), "noema-agent-v1")
            self.assertNotIn(";alg=", params)
            self.assertEqual((int(_param(params, "created")), int(_param(params, "expires"))), (NOW, NOW + s.window_s))
            self.assertRegex(_param(params, "nonce"), r"\A[A-Za-z0-9_-]{22,128}\Z")
            self.assertEqual(_all(req, "Content-Digest")[0], "sha-256=:" + base64.b64encode(hashlib.sha256(req.body).digest()).decode() + ":")
            self.assertTrue(_verifies(w, req))

    def test_two_proposals_never_share_a_nonce(self) -> None:
        with bound() as (b, s, idp, _):
            w = _w(b, s, idp)
            nonces = {_param(_member(_all(_propose(w, b), "Signature-Input")[0])[1], "nonce") for _ in range(5)}
            self.assertEqual(len(nonces), 5)

    def test_a_status_read_keeps_the_legacy_header(self) -> None:
        with bound() as (b, s, idp, _):
            w = _w(b, s, idp)
            req = build.status(w, {"as": "A"}, "prp_SYNTH01", now=NOW)
            self.assertEqual(len(_all(req, wire.SIGNATURE_HEADER)), 1)
            self.assertEqual(_all(req, "Signature-Input"), [])

    def test_with_no_public_address_a_proposal_is_not_runnable(self) -> None:
        with bound() as (b, s, idp, _):
            w = world(b, s, idp, NOW)
            w.public_address = ""
            with self.assertRaises(build.NotRunnable):
                _propose(w, b)


class EveryAttackStillBreaksTheSignature(unittest.TestCase):
    def test_each_named_change_fails_the_independent_check(self) -> None:
        cases = {
            "another key": {"signature": {"sign_with": "B"}},
            "a corrupted signature": {"signature": {"corrupt": True}},
            "another address": {"signature": {"aud": "other"}},
            "another tenant's token signed": {"signature": {"tenant": "other"}},
            "another token signed": {"signature": {"over_token_of": "another_token_of_same_agent"}},
        }
        with bound() as (b, s, idp, _):
            for name, step in cases.items():
                with self.subTest(name):
                    w = _w(b, s, idp)
                    self.assertTrue(b.other_tenant_id, "the test binding names another tenant")
                    self.assertFalse(_verifies(w, _propose(w, b, step)))

    def test_the_header_faults_are_the_profile_headers(self) -> None:
        with bound() as (b, s, idp, _):
            w = _w(b, s, idp)
            absent = _propose(w, b, {"signature": {"absent": True}})
            self.assertEqual((_all(absent, "Signature-Input"), _all(absent, "Signature")), ([], []))
            self.assertEqual(len(_all(_propose(w, b, {"headers": ["duplicate_signature"]}), "Signature")), 2)
            repeated = _all(_propose(w, b, {"headers": ["repeat_param"]}), "Signature-Input")[0]
            self.assertEqual(repeated.count(";nonce="), 2)
            self.assertIn(';alg="none"', _all(_propose(w, b, {"signature": {"extra_param": "alg=none"}}), "Signature-Input")[0])

    def test_the_times_are_the_step_s(self) -> None:
        with bound() as (b, s, idp, _):
            w = _w(b, s, idp)
            params = _member(_all(_propose(w, b, {"signature": {"created": {"window": -2}}}), "Signature-Input")[0])[1]
            self.assertEqual(int(_param(params, "created")), NOW - 2 * s.window_s)


class TheExpiryWait(unittest.TestCase):
    def test_it_reads_the_profile_s_expires(self) -> None:
        with bound() as (b, s, idp, _):
            w = _w(b, s, idp)
            self.assertEqual(build.expires_of(_propose(w, b)), NOW + s.window_s)
            self.assertEqual(build.expires_of(build.status(w, {"as": "A"}, "prp_SYNTH01", now=NOW)), NOW + s.window_s)
            self.assertIsNone(build.expires_of(_propose(w, b, {"signature": {"absent": True}})))
