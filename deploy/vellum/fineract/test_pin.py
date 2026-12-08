"""The Fineract pin (ENV-22; A861, OD-P-161; AGENT-14; INV-14). Vellum Bank runs unmodified Apache Fineract built from an official Apache release source: its version, the SHA-512 of the source
tarball, the fingerprint of the key that signed it, the licence read in the pinned source, and every base image by digest, in one small file (pin.json). No third-party image, no `latest`.
Usage: python3 -I deploy/vellum/fineract/test_pin.py"""
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import verify_pin as vp  # noqa: E402

PIN = json.loads((HERE / "pin.json").read_text(encoding="utf-8"))


class PinFile(unittest.TestCase):
    def test_it_names_one_official_apache_release(self) -> None:
        self.assertEqual(PIN["project"], "Apache Fineract")
        self.assertRegex(PIN["version"], r"^[0-9]+\.[0-9]+\.[0-9]+$")
        for key in ("source_url", "sha512_url", "signature_url", "keys_url"):
            self.assertTrue(PIN[key].startswith("https://downloads.apache.org/fineract/"), key)
        self.assertIn(PIN["version"], PIN["source_url"])
        self.assertNotIn("latest", json.dumps(PIN).lower().replace("unlatest", ""))

    def test_the_source_digest_and_the_signer_are_full_length_values(self) -> None:
        self.assertRegex(PIN["source_sha512"], r"^[0-9a-f]{128}$")
        self.assertRegex(PIN["signer_fingerprint"], r"^[0-9A-F]{40}$")
        self.assertRegex(PIN["signer_signing_fingerprint"], r"^[0-9A-F]{40}$")

    def test_the_licence_was_read_in_the_pinned_source_and_is_recorded(self) -> None:
        lic = PIN["license"]
        self.assertEqual(lic["spdx"], "Apache-2.0")
        self.assertRegex(lic["license_file_sha256"], r"^[0-9a-f]{64}$")
        self.assertRegex(lic["notice_file_sha256"], r"^[0-9a-f]{64}$")
        self.assertIn("read_on", lic)
        self.assertEqual(lic["unmodified"], True)

    def test_every_image_is_pinned_by_digest_and_none_is_a_fineract_image_from_anyone_else(self) -> None:
        for name, ref in PIN["images"].items():
            self.assertRegex(ref, r"^[a-z0-9./_-]+:[A-Za-z0-9._-]+@sha256:[0-9a-f]{64}$", name)
            self.assertTrue(ref.startswith(("postgres:", "eclipse-temurin:")), name)
        self.assertNotIn("fineract", json.dumps(PIN["images"]).lower())

    def test_the_build_is_from_source_unmodified_and_the_runtime_is_the_pinned_jre(self) -> None:
        self.assertEqual(PIN["build"], {"from": "source", "patches": [], "command": "sh ./gradlew --no-daemon -x test -x cucumber :fineract-provider:bootJar"})


