"""The baseline-run library (VOI-16, REQ-VOI-001, REQ-VOI-004, REQ-NFR-003; rulings A377 to A383 and A451, AGENT-13, AGENT-16, INV-21).

What the live Intron baseline run is made of. There is no network and no key here: the adapters, the clock and the key are arguments of the runner that calls this library.

- `AudioStore`: the writer of the private raw-audio store (deploy/compose/audio-store, noema#819). Files 0600 and folders 0700 under `<speaker_ref>/`, set explicitly and not left to the umask, each
  file's modification time set to the ANALYSIS date (the store's retention counts from it), nothing written outside the store, an existing file never overwritten, a link never followed.
- `BaselineSettings`: every setting is required and none has a default (AGENT-16); the values are the Architect's (A380) and are passed in.
- `plan_budget`: the audio budget counted in three parts (generated, sent to speech-to-text, spoken), trimmed from the END of the manifest and never by shortening an item.
- `pause_s`: the pause between sessions, the larger of the minimum and what the vendor's published connections-per-minute limit allows.
- `downsample_pcm16`: text-to-speech answers arrive at 48 kHz and speech-to-text takes 16 kHz only (A191), so synthetic fixtures are reduced by a whole-number ratio.
- `resample_pcm16`: the same reduction for a downward ratio that is not a whole number, for example 22,050 Hz text-to-speech audio to 16 kHz (A1621): a polyphase windowed-sinc low-pass filter.
- `word_error_rate`: counted inside the core stand-in against the script, so no transcript is ever kept.
- `build_report`: counts, stages and failures; never audio, transcript text or a key.
"""

import math
import operator
import os
import re
import stat
from collections import Counter
from collections.abc import Callable, Sequence
from dataclasses import dataclass
from datetime import datetime
from pathlib import Path

from noema_model.providers.speech.base import Locale
from noema_model.voice.bench import AudioOrigin, SessionResult, measure_batch
from noema_model.voice.latency import Stage, nearest_rank_percentile

_SPEAKER_REF = re.compile(r"[A-Za-z0-9_-][A-Za-z0-9._-]{0,63}")  # never starts with a dot: the store scan counts such a name as an object without a speaker reference (SR on #824)
_FILE_NAME = re.compile(r"[A-Za-z0-9_-][A-Za-z0-9._-]{0,127}")  # never starts with a dot
_BYTES_PER_SAMPLE = 2
MAX_READ_BYTES = 16000 * _BYTES_PER_SAMPLE * 60  # a recording of at most a minute of 16 kHz PCM16: a ceiling that refuses a wrong file, not a threshold of the study


class StoreError(Exception):
    """The store refused the write or is not right. The message is fixed text and never carries a name, a path or content."""


_DIR_FLAGS = os.O_RDONLY | getattr(os, "O_DIRECTORY", 0) | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_CLOEXEC", 0)
_FILE_FLAGS = getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_CLOEXEC", 0) | getattr(os, "O_BINARY", 0)


def _verified_dir(descriptor: int, what: str) -> None:
    """The check is made on the DESCRIPTOR that will be used, never on a path that could be swapped between the check and the use: a directory, owned by the caller, mode 0700."""
    info = os.fstat(descriptor)
    if not stat.S_ISDIR(info.st_mode):
        raise StoreError(f"the {what} must be a real directory, not a link")
    if info.st_uid != getattr(os, "geteuid")() or stat.S_IMODE(info.st_mode) != 0o700:
        raise StoreError(f"the {what} must be owned by the user that runs this and be mode 0700")


