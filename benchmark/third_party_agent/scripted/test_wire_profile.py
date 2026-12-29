"""ING-01 (A2068, A2213 to A2215; the Founder's order of 29 Dec 2026, item 6): the RFC 9421 builder of `wire.py` held to the core's verifier.

`services/core/edge/proposalsig/testdata/python_profile_vector.json` is one request the builder signed; `services/core/edge/proposalsig/rfc9421_python_vector_test.go` makes the core's real Verifier accept it
and refuse it when a signed byte changes. These tests hold the builder to the vector from this side: the digest, the parameters and the signature base it builds from the
vector's fields are the vector's bytes, and its signature verifies with the vector's public key, in the low-S form. SYNTHETIC; the file holds the public key only."""
import base64
import json
import re
import unittest
from pathlib import Path

from . import p256, wire

VECTOR = Path(__file__).resolve().parents[3] / "services" / "core" / "edge" / "proposalsig" / "testdata" / "python_profile_vector.json"
N = p256.N


def _vector() -> dict[str, object]:
    doc: dict[str, object] = json.loads(VECTOR.read_text(encoding="utf-8"))
    return doc


class TheProfileVector(unittest.TestCase):
    def setUp(self) -> None:
        self.v = _vector()
        self.h: dict[str, str] = self.v["headers"]  # type: ignore[assignment]

    def test_it_is_synthetic_and_holds_no_private_key(self) -> None:
        text = VECTOR.read_text(encoding="utf-8")
        self.assertEqual(self.v["label"], "SYNTHETIC")
        self.assertNotIn("PRIVATE", text)

    def test_the_digest_is_the_builders_over_the_exact_body(self) -> None:
        self.assertEqual(self.h["Content-Digest"], wire.content_digest(str(self.v["body"]).encode("utf-8")))

    def test_the_signature_input_is_the_builders_parameters(self) -> None:
        params = wire.profile_params(str(self.v["keyid"]), int(self.v["created"]), int(self.v["expires"]), str(self.v["nonce"]))  # type: ignore[call-overload]
        self.assertEqual(self.h["Signature-Input"], f"{wire.PROFILE_LABEL}={params}")
        self.assertIn(f'tag="{wire.PROFILE_TAG}"', params)
        self.assertNotIn("alg=", params)  # the algorithm is the registered key's, never the request's

    def test_the_base_is_the_builders_and_the_signature_verifies_over_it(self) -> None:
        fields = {"content-digest": self.h["Content-Digest"], "content-type": self.h["Content-Type"], "authorization": self.h["Authorization"]}
        params = wire.profile_params(str(self.v["keyid"]), int(self.v["created"]), int(self.v["expires"]), str(self.v["nonce"]))  # type: ignore[call-overload]
        base = wire.signature_base("POST", str(self.v["public_address"]) + str(self.v["path"]), fields, params)
        self.assertEqual(base.decode("ascii"), self.v["signature_base"])
        m = re.fullmatch(rf"{wire.PROFILE_LABEL}=:([A-Za-z0-9+/=]+):", self.h["Signature"])
        self.assertIsNotNone(m)
        assert m is not None
        sig = base64.b64decode(m.group(1))
        self.assertEqual(len(sig), 64)
        self.assertTrue(p256.verify(p256.public_from_pem(str(self.v["public_key_pem"])), base, sig))
        self.assertLessEqual(int.from_bytes(sig[32:], "big"), N // 2, "the low-S form")

    def test_a_changed_byte_of_the_base_does_not_verify(self) -> None:
        base = str(self.v["signature_base"]).encode("ascii")
        sig_text = self.h["Signature"].split(":")[1]
        sig = base64.b64decode(sig_text)
        key = p256.public_from_pem(str(self.v["public_key_pem"]))
        self.assertFalse(p256.verify(key, base.replace(b"SYNTH01", b"SYNTH02"), sig))

    def test_the_covered_components_are_the_closed_list_without_the_pass(self) -> None:
        self.assertEqual(wire.PROFILE_COMPONENTS, ("@method", "@target-uri", "content-digest", "content-type", "authorization"))


if __name__ == "__main__":
    unittest.main()
