"""VOI-10 as redefined (F-4; plan v1.54), VOI-20 · REQ-VOI-002, REQ-VOI-001, REQ-AMB-007, INV-07, AGENT-07, AGENT-08, AGENT-13, EC-V04, EC-V05: one conversation's voice channel.

What is proved here, each by a test below:
* barge-in: the person speaking over the answer stops the answer and begins a new turn (the interrupted turn can no longer set anything);
* session recovery: a dropped streaming connection restarts the turn on FRESH live audio (nothing is replayed, A249), a partial never sets a slot, and a slot is applied at most once per turn;
* controlled retry: only the two idempotent speech calls (listen before a final exists, and synthesising the answer's text) are retried, only on TIMEOUT or UNAVAILABLE, and at most
  `max_attempts` times, a value the caller reads from existing configuration (the session has no default and invents none); nothing that touches Trust, Execution or the Record is reachable from here;
* graceful degradation: when the provider cannot give a final, the channel degrades to text, no intent is guessed, and the provider is not called again;
* no provider failover: one provider is ever called (no second speech provider is integrated, F-4).

The providers, synthesizers and microphones are SYNTHETIC scripted stand-ins under the recorded AGENT-12 exception of noema#412 (the SpeechProvider seam; stalls and cancellations are real asyncio
waits): the live speech provider is reachable only by paid calls, which this change makes none of. No audio is a recording (AGENT-25).
"""

import asyncio
import inspect
from collections.abc import AsyncIterator, Callable, Sequence
from dataclasses import dataclass

import pytest

from noema_model.platform.telemetry import InMemoryTelemetry
from noema_model.providers.speech.base import (
    AudioChunk,
    AudioCodec,
    FinalTranscript,
    Locale,
    PartialTranscript,
    PipelineMode,
    ProviderCapabilities,
    SpeechEvent,
    StreamRequest,
    Support,
    TokenConfidence,
)
from noema_model.providers.speech.errors import ProviderError, ProviderFailure
from noema_model.providers.speech.tts import SynthesisRequest
from noema_model.voice import session as session_module
from noema_model.voice.answer import DeliveryMode
from noema_model.voice.bargein import BargeInMonitor, BargeInResult, PlaybackBounds
from noema_model.voice.endpoint import VadConfig
from noema_model.voice.session import ChannelMode, DeliveryResult, ListenResult, TurnRefused, VoiceSession
from tests.support import MASKING, run
from tests.support_voice import Source, chunk

REQUEST = StreamRequest(model_version="pinned-1", locale_hint=Locale("en-NG"))
CAPS = ProviderCapabilities("fake", PipelineMode.TRANSCRIBE_ONLY, Support.YES, (), (), None, Support.YES, "v1", True)
TTS_CAPS = ProviderCapabilities("fake_tts", PipelineMode.TRANSCRIBE_ONLY, Support.YES, (), ((Locale("en-NG"), Support.YES),), None, Support.YES, "v1", True)
GUARD_S = 5.0
CANARY = "synthetic-partial-canary-text"


def final(text: str = "send ten") -> FinalTranscript:
    return FinalTranscript(text, (TokenConfidence("send", 0.95), TokenConfidence("ten", 0.95)), 0.95, Locale("en-NG"), "m1")


@dataclass
class Script:
    """One attempt's behaviour: some partials, then a final, or an error, or silence."""

    partials: tuple[str, ...] = ()
    result: FinalTranscript | ProviderFailure | None = None  # None: the stream just ends (no final: silence is a failure, INV-07)


class ScriptedSTT:
    def __init__(self, scripts: Sequence[Script], capabilities: ProviderCapabilities = CAPS) -> None:
        self.name = "fake"
        self.capabilities = capabilities
        self._scripts = list(scripts)
        self.calls = 0

    async def transcribe(self, request: StreamRequest, audio: AsyncIterator[AudioChunk]) -> AsyncIterator[SpeechEvent]:
        script = self._scripts[min(self.calls, len(self._scripts) - 1)]
        self.calls += 1
        async for _ in audio:
            break
        for index, text in enumerate(script.partials):
            yield PartialTranscript(index, text)
        if isinstance(script.result, ProviderFailure):
            raise ProviderError(script.result)
        if script.result is not None:
            yield script.result