class Files(unittest.TestCase):
    # Second vellum-stack run (47541175202): Fineract's user could not read the keystore ("/tls/vellum.p12 (Permission denied)"). A one-shot init gives the file to that user; the host copy stays private.
    def test_the_keystore_is_handed_to_fineracts_user_and_to_nobody_else(self) -> None:
        compose = (HERE.parent / "compose.yml").read_text(encoding="utf-8")
        uid = re.search(r"useradd --system --uid ([0-9]+) ", (HERE / "Dockerfile").read_text(encoding="utf-8"))
        self.assertIsNotNone(uid, "Fineract's user needs a fixed uid")
        self.assertIn("  vellum-tls-init:", compose)
        init = compose.partition("  vellum-tls-init:")[2].partition("  vellum-fineract:")[0]
        server = compose.partition("  vellum-fineract:")[2]
        self.assertIn(f"install -o {uid.group(1)} -g {uid.group(1)} -m 0400 /in/vellum.p12 /tls/vellum.p12", init)
        self.assertIn("./secrets/tls:/in:ro", init)
        self.assertIn('network_mode: none', init)
        self.assertIn("vellum_tls:/tls:ro", server)
        self.assertNotIn("./secrets/tls", server)
        self.assertIn("vellum-tls-init: {condition: service_completed_successfully}", server)
        self.assertNotIn("chmod", (HERE.parent / "tls.sh").read_text(encoding="utf-8"))

    # First vellum-stack run (47539175379): the release tarball ships gradlew without the execute bit, so `./gradlew` is "Permission denied". The source is not changed; sh runs it.
    def test_the_dockerfile_runs_the_pinned_build_command_through_sh(self) -> None:
        text = (HERE / "Dockerfile").read_text(encoding="utf-8")
        self.assertIn("RUN " + PIN["build"]["command"] + " && ", text)
        self.assertTrue(PIN["build"]["command"].startswith("sh ./gradlew "))
        self.assertNotIn("chmod", text)

    def test_no_vellum_compose_or_docker_file_uses_latest_or_an_undigested_image(self) -> None:
        root = HERE.parent
        for p in list(root.rglob("*.yml")) + list(root.rglob("Dockerfile")):
            for line in p.read_text(encoding="utf-8").splitlines():
                code = line.split("#", 1)[0]
                m = re.search(r"^\s*(?:image:|FROM)\s+(\S+)", code)
                if m and not m.group(1).startswith("${"):
                    self.assertIn("@sha256:", m.group(1), f"{p.name}: {code.strip()}")
                    self.assertNotIn(":latest", m.group(1), f"{p.name}: {code.strip()}")


class Verify(unittest.TestCase):
    def test_a_matching_tarball_passes_and_one_changed_byte_fails(self) -> None:
        data = b"synthetic source tarball"
        pin = {"source_sha512": hashlib.sha512(data).hexdigest()}
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "src.tar.gz"
            p.write_bytes(data)
            self.assertEqual(vp.check_digest(p, pin), [])
            p.write_bytes(data + b"x")
            self.assertEqual(len(vp.check_digest(p, pin)), 1)

    def test_the_published_sha512_file_must_agree_with_the_pin(self) -> None:
        pin = {"source_sha512": "ab" * 64}
        self.assertEqual(vp.parse_sha512_file("src.tar.gz: " + "AB" * 32 + " " + "AB" * 32 + "\n"), "ab" * 64)
        self.assertEqual(vp.parse_sha512_file(("ab" * 64) + "  src.tar.gz\n"), "ab" * 64)
        self.assertEqual(vp.check_published(("ab" * 64) + "  src.tar.gz\n", pin), [])
        self.assertEqual(len(vp.check_published(("cd" * 64) + "  src.tar.gz\n", pin)), 1)
        self.assertEqual(len(vp.check_published("garbage", pin)), 1)

    def test_the_signature_must_come_from_the_pinned_signer(self) -> None:
        pin = {"signer_fingerprint": "A" * 40, "signer_signing_fingerprint": "B" * 40}
        good = "[GNUPG:] GOODSIG X name\n[GNUPG:] VALIDSIG " + "B" * 40 + " 2026-10-26 1 0 4 0 22 8 00 " + "A" * 40 + "\n"
        self.assertEqual(vp.check_signature(good, pin), [])
        other = good.replace("A" * 40, "C" * 40).replace("B" * 40, "D" * 40)
        self.assertEqual(len(vp.check_signature(other, pin)), 1)
        self.assertEqual(len(vp.check_signature("[GNUPG:] BADSIG X name\n", pin)), 1)
        self.assertEqual(len(vp.check_signature("", pin)), 1)


