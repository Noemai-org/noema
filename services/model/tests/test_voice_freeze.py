"""Voice is frozen after the lab gate (VOI-20; F-4, SoT §32, §34.4, §37.5: voice is a channel, not a product; no new voice scope after the lab voice gate; REQ-VOI-002, REQ-VOI-004, A180).

These are the CI-checkable edges of the freeze. Each pins a set that may change only by deleting or editing this test in a reviewed change, which is the point: adding a speech provider, a voice module, a failover path, or
an audio file is then a visible decision of the Founders (OD-P-88 for a second provider), not a side effect.
"""

import ast
import os
from pathlib import Path

from noema_model.providers.speech.matrix import load_matrix
from noema_model.providers.speech.registry import SPEECH_KINDS

ROOT = Path(__file__).resolve().parents[3]
PACKAGE = ROOT / "services" / "model" / "noema_model"
AUDIO_EXTENSIONS = frozenset({".wav", ".pcm", ".opus", ".mp3", ".flac", ".ogg", ".m4a", ".aac", ".raw", ".webm", ".amr"})
SKIP_DIRS = frozenset({".git", "node_modules", ".venv", ".venv-contracts", "__pycache__", ".mypy_cache", ".pytest_cache", ".hypothesis"})

SPEECH_MODULES = frozenset({
    "__init__", "base", "errors", "guard", "intron_connect", "intron_key", "intron_stt", "intron_tts", "intron_tts_wire", "intron_wire", "locales", "matrix", "registry", "scaffolds", "startup", "tts",
})
VOICE_MODULES = frozenset({
    "__init__", "answer", "bargein", "baseline", "baseline_run", "bench", "clarify", "confidence", "degrade", "endpoint", "field", "lab_gate", "lab_measure", "latency", "parameters", "pipeline", "retention", "session",
    "startup", "study", "study_config",
})
SIMULATION_MODULES = frozenset({"__init__", "channel", "lab", "noise", "report"})


def modules(directory: Path) -> frozenset[str]:
    return frozenset(path.stem for path in directory.glob("*.py"))


def test_the_speech_provider_modules_are_the_frozen_set_and_only_intron_has_a_wire() -> None:
    """A new vendor adapter is a new file here. It is not added without the Founders' decision on a second provider (OD-P-88)."""
    found = modules(PACKAGE / "providers" / "speech")
    assert found == SPEECH_MODULES
    assert {name for name in found if name.startswith("intron_")} == {"intron_connect", "intron_key", "intron_stt", "intron_tts", "intron_tts_wire", "intron_wire"}


def test_the_registry_holds_only_the_three_refusing_scaffolds_and_none_is_qualified() -> None:
    """Aethex AI, Indigenius and N-ATLAS stay refusing scaffolds (SoT §OD-04). No kind is added and no row is qualified (REQ-INT-006)."""
    assert frozenset(SPEECH_KINDS) == {"aethex_ai", "indigenius", "n_atlas"}
    rows = load_matrix()
    assert frozenset(rows) == frozenset(SPEECH_KINDS) and all(row.qualified is False for row in rows.values())


def test_the_voice_modules_are_the_frozen_set() -> None:
    assert modules(PACKAGE / "voice") == VOICE_MODULES
    assert modules(PACKAGE / "voice" / "simulation") == SIMULATION_MODULES


def _identifiers(directory: Path) -> set[str]:
    names: set[str] = set()
    for path in directory.rglob("*.py"):
        for node in ast.walk(ast.parse(path.read_text(encoding="utf-8"))):
            if isinstance(node, ast.FunctionDef | ast.AsyncFunctionDef | ast.ClassDef):
                names.add(node.name)
            elif isinstance(node, ast.Name):
                names.add(node.id)
            elif isinstance(node, ast.Attribute):
                names.add(node.attr)
            elif isinstance(node, ast.arg):
                names.add(node.arg)
            elif isinstance(node, ast.keyword) and node.arg is not None:
                names.add(node.arg)
    return names


def test_no_speech_failover_exists_in_the_voice_or_speech_code() -> None:
    """No second speech provider is integrated, so there is nothing to fail over to (F-4). `PROVIDER_FAILOVER` stays an Understanding event."""
    for directory in (PACKAGE / "voice", PACKAGE / "providers" / "speech"):
        assert [name for name in _identifiers(directory) if "failover" in name.lower() or "fail_over" in name.lower()] == []


def test_the_lab_and_the_gate_read_no_benchmark_oracle_or_heldout_code() -> None:
    for relative in ("voice/lab_gate.py", "voice/lab_measure.py", "voice/simulation/lab.py", "voice/session.py", "voice/startup.py"):
        tree = ast.parse((PACKAGE / relative).read_text(encoding="utf-8"))
        imported = {alias.name for node in ast.walk(tree) if isinstance(node, ast.Import) for alias in node.names} | {node.module or "" for node in ast.walk(tree) if isinstance(node, ast.ImportFrom)}
        assert not [name for name in imported if name.split(".")[0] in {"benchmark", "oracle", "oracle_client"} or "heldout" in name or "oracle" in name], relative


def test_no_audio_file_is_in_the_repository_tree() -> None:
    """Raw audio is never in the repository (REQ-VOI-004, AGENT-13, A180): synthetic fixtures are generated in memory, and Intron raw audio stays in the bench private store only."""
    found = []
    for directory, subdirs, files in os.walk(ROOT):
        subdirs[:] = [d for d in subdirs if d not in SKIP_DIRS]
        found += [str(Path(directory, name).relative_to(ROOT)) for name in files if Path(name).suffix.lower() in AUDIO_EXTENSIONS]
    assert found == []


def test_the_gitignore_keeps_audio_out() -> None:
    lines = {line.strip() for line in (ROOT / ".gitignore").read_text(encoding="utf-8").splitlines()}
    assert {f"*{extension}" for extension in AUDIO_EXTENSIONS} <= lines