class AudioStore:
    """Every operation opens the store, then the speaker folder, then the file, each relative to the descriptor of the one before it and each with `O_NOFOLLOW`, and checks each directory on its
    descriptor. `O_NOFOLLOW` alone covers only the last component of a path, so a path-based open would follow a link in place of the speaker folder or of the store (Codex on #824). This needs
    directory descriptors (POSIX): where they are not available the store is refused rather than used unsafely."""

    def __init__(self, root: Path, now: Callable[[], datetime]) -> None:
        """`now` is the injected clock (INV-21): an analysis date later than it is refused, because it would extend the retention."""
        if os.open not in os.supports_dir_fd or not hasattr(os, "O_NOFOLLOW") or not hasattr(os, "O_DIRECTORY"):
            raise StoreError("the audio store needs a platform with directory descriptors")
        self._now = now
        try:
            info = os.lstat(root)
        except OSError:
            raise StoreError("the audio store does not exist") from None
        if stat.S_ISLNK(info.st_mode) or not stat.S_ISDIR(info.st_mode):
            raise StoreError("the audio store must be a real directory, not a link")
        if info.st_uid != getattr(os, "geteuid")():
            raise StoreError("the audio store is not owned by the user that runs this")
        if stat.S_IMODE(info.st_mode) != 0o700:
            raise StoreError("the audio store must be mode 0700")
        self._root = root

    def _open_root(self) -> int:
        try:
            descriptor = os.open(self._root, _DIR_FLAGS)  # refuses a link in the last component: the store may have been swapped since it was checked
        except OSError:
            raise StoreError("the audio store could not be opened") from None
        try:
            _verified_dir(descriptor, "audio store")
        except BaseException:
            os.close(descriptor)
            raise
        return descriptor

    def _open_folder(self, root_fd: int, speaker_ref: str, *, create: bool) -> int:
        try:
            try:
                descriptor = os.open(speaker_ref, _DIR_FLAGS, dir_fd=root_fd)
            except FileNotFoundError:
                if not create:
                    raise
                os.mkdir(speaker_ref, 0o700, dir_fd=root_fd)
                descriptor = os.open(speaker_ref, _DIR_FLAGS, dir_fd=root_fd)
                os.fchmod(descriptor, 0o700)  # not left to the umask
        except OSError:
            raise StoreError("the speaker folder must be a real directory, not a link") from None  # a link, a plain file or a missing folder
        try:
            _verified_dir(descriptor, "speaker folder")
        except BaseException:
            os.close(descriptor)
            raise
        return descriptor

    def write(self, speaker_ref: str, name: str, data: bytes, analysed_on: datetime) -> None:
        """Write one file under `<store>/<speaker_ref>/`, mode 0600, in a folder of mode 0700, with `analysed_on` as its modification time."""
        if not _SPEAKER_REF.fullmatch(speaker_ref) or speaker_ref in (".", ".."):
            raise StoreError("a speaker reference must be a plain name")
        if not _FILE_NAME.fullmatch(name):
            raise StoreError("a file name must be a plain name")
        if analysed_on.tzinfo is None:
            raise StoreError("the analysis date must carry a time zone")
        if analysed_on > self._now():
            raise StoreError("the analysis date is in the future and would extend the retention")
        root_fd = self._open_root()
        try:
            folder_fd = self._open_folder(root_fd, speaker_ref, create=True)
            try:
                self._write_file(folder_fd, name, data, analysed_on)
            finally:
                os.close(folder_fd)
        finally:
            os.close(root_fd)

    @staticmethod
    def _write_file(folder_fd: int, name: str, data: bytes, analysed_on: datetime) -> None:
        try:
            descriptor = os.open(name, os.O_WRONLY | os.O_CREAT | os.O_EXCL | _FILE_FLAGS, 0o600, dir_fd=folder_fd)
        except FileExistsError:
            raise StoreError("the file already exists and is never overwritten") from None
        except OSError:
            raise StoreError("the audio store could not be written") from None
        try:
            try:
                os.fchmod(descriptor, 0o600)  # not left to the umask
                written = 0
                while written < len(data):
                    written += os.write(descriptor, data[written:])
                os.fsync(descriptor)
                stamp = analysed_on.timestamp()
                os.utime(descriptor, (stamp, stamp))  # the retention counts from the analysis date; set on the open file, not on a path
            finally:
                os.close(descriptor)
        except OSError:
            try:
                os.unlink(name, dir_fd=folder_fd)  # a partial file is never kept: it would hold raw audio and block the name for ever (O_EXCL)
            except OSError:
                pass
            raise StoreError("the audio store could not be written") from None

    def read(self, speaker_ref: str, name: str) -> bytes:
        """Read one file under `<store>/<speaker_ref>/` (a recording made earlier). Plain names only, no link followed in any component, at most `MAX_READ_BYTES`, and the whole file or an error."""
        if not _SPEAKER_REF.fullmatch(speaker_ref) or speaker_ref in (".", "..") or not _FILE_NAME.fullmatch(name):
            raise StoreError("a name must be a plain name")
        root_fd = self._open_root()
        try:
            folder_fd = self._open_folder(root_fd, speaker_ref, create=False)
            try:
                return self._read_file(folder_fd, name)
            finally:
                os.close(folder_fd)
        finally:
            os.close(root_fd)

    @staticmethod
    def _read_file(folder_fd: int, name: str) -> bytes:
        try:
            descriptor = os.open(name, os.O_RDONLY | _FILE_FLAGS, dir_fd=folder_fd)
        except OSError:
            raise StoreError("the audio store file could not be read") from None
        try:
            info = os.fstat(descriptor)
            if not stat.S_ISREG(info.st_mode) or info.st_size > MAX_READ_BYTES:
                raise StoreError("the audio store file is not a regular file of a size a recording can have")
            chunks: list[bytes] = []
            remaining = info.st_size
            while remaining > 0:  # a single read may return fewer bytes than asked for
                chunk = os.read(descriptor, remaining)
                if not chunk:
                    raise StoreError("the audio store file ended before its declared size")
                chunks.append(chunk)
                remaining -= len(chunk)
            return b"".join(chunks)
        except OSError:
            raise StoreError("the audio store file could not be read") from None
        finally:
            os.close(descriptor)


