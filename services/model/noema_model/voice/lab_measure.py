"""The lab measurement glue: a final transcript and the slots its script says were spoken, to the key-slot document the lab voice gate reads (VOI-20; REQ-VOI-003, REQ-AMB-007, REQ-VOI-005, EC-A11, EC-V04; SoT §38.2).

Pure functions and a tally; no provider, no clock, no I/O. The expected slots are the words of the utterance's own script (the text the synthetic audio was made from), never an oracle (INV-22).

* A slot is FOUND when its words appear in the transcript contiguously and in order (case and punctuation are not errors). Its confidence is the minimum over its tokens, a missing token confidence counting as low
  (`confidence.py`, REQ-VOI-003). A found slot is correct.
* A slot whose words are not found is INCORRECT and UNMATCHED. No token vouches for it, so there is no production confidence to judge: it lowers key-slot accuracy, is reported on its own, and is NOT counted in the
  low-confidence totals, so a wrong value can never be turned into a clarification the production path would not make.
* The utterance's step is `decide_voice_step` over the found slots: a low slot gives CONFIRM_SLOT (or OFFER_TEXT after `max_failed_turns`), never PROCEED. Every low slot of a non-PROCEED utterance is clarified; every low
  slot of a PROCEED utterance would be acted on (by construction there is none: this is the measure that would show it if `decide_voice_step` ever let one through).
* The threshold and the turn limit are arguments (the pack's, AGENT-16); a threshold that would fail open is refused. The measures hold counts, never text.
"""

import math
import re
from collections.abc import Sequence
from dataclasses import dataclass, field

from noema_model.providers.speech.base import FinalTranscript
from noema_model.voice.clarify import KeySlot, StepKind, decide_voice_step
from noema_model.voice.confidence import is_low_confidence, slot_confidence


@dataclass(frozen=True, slots=True)
class ExpectedSlot:
    name: str
    words: tuple[str, ...]  # the spoken words of the slot's value, from the script

    def __post_init__(self) -> None:
        if not self.name.strip() or not self.words or any(not _normal(word) for word in self.words):
            raise ValueError("an expected slot needs a name and at least one word")


@dataclass(frozen=True, slots=True)
class UtteranceMeasure:
    slots: int
    correct: int
    unmatched: int
    low: int
    clarified: int
    acted_on: int


def _normal(word: str) -> str:
    return re.sub(r"[^\w]", "", word.lower())


def measure_utterance(transcript: FinalTranscript, expected: Sequence[ExpectedSlot], *, threshold: float, max_failed_turns: int) -> UtteranceMeasure:
    if not expected:
        raise ValueError("the caller must name the expected key slots")
    if isinstance(threshold, bool) or not (math.isfinite(threshold) and 0.0 < threshold <= 1.0):
        raise ValueError("the threshold must be a ratio above 0 and at most 1")
    heard = [(_normal(token.text), token.confidence) for token in transcript.tokens]
    found: list[KeySlot] = []
    unmatched = 0
    for slot in expected:
        words = [_normal(word) for word in slot.words]
        start = next((i for i in range(len(heard) - len(words) + 1) if [w for w, _ in heard[i:i + len(words)]] == words), None)
        if start is None:
            unmatched += 1
            continue
        span = heard[start:start + len(words)]
        found.append(KeySlot(slot.name, " ".join(w for w, _ in span), slot_confidence([confidence for _, confidence in span])))
    low = [slot for slot in found if is_low_confidence(slot.confidence, threshold)]
    if not found:
        return UtteranceMeasure(len(expected), 0, unmatched, 0, 0, 0)
    step = decide_voice_step(found, threshold, 0, max_failed_turns)
    proceeded = step.kind is StepKind.PROCEED
    return UtteranceMeasure(len(expected), len(found), unmatched, len(low), 0 if proceeded else len(low), len(low) if proceeded else 0)


@dataclass
class LabTally:
    run_id: str
    labels: set[str] = field(default_factory=set)  # the distinct cases measured (each case may be measured under several conditions)
    slots: int = 0
    correct: int = 0
    unmatched: int = 0
    low: int = 0
    clarified: int = 0
    acted_on: int = 0
    origins: dict[str, int] = field(default_factory=dict)
    by_condition: dict[str, dict[str, int]] = field(default_factory=dict)

    def add(self, label: str, condition: str, measure: UtteranceMeasure, *, origin: str) -> None:
        self.labels.add(label)
        self.slots += measure.slots
        self.correct += measure.correct
        self.unmatched += measure.unmatched
        self.low += measure.low
        self.clarified += measure.clarified
        self.acted_on += measure.acted_on
        self.origins[origin] = self.origins.get(origin, 0) + 1
        row = self.by_condition.setdefault(condition, {"n": 0, "correct": 0})
        row["n"] += measure.slots
        row["correct"] += measure.correct


def key_slot_document(tally: LabTally) -> dict[str, object]:
    """The document `lab_gate` reads. Counts only."""
    if not tally.labels:
        raise ValueError("no utterance was measured")
    return {
        "version": 1,
        "run_id": tally.run_id,
        "cases": len(tally.labels),
        "origins": dict(sorted(tally.origins.items())),
        "slots": {"n": tally.slots, "correct": tally.correct, "unmatched": tally.unmatched},
        "low_confidence": {"n": tally.low, "clarified": tally.clarified, "acted_on": tally.acted_on},
        "by_condition": {name: dict(row) for name, row in sorted(tally.by_condition.items())},
    }
