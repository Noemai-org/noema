"""One conversation's voice channel: barge-in, session recovery, controlled retry and degradation to text (VOI-10 as redefined, VOI-20; F-4, plan v1.54).

REQ-VOI-002 (failure behaviour), REQ-VOI-001, REQ-AMB-007; INV-07, AGENT-07, AGENT-08, AGENT-13, EC-V04, EC-V05; rulings A249 (no replay), A1720.

What this adds to the single-attempt pieces (`degrade.transcribe_or_text`, `bargein.play_until_barge_in`, `answer.deliver_answer`), and what it does not:

* **Turns.** Every attempt to hear the person is a numbered turn. A turn can set a slot only after it has produced a FINAL transcript, and only while it is the current turn. A partial
  transcript reaches the display callback and nothing else; no turn is final until `transcribe_or_text` returns an utterance, so a partial cannot set a slot by any path here.
  `apply_slot` applies a slot at most once per (turn, slot): the same value again is a no-op, a different value is a conflict. A new turn, by a restart or by a barge-in, makes the old token stale.
* **Recovery is a restart, not a resume.** A dropped stream cannot be resumed: the provider keeps no session and the audio is never kept or replayed (A249, AGENT-13). The turn restarts on a FRESH live
  source from `new_source()`, after `on_restart(attempt)` has told the person to say it again. Nothing the dead attempt showed can set anything.
* **Retry is controlled.** Only the two idempotent speech calls are retried: listening before any final exists, and synthesising the same masked text. Only on TIMEOUT or UNAVAILABLE (a
  refusal, a malformed reply and a rate limit are never repeated; an unexpected adapter error is a bug and is not repeated). At most `max_attempts` times, a number from the speech configuration (`SpeechAssembly.max_attempts`, required, no value
  committed anywhere: no existing configuration held a speech retry budget, so the schema is built and the value is the deployer's, AGENT-16): this class has no default and sets none. Nothing here can reach Trust, Execution, Outcome or the Record, and nothing is retried that is not one of those two calls.
* **Degradation.** When the provider cannot give a final, the listening channel becomes TEXT: no utterance, no guessed intent, `offer_text`, and the provider is not called again and no microphone is opened.
  A text-to-speech outage alone shows the answer as text and leaves listening as it was (PERD §35.3).
* **No failover.** One provider. A second speech provider is a Founder decision at pilot readiness (OD-P-88, F-4); none is integrated.

Observability: `VOICE_CHANNEL_DEGRADED`, `VOICE_BARGE_IN` and `VOICE_ANSWER_TEXT_ONLY` telemetry events carry counts and failure kind names only, never text or audio. They are not Record events:
the voice package never writes the Record (the gateway and core do, on the input that follows), and PERD §35.4 adds no event kind for voice.
"""

import itertools
import logging
from collections.abc import Callable, Mapping
from dataclasses import dataclass
from enum import StrEnum

from noema_model.platform.masking import MaskingLimits
from noema_model.platform.telemetry import Telemetry
from noema_model.providers.speech.base import SpeechProvider, StreamRequest
from noema_model.providers.speech.errors import ProviderFailure
from noema_model.providers.speech.tts import SpeechSynthesizer, SynthesisRequest
from noema_model.voice.answer import Delivery, DeliveryMode, deliver_answer
from noema_model.voice.bargein import BargeInMonitor, BargeInResult, PlaybackBounds, play_until_barge_in
from noema_model.voice.degrade import transcribe_or_text
from noema_model.voice.endpoint import AudioSource
from noema_model.voice.pipeline import FinalUtterance
from noema_model.providers.speech.base import AudioChunk

logger = logging.getLogger(__name__)

RETRYABLE = frozenset({ProviderFailure.TIMEOUT, ProviderFailure.UNAVAILABLE})  # transient transport failures only; never a refusal, a malformed reply or a rate limit
_OWNERS = itertools.count(1)  # one number per session, never reused, so a token cannot be mistaken for another session's


class ChannelMode(StrEnum):
    VOICE = "VOICE"
    TEXT = "TEXT"


class TurnRefused(Exception):
    """A slot or a call was refused. `code` is one of STALE_TURN, TURN_NOT_FINAL, FOREIGN_TOKEN, SLOT_CONFLICT, EMPTY_SLOT, SESSION_BUSY. The text is the code only."""

    def __init__(self, code: str) -> None:
        super().__init__(code)
        self.code = code


@dataclass(frozen=True, slots=True)
class TurnToken:
    """The right to apply slots from one turn's final utterance. Only `VoiceSession.listen` makes a usable one."""

    turn: int
    owner: int


@dataclass(frozen=True, slots=True)
class ListenResult:
    utterance: FinalUtterance | None  # None whenever there is no final: the person is offered text and nothing is guessed
    token: TurnToken | None  # set exactly when there is an utterance
    mode: ChannelMode
    attempts: int  # attempts made in this call (0 when the channel was already text)
    failures: tuple[ProviderFailure, ...]  # one per failed attempt, in order, for the caller to record
    offer_text: bool
    skipped: bool  # True when the provider was not allowed to hear the audio (not qualified, or data terms unconfirmed)


@dataclass(frozen=True, slots=True)
class DeliveryResult:
    delivery: Delivery
    attempts: int  # synthesis calls made (0 when no provider was called)


