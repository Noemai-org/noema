"""The anchor store identity init step (deploy/compose/ops-anchor/init.py; REC-07, REQ-AUD-007, REQ-SEC-001; INV-29, AGENT-16, AGENT-13; A2390d).

The ops process reads the two identities of the anchor store (a put-only writer and a read-only reader) from two files with the shared checked reader: a regular file owned by the process user, mode 0400,
no link. Compose cannot give a file secret that mode or owner, so a one-shot step copies two file secrets into one volume and checks each by reading it as that user. These tests run the real script on real
files (the target user is the current user, so no privilege is needed) and check that it fails closed and never prints a value. SYNTHETIC values: no real store, key or secret."""
import json
import os
import stat
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / "init.py"
DOC = {"schema_version": "1.0", "region": "us-east-1", "bucket": "noema-synthetic-anchor", "key_id": "SYNTHETICWRITER00001", "secret": "synthetic-writer-secret-not-real"}
READER = {**DOC, "key_id": "SYNTHETICREADER00001", "secret": "synthetic-reader-secret-not-real"}


class InitAnchorStore(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        root = Path(self.tmp.name)
        self.src, self.out = root / "src", root / "out"
        self.src.mkdir()
        self.out.mkdir()
        self.put("anchor_writer_settings", DOC)
        self.put("anchor_verifier_settings", READER)

    def put(self, name: str, doc) -> None:
        (self.src / name).write_text(doc if isinstance(doc, str) else json.dumps(doc), encoding="utf-8")

    def run_step(self, **extra: str) -> subprocess.CompletedProcess[str]:
        spec = f"anchor_writer_settings={self.out}/writer.json anchor_verifier_settings={self.out}/verifier.json"
        env = {"PATH": os.environ.get("PATH", ""), "ANCHOR_INIT_SRC": str(self.src), "ANCHOR_INIT_FILES": spec, "ANCHOR_INIT_UID": str(os.getuid()), "ANCHOR_INIT_GID": str(os.getgid())}
        env.update(extra)
        return subprocess.run([sys.executable, "-I", str(SCRIPT)], env=env, capture_output=True, text=True, check=False)

    def assert_nothing_written_and_no_value_printed(self, r: subprocess.CompletedProcess[str]) -> None:
        self.assertNotEqual(r.returncode, 0)
        self.assertEqual(sorted(p.name for p in self.out.iterdir()), [])
        for secret in (DOC["secret"], READER["secret"], DOC["key_id"], READER["key_id"]):
            self.assertNotIn(secret, r.stdout + r.stderr)

    def test_two_files_are_written_mode_0400_owned_by_the_user_and_equal_the_secrets(self) -> None:
        r = self.run_step()
        self.assertEqual(r.returncode, 0, r.stderr)
        for name, doc in (("writer.json", DOC), ("verifier.json", READER)):
            st = (self.out / name).stat()
            self.assertEqual(stat.S_IMODE(st.st_mode), 0o400)
            self.assertEqual(st.st_uid, os.getuid())
            self.assertEqual(json.loads((self.out / name).read_text(encoding="utf-8")), doc)
        for secret in (DOC["secret"], READER["secret"]):
            self.assertNotIn(secret, r.stdout + r.stderr)

    def test_a_second_run_replaces_the_files(self) -> None:
        self.assertEqual(self.run_step().returncode, 0)
        self.assertEqual(self.run_step().returncode, 0)

    def test_the_reader_must_be_another_identity_than_the_writer(self) -> None:
        for same in ({**READER, "key_id": DOC["key_id"]}, DOC):
            self.put("anchor_verifier_settings", same)
            self.assert_nothing_written_and_no_value_printed(self.run_step())

    def test_a_document_that_is_not_the_stores_is_refused(self) -> None:
        bad = {"an unknown member": {**DOC, "extra": "x"}, "another schema version": {**DOC, "schema_version": "2.0"}, "an empty secret": {**DOC, "secret": ""},
               "a region that is not one": {**DOC, "region": "mars"}, "a bucket that is not one": {**DOC, "bucket": "A_B"}, "a missing key id": {k: v for k, v in DOC.items() if k != "key_id"},
               "not JSON": "not json", "trailing data": json.dumps(DOC) + "{}", "a list": [DOC], "a number as the secret": {**DOC, "secret": 7}}
        for label, doc in bad.items():
            with self.subTest(label):
                self.put("anchor_writer_settings", doc)
                self.assert_nothing_written_and_no_value_printed(self.run_step())

    def test_a_missing_or_linked_secret_is_refused(self) -> None:
        (self.src / "anchor_writer_settings").unlink()
        self.assert_nothing_written_and_no_value_printed(self.run_step())
        (self.src / "real").write_text(json.dumps(DOC), encoding="utf-8")
        (self.src / "anchor_writer_settings").symlink_to(self.src / "real")
        self.assert_nothing_written_and_no_value_printed(self.run_step())

    def test_a_bad_specification_is_refused(self) -> None:
        for spec in ("", f"anchor_writer_settings={self.out}/w.json", f"anchor_writer_settings=relative.json anchor_verifier_settings={self.out}/v.json",
                     f"anchor_writer_settings={self.out}/x.json anchor_verifier_settings={self.out}/x.json", f"anchor_writer_settings={self.out}/../w.json anchor_verifier_settings={self.out}/v.json",
                     f"anchor_writer_settings={self.out}/w.json anchor_verifier_settings={self.out}/v.json extra={self.out}/e.json"):
            with self.subTest(spec):
                self.assert_nothing_written_and_no_value_printed(self.run_step(ANCHOR_INIT_FILES=spec))

    def test_a_root_or_missing_user_is_refused(self) -> None:
        for extra in ({"ANCHOR_INIT_UID": "0"}, {"ANCHOR_INIT_UID": ""}, {"ANCHOR_INIT_GID": "root"}):
            self.assert_nothing_written_and_no_value_printed(self.run_step(**extra))

    def test_a_directory_with_another_entry_is_refused(self) -> None:
        (self.out / "other").write_text("x", encoding="utf-8")
        r = self.run_step()
        self.assertNotEqual(r.returncode, 0)
        self.assertFalse((self.out / "writer.json").exists())


if __name__ == "__main__":
    unittest.main()
