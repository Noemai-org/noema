#!/usr/bin/env python3
"""Verifies the Fineract source tarball against pin.json (ENV-22; A861; AGENT-14). Offline checks take files; `--fetch` downloads them from the pinned Apache URLs first.

  verify_pin.py --fetch DIR            download the tarball, its .sha512, its .asc and the KEYS file into DIR, then verify
  verify_pin.py --tarball F --sha512 F --sig F --keys F

It checks: the tarball's SHA-512 equals the pin; the .sha512 Apache published equals the pin (so the pin and Apache agree); the signature is GOOD and made by the pinned key (both fingerprints). A mismatch
exits 1 and names it. Standard library and the `gpg` command only.
"""
import argparse
import hashlib
import json
import re
import subprocess
import sys
import tempfile
import urllib.request
from pathlib import Path

PIN = Path(__file__).resolve().parent / "pin.json"


def parse_sha512_file(text: str) -> str:
    """The first 128 hex digits of the file, lower case. Apache publishes either `hash  name` or gpg's grouped upper-case form `name: HHHHHHHH HHHHHHHH ...`; a leading `name:` is dropped, spaces are ignored."""
    body = re.sub(r"^[^\n:]*:\s", "", text, count=1) if re.match(r"^[^\n:]*:\s", text) else text
    m = re.search(r"[0-9a-fA-F]{128}", re.sub(r"\s+", "", body))
    return m.group(0).lower() if m else ""


def check_digest(tarball: Path, pin: dict) -> list:
    got = hashlib.sha512(tarball.read_bytes()).hexdigest()
    return [] if got == pin["source_sha512"] else [f"the tarball's SHA-512 is {got[:16]}..., the pin says {pin['source_sha512'][:16]}..."]


def check_published(text: str, pin: dict) -> list:
    got = parse_sha512_file(text)
    if len(got) != 128:
        return ["the published .sha512 file holds no SHA-512"]
    return [] if got == pin["source_sha512"] else ["the SHA-512 Apache published is not the pinned one"]


def check_signature(status: str, pin: dict) -> list:
    if "[GNUPG:] GOODSIG" not in status:
        return ["the signature is not a good signature"]
    for line in status.splitlines():
        parts = line.split()
        if len(parts) >= 12 and parts[:2] == ["[GNUPG:]", "VALIDSIG"]:
            if parts[2] == pin["signer_signing_fingerprint"] and parts[-1] == pin["signer_fingerprint"]:
                return []
            return ["the signature was made by a key that is not the pinned one"]
    return ["the signature has no VALIDSIG line"]


def verify(tarball: Path, sha512_file: Path, sig: Path, keys: Path, pin: dict) -> list:
    problems = check_digest(tarball, pin) + check_published(sha512_file.read_text(encoding="utf-8", errors="replace"), pin)
    with tempfile.TemporaryDirectory() as home:
        env = {"GNUPGHOME": home, "PATH": "/usr/bin:/bin:/usr/local/bin"}
        subprocess.run(["gpg", "--batch", "--quiet", "--import", str(keys)], env=env, capture_output=True, check=False)
        out = subprocess.run(["gpg", "--batch", "--status-fd", "1", "--verify", str(sig), str(tarball)], env=env, capture_output=True, text=True, check=False)
    return problems + check_signature(out.stdout, pin)


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--fetch", type=Path)
    ap.add_argument("--tarball", type=Path)
    ap.add_argument("--sha512", type=Path)
    ap.add_argument("--sig", type=Path)
    ap.add_argument("--keys", type=Path)
    args = ap.parse_args(argv)
    pin = json.loads(PIN.read_text(encoding="utf-8"))
    if args.fetch:
        args.fetch.mkdir(parents=True, exist_ok=True)
        files = {"tarball": "source_url", "sha512": "sha512_url", "sig": "signature_url", "keys": "keys_url"}
        for attr, key in files.items():
            dest = args.fetch / pin[key].rsplit("/", 1)[1]
            with urllib.request.urlopen(pin[key], timeout=300) as r, open(dest, "wb") as f:  # noqa: S310 (https URLs from the pin)
                while chunk := r.read(1 << 20):
                    f.write(chunk)
            setattr(args, attr, dest)
    if not (args.tarball and args.sha512 and args.sig and args.keys):
        ap.error("give --fetch DIR or all of --tarball, --sha512, --sig, --keys")
    problems = verify(args.tarball, args.sha512, args.sig, args.keys, pin)
    for p in problems:
        print("verify_pin FAIL: " + p)
    if not problems:
        print(f"verify_pin: Apache Fineract {pin['version']} source: SHA-512 matches the pin and Apache's file; signature good, made by {pin['signer_fingerprint'][-16:]}")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
