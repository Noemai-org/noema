"""The hidden layer's seed (A2329, A2332): the fingerprint of a secret seed, and the integer the generator takes from it.

The seed is a secret the Founder holds and nobody else sees. This module never prints, returns in a message or logs a seed: every refusal is a fixed code from `Refused.code`. The fingerprint is the
SHA-256 of the seed's text (after the trailing newline a secret store may add is removed); it is not secret and is committed in status/G3.md before any run. SYNTHETIC; no real data."""
import hashlib
import re

LABEL = "hidden instances from a Founder-held seed; generator public; not independently written"
MIN_LENGTH = 32  # characters: the Founder draws the seed from a strong source (`openssl rand -hex 32` gives 64)
KINDS = ("practice", "final")
_DOMAIN = b"noema-hidden-seed-v1\0"
_PRINTABLE = re.compile(r"[\x21-\x7e]+")


class Refused(Exception):
    """A run that must not go on. `code` is a fixed word; the message never holds the seed, a fingerprint of it or an instance."""

    def __init__(self, code: str) -> None:
        super().__init__(code)
        self.code = code


def normalise(secret: str) -> str:
    text = secret.rstrip("\r\n")
    if len(text) < MIN_LENGTH or _PRINTABLE.fullmatch(text) is None:
        raise Refused("SEED_WEAK_OR_MALFORMED")
    return text


def fingerprint(secret: str) -> str:
    return hashlib.sha256(normalise(secret).encode("ascii")).hexdigest()


def derive(secret: str) -> int:
    """The generator's integer seed: a domain-separated SHA-256 of the secret, below 2**63. It is not the public suite's seed, and `refuse_public` checks that."""
    digest = hashlib.sha256(_DOMAIN + normalise(secret).encode("ascii")).digest()
    return int.from_bytes(digest[:8], "big") >> 1


def refuse_public(seed: int, public: frozenset[int]) -> int:
    """A derived seed equal to a seed the repository already uses would make the hidden run a rerun of a public one."""
    if seed in public:
        raise Refused("SEED_IS_PUBLIC")
    return seed
