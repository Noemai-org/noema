"""Print the fingerprint of the G3 hidden seed, read from standard input (A2329, A2331).

    printf '%s' "$SEED" | python3 -I tools/ci/seed_fingerprint.py

The fingerprint is the SHA-256 of the seed's bytes, lowercase hex, with ONE trailing newline removed (so `echo "$SEED" | ...` and `printf '%s' "$SEED" | ...` agree). It is the line the Founder
commits in status/G3.md. The seed is never printed, never put in an argument and never written anywhere. Test vector (not the Founder's seed): `abc` gives
ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad."""
import hashlib
import sys


class SeedError(ValueError):
    """The seed is empty."""


def fingerprint(seed: bytes) -> str:
    if seed.endswith(b"\n"):
        seed = seed[:-1]
    if not seed:
        raise SeedError("the seed is empty")
    return hashlib.sha256(seed).hexdigest()


def main() -> int:
    try:
        print(fingerprint(sys.stdin.buffer.read()))
    except SeedError as err:
        print(f"seed_fingerprint: {err}", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
