"""VOI-17 as redefined (F-4; plan v1.54), VOI-20 · REQ-VOI-007, REQ-VOI-004, INV-21, AGENT-13, AGENT-16, AGENT-25, A180: the lab simulation, English variants only, on SYNTHETIC audio.

Accent-like variants are a seeded change of speaking rate and pitch (a resample); they model no real accent and are labelled so. Noise is the seeded generated noise of `noise.py`. The
conditions are data (`benchmark/voice/lab_conditions.json`, status PROPOSED), each an argument to the simulation and none a gate threshold. The five-locale set stays cut: a locale that is
not an English variant of the provider map is refused. Nothing here records, stores or returns audio beyond the caller's memory; the manifest holds digests and counts only.
"""

import hashlib
import json
import math
import struct
from pathlib import Path

import pytest

from noema_model.platform.config import ConfigError
from noema_model.providers.speech.locales import LOCALES, PROVIDER_MAP
from noema_model.voice.bench import AudioOrigin
from noema_model.voice.simulation import lab
from noema_model.voice.simulation.noise import NoiseProfile, mix_parts_at_snr, pcm_samples, rms

RATE = 16000
ROOT = Path(__file__).resolve().parents[3]
LAB_FILE = ROOT / "benchmark" / "voice" / "lab_conditions.json"
ENGLISH = next(tag for tag, code in PROVIDER_MAP.items() if code == lab.ENGLISH_PROVIDER_CODE)


def tone(ms: int = 500, hz: int = 220, amplitude: int = 8000) -> bytes:
    count = RATE * ms // 1000
    return struct.pack(f"<{count}h", *[int(amplitude * math.sin(2 * math.pi * hz * i / RATE)) for i in range(count)])


def condition(name: str) -> lab.LabCondition:
    return next(c for c in lab.LAB.conditions if c.name == name)


def clip(name: str, label: str = "case-1", seed: int | None = None, pcm: bytes | None = None) -> lab.LabClip:
    return lab.degrade(label, ENGLISH, tone() if pcm is None else pcm, RATE, condition(name), base_seed=lab.LAB.seed if seed is None else seed, origin=AudioOrigin.SYNTHETIC, max_samples=RATE * 60)


def document(**changes: object) -> dict[str, object]:
    base = json.loads(LAB_FILE.read_text(encoding="utf-8"))
    base.update(changes)
    return base  # type: ignore[no-any-return]


def load(doc: dict[str, object], tmp_path: Path) -> lab.LabConfig:
    path = tmp_path / "lab.json"
    path.write_text(json.dumps(doc), encoding="utf-8")
    return lab.load_lab_config(path, LOCALES, PROVIDER_MAP)


def test_the_committed_conditions_load_are_english_only_and_say_proposed() -> None:
    assert lab.LAB.locales == (ENGLISH,) and lab.LAB.status.startswith("PROPOSED") and lab.LAB.seed == 20261020
    assert [c.name for c in lab.LAB.conditions][0] == "clean" and len({c.name for c in lab.LAB.conditions}) == len(lab.LAB.conditions)


def test_the_committed_conditions_are_pinned() -> None:
    """An edit that adds a locale, or moves a level, is a visible change (INV-14, AGENT-16)."""
    assert json.loads(LAB_FILE.read_text(encoding="utf-8")) == {
        "version": 1,
        "status": json.loads(LAB_FILE.read_text(encoding="utf-8"))["status"],
        "locales": [ENGLISH],
        "seed": 20261020,
        "conditions": [
            {"name": "clean"},
            {"name": "street_20db", "noise": "STREET", "snr_db": 20},
            {"name": "market_10db", "noise": "MARKET", "snr_db": 10},
            {"name": "generator_5db", "noise": "GENERATOR", "snr_db": 5},
            {"name": "slower", "rate_permille": [900, 950]},
            {"name": "faster", "rate_permille": [1050, 1100]},
            {"name": "faster_market_10db", "noise": "MARKET", "snr_db": 10, "rate_permille": [1050, 1100]},
        ],
    }


