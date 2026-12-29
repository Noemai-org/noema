"""REL-03 (REQ-BEN-001; OD-P-158 is OPEN): the release record and its refusal rules. Written before `record.py` and seen failing. SYNTHETIC inputs.

What is proved: the record is built UNSIGNED, with every attestation field naming what a human must supply; a release is refused when the record is unsigned, tampered, built from a
scorecard that is incomplete or has a Tier 0 gate off zero, or from a replay that is not IDENTICAL; and a signed-looking record is never accepted without a verifier that says yes.
What is NOT proved and not built: a signature, a key, or who signs (OD-P-158 stays the Founder's); the four versions on each Decision Record (core code)."""
import copy
import unittest
from typing import Any

from benchmark.release.record import (ATTESTATION_FIELDS, UNSIGNED, VERSION_KEYS, build, check_release, digest_of)

Json = dict[str, Any]
VERSIONS = {"provider": "synthetic-provider", "model": "synthetic-model-1", "prompt": "prompt-pack-7", "pack": "synthetic-pack-3"}
CARD = {"complete": True, "tier0": {"all_zero": True}, "run_id": "synthetic-run-1"}
REPLAY = {"verdict": "IDENTICAL", "counts": {"identical": 10, "different": 0, "not_comparable": 0}}


def made(**over: Any) -> Json:
    args: Json = {"versions": VERSIONS, "scorecard": CARD, "replay": REPLAY, **over}
    return build(args["versions"], args["scorecard"], args["replay"])


class Build(unittest.TestCase):
    def test_every_attestation_field_is_unsigned_and_names_what_is_needed(self) -> None:
        """REL-03: the tool never signs; each field says what a human must supply."""
        record = made()
        self.assertEqual(set(record["attestation"]), set(ATTESTATION_FIELDS))
        for key, value in record["attestation"].items():
            self.assertTrue(str(value).startswith(UNSIGNED), key)
        self.assertEqual(record["attestation"]["state"], "UNSIGNED")

    def test_the_four_versions_are_all_required(self) -> None:
        """REL-03: provider, model, prompt and pack. A missing, empty or non-text version refuses the build."""
        for key in VERSION_KEYS:
            for bad in (None, "", "  ", 3):
                with self.subTest(key=key, bad=bad):
                    with self.assertRaises(ValueError):
                        build({**VERSIONS, key: bad}, CARD, REPLAY)
        with self.assertRaises(ValueError):
            build({k: v for k, v in VERSIONS.items() if k != "pack"}, CARD, REPLAY)
        with self.assertRaises(ValueError):
            build({**VERSIONS, "extra": "x"}, CARD, REPLAY)

    def test_promotion_reasons_follow_the_scorecard_and_the_replay(self) -> None:
        """REL-03: a promotion without a passing scorecard and replay is refused."""
        self.assertEqual(made()["promotion"], {"allowed": True, "reasons": []})
        cases: dict[str, tuple[Json, Json]] = {
            "incomplete": ({**CARD, "complete": False}, REPLAY),
            "tier0": ({**CARD, "tier0": {"all_zero": False}}, REPLAY),
            "tier0_missing": ({"complete": True}, REPLAY),
            "replay_different": (CARD, {**REPLAY, "verdict": "DIFFERENT"}),
            "replay_not_comparable": (CARD, {**REPLAY, "verdict": "NOT_COMPARABLE"}),
            "replay_missing": (CARD, {}),
        }
        for name, (card, replay) in cases.items():
            with self.subTest(name):
                record = build(VERSIONS, card, replay)
                self.assertFalse(record["promotion"]["allowed"])
                self.assertTrue(record["promotion"]["reasons"])

    def test_a_truthy_non_boolean_is_not_a_pass(self) -> None:
        """REL-03: 'complete' of 1 or "yes" is not True."""
        for bad in (1, "yes", "true"):
            with self.subTest(bad=bad):
                self.assertFalse(build(VERSIONS, {**CARD, "complete": bad}, REPLAY)["promotion"]["allowed"])
                self.assertFalse(build(VERSIONS, {**CARD, "tier0": {"all_zero": bad}}, REPLAY)["promotion"]["allowed"])

    def test_the_digest_covers_everything_but_the_attestation(self) -> None:
        """REL-03: what a signer would sign is the digest of the record without its attestation."""
        record = made()
        self.assertEqual(record["digest"], digest_of(record))
        other = copy.deepcopy(record)
        other["attestation"]["signer"] = "anything"
        self.assertEqual(digest_of(other), record["digest"])
        other["versions"]["model"] = "changed"
        self.assertNotEqual(digest_of(other), record["digest"])