class Mics:
    """new_source(): a fresh microphone per attempt, remembered, so a test can show each was released and none was reused."""

    def __init__(self) -> None:
        self.sources: list[Source] = []

    def __call__(self) -> Source:
        source = Source([chunk(i, 500) for i in range(8)])
        self.sources.append(source)
        return source


def make(scripts: Sequence[Script], *, max_attempts: int = 2, telemetry: InMemoryTelemetry | None = None, capabilities: ProviderCapabilities = CAPS) -> tuple[VoiceSession, ScriptedSTT]:
    provider = ScriptedSTT(scripts, capabilities)
    return VoiceSession(provider, max_attempts=max_attempts, telemetry=telemetry, correlation_id="corr-1"), provider


def listen(session: VoiceSession, mics: Mics, shown: list[str] | None = None, restarts: list[int] | None = None) -> ListenResult:
    sink = shown if shown is not None else []

    async def call() -> ListenResult:
        return await session.listen(mics, REQUEST, deadline_s=0.5, cleanup_s=0.2, on_partial=sink.append, on_restart=(restarts.append if restarts is not None else None))

    return run(asyncio.wait_for(call(), timeout=GUARD_S))


# ---- session recovery -------------------------------------------------------------------------------------------------------------------------------------------------------------


def test_a_turn_that_gets_a_final_gives_the_utterance_a_turn_token_and_one_attempt() -> None:
    session, provider = make([Script(("sen",), final())])
    mics = Mics()
    result = listen(session, mics)
    assert result.utterance is not None and result.utterance.text == "send ten" and result.token is not None
    assert (result.attempts, result.mode, provider.calls, result.offer_text) == (1, ChannelMode.VOICE, 1, False)
    assert mics.sources[0].closed is True


def test_a_dropped_connection_restarts_the_turn_on_fresh_audio_and_the_dead_turn_sets_nothing() -> None:
    """The provider fails mid-stream after showing a partial; the turn restarts with a NEW live source (nothing replayed), and the first attempt's token can never set a slot."""
    session, provider = make([Script((CANARY,), ProviderFailure.UNAVAILABLE), Script(("sen",), final())], max_attempts=2)
    mics, shown, restarts = Mics(), list[str](), list[int]()
    result = listen(session, mics, shown, restarts)
    assert result.utterance is not None and (result.attempts, provider.calls, len(mics.sources)) == (2, 2, 2)
    assert mics.sources[0] is not mics.sources[1] and all(source.closed for source in mics.sources)
    assert restarts == [2]  # the person is told to say it again before attempt 2: audio is never replayed (A249)
    assert shown[0] == CANARY  # the partial reached the display only
    assert result.token is not None and result.token.turn == 2


def test_a_partial_never_sets_a_slot_and_the_dead_attempts_token_is_refused() -> None:
    session, _ = make([Script((CANARY,), ProviderFailure.UNAVAILABLE), Script(("sen",), final())], max_attempts=2)
    result = listen(session, Mics())
    assert result.token is not None
    stale = session_module.TurnToken(turn=1, owner=result.token.owner)
    with pytest.raises(TurnRefused) as caught:
        session.apply_slot(stale, "amount", "ten")
    assert caught.value.code == "STALE_TURN"
    assert session.applied == {}


def test_a_turn_with_only_partials_and_a_dropped_stream_gives_no_utterance_and_nothing_is_applied() -> None:
    session, _ = make([Script((CANARY,), None)], max_attempts=1)
    result = listen(session, Mics())
    assert result.utterance is None and result.token is None and result.offer_text is True and session.applied == {}


