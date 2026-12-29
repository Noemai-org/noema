"""UND-15 (REQ-INT-002, A261): the recordings the bench model of one dispatch answered from, read from the repository at the dispatch SHA and never from the files of the checkout.

The G1 stack starts from `bench-model.yml` and `bench-stack.yml` of the commit it was dispatched on, and `netcheck/profiles.py` fails the run when the resulting model is not the replay one with one read-only
bind at /run/replay. So those two files at that commit say which recordings the run had. Anything else than one such bind is refused: a run whose Understanding was not a recorded replay must not be labelled one."""
import json
import re
import subprocess
from typing import Any

MODEL, STACK = "deploy/compose/bench-model.yml", "deploy/compose/bench-stack.yml"
_SHA = re.compile(r"[0-9a-f]{40}")
_PROFILE = re.compile(r'^\s*NOEMA_MODEL_PROVIDER_PROFILE: *"?([^"\s]*)"?\s*$', re.MULTILINE)
_SOURCE = re.compile(r"^\s*(?:- )?source: \.\./\.\./(services/model/tests/fixtures/replay/[A-Za-z0-9_-]+)\n\s*target: /run/replay\s*$", re.MULTILINE)
_REPLAY_SETTING = re.compile(r"NOEMA_MODEL_PROVIDER_PROFILE|NOEMA_MODEL_REPLAY_FIXTURES_DIR|/run/replay\b")


class RecordingsError(ValueError):
    pass


def _at(sha: str, path: str) -> str:
    try:
        return subprocess.run(["git", "show", f"{sha}:{path}"], check=True, capture_output=True, text=True, encoding="utf-8", timeout=30).stdout
    except (OSError, subprocess.SubprocessError) as exc:
        raise RecordingsError(f"{path} cannot be read at the dispatch SHA {sha} (fetch that commit first): {exc.__class__.__name__}") from exc


def _settings(text: str) -> str:
    return "\n".join(line for line in text.splitlines() if not line.lstrip().startswith("#")) + "\n"


def manifest_of(sha: str) -> Any:
    """The manifest of the recordings mounted by the dispatch at `sha`. Run from the repository root."""
    if not _SHA.fullmatch(sha):
        raise RecordingsError("the dispatch SHA is not a full commit SHA")
    model, stack = _settings(_at(sha, MODEL)), _settings(_at(sha, STACK))
    if _REPLAY_SETTING.search(stack):
        raise RecordingsError(f"{STACK} at the dispatch SHA changes the model's provider or recordings: which ones the run had is not settled")
    if _PROFILE.findall(model) != ["replay"]:
        raise RecordingsError(f"{MODEL} at the dispatch SHA does not make the model the replay one: its Understanding was not a recorded replay")
    sources, targets = _SOURCE.findall(model), re.findall(r"target: /run/replay\s*$", model, re.MULTILINE)
    if len(sources) != 1 or len(targets) != 1:
        raise RecordingsError(f"{MODEL} at the dispatch SHA does not mount exactly one set of recordings at /run/replay")
    return json.loads(_at(sha, f"{sources[0]}/manifest.json"))