def _positive(value: float, what: str) -> float:
    if isinstance(value, bool) or not (math.isfinite(value) and value > 0):
        raise ValueError(f"{what} must be a positive finite number from configuration")
    return value


def _whole(value: int, what: str) -> int:
    if isinstance(value, bool) or not isinstance(value, int) or value < 1:
        raise ValueError(f"{what} must be a positive whole number from configuration")
    return value


@dataclass(frozen=True, slots=True)
class BaselineSettings:
    """Every field is required: the values are the Architect's (A380) and come from outside the code (AGENT-16)."""

    stt_final_s: float
    response_s: float
    tts_first_s: float
    session_s: float
    read_s: float
    close_s: float
    hold_s: float
    concurrency: int
    min_pause_s: float
    connections_per_minute: int  # the vendor's published limit on new connections per minute (sourced in docs/voice/intron-docs-notes-DRAFT.md)
    connections_per_session: int  # how many connections one session opens (speech-to-text and text-to-speech)
    budget_minutes: float

    def __post_init__(self) -> None:
        for what in ("stt_final_s", "response_s", "tts_first_s", "session_s", "read_s", "close_s", "hold_s", "min_pause_s", "budget_minutes"):
            _positive(getattr(self, what), what)
        _whole(self.connections_per_minute, "connections_per_minute")
        _whole(self.connections_per_session, "connections_per_session")
        if _whole(self.concurrency, "concurrency") != 1:
            raise ValueError("sessions run one at a time (A380)")


def pause_s(settings: BaselineSettings) -> float:
    """The pause between sessions: the larger of the minimum and the time the published connection limit needs for the connections one session opens."""
    return max(settings.min_pause_s, 60.0 * settings.connections_per_session / settings.connections_per_minute)


@dataclass(frozen=True, slots=True)
class ManifestItem:
    label: str
    locale: Locale
    origin: AudioOrigin
    speaker_ref: str
    audio_s: float  # the utterance's length in seconds (declared in the manifest, the estimate the budget is planned from)
    answer_s: float  # the spoken answer's length in seconds
    script: str | None  # what was said; required for a recording of a team member, so its accuracy can be counted
    file: str | None = None  # a recording of a team member: its file name under `<store>/<speaker_ref>/`

    def __post_init__(self) -> None:
        _positive(self.audio_s, "audio_s")
        _positive(self.answer_s, "answer_s")
        if self.origin is AudioOrigin.TEAM_RECORDING and not (self.script and self.script.strip()):
            raise ValueError("a recording of a team member needs its script")


@dataclass(frozen=True, slots=True)
class BudgetPlan:
    kept: tuple[ManifestItem, ...]
    dropped: tuple[ManifestItem, ...]
    generation_s: float
    stt_s: float
    spoken_s: float

    @property
    def total_s(self) -> float:
        return self.generation_s + self.stt_s + self.spoken_s


def plan_budget(items: Sequence[ManifestItem], *, budget_minutes: float) -> BudgetPlan:
    """The three parts of the budget (generated by text-to-speech, sent to speech-to-text, spoken as answers) counted together against `budget_minutes`. An item that does not fit is dropped with
    everything after it: the manifest is trimmed from its end, never reordered and never shortened."""
    if not items:
        raise ValueError("the manifest has no items")
    limit = _positive(budget_minutes, "budget_minutes") * 60.0
    generation = stt = spoken = 0.0
    kept: list[ManifestItem] = []
    for index, entry in enumerate(items):
        add_generation = entry.audio_s if entry.origin is AudioOrigin.SYNTHETIC else 0.0
        if generation + add_generation + stt + entry.audio_s + spoken + entry.answer_s > limit + 1e-9:
            return BudgetPlan(tuple(kept), tuple(items[index:]), generation, stt, spoken)
        generation, stt, spoken = generation + add_generation, stt + entry.audio_s, spoken + entry.answer_s
        kept.append(entry)
    return BudgetPlan(tuple(kept), (), generation, stt, spoken)