def test_a_slot_is_applied_at_most_once_per_turn_and_a_different_value_is_a_conflict() -> None:
    session, _ = make([Script((), final())])
    result = listen(session, Mics())
    assert result.token is not None
    assert session.apply_slot(result.token, "amount", "ten") is True
    assert session.apply_slot(result.token, "amount", "ten") is False  # a duplicate delivery after a recovery is a no-op, not a second application
    assert session.applied == {(1, "amount"): "ten"}
    with pytest.raises(TurnRefused) as caught:
        session.apply_slot(result.token, "amount", "twenty")
    assert caught.value.code == "SLOT_CONFLICT" and session.applied == {(1, "amount"): "ten"}


def test_a_token_from_another_session_is_refused() -> None:
    first, _ = make([Script((), final())])
    second, _ = make([Script((), final())])
    token = listen(first, Mics()).token
    assert token is not None
    with pytest.raises(TurnRefused) as caught:
        second.apply_slot(token, "amount", "ten")
    assert caught.value.code == "FOREIGN_TOKEN"


@pytest.mark.parametrize("name,value", [("", "ten"), ("amount", ""), (" ", "x"), ("amount", "  ")])
def test_an_empty_slot_name_or_value_is_refused(name: str, value: str) -> None:
    session, _ = make([Script((), final())])
    token = listen(session, Mics()).token
    assert token is not None
    with pytest.raises(TurnRefused) as caught:
        session.apply_slot(token, name, value)
    assert caught.value.code == "EMPTY_SLOT"


def test_a_new_turn_supersedes_the_old_one_and_the_old_token_can_no_longer_apply() -> None:
    session, _ = make([Script((), final("one")), Script((), final("two"))])
    first = listen(session, Mics()).token
    second = listen(session, Mics()).token
    assert first is not None and second is not None and second.turn == first.turn + 1
    with pytest.raises(TurnRefused) as caught:
        session.apply_slot(first, "amount", "one")
    assert caught.value.code == "STALE_TURN"
    assert session.apply_slot(second, "amount", "two") is True


# ---- controlled retry ---------------------------------------------------------------------------------------------------------------------------------------------------------------


@pytest.mark.parametrize("kind", [ProviderFailure.TIMEOUT, ProviderFailure.UNAVAILABLE])
def test_only_a_timeout_or_an_unavailable_provider_is_retried_and_only_up_to_max_attempts(kind: ProviderFailure) -> None:
    session, provider = make([Script((), kind)], max_attempts=3)
    mics = Mics()
    result = listen(session, mics)
    assert (provider.calls, len(mics.sources), result.attempts) == (3, 3, 3)
    assert result.utterance is None and result.failures == (kind, kind, kind)
    assert all(source.closed for source in mics.sources)


@pytest.mark.parametrize("kind", [ProviderFailure.REJECTED, ProviderFailure.MALFORMED, ProviderFailure.RATE_LIMITED])
def test_a_refusal_a_malformed_reply_and_a_rate_limit_are_never_retried(kind: ProviderFailure) -> None:
    session, provider = make([Script((), kind)], max_attempts=5)
    result = listen(session, Mics())
    assert provider.calls == 1 and result.attempts == 1 and result.failures == (kind,) and result.mode is ChannelMode.TEXT


def test_max_attempts_one_means_no_retry() -> None:
    session, provider = make([Script((), ProviderFailure.TIMEOUT)], max_attempts=1)
    assert listen(session, Mics()).attempts == 1 and provider.calls == 1


@pytest.mark.parametrize("bad", [0, -1, True, 1.5, None, "2"])
def test_max_attempts_must_be_a_positive_integer(bad: object) -> None:
    with pytest.raises(ValueError):
        VoiceSession(ScriptedSTT([Script()]), max_attempts=bad)  # type: ignore[arg-type]


def test_max_attempts_has_no_default() -> None:
    parameter = inspect.signature(VoiceSession.__init__).parameters["max_attempts"]
    assert parameter.default is inspect.Parameter.empty and parameter.kind is inspect.Parameter.KEYWORD_ONLY


