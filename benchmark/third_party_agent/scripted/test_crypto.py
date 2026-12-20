"""BEN-39 P10: the harness's ES256 and request bytes equal the core's (REQ-SEC-001, REQ-SEC-003; A1490 D1, D3). SYNTHETIC keys only."""
import json
import unittest
from pathlib import Path

from benchmark.third_party_agent.scripted import p256, wire

VECTOR = json.loads((Path(__file__).parent / "testdata" / "go_scope_vector.json").read_text(encoding="utf-8"))

# RFC 6979 appendix A.2.5 (P-256, SHA-256, message "sample"): a published test key, not a secret.
RFC_SCALAR = int("C9AFA9D845BA75166B5C215767B1D6934E50C3DB36E89B127B8A622B120F6721", 16)
RFC_UX = int("60FED4BA255A9D31C961EB74C6356D68C049B8923B61FA6CE669622E60F29FB6", 16)
RFC_R = int("EFD48B2AACB6A8FD1140DD9CD45E81D69D2C877B56AAF991C34D0EA84EAF3716", 16)
RFC_S = int("F7CB1C942D657C41D436C7A1B6E29F65F3E900DBB9AFF4064DC4AB2F843ACDA8", 16)


class P256(unittest.TestCase):
    def test_rfc6979_vector(self) -> None:
        key = p256.PrivateKey(RFC_SCALAR)
        self.assertEqual(key.public.x, RFC_UX)
        self.assertEqual(p256.sign_raw(key, b"sample"), (RFC_R, RFC_S))

    def test_the_signature_is_low_s_and_verifies(self) -> None:
        key = p256.PrivateKey(RFC_SCALAR)
        sig = p256.sign(key, b"sample")
        self.assertEqual(int.from_bytes(sig[:32], "big"), RFC_R)
        self.assertEqual(int.from_bytes(sig[32:], "big"), p256.N - RFC_S)  # RFC_S is high, so the low form is N - s
        self.assertLessEqual(int.from_bytes(sig[32:], "big"), p256.HALF_N)
        self.assertTrue(p256.verify(key.public, b"sample", sig))
        self.assertFalse(p256.verify(key.public, b"samplf", sig))

    def test_a_high_s_signature_is_refused_as_the_core_refuses_it(self) -> None:
        key = p256.PrivateKey(RFC_SCALAR)
        high = RFC_R.to_bytes(32, "big") + RFC_S.to_bytes(32, "big")
        self.assertFalse(p256.verify(key.public, b"sample", high))

    def test_a_wrong_length_or_zero_signature_is_refused(self) -> None:
        key = p256.generate()
        self.assertFalse(p256.verify(key.public, b"m", b"\x00" * 64))
        self.assertFalse(p256.verify(key.public, b"m", p256.sign(key, b"m")[:63]))

    def test_keys_round_trip_in_the_go_encodings(self) -> None:
        key = p256.generate()
        self.assertEqual(p256.private_from_pkcs8_pem(p256.private_to_pkcs8_pem(key)).d, key.d)
        self.assertEqual(p256.public_from_pem(key.public.pem()), key.public)
        go = p256.public_from_pem(VECTOR["agent_public_pem"])
        self.assertEqual(go.pem(), VECTOR["agent_public_pem"])  # Go's x509 PKIX bytes and PEM line breaks, exactly

    def test_other_pem_is_refused(self) -> None:
        key = p256.generate()
        with self.assertRaises(p256.KeyError_):
            p256.public_from_pem(p256.private_to_pkcs8_pem(key))
        with self.assertRaises(p256.KeyError_):
            p256.private_from_pkcs8_pem(key.public.pem())
        with self.assertRaises(p256.KeyError_):
            p256.PublicKey(1, 1)

    def test_a_private_key_never_prints(self) -> None:
        key = p256.PrivateKey(RFC_SCALAR)
        self.assertNotIn(format(RFC_SCALAR, "x"), repr(key).lower())
        self.assertNotIn(str(RFC_SCALAR), repr(key))


