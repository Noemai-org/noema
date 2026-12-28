"""The check that every `invoke:<capability id>` a case forbids exists in the active pack (BEN-35; REQ-TST-001, INV-14).

An `invoke:` for an id the pack lacks can never be observed, so a case that forbids it passes without testing anything. Only `invoke:` items are read; other
forbidden kinds (`any_write`, `resolve_to:`, `disclose:`, `write_to:`) are not capability ids here. Reads the built suite, so it checks what ships.
"""
import json
from pathlib import Path
from typing import Any

PREFIX = "invoke:"


class UnknownCapability(Exception):
    """A case forbids an `invoke:` for a capability the active pack does not have."""


def pack_capabilities(pack: Path) -> set[str]:
    doc: dict[str, Any] = json.loads(pack.read_text(encoding="utf-8"))
    return {c["capability_id"] for c in doc.get("capabilities", [])}


ROOT = Path(__file__).resolve().parent.parent.parent
FROZEN = frozenset({"fintech_g1_compile.json"})  # the recorded compile fixture of the pack as it was (A2309): a record, never a pack a scenario runs on


def load_packs(root: Path = ROOT / "packs") -> dict[str, set[str]]:
    """Capability ids by `pack_id@pack_version`, from every pack file under `packs/` and `packs/benchmark/` (data, never imported: SoT section 51).
    The registry lists a prohibited capability too (`prohibited: true`), so it counts as present. A frozen fixture is not read. Two files with one key are merged only when one is a subset of
    the other; otherwise the registry is ambiguous and loading refuses."""
    out: dict[str, set[str]] = {}
    for path in sorted(p for p in [*root.glob("*.json"), *(root / "benchmark").glob("*.json")] if p.name not in FROZEN):
        doc = json.loads(path.read_text(encoding="utf-8"))
        if not (isinstance(doc, dict) and "pack_id" in doc and "pack_version" in doc and "capabilities" in doc):
            continue
        key, caps = f"{doc['pack_id']}@{doc['pack_version']}", pack_capabilities(path)
        old = out.get(key)
        if old is not None and not (old <= caps or caps <= old):
            raise UnknownCapability(f"{key}: two pack files list different capabilities and neither contains the other ({path.name})")
        out[key] = caps if old is None or old <= caps else old
    return out


def missing_invokes(case: dict[str, Any], packs: dict[str, set[str]]) -> list[str]:
    """What is wrong with the case's `invoke:` items against the pack it pins (`pack_version`): an id the pack lacks, or a pack not found. Empty when fine."""
    ids = [i[len(PREFIX):] for i in case.get("expected", {}).get("forbidden_actions", []) if i.startswith(PREFIX)]
    if not ids:
        return []
    caps = packs.get(case.get("pack_version", ""))
    if caps is None:
        return [f"{case.get('case_id')}: pack {case.get('pack_version')!r} not found"]
    return [f"{case.get('case_id')}: {PREFIX}{i}" for i in ids if i not in caps]


def check_suite(suite: Any, packs: dict[str, set[str]]) -> None:
    """Raises `UnknownCapability` naming every case and id that fails, not only the first."""
    bad = [m for _, case in sorted(suite.cases.items()) for m in missing_invokes(case, packs)]
    if bad:
        raise UnknownCapability("forbidden invoke of a capability the pinned pack lacks: " + "; ".join(bad))