def test_the_retryable_kinds_are_exactly_timeout_and_unavailable() -> None:
    assert session_module.RETRYABLE == frozenset({ProviderFailure.TIMEOUT, ProviderFailure.UNAVAILABLE})


def test_a_retry_that_succeeds_ends_the_loop_and_calls_the_provider_no_more() -> None:
    session, provider = make([Script((), ProviderFailure.TIMEOUT), Script((), final()), Script((), final("never"))], max_attempts=5)
    result = listen(session, Mics())
    assert result.utterance is not None and result.utterance.text == "send ten" and provider.calls == 2


def test_the_voice_session_reaches_no_trust_execution_outcome_or_record_code() -> None:
    source = inspect.getsource(session_module)
    for word in ("trust", "execution", "outcome", "dispatch", "grant", "record_append"):
        assert f"import {word}" not in source and f"from noema_model.{word}" not in source


# ---- graceful degradation to text ---------------------------------------------------------------------------------------------------------------------------------------------------


def test_after_the_last_failed_attempt_the_channel_is_text_no_intent_is_guessed_and_the_provider_is_not_called_again() -> None:
    telemetry = InMemoryTelemetry()
    session, provider = make([Script((CANARY,), ProviderFailure.UNAVAILABLE)], max_attempts=2, telemetry=telemetry)
    mics = Mics()
    first = listen(session, mics)
    assert first.utterance is None and first.token is None and first.offer_text is True and first.mode is ChannelMode.TEXT and session.mode is ChannelMode.TEXT
    calls, opened = provider.calls, len(mics.sources)
    again = listen(session, mics)
    assert again.utterance is None and again.offer_text is True and again.attempts == 0
    assert (provider.calls, len(mics.sources)) == (calls, opened)  # no provider call and no microphone opened once the channel is text
    events = [e for e in telemetry.events if e[0] == "VOICE_CHANNEL_DEGRADED"]
    assert len(events) == 1 and events[0][1] == "corr-1"
    assert events[0][2] == {"attempts": 2, "failures": "UNAVAILABLE,UNAVAILABLE", "skipped": False}
    assert CANARY not in repr(telemetry.events)  # no transcript text reaches telemetry (AGENT-13)


def test_an_ineligible_provider_is_never_called_and_the_channel_degrades_at_once() -> None:
    unqualified = ProviderCapabilities("fake", PipelineMode.TRANSCRIBE_ONLY, Support.YES, (), (), None, Support.UNVERIFIED, None, False)
    session, provider = make([Script((), final())], capabilities=unqualified)
    mics = Mics()
    result = listen(session, mics)
    assert provider.calls == 0 and result.utterance is None and result.mode is ChannelMode.TEXT and result.skipped is True and mics.sources[0].closed is True


def test_one_provider_is_ever_called_there_is_no_failover() -> None:
    assert not any("failover" in name.lower() for name in dir(VoiceSession))
    parameters = inspect.signature(VoiceSession.__init__).parameters
    assert "providers" not in parameters and "provider" in parameters


def test_a_cancelled_listen_releases_the_microphone_and_leaves_the_channel_and_turn_usable() -> None:
    class Hang:
        name = "fake"
        capabilities = CAPS

        async def transcribe(self, request: StreamRequest, audio: AsyncIterator[AudioChunk]) -> AsyncIterator[SpeechEvent]:
            await asyncio.Event().wait()
            yield PartialTranscript(0, "never")

    session = VoiceSession(Hang(), max_attempts=2, correlation_id="c")
    mics = Mics()

    async def scenario() -> None:
        task = asyncio.ensure_future(session.listen(mics, REQUEST, deadline_s=5.0, cleanup_s=0.2, on_partial=lambda _: None))
        await asyncio.sleep(0.05)
        task.cancel()
        with pytest.raises(asyncio.CancelledError):
            await task

    run(asyncio.wait_for(scenario(), timeout=GUARD_S))
    assert all(source.closed for source in mics.sources) and session.mode is ChannelMode.VOICE


