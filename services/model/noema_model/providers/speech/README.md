# services/model/noema_model/providers/speech

Date: 2026-12-22 · Status: neutral types, guard (wired at start-up, VOI-20) and Intron adapters built; three other vendors are refusing scaffolds; **frozen after the lab voice gate (F-4): no new provider**

## What this is for

These modules put speech vendors behind one provider-neutral interface: audio in, partial and final transcript events out, and text in, audio chunks out. An adapter does nothing else; deciding that a transcript is usable, degrading to text and clarifying are the voice package's job. Only `harness/` and `voice/` import this folder.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- VOI-01 – SpeechProvider interface (audio in – tasks.csv says In progress, blocked: true
- VOI-04 – TTS options per provider for all five locales – tasks.csv says In progress, blocked: true
- VOI-16 – Voice latency in isolation – tasks.csv says In progress, blocked: true
- VOI-18 – Modular voice pipeline guard – tasks.csv says Done, blocked: false

- PERD REQs: REQ-VOI-002, REQ-VOI-003, REQ-VOI-006.
- SoT IDs cited by the code: INV-07, INV-29, BD-16, AGENT-13, AGENT-16; rulings A179 to A181, A191, A228, A241, A249 (named in the code).

## What is done

- `base.py`, `tts.py`, `errors.py`: the neutral `SpeechProvider`, `SpeechSynthesizer` and event types. A partial transcript carries no confidences and cannot be turned into a final one.
- `guard.py` (VOI-18): the `bench` and `demo` profiles refuse any provider whose mode is speech-to-speech, and refuse an unknown profile.
- `startup.py` (DEBT-15, VOI-20): parses the speech configuration named by `NOEMA_MODEL_SPEECH_CONFIG` (`version`, `max_attempts`, and one entry per provider: `kind`, `endpoint`, `credential_file`, `timeout_ms`, `max_response_bytes`); it opens no credential and builds nothing. `voice/startup.py` runs the guard on what it parsed before anything is built; `create_app` calls that first. Tests: `tests/test_speech_startup.py`, `tests/test_main_speech_startup.py`.
- `matrix.py` and `deploy/speech/capability_matrix.json`: the capability matrix as data; all 36 locale and capability cells are `UNVERIFIED` and every provider has `qualified: false`.
- `intron_stt.py`, `intron_tts.py`, `intron_wire.py`, `intron_tts_wire.py`, `intron_connect.py`, `intron_key.py`: the Intron streaming speech-to-text and text-to-speech adapters, their pure wire functions, the WebSocket connector (`websockets` 17.3, approved by A249) and the key reader (a file only the owner can read, read at call time).
- `registry.py` and `scaffolds.py`: kinds for Aethex AI, Indigenius and N-ATLAS as scaffolds that refuse before contacting anything, because no vendor document or sample was read for them.
- Tests: `tests/test_speech_contract.py`, `test_speech_guard.py`, `test_intron_wire.py`, `test_intron_stt.py`, `test_intron_tts.py`, `test_intron_connect.py`, `test_intron_key_file.py`.

## What is not done

- The speech start-up configuration can name only the registered kinds, which are the three scaffolds. Intron is not a kind there (its speech-to-text and text-to-speech adapters have different shapes from `SpeechProvider`'s single seat and need a matrix row with a pinned model version first, A182), so the guard has nothing integrated to refuse today; it is tested with synthetic rows.

- The Intron adapters are not registered in `registry.py` and have no row in `capability_matrix.json`; the only caller found is `voice/baseline_run.py`. Wiring them into the service is not recorded as done.
- No live Intron session is recorded in the repository as run by these tests; the baseline run (`services/model/bench`) needs a key and a Founder-approved host.
- tasks.csv: VOI-01 In progress (blocked), VOI-04 In progress (blocked): TTS options for all five locales, OQ-07 and the first record naming a speech model version (Intron's responses carried none in the documents read) are open.

## Frozen (F-4, VOI-20)

The provider set is closed: Intron Sahara v2.5 is the one integrated provider (behind separate speech-to-text and text-to-speech interfaces); Aethex AI, Indigenius and N-ATLAS stay refusing scaffolds; no second provider is integrated, so there is no failover (a second provider is a Founder decision at pilot readiness, OD-P-88). `tests/test_voice_freeze.py` pins the module set, the registry kinds and the matrix (no row qualified), and fails on any `failover` identifier here or in `voice/`.

## Blockers and constraints

- INV-29: the key never comes from the environment, a log or an error; only from the file named by `INTRON_API_KEY_FILE`.
- AGENT-16: every timeout and the largest message are arguments; no preset in code.
- Import rule: only `harness/` and `voice/` import this folder (A9, `tools/lint/pyrules.py`). A speech-to-speech provider is refused in `bench` and `demo` (REQ-VOI-006).
- A speech model version must be pinned and qualified before use (REQ-INT-006, A182).

## What it needs

An Intron model and version identifier, a verified capability matrix, the voice names (OQ-07) and the Founder-approved host list for the baseline run.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Voice | the package that drives these adapters | [services/model/noema_model/voice/README.md](../../voice/README.md) |
| Baseline settings | settings and proposed manifests for the live run | [services/model/bench/README.md](../../../bench/README.md) |
| Providers (parent) | import rules | [services/model/noema_model/providers/README.md](../README.md) |
| Voice notes | vendor documentation notes and run plan (drafts) | [docs/voice/intron-docs-notes-DRAFT.md](../../../../../docs/voice/intron-docs-notes-DRAFT.md) |
| Import rules | the lint rules that bind this package | [tools/lint/pyrules.py](../../../../../tools/lint/pyrules.py) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../../../../.github/workflows/model.yml) |

## How to run its tests

From `services/model/`: `python -m pytest` and `python -m mypy` (the `model` job in `.github/workflows/model.yml` runs both with the hash-locked `requirements-dev.lock`; `make test` and `make lint` at the repository root run them in a `.venv`).

## Sources and gaps

Read: module docstrings, `capability_matrix.json`, `registry.py`, grep for adapter users, tasks.csv. Not recorded: any live run; which Intron model version is current.
