"""SEC-21 (A2010): the body of a qualification record, prepared for signing. SYNTHETIC records."""
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools" / "qualsign"))
import prepare  # noqa: E402

REC = {"schema_version": "1.0", "b": 2, "a": "x", "sig": {"key_id": "qualification.ed25519.1", "value": "0" * 128}}


class Prepare(unittest.TestCase):
    def test_sig_is_removed_the_tenant_is_added_and_keys_are_sorted(self) -> None:
        self.assertEqual(prepare.body(REC, "t1"), '{"a":"x","b":2,"schema_version":"1.0","tenant_id":"t1"}')

    def test_no_tenant_and_another_major_are_refused(self) -> None:
        with self.assertRaises(ValueError):
            prepare.body(REC, "")
        with self.assertRaises(ValueError):
            prepare.body({**REC, "schema_version": "2.0"}, "t1")

    def test_the_input_is_not_changed(self) -> None:
        before = dict(REC)
        prepare.body(REC, "t1")
        self.assertEqual(REC, before)

    def test_the_command_prints_the_body_only(self) -> None:
        import json
        import tempfile
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "r.json"
            p.write_text(json.dumps(REC), encoding="utf-8")
            done = subprocess.run([sys.executable, "-I", str(ROOT / "tools/qualsign/prepare.py"), str(p), "t1"], capture_output=True, check=False)
        self.assertEqual((done.returncode, done.stdout.decode()), (0, '{"a":"x","b":2,"schema_version":"1.0","tenant_id":"t1"}'))


if __name__ == "__main__":
    unittest.main()


class Kinds(unittest.TestCase):
    """R23: the soak and release-record kinds carry no tenant; only the connector qualification is signed for a tenant."""

    def test_the_new_kinds_sign_the_record_without_sig_and_without_a_tenant(self) -> None:
        for kind in ("soak-qualification", "model-qualification", "release-attestation"):
            self.assertEqual(prepare.body(REC, "", kind=kind), '{"a":"x","b":2,"schema_version":"1.0"}', kind)
            self.assertEqual(prepare.body(REC, "t1", kind=kind), '{"a":"x","b":2,"schema_version":"1.0"}', kind)

    def test_an_unknown_kind_and_a_tenantless_connector_record_are_refused(self) -> None:
        with self.assertRaises(ValueError):
            prepare.body(REC, "t1", kind="receipt")
        with self.assertRaises(ValueError):
            prepare.body(REC, "", kind="connector-qualification")