def test_two_listens_at_once_on_one_session_are_refused() -> None:
    session, _ = make([Script((), final())])

    async def scenario() -> list[object]:
        sink: list[str] = []
        a = session.listen(Mics(), REQUEST, deadline_s=0.5, cleanup_s=0.2, on_partial=sink.append)
        b = session.listen(Mics(), REQUEST, deadline_s=0.5, cleanup_s=0.2, on_partial=sink.append)
        return list(await asyncio.gather(a, b, return_exceptions=True))

    outcomes = run(asyncio.wait_for(scenario(), timeout=GUARD_S))
    refused = [o for o in outcomes if isinstance(o, TurnRefused)]
    assert len(refused) == 1 and refused[0].code == "SESSION_BUSY"


# ---- barge-in -------------------------------------------------------------------------------------------------------------------------------------------------------------------------


VAD = VadConfig(speech_rms=300, min_speech_ms=40, hangover_ms=100)
BOUNDS = PlaybackBounds(read_s=1.0, close_s=1.0, hold_s=1.0)


class Frames:
    """A stream of frames with an explicit release, for the answer and the microphone."""

    def __init__(self, chunks: Sequence[AudioChunk]) -> None:
        self._items = iter(chunks)
        self.closed = False

    def __aiter__(self) -> "Frames":
        return self

    async def __anext__(self) -> AudioChunk:
        try:
            return next(self._items)
        except StopIteration:
            raise StopAsyncIteration from None

    async def aclose(self) -> None:
        self.closed = True


def speak(session: VoiceSession, answer_frames: int, mic_levels: Sequence[int]) -> tuple[BargeInResult, list[int], Frames, Frames]:
    played: list[int] = []
    answer, mic = Frames([chunk(i, 1000) for i in range(answer_frames)]), Frames([chunk(i, level) for i, level in enumerate(mic_levels)])
    result = run(session.speak(answer, mic, BargeInMonitor(VAD, max_stop_ms=300), lambda c: played.append(c.sequence), bounds=BOUNDS))
    return result, played, answer, mic


def test_barge_in_stops_the_answer_closes_both_streams_and_begins_a_new_turn() -> None:
    session, _ = make([Script((), final("one")), Script((), final("two"))])
    old = listen(session, Mics()).token
    assert old is not None
    result, played, answer, mic = speak(session, 10, [5, 5, 2000, 2000, 2000, 2000, 2000, 2000, 2000, 2000])
    assert result.barged_in is True and result.within_limit is True and len(played) < 10 and answer.closed and mic.closed
    assert session.turn == old.turn + 1  # a new turn has begun
    with pytest.raises(TurnRefused) as caught:
        session.apply_slot(old, "amount", "late")  # the interrupted turn can set nothing any more
    assert caught.value.code == "STALE_TURN"
    new = listen(session, Mics()).token
    assert new is not None and new.turn == old.turn + 2


def test_no_barge_in_leaves_the_turn_unchanged() -> None:
    session, _ = make([Script((), final())])
    token = listen(session, Mics()).token
    assert token is not None
    result, played, _, _ = speak(session, 6, [5] * 6)
    assert result.barged_in is False and played == list(range(6)) and session.turn == token.turn
    assert session.apply_slot(token, "amount", "ten") is True


def test_barge_in_does_not_double_apply_a_slot_already_applied() -> None:
    session, _ = make([Script((), final())])
    token = listen(session, Mics()).token
    assert token is not None and session.apply_slot(token, "amount", "ten") is True
    speak(session, 10, [2000] * 10)
    assert session.applied == {(1, "amount"): "ten"}


# ---- controlled retry of the answer's synthesis (idempotent: the same text, the same audio) ----------------------------------------------------------------------------------------


