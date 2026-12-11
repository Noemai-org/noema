"""The database image's sources (deploy/spike/pgsodium/Dockerfile; ruling A1036): building it fetches nothing from github.com. libsodium is the base image's
distro package at a pinned version; pgsodium is a committed archive of the pinned commit, checked against its SHA-256 before it is unpacked. Reads files; builds nothing."""
import hashlib
import re
import tarfile
import unittest
from pathlib import Path

FOLDER = Path(__file__).resolve().parents[2] / "deploy" / "spike" / "pgsodium"
DOCKERFILE = FOLDER / "Dockerfile"


def instructions() -> list[str]:
    """The Dockerfile's instructions: comments dropped, continued lines joined."""
    kept = [line for line in DOCKERFILE.read_text(encoding="utf-8").splitlines() if not line.lstrip().startswith("#")]
    return [line for line in "\n".join(kept).replace("\\\n", " ").splitlines() if line.strip()]


def argument(name: str) -> str:
    found = [match.group(1) for line in instructions() if (match := re.fullmatch(rf"ARG {name}=(\S+)", line))]
    assert len(found) == 1, f"ARG {name} is given {len(found)} times"
    return found[0]


def archive() -> Path:
    found = sorted((FOLDER / "vendor").glob("pgsodium-*.tar.gz"))
    assert len(found) == 1, f"one pgsodium archive is expected, found {len(found)}"
    return found[0]


class NothingFromGitHub(unittest.TestCase):
    def test_no_instruction_names_github_or_downloads_by_url(self) -> None:
        for line in instructions():
            self.assertNotIn("github", line.lower())
            self.assertNotRegex(line, r"\b(curl|wget)\b|\bgit (clone|fetch)\b|https?://")

    def test_libsodium_is_the_distro_package_at_the_pinned_version(self) -> None:
        installs = " ".join(line for line in instructions() if line.startswith("RUN apk add"))
        self.assertRegex(installs, r"\blibsodium-dev~=1\.0\.22(\s|$)")

    def test_the_pgsodium_archive_is_checked_against_its_pin_before_it_is_unpacked(self) -> None:
        self.assertEqual(argument("PGSODIUM_SHA256"), hashlib.sha256(archive().read_bytes()).hexdigest())
        self.assertIn(f"COPY vendor/{archive().name} pgsodium.tar.gz", instructions())
        step = next(line for line in instructions() if line.startswith("RUN ") and "tar -xzf pgsodium.tar.gz" in line)
        self.assertIn('echo "${PGSODIUM_SHA256}  pgsodium.tar.gz" | sha256sum -c -', step)
        self.assertLess(step.index("sha256sum -c -"), step.index("tar -xzf"), "the archive is unpacked before it is checked")

    def test_the_archive_is_of_the_pinned_commit(self) -> None:
        with tarfile.open(archive()) as tar:
            tar.getmembers()
            self.assertEqual(tar.pax_headers.get("comment"), argument("PGSODIUM_COMMIT"))  # git archive records the commit it was made from
        self.assertIn(argument("PGSODIUM_COMMIT")[:8], archive().name)


if __name__ == "__main__":
    unittest.main()