class Gradle(unittest.TestCase):
    """A885 order: the Gradle distribution the release's wrapper names is fetched, checked against a pinned SHA-256 and put where the wrapper looks. Fineract's source is not changed."""

    URL = "https://services.gradle.org/distributions/gradle-9.7.1-bin.zip"

    def wrapper(self, url: str) -> str:
        return "distributionBase=GRADLE_USER_HOME\ndistributionUrl=" + url.replace(":", "\\:") + "\nzipStorePath=wrapper/dists\n"

    def test_the_distribution_is_pinned_by_url_and_sha256(self) -> None:
        self.assertEqual(PIN["gradle"]["distribution_url"], self.URL)
        self.assertRegex(PIN["gradle"]["distribution_sha256"], r"^[0-9a-f]{64}$")

    def test_a_verified_distribution_is_seeded_where_the_wrapper_looks(self) -> None:
        data = b"synthetic distribution"
        pin = {"gradle": {"distribution_url": self.URL, "distribution_sha256": hashlib.sha256(data).hexdigest()}}
        with tempfile.TemporaryDirectory() as d:
            z = Path(d) / "g.zip"
            z.write_bytes(data)
            home = Path(d) / "home"
            self.assertEqual(vp.seed_gradle(z, self.wrapper(self.URL), home, pin), [])
            self.assertEqual((home / "wrapper/dists/gradle-9.7.1-bin/1w1c7tv4s851m17nbqdsro2tv/gradle-9.7.1-bin.zip").read_bytes(), data)

    def test_a_changed_distribution_or_another_wrapper_url_seeds_nothing(self) -> None:
        data = b"synthetic distribution"
        pin = {"gradle": {"distribution_url": self.URL, "distribution_sha256": hashlib.sha256(data).hexdigest()}}
        with tempfile.TemporaryDirectory() as d:
            z, home = Path(d) / "g.zip", Path(d) / "home"
            z.write_bytes(data + b"x")
            self.assertEqual(len(vp.seed_gradle(z, self.wrapper(self.URL), home, pin)), 1)
            z.write_bytes(data)
            self.assertEqual(len(vp.seed_gradle(z, self.wrapper(self.URL.replace("9.7.1", "9.9.9")), home, pin)), 1)
            self.assertEqual(len(vp.seed_gradle(z, "nothing=here\n", home, pin)), 1)
            self.assertFalse(home.exists())

    def test_the_build_seeds_the_distribution_and_proves_the_source_unchanged(self) -> None:
        # run 47577258621: `tar -d --strip-components=1` fails on the tarball's own top directory, whose stripped name is empty. The proof is a hash list of every extracted file, checked after the build.
        text = (HERE / "Dockerfile").read_text(encoding="utf-8")
        listed = text.find("find . -type f -print0 | xargs -0 sha256sum > /src/source.sha256")
        seed, build = text.find("verify_pin.py --seed-gradle"), text.find("RUN " + PIN["build"]["command"])
        same = text.find("sha256sum --check --quiet --strict /src/source.sha256")
        self.assertTrue(0 <= listed < seed < build < same, (listed, seed, build, same))
        self.assertNotIn("tar -d", text)


class Tls(unittest.TestCase):
    # ENV-21, ENV-22: the proxy trusts a synthetic bench CA, mounted as a file, for Fineract; the CA's key does not outlive the one certificate it signs.
    def test_the_certificate_comes_from_a_synthetic_ca_whose_key_is_gone(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            env = dict(os.environ, MSYS_NO_PATHCONV="1")
            at = Path(d).as_posix()

            def run(*args: str) -> str:
                return subprocess.run(args, check=True, capture_output=True, text=True, env=env).stdout

            run("sh", (HERE.parent / "tls.sh").as_posix(), at)
            self.assertEqual(sorted(os.listdir(d)), ["ca.crt", "vellum.crt", "vellum.p12"])
            run("openssl", "verify", "-CAfile", f"{at}/ca.crt", f"{at}/vellum.crt")
            ca, server = run("openssl", "x509", "-in", f"{at}/ca.crt", "-noout", "-text"), run("openssl", "x509", "-in", f"{at}/vellum.crt", "-noout", "-text")
            self.assertIn("SYNTHETIC", ca)
            self.assertIn("CA:TRUE", ca)
            self.assertIn("CA:FALSE", server)
            self.assertIn("DNS:vellum-fineract", server)


if __name__ == "__main__":
    unittest.main()