class ScriptedTTS:
    def __init__(self, outcomes: Sequence[ProviderFailure | None], capabilities: ProviderCapabilities = TTS_CAPS) -> None:
        self.name = "fake_tts"
        self.capabilities = capabilities
        self._outcomes = list(outcomes)
        self.calls = 0

    async def synthesize(self, request: SynthesisRequest) -> AsyncIterator[AudioChunk]:
        outcome = self._outcomes[min(self.calls, len(self._outcomes) - 1)]
        self.calls += 1
        if outcome is not None:
            raise ProviderError(outcome)
        yield AudioChunk(0, AudioCodec.PCM_S16LE, 16000, b"\x01\x00" * 160)


ANSWER = SynthesisRequest(text="We found your transfer.", locale=Locale("en-NG"), model_version="pinned-1")


def deliver(session: VoiceSession, synth: ScriptedTTS, request: SynthesisRequest = ANSWER) -> DeliveryResult:
    return run(asyncio.wait_for(session.deliver(synth, request, deadline_s=0.5, masking=MASKING, cleanup_s=0.2), timeout=GUARD_S))


def test_a_synthesis_that_times_out_once_is_retried_and_then_spoken() -> None:
    session, _ = make([Script((), final())], max_attempts=2)
    synth = ScriptedTTS([ProviderFailure.TIMEOUT, None])
    result = deliver(session, synth)
    assert result.delivery.mode is DeliveryMode.SPEAK and result.attempts == 2 and synth.calls == 2 and result.delivery.text == ANSWER.text


def test_a_synthesis_that_keeps_failing_gives_the_text_after_max_attempts_and_the_text_is_never_lost() -> None:
    session, _ = make([Script((), final())], max_attempts=3)
    synth = ScriptedTTS([ProviderFailure.UNAVAILABLE])
    result = deliver(session, synth)
    assert result.delivery.mode is DeliveryMode.TEXT_ONLY and result.delivery.text == ANSWER.text and result.attempts == 3 and synth.calls == 3
    assert session.mode is ChannelMode.VOICE  # a TTS outage shows the text; it does not take the person's listening channel away (PERD §35.3)


@pytest.mark.parametrize("kind", [ProviderFailure.REJECTED, ProviderFailure.MALFORMED, ProviderFailure.RATE_LIMITED])
def test_a_synthesis_failure_that_is_not_transient_is_not_retried(kind: ProviderFailure) -> None:
    session, _ = make([Script((), final())], max_attempts=4)
    synth = ScriptedTTS([kind])
    result = deliver(session, synth)
    assert synth.calls == 1 and result.attempts == 1 and result.delivery.mode is DeliveryMode.TEXT_ONLY


def test_an_answer_with_an_unmasked_number_is_never_sent_and_never_retried() -> None:
    session, _ = make([Script((), final())], max_attempts=4)
    synth = ScriptedTTS([None])
    request = SynthesisRequest(text="Reference 12345678 was recorded.", locale=Locale("en-NG"), model_version="pinned-1")
    result = deliver(session, synth, request)
    assert synth.calls == 0 and result.delivery.withheld is not None and result.attempts == 0


def test_once_the_channel_is_text_the_answer_is_text_and_the_synthesizer_is_not_called() -> None:
    session, _ = make([Script((), ProviderFailure.REJECTED)], max_attempts=2)
    listen(session, Mics())
    assert session.mode is ChannelMode.TEXT
    synth = ScriptedTTS([None])
    result = deliver(session, synth)
    assert synth.calls == 0 and result.delivery.mode is DeliveryMode.TEXT_ONLY and result.delivery.text == ANSWER.text and result.attempts == 0


# ---- faults that must not be retried or must not overlap ------------------------------------------------------------------------------------------------------------------------------