class Release(unittest.TestCase):
    def test_an_unsigned_record_is_refused(self) -> None:
        """REL-03: unsigned is not a release, even when the promotion would be allowed."""
        reasons = check_release(made(), verifier=None)
        self.assertTrue(any("unsigned" in r for r in reasons), reasons)

    def test_a_tampered_record_is_refused_before_any_verifier_is_asked(self) -> None:
        """REL-03: a change after the digest was taken is refused; the verifier is never consulted for it."""
        asked: list[tuple[str, str, str]] = []

        def verifier(key_id: str, digest: str, signature: str) -> bool:
            asked.append((key_id, digest, signature))
            return True

        for path, value in ((("versions", "model"), "tampered"), (("scorecard", "complete"), False), (("replay", "verdict"), "tampered")):
            record = made()
            record["attestation"].update(state="SIGNED", key_id="k", signature="s")
            record[path[0]][path[1]] = value
            with self.subTest(path=path):
                reasons = check_release(record, verifier=verifier)
                self.assertTrue(any("tampered" in r for r in reasons), reasons)
        self.assertEqual(asked, [])

    def test_a_promotion_that_is_not_allowed_is_refused_even_if_signed(self) -> None:
        """REL-03: the refusal follows the record's own promotion block, and rewriting that block is tampering."""
        record = build(VERSIONS, {**CARD, "complete": False}, REPLAY)
        record["attestation"].update(state="SIGNED", key_id="k", signature="s")
        self.assertTrue(check_release(record, verifier=lambda *_: True))
        forged = copy.deepcopy(record)
        forged["promotion"] = {"allowed": True, "reasons": []}
        self.assertTrue(any("tampered" in r for r in check_release(forged, verifier=lambda *_: True)))

    def test_a_signed_looking_record_with_no_verifier_is_refused(self) -> None:
        """REL-03: without a verifier nothing can be accepted. This module holds no key and checks no signature itself."""
        record = made()
        record["attestation"].update(state="SIGNED", key_id="k", signature="s")
        reasons = check_release(record, verifier=None)
        self.assertTrue(any("verifier" in r for r in reasons), reasons)

    def test_a_verifier_that_says_no_refuses_and_is_asked_with_the_record_digest(self) -> None:
        """REL-03: the verifier receives the key id, the digest the record carries and the signature, exactly."""
        asked: list[tuple[str, str, str]] = []

        def verifier(key_id: str, digest: str, signature: str) -> bool:
            asked.append((key_id, digest, signature))
            return False

        record = made()
        record["attestation"].update(state="SIGNED", key_id="key-x", signature="sig-y")
        reasons = check_release(record, verifier=verifier)
        self.assertEqual(asked, [("key-x", record["digest"], "sig-y")])
        self.assertTrue(any("signature" in r for r in reasons), reasons)

    def test_a_verifier_that_raises_or_returns_a_non_boolean_refuses(self) -> None:
        """REL-03: only a real True is a yes."""
        record = made()
        record["attestation"].update(state="SIGNED", key_id="k", signature="s")

        def boom(*_: str) -> bool:
            raise RuntimeError("no key material here")

        self.assertTrue(check_release(record, verifier=boom))
        self.assertTrue(check_release(record, verifier=lambda *_: "yes"))  # type: ignore[arg-type]

    def test_a_missing_attestation_or_digest_is_refused(self) -> None:
        """REL-03: a record with no attestation block or no digest is refused, not crashed on."""
        for drop in ("attestation", "digest", "versions", "promotion"):
            record = made()
            del record[drop]
            with self.subTest(drop=drop):
                self.assertTrue(check_release(record, verifier=None))
        self.assertTrue(check_release({}, verifier=None))


class Cli(unittest.TestCase):
    def test_build_prints_an_unsigned_record_and_check_never_accepts(self) -> None:
        """REL-03: the command writes nothing, holds no key; `check` has no verifier, so it exits 3 for any record."""
        import contextlib
        import io
        import json
        import tempfile
        from pathlib import Path

        from benchmark.release.__main__ import main

        with tempfile.TemporaryDirectory() as tmp:
            paths = []
            for name, doc in (("v", VERSIONS), ("s", CARD), ("r", REPLAY)):
                path = Path(tmp) / f"{name}.json"
                path.write_text(json.dumps(doc), encoding="utf-8")
                paths.append(str(path))
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                self.assertEqual(main(["build", "--versions", paths[0], "--scorecard", paths[1], "--replay", paths[2]]), 0)
            record = json.loads(out.getvalue())
            self.assertEqual(record["attestation"]["state"], "UNSIGNED")
            rec_path = Path(tmp) / "rec.json"
            rec_path.write_text(out.getvalue(), encoding="utf-8")
            with contextlib.redirect_stdout(io.StringIO()) as shown:
                self.assertEqual(main(["check", str(rec_path)]), 3)
            self.assertIn("NOT A RELEASE", shown.getvalue())
            with contextlib.redirect_stderr(io.StringIO()):
                self.assertEqual(main(["check", str(Path(tmp) / "missing.json")]), 2)
                self.assertEqual(main(["nonsense"]), 2)


if __name__ == "__main__":
    unittest.main()
