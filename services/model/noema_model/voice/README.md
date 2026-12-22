# services/model/noema_model/voice

Date: 2026-12-22 · Status: built library of voice logic; no endpoint; **voice is frozen after the lab voice gate (F-4, VOI-20): no new voice scope**; the lab gate has not been run on real inputs

## What this is for

Voice turns speech into a final utterance the rest of the service can trust, and an answer into speech where a qualified provider covers the locale. It sits between the provider-neutral speech adapters and the input gateway: partial transcripts go to the screen only, a final transcript becomes one utterance, per-token confidence becomes per-slot confidence, and a speech failure degrades to text. It also holds the measurement code for the voice latency baseline and the field gate.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- VOI-02 – Streaming pipeline – tasks.csv says Done, blocked: false
- VOI-03 – Per-token to per-slot confidence (minimum over the slot) – tasks.csv says Done, blocked: false
- VOI-04 – TTS options per provider for all five locales – tasks.csv says In progress, blocked: true
- VOI-05 – Voice subset recording plan (A379) – tasks.csv says In progress, blocked: false
- VOI-06 – Record the voice subset, first half (≥ 50 sessions) – tasks.csv says In progress, blocked: true
- VOI-10 – Barge-in, session recovery, controlled retry and degradation to text; no provider failover (F-4, plan v1.54) – tasks.csv says In progress, blocked: true
- VOI-14 – Voice gate analysis – tasks.csv says In progress, blocked: true
- VOI-16 – Voice latency in isolation – tasks.csv says In progress, blocked: true
- VOI-17 – Voice simulation library, redefined to the lab: English variants, seeded accent-like and noise conditions on synthetic audio – tasks.csv says In progress, blocked: true
- VOI-18 – Modular voice pipeline guard – Done per tasks.csv; its start-up wiring (DEBT-15) is in `startup.py` (VOI-20)
- VOI-20 – the lab voice gate, DEBT-15 wiring, the voice session, and the freeze
- AMB-04 – Key-slot speech confidence – tasks.csv says Backlog, blocked: true
- TST-04 – Audit of the test suite – tasks.csv says Done, blocked: false

- PERD REQs: REQ-VOI-001, REQ-VOI-002, REQ-VOI-003, REQ-VOI-004, REQ-VOI-005, REQ-VOI-006, REQ-VOI-007, REQ-AMB-007, REQ-NFR-003, REQ-TST-004.
- SoT IDs cited by the code: INV-07, INV-21, AGENT-12, AGENT-13, AGENT-16; EC-V02, EC-V04, EC-V05, EC-A11; A126b, A241, A249, A377 to A383, A451, A715 (named in the code).

## What is done