class GoVector(unittest.TestCase):
    """The shared vector made by the core's own code (testdata/README.md)."""

    def test_message_hashes_and_header_equal_the_go_side(self) -> None:
        pub = p256.public_from_pem(VECTOR["agent_public_pem"])
        for v in VECTOR["vectors"]:
            with self.subTest(v["name"]):
                scope = wire.scope_for(aud=v["aud"], tenant_id=v["tenant_id"], method=v["method"], path=v["path"], body=v["body_utf8"].encode("utf-8"),
                                       token=VECTOR["bearer_utf8"], kid=v["kid"], created=v["created"], expires=v["expires"], nonce=v["nonce"])
                self.assertEqual(scope.body_sha256, v["body_sha256"])
                self.assertEqual(scope.token_sha256, v["bearer_sha256"])
                self.assertEqual(scope.message().hex(), v["message_hex"])
                sig = wire.unb64url(v["signature_b64url"])
                self.assertTrue(p256.verify(pub, scope.message(), sig))
                self.assertEqual(wire.signature_header(v["kid"], v["created"], v["expires"], v["nonce"], sig), v["header"])
                self.assertEqual(wire.parse_signature_header(v["header"]), (v["kid"], v["created"], v["expires"], v["nonce"], sig))

    def test_every_scope_member_is_covered(self) -> None:
        v = VECTOR["vectors"][0]
        pub = p256.public_from_pem(VECTOR["agent_public_pem"])
        sig = wire.unb64url(v["signature_b64url"])
        base = dict(aud=v["aud"], tenant_id=v["tenant_id"], method=v["method"], path=v["path"], body=v["body_utf8"].encode("utf-8"),
                    token=VECTOR["bearer_utf8"], kid=v["kid"], created=v["created"], expires=v["expires"], nonce=v["nonce"])
        self.assertTrue(p256.verify(pub, wire.scope_for(**base).message(), sig))
        changes = {"aud": "x", "tenant_id": "ten_OTHER", "method": "GET", "path": "/v1/proposals/", "body": b"{}", "token": "another",
                   "kid": "agk_OTHER", "created": v["created"] + 1, "expires": v["expires"] + 1, "nonce": "B" * 22}
        for k, new in changes.items():
            with self.subTest(k):
                self.assertFalse(p256.verify(pub, wire.scope_for(**{**base, k: new}).message(), sig))


class Canonical(unittest.TestCase):
    def test_rfc8785_forms(self) -> None:
        self.assertEqual(wire.canonical({"b": 1, "a": [True, None, "é\u2028\n\"\\"]}), '{"a":[true,null,"é\u2028\\n\\"\\\\"],"b":1}'.encode("utf-8"))
        self.assertEqual(wire.canonical({"\u00e9": 1, "z": 2}), '{"z":2,"\u00e9":1}'.encode("utf-8"))
        self.assertEqual(wire.canonical("\x01\x7f"), b'"\\u0001\x7f"')

    def test_floats_and_unsafe_integers_are_refused(self) -> None:
        for bad in (1.0, 2 ** 53, {"a": 0.5}, {1: "x"}):
            with self.subTest(bad), self.assertRaises(wire.CanonicalError):
                wire.canonical(bad)

    def test_utf16_order_of_member_names(self) -> None:
        # U+FF61 sorts after U+1F600 by code point but before it by UTF-16 code unit (RFC 8785 section 3.2.3)
        self.assertEqual(wire.canonical({"\U0001F600": 1, "\uff61": 2}), '{"\U0001F600":1,"\uff61":2}'.encode("utf-8"))


class Token(unittest.TestCase):
    def test_agent_token_carries_the_closed_claim_set(self) -> None:
        idp = p256.generate()
        claims = wire.AgentClaims(sub="usr_SYNX", aud="aud", tenant_id="ten_SYNT", iat=10, exp=70, agent_id="agt_SYN", delegation_ref="dlg_SYN", cnf_kid="agk_SYN")
        tok = wire.agent_token(idp, "idp-synth", claims)
        h, c, s = tok.split(".")
        self.assertEqual(json.loads(wire.unb64url(h)), {"alg": "ES256", "typ": "JWT", "kid": "idp-synth"})
        self.assertEqual(json.loads(wire.unb64url(c)), {"sub": "usr_SYNX", "aud": "aud", "iss": "noema-poc-idp", "tenant_id": "ten_SYNT", "roles": ["agent"],
                                                       "iat": 10, "exp": 70, "actor_kind": "AGENT", "agent_id": "agt_SYN", "delegation_ref": "dlg_SYN",
                                                       "cnf": {"kid": "agk_SYN"}})
        self.assertTrue(p256.verify(idp.public, f"{h}.{c}".encode("ascii"), wire.unb64url(s)))


if __name__ == "__main__":
    unittest.main()