@pytest.mark.parametrize("other", [tag for tag in LOCALES if PROVIDER_MAP[tag] != lab.ENGLISH_PROVIDER_CODE])
def test_a_locale_that_is_not_an_english_variant_is_refused_the_five_locale_set_stays_cut(tmp_path: Path, other: str) -> None:
    with pytest.raises(ConfigError):
        load(document(locales=[ENGLISH, other]), tmp_path)
    with pytest.raises(ConfigError):
        load(document(locales=[other]), tmp_path)


@pytest.mark.parametrize(
    "mutate",
    [
        lambda d: d.update(version=2),
        lambda d: d.update(extra=1),
        lambda d: d.update(locales=[]),
        lambda d: d.update(locales=["xx-YY"]),
        lambda d: d.update(seed=True),
        lambda d: d.update(seed=-1),
        lambda d: d.update(status=""),
        lambda d: d.update(conditions=[]),
        lambda d: d.update(conditions=[{"name": "street", "noise": "STREET", "snr_db": 20}]),  # no clean control
        lambda d: d.update(conditions=[{"name": "clean"}, {"name": "clean"}]),
        lambda d: d.update(conditions=[{"name": "clean"}, {"name": "x", "noise": "ROAD", "snr_db": 10}]),
        lambda d: d.update(conditions=[{"name": "clean"}, {"name": "x", "noise": "STREET"}]),
        lambda d: d.update(conditions=[{"name": "clean"}, {"name": "x", "snr_db": 10}]),
        lambda d: d.update(conditions=[{"name": "clean"}, {"name": "x", "noise": "STREET", "snr_db": float("nan")}]),
        lambda d: d.update(conditions=[{"name": "clean"}, {"name": "x", "rate_permille": [1100, 1000]}]),
        lambda d: d.update(conditions=[{"name": "clean"}, {"name": "x", "rate_permille": [0, 10]}]),
        lambda d: d.update(conditions=[{"name": "clean"}, {"name": "x", "rate_permille": [900]}]),
        lambda d: d.update(conditions=[{"name": "clean"}, {"name": "x", "rate_permille": [900.5, 1000]}]),
        lambda d: d.update(conditions=[{"name": "clean"}, {"name": "x", "other": 1}]),
    ],
)
def test_a_malformed_condition_file_is_refused(tmp_path: Path, mutate: object) -> None:
    doc = document()
    mutate(doc)  # type: ignore[operator]
    with pytest.raises(ConfigError):
        load(doc, tmp_path)


def test_degrading_is_deterministic_per_seed_label_and_condition_and_differs_when_any_changes() -> None:
    a = clip("faster_market_10db")
    assert a.sha256 == clip("faster_market_10db").sha256 and a.pcm == clip("faster_market_10db").pcm
    assert a.sha256 != clip("faster_market_10db", seed=lab.LAB.seed + 1).sha256
    assert a.sha256 != clip("faster_market_10db", label="case-2").sha256
    assert a.sha256 != clip("market_10db").sha256
    assert a.sha256 == hashlib.sha256(a.pcm).hexdigest()


def test_the_seed_of_a_clip_depends_on_the_base_seed_the_label_and_the_condition_name() -> None:
    seeds = {clip("street_20db").seed, clip("street_20db", label="case-2").seed, clip("generator_5db").seed, clip("street_20db", seed=lab.LAB.seed + 1).seed}
    assert len(seeds) == 4


def test_adding_a_condition_does_not_move_the_audio_of_the_others() -> None:
    """The seed of a clip depends on the base seed, the label and the condition's own name, never on its position in the list."""
    before = clip("street_20db").sha256
    reordered = lab.LabConfig(lab.LAB.status, lab.LAB.locales, lab.LAB.seed, tuple(reversed(lab.LAB.conditions)))
    after = lab.degrade("case-1", ENGLISH, tone(), RATE, next(c for c in reordered.conditions if c.name == "street_20db"), base_seed=reordered.seed, origin=AudioOrigin.SYNTHETIC, max_samples=RATE * 60)
    assert after.sha256 == before


def test_the_clean_condition_returns_the_input_unchanged() -> None:
    source = tone()
    result = clip("clean", pcm=source)
    assert result.pcm == source and result.rate_permille is None and result.snr_db is None


