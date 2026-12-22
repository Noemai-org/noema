"""The lab simulation: English variants on SYNTHETIC audio (VOI-17 as redefined, VOI-20; F-4, SoT §37.5; REQ-VOI-007, REQ-VOI-004, INV-21, AGENT-13, AGENT-16, A180).

The lab voice gate replaces the field gate, so the simulation is the lab's: it degrades synthetic English speech with seeded accent-like and noise conditions, and the gate measures what the
pipeline does with the result. Five-locale and field-network (3G) conditions stay cut: a locale whose provider code is not the English code is refused at load, and `channel.py`'s network
model is not used here.

* **Accent-like** means a seeded change of speaking rate and pitch together (a resample at a ratio in permille drawn from the condition's range). It is a stand-in. It models no real
  accent, and no report may say it does.
* **Noise** is the generated STREET, MARKET or GENERATOR noise of `noise.py` mixed at the condition's signal-to-noise ratio. It is a stand-in, not a field measurement.
* **Determinism (INV-21).** The seed of a clip is derived from the base seed, the clip's label and the condition's NAME, never its position, so adding a condition moves no other clip.
* **No audio leaves memory.** `degrade` returns the clip to the caller; `manifest` carries digests and counts only (AGENT-13, REQ-VOI-004). Only SYNTHETIC origin is accepted: a team recording is refused (A180).

The conditions are data, `benchmark/voice/lab_conditions.json`, status PROPOSED: every level and range is an argument to this simulation and none is a threshold of any gate (AGENT-16).
"""

import hashlib
import json
import math
import random
from collections.abc import Mapping, Sequence
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

from noema_model.platform.config import ConfigError, config_dir, reject_unknown, require_int, require_mapping, require_str
from noema_model.providers.speech.locales import LOCALES, PROVIDER_MAP
from noema_model.voice.bench import AudioOrigin
from noema_model.voice.simulation.noise import NoiseProfile, mix_at_snr, pcm_bytes, pcm_samples

LAB_PATH = config_dir("benchmark", "voice", "lab_conditions.json")
ENGLISH_PROVIDER_CODE = "en"  # the provider map's code for English: the lab is measured in English only (SoT §37.5)
_PERMILLE = 1000
_INT16_MAX = 32767
_INT16_MIN = -32768


@dataclass(frozen=True, slots=True)
class LabCondition:
    name: str
    noise: NoiseProfile | None
    snr_db: float | None
    rate_permille: tuple[int, int] | None  # inclusive range; 1000 leaves the speech as it is


@dataclass(frozen=True, slots=True)
class LabConfig:
    status: str
    locales: tuple[str, ...]
    seed: int
    conditions: tuple[LabCondition, ...]


def _condition(raw: object, index: int) -> LabCondition:
    where = f"lab conditions[{index}]"
    source = require_mapping(raw, where)
    reject_unknown(source, frozenset({"name", "noise", "snr_db", "rate_permille"}), where)
    name = require_str(source, "name", where)
    if ("noise" in source) != ("snr_db" in source):
        raise ConfigError(f"{where}: noise and snr_db go together")
    profile: NoiseProfile | None = None
    snr: float | None = None
    if "noise" in source:
        try:
            profile = NoiseProfile(require_str(source, "noise", where))
        except ValueError:
            raise ConfigError(f"{where}.noise: unknown profile") from None
        raw_snr = source["snr_db"]
        if isinstance(raw_snr, bool) or not isinstance(raw_snr, int | float) or not math.isfinite(raw_snr):
            raise ConfigError(f"{where}.snr_db: expected a finite number")
        snr = float(raw_snr)
    rate: tuple[int, int] | None = None
    if "rate_permille" in source:
        pair = source["rate_permille"]
        if not isinstance(pair, list) or len(pair) != 2 or any(isinstance(v, bool) or not isinstance(v, int) or v < 1 for v in pair) or pair[0] > pair[1]:
            raise ConfigError(f"{where}.rate_permille: expected [low, high], whole numbers, 1 or more, low not above high")
        rate = (pair[0], pair[1])
    return LabCondition(name, profile, snr, rate)


