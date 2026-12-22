"""decision-record.v3 signing label (A942; AGENT-15, REQ-TRU-001): what the schema states is also what the code and the independent vector do.

Each version has its own domain label. v3 signs `noema/decision-record/v3`, one 0x00 byte and the JCS form of the record without `sig.value`. The vector is
computed here in Python, independently of the Go code (`services/core/trust/grants/record_v3_test.go` requires the same bytes).
"""
import hashlib
import hmac
import json
import subprocess
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
import jcs_ref  # noqa: E402
from validate import FIXTURES, ROOT, SCHEMAS as SCHEMA_DIR  # noqa: E402

LABELS = {1: b"noema/decision-record/v1", 2: b"noema/decision-record/v2", 3: b"noema/decision-record/v3"}
KEY = bytes([2]) * 32  # SYNTHETIC test key k2, the same bytes as in services/core/trust/grants/grants_test.go
VECTOR = FIXTURES / "decision_record_v3_signing_vector.json"
RECORD = FIXTURES / "valid" / "decision-record.v3" / "allow_all_nine_members.json"


def body_of(doc):
    doc = dict(doc)
    doc["sig"] = {"key_id": "k2"}
    return jcs_ref.jcs(doc).encode("utf-8")


class DecisionRecordV3Signing(unittest.TestCase):
    def test_the_v3_vector_exists_and_is_current(self):
        out = subprocess.run([sys.executable, "-I", str(ROOT / "tools" / "decision_record_vector.py"), "--check"], capture_output=True, text=True)
        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertTrue(VECTOR.exists(), "contracts/fixtures/decision_record_v3_signing_vector.json is missing")

    def test_the_vector_is_the_v3_label_over_the_all_members_fixture(self):
        v = json.loads(VECTOR.read_text())
        self.assertEqual(v["label"], LABELS[3].decode())
        self.assertEqual(v["record_fixture"], "valid/decision-record.v3/allow_all_nine_members.json")
        self.assertEqual(v["key_id"], "k2")
        signed = bytes.fromhex(v["signed_bytes_hex"])
        self.assertTrue(signed.startswith(LABELS[3] + b"\x00"))
        self.assertEqual(signed[len(LABELS[3]) + 1:], body_of(json.loads(RECORD.read_text())))
        self.assertEqual(hmac.new(KEY, signed, hashlib.sha256).hexdigest(), v["signature_hex"])

    def test_each_version_has_its_own_label_and_the_signatures_differ(self):
        body = body_of(json.loads(RECORD.read_text()))
        sigs = {n: hmac.new(KEY, label + b"\x00" + body, hashlib.sha256).hexdigest() for n, label in LABELS.items()}
        self.assertEqual(len(set(sigs.values())), 3, "two versions' labels give one signature")
        self.assertEqual(len(set(LABELS.values())), 3)
        v = json.loads(VECTOR.read_text())
        self.assertEqual(v["signature_hex"], sigs[3])
        self.assertNotIn(v["signature_hex"], (sigs[1], sigs[2]))

    def test_the_v2_vector_is_not_the_v3_vector(self):
        v2 = json.loads((FIXTURES / "decision_record_signing_vector.json").read_text())
        v3 = json.loads(VECTOR.read_text())
        self.assertEqual(v2["label"], LABELS[2].decode())
        self.assertNotEqual(v2["signature_hex"], v3["signature_hex"])
        self.assertNotEqual(v2["signed_bytes_hex"][:2 * (len(LABELS[2]) + 1)], v3["signed_bytes_hex"][:2 * (len(LABELS[3]) + 1)])

    def test_the_schema_and_the_doc_state_the_v3_rule(self):
        text = (SCHEMA_DIR / "decision-record.v3.json").read_text()
        self.assertIn("noema/decision-record/v3", text)
        doc = (ROOT / "docs" / "decision-record-v3-signing.md").read_text()
        for needle in ("noema/decision-record/v3", "0x00", "key_id", "SignRecordV3", "VerifyRecordV3", "decision_record_v3_signing_vector.json"):
            self.assertIn(needle, doc, needle)


if __name__ == "__main__":
    unittest.main()