def downsample_pcm16(data: bytes, src_hz: int, dst_hz: int) -> bytes:
    """Reduce 16-bit little-endian mono PCM by a whole-number ratio, averaging each group of samples. A partial group at the end is dropped. Only a whole-number ratio downwards is supported."""
    for rate in (src_hz, dst_hz):
        if isinstance(rate, bool) or not isinstance(rate, int) or rate < 1:
            raise ValueError("a sample rate must be a positive whole number")
    if len(data) % _BYTES_PER_SAMPLE:
        raise ValueError("PCM16 data must be a whole number of samples")
    if dst_hz > src_hz or src_hz % dst_hz:
        raise ValueError("only a whole-number ratio downwards is supported")
    ratio = src_hz // dst_hz
    if ratio == 1:
        return data
    samples = [int.from_bytes(data[i:i + 2], "little", signed=True) for i in range(0, len(data), 2)]
    out = bytearray()
    for start in range(0, len(samples) - len(samples) % ratio, ratio):
        out += (sum(samples[start:start + ratio]) // ratio).to_bytes(2, "little", signed=True)
    return bytes(out)


# The resampler's filter (A1621). Not thresholds of the study: they fix the filter's shape, and the tests of A1622 hold its level, its length and its rejection above the new Nyquist limit.
_SINC_LOBES = 16  # half-length of the filter in lobes of the low-pass sinc: 16 a side reach 23 input samples a side at 22,050 to 16,000 Hz (320/441), 45 at 44,100 Hz
_KAISER_BETA = 8.6  # the window's shape: its side lobes are far below the 40 dB the tests require
MAX_FILTER_COEFFICIENTS = 1 << 20  # a ceiling on the polyphase table (phases times taps) that refuses a rate the provider declared but cannot have meant (Codex on #1577); 22,050 Hz needs 320 × 47 = 15,040 and 44,100 Hz 160 × 91 = 14,560. Not a threshold of the study


def _bessel_i0(x: float) -> float:
    """The modified Bessel function of the first kind, order zero, by its power series, which converges for every finite x; the Kaiser window needs it."""
    total, term, k = 1.0, 1.0, 1
    while term > total * 1e-17:
        term *= (x / (2 * k)) ** 2
        total += term
        k += 1
    return total


def _phase_filters(up: int, down: int) -> tuple[int, list[list[float]]]:
    """The coefficients of every phase of the polyphase filter, each normalised to sum to one so that a constant keeps its level exactly.

    Output sample n sits at input position n * down / up, whose whole part is (n * down) // up and whose fraction is phase / up with phase = (n * down) % up. Phase p weighs input sample
    (whole part + j) by h(p / up - j) for j in [-half, half], where h is a sinc whose cut-off is the lower Nyquist limit (up / down of the input's), under a Kaiser window."""
    cutoff = up / down  # the output's Nyquist limit as a fraction of the input's
    width = _SINC_LOBES / cutoff  # the window's half-width in input samples
    half = math.ceil(width)
    norm = _bessel_i0(_KAISER_BETA)
    filters = []
    for phase in range(up):
        offset = phase / up
        taps = []
        for j in range(-half, half + 1):
            t = offset - j
            if abs(t) >= width:
                taps.append(0.0)
                continue
            sinc = 1.0 if t == 0 else math.sin(math.pi * cutoff * t) / (math.pi * cutoff * t)
            window = _bessel_i0(_KAISER_BETA * math.sqrt(1.0 - (t / width) ** 2)) / norm
            taps.append(cutoff * sinc * window)
        total = math.fsum(taps)
        filters.append([tap / total for tap in taps])
    return half, filters


def resample_pcm16(data: bytes, src_hz: int, dst_hz: int) -> bytes:
    """Reduce 16-bit little-endian mono PCM from src_hz to dst_hz for any downward ratio, by a polyphase windowed-sinc low-pass filter (A1621).

    The ratio is reduced by the greatest common divisor (22,050 to 16,000 is 320/441; 44,100 to 16,000 is 160/441), the output holds exactly floor(N * up / down) samples, each rounded half away from zero and clamped to the
    16-bit range. Samples beyond either end of the input are read as zero. Plain float arithmetic in a fixed order: identical input gives identical bytes (INV-21). The same rate returns the input;
    an upward ratio is refused, and so is a pair whose table of phases and taps would exceed MAX_FILTER_COEFFICIENTS, before any of it is built. `downsample_pcm16` stays the path for a whole-number
    ratio."""
    for rate in (src_hz, dst_hz):
        if isinstance(rate, bool) or not isinstance(rate, int) or rate < 1:
            raise ValueError("a sample rate must be a positive whole number")
    if len(data) % _BYTES_PER_SAMPLE:
        raise ValueError("PCM16 data must be a whole number of samples")
    if dst_hz > src_hz:
        raise ValueError("only a ratio downwards is supported")
    if dst_hz == src_hz:
        return data
    common = math.gcd(src_hz, dst_hz)
    up, down = dst_hz // common, src_hz // common
    if up * (2 * math.ceil(_SINC_LOBES * down / up) + 1) > MAX_FILTER_COEFFICIENTS:
        raise ValueError("the filter for this pair of rates would be too large to build")
    count = len(data) // _BYTES_PER_SAMPLE
    length = count * up // down
    if not length:
        return b""
    half, filters = _phase_filters(up, down)
    padded = [0] * half + [int.from_bytes(data[i:i + 2], "little", signed=True) for i in range(0, len(data), 2)] + [0] * (half + 1)
    out = bytearray()
    for n in range(length):
        whole, phase = divmod(n * down, up)
        value = math.fsum(map(operator.mul, filters[phase], padded[whole:whole + 2 * half + 1]))  # padded[whole + half + j] is input sample whole + j
        rounded = math.floor(value + 0.5) if value >= 0 else -math.floor(-value + 0.5)
        out += max(-32768, min(32767, rounded)).to_bytes(2, "little", signed=True)
    return bytes(out)


def _words(text: str) -> list[str]:
    return re.sub(r"[^\w\s]", " ", text.lower()).split()


def word_error_rate(reference: str, hypothesis: str) -> float:
    """Word edit distance over the number of reference words; case and punctuation are not errors."""
    ref, hyp = _words(reference), _words(hypothesis)
    if not ref:
        raise ValueError("the reference has no words")
    previous = list(range(len(hyp) + 1))
    for i, word in enumerate(ref, start=1):
        current = [i]
        for j, other in enumerate(hyp, start=1):
            current.append(min(previous[j] + 1, current[j - 1] + 1, previous[j - 1] + (word != other)))
        previous = current
    return previous[-1] / len(ref)


def _percentiles(values: list[float]) -> dict[str, int | None]:
    if not values:
        return {"p50": None, "p95": None}
    return {"p50": round(nearest_rank_percentile(values, 0.5)), "p95": round(nearest_rank_percentile(values, 0.95))}


def build_report(results: Sequence[SessionResult], *, wers: Sequence[float], target_ms: int, spent: dict[str, float], budget_s: float, dropped: int) -> dict[str, object]:
    """Counts, stages, failures, budget and accuracy, as plain numbers. Never audio, transcript text or a key; a session is named by nothing here. No verdict is written: the target is printed as a fact."""
    if not results:
        raise ValueError("no sessions")
    summary = measure_batch(results, target_ms=target_ms)
    complete = [r.timeline.durations() for r in results if r.failure is None and r.timeline.complete]
    stages = {
        "stt": _percentiles([float(d[Stage.FINAL_TRANSCRIPT]) for d in complete]),
        "response": _percentiles([float(d[Stage.INTENT_ADMITTED] + d[Stage.ANSWER_TEXT]) for d in complete]),
        "tts": _percentiles([float(d[Stage.FIRST_AUDIO]) for d in complete]),
    }
    total = spent["generation_s"] + spent["stt_s"] + spent["spoken_s"]
    return {
        "sessions": {"total": summary.n_total, "complete": summary.n_complete, "incomplete": summary.n_incomplete},
        "stages_ms": stages,
        "total_p95_ms": round(summary.p95_ms) if math.isfinite(summary.p95_ms) else None,  # None when an incomplete session is the worst case
        "target_ms": target_ms,
        "failures": dict(Counter(r.failure.name for r in results if r.failure is not None)),
        "origins": dict(Counter(r.origin.value for r in results)),
        "dropped_from_manifest": dropped,
        "budget": {"generation_s": spent["generation_s"], "stt_s": spent["stt_s"], "spoken_s": spent["spoken_s"], "total_s": total, "of_s": budget_s},
        "accuracy": {"team_recordings": len(wers), "mean_word_error_rate": round(sum(wers) / len(wers), 4) if wers else None},
    }