- `endpoint.py` (end-of-speech detection on PCM, deterministic, no clock) and `pipeline.py` (the stream from provider events to one `FinalUtterance`; partials go to a display callback only; the provider runs in its own task so a deadline or cancellation never waits for provider shutdown).
- `confidence.py` (slot confidence is the minimum over its tokens; a missing confidence counts as 0.0) and `clarify.py` (confirm the heard value, or offer text after the allowed failed turns; a decision function only).
- `answer.py` (speech only where the capability matrix says YES and the provider is qualified; the text is always shown), `bargein.py` (answer stops when the person speaks over it; the stop limit is an argument), `degrade.py` (one attempt, one provider, then text; no replay to a second provider, A249).
- `startup.py` (DEBT-15, REQ-VOI-006): `assemble_speech` is called first by `create_app`. It reads `NOEMA_MODEL_SPEECH_CONFIG`, resolves each configured provider to its capability-matrix row, runs `check_modular_pipeline`, and only then reads a credential or builds a provider; a speech-to-speech provider in `bench` or `demo`, or voice configured with an absent or unknown `NOEMA_PROFILE`, stops the start. No configuration named means voice is off. `max_attempts` is a required member of that configuration and no value is committed.
- `session.py` (VOI-10 as redefined, REQ-VOI-002): `VoiceSession` numbers each turn; barge-in (`speak`) stops the answer and begins a new turn; a dropped stream restarts the turn on fresh live audio (never a replay, A249) up to `max_attempts`, only on TIMEOUT or UNAVAILABLE; a slot is applied at most once per turn and only from a final; when the provider cannot give a final the channel degrades to text and the provider is not called again; the answer's synthesis is retried under the same bound and the text is never lost. One provider, no failover.
- `lab_gate.py` (REQ-VOI-005): the runnable lab voice gate, `python -m noema_model.voice.lab_gate ...`; see `benchmark/voice/README.md`. `lab_measure.py` builds the key-slot document it reads. `simulation/lab.py` is the lab's seeded English-variant simulation.
- `field.py` (`measure` gives numbers with no verdict; `analyse` applies the field gate and refuses weaker arguments than the Founder's decision). **The field gate is cut (F-4); `field.py` stays as built, is not used by the lab gate except for its exact interval, and gains no caller.**, `latency.py`, `bench.py` and `baseline.py` and `baseline_run.py` (the live Intron baseline run: budget, report, store; settings in `services/model/bench`), `retention.py` and `study.py` (speaker register, bucket scan, retention timer, annotations).
- [simulation/](simulation/README.md): seeded synthetic noise, microphone and 3G channel models, and the lab's English-variant conditions (VOI-17).
- Tests: `tests/test_voice_*.py` (about 40 files, listed in the directory) with shared doubles in `tests/support_voice.py`. The scripted stand-in providers are a recorded exception to AGENT-12 granted by the Security Reviewer on noema#412 (see `docs/audits/TST-04-test-suite-audit.md`).

**Locales and study configuration (VOI-19).** No locale is written in code. `deploy/speech/locales.json` lists the configured locales, checked at load against the provider map `deploy/speech/intron_locales.json` and, row by row, by the capability matrix. `benchmark/voice/study_config.json` names the Pidgin locale and the other locales the study and the field gate require; fewer than five in all is refused, and so is a Pidgin locale equal to one of the others (A963). The gate, study and noise parameters are in `benchmark/voice/parameters.json` (A1070). Tests: `tests/test_voice_locales_config.py`, `tests/test_voice_config_location.py`.

## What is not done

- **The lab voice gate has not been run on real inputs.** It needs the voice-subset and demo-script scorecards from the benchmark runner (a core stack), a text scorecard of the same cases, a key-slot document from a live synthetic-audio run on Intron (paid calls, not made), and a latency report with the real core in the response stage. Until they exist its outcome is BLOCKED, with each missing input named (see `status/VOI-20.md`).

- No endpoint: nothing in `main.py` mounts a voice route; the UI's push-to-talk has no live voice sink (see `ui/overlay`).
- tasks.csv says VOI-04, VOI-05, VOI-06, VOI-10, VOI-14, VOI-16 and VOI-17 are In progress (blocked for all but VOI-05), and VOI-07 to VOI-09, VOI-11 to VOI-13 and VOI-15 are Backlog: the recorded voice subset, field sessions in the real conditions and the field gate analysis on real data have not happened. VOI-02 and VOI-03 are Done.
- The Intron adapters are used only by `baseline_run.py`; they are not part of a served request path.
- TTS options for the five locales and the voice names (VOI-04, OQ-07) are open.

## Frozen after the lab gate (F-4, VOI-20)

Voice is one input channel into the same governed core: not a product, not sold, no marketing claim. **Closed, and guarded by `tests/test_voice_freeze.py`:** the set of speech provider modules and of voice modules (a new one is a visible edit of that test); the registry of three refusing scaffolds, none qualified; no failover identifier anywhere in `voice/` or `providers/speech/`; no audio file in the repository tree and an audio block in `.gitignore`. **Cut and not built:** field sessions and devices, the 100-session and Pidgin requirements, the five-locale lab (the lab is English), 3G/network conditions in the lab, provider failover (no second provider is integrated; OD-P-88), and the baseline-runner provider refactor (DEBT-104, unscheduled). **Not touched:** `baseline_run.py`'s coupling to the Intron adapters, the field gate, every threshold.

## Blockers and constraints

- Imports only `platform` and `providers/speech` (ruling A9, `tools/lint/pyrules.py`).
- A partial transcript never sets a slot; raw audio is never kept without consent and never in the repository, a fixture, a log or a PR (AGENT-13, REQ-VOI-004).
- No threshold, timeout, latency target or stop limit is set in code (AGENT-16): all are arguments or settings.
- A latency claim passes only if the upper 95% bound of the P95 is at or below the target (A126b). Real-conditions gate VOI-14 needs the field sessions (plan §3.1 gates).

## What it needs

A live Intron key and the Founder-approved host list (baseline run), the recorded voice subset and field sessions, native-speaker review for the simulation report, and the voice endpoint decision.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Speech providers | the adapters the voice package drives | [services/model/noema_model/providers/speech/README.md](../providers/speech/README.md) |
| Input gateway | receives the final utterance | [services/model/noema_model/understanding/gateway/README.md](../understanding/gateway/README.md) |
| Baseline settings | settings read by `baseline_run.py` | [services/model/bench/README.md](../../bench/README.md) |
| Simulation | child package | [services/model/noema_model/voice/simulation/README.md](simulation/README.md) |
| Voice drafts | recording plan, field protocol and Intron notes (drafts) | [docs/voice/recording-plan-DRAFT.md](../../../../docs/voice/recording-plan-DRAFT.md) |
| UI push-to-talk | sends PCM to a voice sink once one exists | [ui/overlay/VOICE-CAPTURE.md](../../../../ui/overlay/VOICE-CAPTURE.md) |
| Import rules | the lint rules that bind this package | [tools/lint/pyrules.py](../../../../tools/lint/pyrules.py) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../../../.github/workflows/model.yml) |

## How to run its tests

From `services/model/`: `python -m pytest tests/test_voice_pipeline.py tests/test_voice_confidence.py tests/test_voice_field.py` (or any `tests/test_voice_*.py`); full suite `python -m pytest`.

## Sources and gaps

Read: the old README (it said barge-in, failover and TTS came later; they are now in the code and their tests exist, so it was rewritten), all module docstrings, tasks.csv, test file names. Not recorded: a live Intron run result.
