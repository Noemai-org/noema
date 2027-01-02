"""SEC-07 / G3 (A2329, A2331): the fingerprint of the hidden seed, printed from stdin so the Founder never computes it by hand. The fingerprint is the SHA-256 of the seed's bytes, as lowercase hex, with ONE trailing newline removed. SYNTHETIC test vectors only: these are not the Founder's seed."""
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools" / "ci"))  # run as `python3 -I tools/ci/test_seed_fingerprint.py`, which drops the checkout root from the path
import seed_fingerprint  # noqa: E402
ABC = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"  # SHA-256("abc"), the NIST test vector
EMPTY = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"


class Fingerprint(unittest.TestCase):
    def test_the_nist_vector(self) -> None:
        self.assertEqual(seed_fingerprint.fingerprint(b"abc"), ABC)

    def test_one_trailing_newline_is_removed_and_no_more(self) -> None:
        self.assertEqual(seed_fingerprint.fingerprint(b"abc\n"), ABC)
        self.assertNotEqual(seed_fingerprint.fingerprint(b"abc\n\n"), ABC)
        self.assertNotEqual(seed_fingerprint.fingerprint(b"abc "), ABC)

    def test_an_empty_seed_is_refused(self) -> None:
        with self.assertRaises(seed_fingerprint.SeedError):
            seed_fingerprint.fingerprint(b"")
        with self.assertRaises(seed_fingerprint.SeedError):
            seed_fingerprint.fingerprint(b"\n")

    def test_the_command_prints_only_the_fingerprint_and_never_the_seed(self) -> None:
        done = subprocess.run([sys.executable, "-I", str(ROOT / "tools" / "ci" / "seed_fingerprint.py")], input=b"abc\n", capture_output=True, cwd=ROOT, check=False)
        self.assertEqual((done.returncode, done.stdout.decode().strip(), done.stderr), (0, ABC, b""))

    def test_the_command_refuses_an_empty_seed_and_prints_no_fingerprint(self) -> None:
        done = subprocess.run([sys.executable, "-I", str(ROOT / "tools" / "ci" / "seed_fingerprint.py")], input=b"", capture_output=True, cwd=ROOT, check=False)
        self.assertEqual((done.returncode, done.stdout), (2, b""))
        self.assertNotIn(EMPTY, done.stderr.decode())


if __name__ == "__main__":
    unittest.main()