def load_lab_config(path: Path, configured: Sequence[str], provider_map: Mapping[str, str]) -> LabConfig:
    try:
        document: Any = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise ConfigError(f"lab conditions: cannot read {path.name}") from error
    source = require_mapping(document, "lab conditions")
    reject_unknown(source, frozenset({"version", "status", "locales", "seed", "conditions"}), "lab conditions")
    if require_int(source, "version", "lab conditions", minimum=1) != 1:
        raise ConfigError("lab conditions.version: unsupported")
    status = require_str(source, "status", "lab conditions")
    seed = require_int(source, "seed", "lab conditions", minimum=0)
    locales = source.get("locales")
    if not isinstance(locales, list) or not locales or len(set(locales)) != len(locales):
        raise ConfigError("lab conditions.locales: expected a non-empty list of distinct locales")
    for tag in locales:
        if not isinstance(tag, str) or tag not in configured:
            raise ConfigError("lab conditions.locales: not a configured locale")
        if provider_map.get(tag) != ENGLISH_PROVIDER_CODE:
            raise ConfigError("lab conditions.locales: the lab is English only (F-4); the five-locale set stays cut")
    rows = source.get("conditions")
    if not isinstance(rows, list) or not rows:
        raise ConfigError("lab conditions.conditions: expected a non-empty list")
    conditions = tuple(_condition(row, index) for index, row in enumerate(rows))
    if len({c.name for c in conditions}) != len(conditions):
        raise ConfigError("lab conditions.conditions: duplicate name")
    if not any(c.noise is None and c.rate_permille is None for c in conditions):
        raise ConfigError("lab conditions.conditions: a clean control (no noise, no rate change) is required")
    return LabConfig(status, tuple(locales), seed, conditions)


LAB = load_lab_config(LAB_PATH, LOCALES, PROVIDER_MAP)


@dataclass(frozen=True, slots=True)
class LabClip:
    label: str
    locale: str
    condition: str
    rate_hz: int
    samples: int
    rate_permille: int | None
    snr_db: float | None
    seed: int
    source_sha256: str
    sha256: str
    pcm: bytes = field(repr=False)


def apply_rate(pcm: bytes, permille: int) -> bytes:
    """Play the clip `permille`/1000 times as fast: a linear-interpolation resample in integer arithmetic, so the same input gives the same bytes on every platform. Speed and pitch move together."""
    if permille < 1:
        raise ValueError("the rate must be positive")
    if permille == _PERMILLE:
        return pcm
    source = pcm_samples(pcm)
    count = (len(source) * _PERMILLE + permille - 1) // permille
    out: list[int] = []
    for i in range(count):
        position = i * permille
        index, fraction = divmod(position, _PERMILLE)
        a = source[min(index, len(source) - 1)]
        b = source[min(index + 1, len(source) - 1)]
        out.append(max(_INT16_MIN, min(_INT16_MAX, (a * (_PERMILLE - fraction) + b * fraction) // _PERMILLE)))
    return pcm_bytes(out)


def _clip_seed(base_seed: int, label: str, condition: str) -> int:
    return int.from_bytes(hashlib.sha256(f"{base_seed}|{label}|{condition}".encode()).digest()[:8], "big")


def degrade(label: str, locale: str, pcm: bytes, rate_hz: int, condition: LabCondition, *, base_seed: int, origin: AudioOrigin, max_samples: int) -> LabClip:
    """One synthetic English clip under one condition. `max_samples` is the caller's bound on the clip (no default, AGENT-16); a longer clip is refused before any work."""
    if not isinstance(origin, AudioOrigin) or origin is not AudioOrigin.SYNTHETIC:
        raise ValueError("the lab simulation takes SYNTHETIC audio only (A180)")
    if locale not in LAB.locales:
        raise ValueError("the lab simulation is English only (F-4)")
    if rate_hz < 1 or max_samples < 1:
        raise ValueError("rate and limit must be positive")
    samples = pcm_samples(pcm)  # refuses empty and odd-length audio
    if len(samples) > max_samples:
        raise ValueError("the clip is longer than the caller's limit")
    seed = _clip_seed(base_seed, label, condition.name)
    rng = random.Random(seed)
    permille: int | None = None
    out = pcm
    if condition.rate_permille is not None:
        permille = rng.randint(*condition.rate_permille)
        out = apply_rate(out, permille)
    if condition.noise is not None and condition.snr_db is not None:
        out = mix_at_snr(out, condition.noise, condition.snr_db, rate_hz, rng)
    return LabClip(label, locale, condition.name, rate_hz, len(pcm_samples(out)), permille, condition.snr_db, seed,
                   hashlib.sha256(pcm).hexdigest(), hashlib.sha256(out).hexdigest(), out)


def manifest(clips: Sequence[LabClip], config: LabConfig) -> str:
    """The record of a lab run's clips: digests and counts, never audio. Canonical JSON, so the same clips give the same bytes."""
    document = {
        "synthetic": True,
        "conditions_status": config.status,
        "locales": list(config.locales),
        "seed": config.seed,
        "clips": [
            {"label": c.label, "locale": c.locale, "condition": c.condition, "rate_hz": c.rate_hz, "samples": c.samples, "rate_permille": c.rate_permille,
             "snr_db": c.snr_db, "seed": c.seed, "source_sha256": c.source_sha256, "sha256": c.sha256}
            for c in clips
        ],
    }
    return json.dumps(document, sort_keys=True, separators=(",", ":"))
