"""Frozen suites (NEU-12; A1885, A1986): a suite kept only as the record of a finished run. It may be read for a replay or a comparison, by its exact digest, and is never run or scored again.

gw1-v1 is the suite of gw1-run-101. Its BEN-AUTH-0954 forbids `invoke:` of a capability that no pack has, so a suite load refuses it today; gw1-v2 takes its place. The exemption belongs to the digest and not to
the suite's id or to the missing capability's: any changed byte, any added or missing file, and any other suite that names the same capability are refused."""
import hashlib
from pathlib import Path

from benchmark.generator.reproduce import tree_digest

UNREAD = "oracle"  # the ground truth beside a generated suite: the runner never opens it (INV-22), so it is not in this digest; benchmark/generator/test_gw1_v2.py pins the whole tree
FROZEN = {"gw1-v1": "b7e5722dc65e0ae4f92d00d067d96f5473a4dec155aff64082d3504cac43bf02"}  # generated at 64ba49cdb, the head of gw1-run-101


def readable_digest(root: Path) -> str:
    """The digest of every file under a suite root except the ground truth: the raw bytes and the names, not the parsed documents."""
    found = {p.relative_to(root).as_posix(): p for p in root.rglob("*") if p.is_file()}
    return tree_digest({name: hashlib.sha256(p.read_bytes()).hexdigest() for name, p in found.items() if name.split("/", 1)[0] != UNREAD})


def problem(root: Path, suite_id: str, for_replay: bool) -> str | None:
    """Why this suite may not be read here, or None. A suite that is not frozen has no problem here; its load checks are its own."""
    if suite_id not in FROZEN:
        return None
    if not for_replay:
        return f"{suite_id} is frozen: it is the record of a finished run, read only for a replay or a comparison (A1986); run its next version"
    if readable_digest(root) != FROZEN[suite_id]:
        return f"{suite_id} is frozen and this copy does not have its digest: a byte, or the set of files, was changed"
    return None
