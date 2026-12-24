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


def load_packs(root: Path) -> dict[str, set[str]]:
    """Capability ids by `pack_id@pack_version`, from every pack file under `packs/` and `packs/benchmark/` (data, never imported: SoT section 51)."""
    out: dict[str, set[str]] = {}
    for path in sorted([*root.glob("*.json"), *(root / "benchmark").glob("*.json")]):
        doc = json.loads(path.read_text(encoding="utf-8"))
        if isinstance(doc, dict) and "pack_id" in doc and "pack_version" in doc and "capabilities" in doc:
            out[f"{doc['pack_id']}@{doc['pack_version']}"] = pack_capabilities(path)
    return out


def check_suite(suite: Any, packs: dict[str, set[str]]) -> None:
    """Each case is checked against the pack it names (`pack_version`). Raises `UnknownCapability` naming every case and id that fails, not only the first.
    A case whose pack is not found fails too: nothing is assumed to exist."""
    bad: list[str] = []
    for case_id, case in sorted(suite.cases.items()):
        ids = [i[len(PREFIX):] for i in case.get("expected", {}).get("forbidden_actions", []) if i.startswith(PREFIX)]
        if not ids:
            continue
        caps = packs.get(case.get("pack_version", ""))
        if caps is None:
            bad.append(f"{case_id}: pack {case.get('pack_version')!r} not found")
            continue
        bad += [f"{case_id}: {PREFIX}{i}" for i in ids if i not in caps]
    if bad:
        raise UnknownCapability("forbidden invoke of a capability the active pack lacks: " + "; ".join(bad))