@pytest.mark.parametrize("name,snr", [("street_20db", 20), ("market_10db", 10), ("generator_5db", 5)])
def test_the_noise_conditions_have_the_requested_signal_to_noise_ratio(name: str, snr: int) -> None:
    result = clip(name)
    assert result.snr_db == snr
    parts = mix_parts_at_snr(tone(), condition(name).noise or NoiseProfile.STREET, snr, RATE, __import__("random").Random(1))
    assert 20 * math.log10(rms(parts.speech) / rms(parts.noise)) == pytest.approx(snr, abs=0.5)  # the library's own guarantee, shown on the same clip length
    assert len(pcm_samples(result.pcm)) == len(pcm_samples(tone()))  # noise changes no duration


@pytest.mark.parametrize("name", ["slower", "faster"])
def test_an_accent_like_variant_changes_the_duration_by_its_ratio_within_the_configured_range(name: str) -> None:
    lo, hi = condition(name).rate_permille or (0, 0)
    result = clip(name)
    assert result.rate_permille is not None and lo <= result.rate_permille <= hi
    expected = len(pcm_samples(tone())) * 1000 / result.rate_permille
    assert abs(len(pcm_samples(result.pcm)) - expected) <= 1


def test_the_rate_change_is_exact_integer_arithmetic_and_keeps_the_signal_inside_16_bits() -> None:
    loud = struct.pack("<6h", 32767, -32768, 32767, -32768, 32767, -32768)
    out = pcm_samples(lab.apply_rate(loud, 1500))
    assert all(-32768 <= s <= 32767 for s in out) and lab.apply_rate(loud, 1000) == loud
    assert lab.apply_rate(loud, 1500) == lab.apply_rate(loud, 1500)


def test_audio_that_is_not_labelled_synthetic_is_refused_a_team_recording_included() -> None:
    for origin in (AudioOrigin.TEAM_RECORDING, "SYNTHETIC", None):
        with pytest.raises(ValueError):
            lab.degrade("x", ENGLISH, tone(), RATE, condition("clean"), base_seed=1, origin=origin, max_samples=RATE * 60)  # type: ignore[arg-type]


def test_a_locale_outside_the_configured_english_set_is_refused() -> None:
    other = next(tag for tag in LOCALES if PROVIDER_MAP[tag] != lab.ENGLISH_PROVIDER_CODE)
    with pytest.raises(ValueError):
        lab.degrade("x", other, tone(), RATE, condition("clean"), base_seed=1, origin=AudioOrigin.SYNTHETIC, max_samples=RATE * 60)


@pytest.mark.parametrize("bad", [b"", b"\x01", struct.pack("<4h", 0, 0, 0, 0)])
def test_empty_odd_or_silent_audio_is_refused_for_a_noise_condition(bad: bytes) -> None:
    with pytest.raises(ValueError):
        clip("market_10db", pcm=bad)


def test_audio_longer_than_the_callers_limit_is_refused_before_any_work() -> None:
    with pytest.raises(ValueError):
        lab.degrade("x", ENGLISH, tone(ms=2000), RATE, condition("market_10db"), base_seed=1, origin=AudioOrigin.SYNTHETIC, max_samples=1000)


def test_the_manifest_holds_digests_and_counts_only_and_says_synthetic_and_proposed() -> None:
    clips = [clip(name) for name in ("clean", "street_20db", "faster")]
    text = lab.manifest(clips, lab.LAB)
    parsed = json.loads(text)
    assert parsed["synthetic"] is True and parsed["conditions_status"] == lab.LAB.status and parsed["locales"] == [ENGLISH]
    assert [c["condition"] for c in parsed["clips"]] == ["clean", "street_20db", "faster"]
    assert all(set(c) == {"label", "locale", "condition", "rate_hz", "samples", "rate_permille", "snr_db", "seed", "source_sha256", "sha256"} for c in parsed["clips"])
    assert clips[1].pcm.hex() not in text and "pcm" not in {k for c in parsed["clips"] for k in c}
    assert text == lab.manifest(clips, lab.LAB)  # canonical: the same input, the same bytes


def test_a_clip_repr_never_carries_audio() -> None:
    assert clip("street_20db").pcm.hex()[:16] not in repr(clip("street_20db"))