class VoiceSession:
    def __init__(self, provider: SpeechProvider, *, max_attempts: int, telemetry: Telemetry | None = None, correlation_id: str = "uncorrelated") -> None:
        if type(max_attempts) is not int or max_attempts < 1:
            raise ValueError("max_attempts must be a positive integer read from configuration")
        self._provider = provider
        self._max_attempts = max_attempts
        self._telemetry = telemetry
        self._correlation_id = correlation_id
        self._owner = next(_OWNERS)
        self._turn = 0
        self._final_turn: int | None = None
        self._mode = ChannelMode.VOICE
        self._busy = False
        self._applied: dict[tuple[int, str], str] = {}

    @property
    def turn(self) -> int:
        return self._turn

    @property
    def mode(self) -> ChannelMode:
        return self._mode

    @property
    def applied(self) -> dict[tuple[int, str], str]:
        return dict(self._applied)

    def _emit(self, name: str, fields: Mapping[str, str | int | bool]) -> None:
        if self._telemetry is not None:
            self._telemetry.event(name, self._correlation_id, fields)
        else:
            logger.warning(name, extra={"correlation_id": self._correlation_id, **fields})

    def _begin_turn(self) -> int:
        self._turn += 1
        self._final_turn = None
        return self._turn

    async def listen(
        self,
        new_source: Callable[[], AudioSource],
        request: StreamRequest,
        *,
        deadline_s: float,
        on_partial: Callable[[str], None],
        cleanup_s: float | None = None,
        hold_s: float | None = None,
        on_restart: Callable[[int], None] | None = None,
    ) -> ListenResult:
        """Hear one utterance, restarting the turn on fresh audio after a transient failure, up to `max_attempts`; then degrade to text."""
        if self._busy:
            raise TurnRefused("SESSION_BUSY")
        self._busy = True
        try:
            if self._mode is ChannelMode.TEXT:
                return ListenResult(None, None, ChannelMode.TEXT, 0, (), True, False)
            failures: list[ProviderFailure] = []
            skipped = False
            for attempt in range(1, self._max_attempts + 1):
                if attempt > 1 and on_restart is not None:
                    on_restart(attempt)
                turn = self._begin_turn()
                result = await transcribe_or_text(self._provider, request, new_source(), deadline_s=deadline_s, on_partial=on_partial, cleanup_s=cleanup_s, hold_s=hold_s,
                                                  telemetry=self._telemetry, correlation_id=self._correlation_id)
                if result.utterance is not None:
                    self._final_turn = turn
                    return ListenResult(result.utterance, TurnToken(turn, self._owner), ChannelMode.VOICE, attempt, tuple(failures), False, False)
                failure = result.failure if result.failure is not None else ProviderFailure.UNAVAILABLE
                failures.append(failure)
                skipped = result.skipped
                if skipped or result.error_type is not None or failure not in RETRYABLE:
                    break
            self._mode = ChannelMode.TEXT
            self._emit("VOICE_CHANNEL_DEGRADED", {"attempts": len(failures), "failures": ",".join(kind.value for kind in failures), "skipped": skipped})
            return ListenResult(None, None, ChannelMode.TEXT, len(failures), tuple(failures), True, skipped)
        finally:
            self._busy = False

    def apply_slot(self, token: TurnToken, name: str, value: str) -> bool:
        """Apply one key-slot value from a final turn. True when applied now, False when the same value was already applied for this turn."""
        if token.owner != self._owner:
            raise TurnRefused("FOREIGN_TOKEN")
        if token.turn != self._turn:
            raise TurnRefused("STALE_TURN")
        if self._final_turn != token.turn:
            raise TurnRefused("TURN_NOT_FINAL")
        if not name.strip() or not value.strip():
            raise TurnRefused("EMPTY_SLOT")
        key = (token.turn, name)
        if key in self._applied:
            if self._applied[key] == value:
                return False
            raise TurnRefused("SLOT_CONFLICT")
        self._applied[key] = value
        return True

    async def speak(
        self, answer: AudioSource, microphone: AudioSource, monitor: BargeInMonitor, play: Callable[[AudioChunk], None], *, bounds: PlaybackBounds
    ) -> BargeInResult:
        """Play the answer; if the person speaks over it the answer stops and a new turn begins, so the interrupted turn can set nothing."""
        if self._busy:
            raise TurnRefused("SESSION_BUSY")
        self._busy = True
        try:
            result = await play_until_barge_in(answer, microphone, monitor, play, bounds=bounds, telemetry=self._telemetry, correlation_id=self._correlation_id)
            if result.barged_in:
                self._begin_turn()
                self._emit("VOICE_BARGE_IN", {"stopped_after_ms": result.stopped_after_ms if result.stopped_after_ms is not None else -1,
                                              "within_limit": result.within_limit is True, "release_failed": result.release_failed})
            return result
        finally:
            self._busy = False

    async def deliver(self, synthesizer: SpeechSynthesizer, request: SynthesisRequest, *, deadline_s: float, masking: MaskingLimits, cleanup_s: float | None = None) -> DeliveryResult:
        """The answer, spoken where possible, as text always. A transient synthesis failure is tried again up to `max_attempts` (the same masked text, so the call is idempotent)."""
        if self._mode is ChannelMode.TEXT:
            return DeliveryResult(Delivery(DeliveryMode.TEXT_ONLY, request.text, (), None), 0)
        made = 0
        while True:
            delivery = await deliver_answer(synthesizer, request, deadline_s=deadline_s, masking=masking, cleanup_s=cleanup_s)
            if delivery.mode is DeliveryMode.SPEAK:
                return DeliveryResult(delivery, made + 1)
            if delivery.failure is None:
                return DeliveryResult(delivery, made)  # no provider was called: the locale is not covered, or the text was withheld (A246)
            made += 1
            if delivery.error_type is not None or delivery.failure not in RETRYABLE or made >= self._max_attempts:
                self._emit("VOICE_ANSWER_TEXT_ONLY", {"attempts": made, "failure": delivery.failure.value})
                return DeliveryResult(delivery, made)
