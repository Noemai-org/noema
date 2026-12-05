"""Skeleton: not built yet (BEN-39). The tests are written first."""
from pathlib import Path
from typing import Any

Json = dict[str, Any]


class DeclarationError(Exception):
    pass


def load_declaration(path: Path) -> Any:
    return None


def compare(human: Json, agent: Json, human_correlation: str | None, agent_correlation: str | None) -> Json:
    return {}


def run_pair(env: Any, suite: Any, out: Path, declaration: Any, *, commit_sha: str | None, providers: list[str], suite_manifest_bytes: bytes,
             only: set[str] | None = None, reply_timeout_s: float = 30.0) -> Json:
    return {}