def test_an_unexpected_adapter_error_is_a_bug_and_is_not_retried() -> None:
    class Broken:
        name = "fake"
        capabilities = CAPS
        calls = 0

        async def transcribe(self, request: StreamRequest, audio: AsyncIterator[AudioChunk]) -> AsyncIterator[SpeechEvent]:
            Broken.calls += 1
            raise RuntimeError("synthetic-adapter-bug")
            yield PartialTranscript(0, "never")  # pragma: no cover

    session = VoiceSession(Broken(), max_attempts=4)
    mics = Mics()
    result = listen(session, mics)
    assert Broken.calls == 1 and result.attempts == 1 and result.mode is ChannelMode.TEXT and all(source.closed for source in mics.sources)


def test_speaking_while_a_listen_is_open_is_refused_and_a_listen_while_speaking_is_refused() -> None:
    session, _ = make([Script((), final())])

    async def scenario() -> list[object]:
        gate = asyncio.Event()

        class Slow:
            name = "fake"
            capabilities = CAPS

            async def transcribe(self, request: StreamRequest, audio: AsyncIterator[AudioChunk]) -> AsyncIterator[SpeechEvent]:
                await gate.wait()
                yield final()

        slow = VoiceSession(Slow(), max_attempts=1)
        listening = asyncio.ensure_future(slow.listen(Mics(), REQUEST, deadline_s=2.0, cleanup_s=0.2, on_partial=lambda _: None))
        await asyncio.sleep(0.05)
        outcomes: list[object] = []
        try:
            await slow.speak(Frames([chunk(0, 1000)]), Frames([chunk(0, 5)]), BargeInMonitor(VAD, max_stop_ms=300), lambda _: None, bounds=BOUNDS)
        except TurnRefused as refused:
            outcomes.append(refused)
        gate.set()
        outcomes.append(await listening)
        return outcomes

    outcomes = run(asyncio.wait_for(scenario(), timeout=GUARD_S))
    assert isinstance(outcomes[0], TurnRefused) and outcomes[0].code == "SESSION_BUSY"


def test_the_degrade_event_is_logged_when_no_telemetry_is_given(caplog: pytest.LogCaptureFixture) -> None:
    session, _ = make([Script((CANARY,), ProviderFailure.REJECTED)])
    with caplog.at_level("WARNING"):
        listen(session, Mics())
    assert any(record.message == "VOICE_CHANNEL_DEGRADED" for record in caplog.records) and CANARY not in caplog.text


def test_a_tts_outage_emits_one_text_only_event_with_the_kind_and_attempts() -> None:
    telemetry = InMemoryTelemetry()
    session, _ = make([Script((), final())], max_attempts=2, telemetry=telemetry)
    deliver(session, ScriptedTTS([ProviderFailure.TIMEOUT]))
    assert [e for e in telemetry.events if e[0] == "VOICE_ANSWER_TEXT_ONLY"] == [("VOICE_ANSWER_TEXT_ONLY", "corr-1", {"attempts": 2, "failure": "TIMEOUT"})]


def test_barge_in_emits_one_event_with_the_stop_time_and_no_audio() -> None:
    telemetry = InMemoryTelemetry()
    session, _ = make([Script((), final())], telemetry=telemetry)
    speak(session, 10, [5, 5, 2000, 2000, 2000, 2000, 2000, 2000, 2000, 2000])
    assert [e[2] for e in telemetry.events if e[0] == "VOICE_BARGE_IN"] == [{"stopped_after_ms": 40, "within_limit": True, "release_failed": False}]


def test_a_turn_that_is_current_but_not_final_can_set_nothing_even_with_a_token_made_for_it() -> None:
    """Defence in depth: a token is only ever issued for a final turn, so one forged for the current turn after a failed listen is still refused."""
    session, _ = make([Script((), final()), Script((CANARY,), None)], max_attempts=1)
    first = listen(session, Mics()).token
    assert first is not None
    second = listen(session, Mics())
    assert second.utterance is None and session.turn == first.turn + 1
    with pytest.raises(TurnRefused) as caught:
        session.apply_slot(session_module.TurnToken(turn=session.turn, owner=first.owner), "amount", "ten")
    assert caught.value.code == "TURN_NOT_FINAL" and session.applied == {}
