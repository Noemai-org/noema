"""Loader and term scan for the neutral synthetic example pack (A1074, D8). SYNTHETIC. Imports no real pack."""
import json
import re
from pathlib import Path
from typing import Any

_DIR = Path(__file__).resolve().parents[2] / "testdata" / "neutralpack"


def raw() -> str:
    return (_DIR / "pack.json").read_text(encoding="utf-8")


def scan(doc: str) -> list[str]:
    """Every forbidden word or pattern found in doc (case-insensitive, whole words)."""
    terms = json.loads((_DIR / "forbidden_terms.json").read_text(encoding="utf-8"))
    found: list[str] = [w for w in terms["words"] if re.search(r"\b" + re.escape(w) + r"\b", doc, re.I)]
    found += [p for p in terms["patterns"] if re.search(p, doc, re.I)]
    return found


def load() -> dict[str, Any]:
    text = raw()
    bad = scan(text)
    if bad:
        raise ValueError(f"neutralpack: forbidden terms in fixture: {bad}")
    pack = json.loads(text)
    if not isinstance(pack, dict) or pack.get("label") != "SYNTHETIC":
        raise ValueError("neutralpack: label must be SYNTHETIC")
    return pack
