# services/model/noema_model/providers/llm

Date: 2026-12-06 · Status: built adapters for text and decision models; fixtures only, no live call

## What this is for

These adapters turn one neutral model request into one vendor HTTP call and back. They never judge the content (the harness does), never retry and never fail over (the harness does). They drop vendor reasoning output so it cannot reach a record or a log. Only `harness/` imports this folder.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UND-03 – Provider adapters for GPT, Gemini and Claude – tasks.csv says In progress, blocked: true
- UND-15 – Recorded-replay Understanding provider under providers/ – tasks.csv says Backlog, blocked: true
- UND-12 – Async-safety check of the provider transport – tasks.csv says Done, blocked: false
- UND-08 – Provider outage path (PUS-04) – tasks.csv says Backlog, blocked: true

- PERD REQs: REQ-INT-002, REQ-BEN-005, REQ-TST-004, REQ-TST-010.
- SoT IDs cited by the code: INV-29, INV-21, BD-16, AGENT-12, AGENT-16; rulings A619, A635, A679, A812 are cited in the code.

## What is done

- `base.py`: neutral request, response and error types and the `Transport` seam.
- `transport.py`: `UrllibTransport` (standard library, https only, no redirects, size cap, hard deadline, bounded worker pool). No vendor SDK is used.
- Adapters, one HTTP call each: `openai_chat.py`, `openai_responses.py`, `anthropic_messages.py`, `gemini_generate.py`, and the decision-model adapter `openai_decisions.py`. `registry.py` maps a configured `kind` to its adapter.
- `replay.py` (`ReplayTransport`) and `profile.py` (live versus replay choice): see the retained sections below.
- Tests: `tests/test_providers_contract.py`, `test_transport.py`, `test_transport_async_safety.py`, `test_transport_header_leak.py`, `test_openai_decisions.py`, `test_openai_responses.py`, `test_replay_transport.py`, `test_provider_profile.py`, `test_provider_mode_configs.py`, `test_http_evil_provider.py`.

### Detail kept from the earlier providers README

#### OpenAI Responses (`llm/openai_responses.py`)

Kind `openai_responses`: `POST /v1/responses` with `instructions`, `input`, a strict `json_schema` text format, `max_output_tokens`, `store: false` and `reasoning.effort` from the provider configuration (the adapter holds no effort of its own). The reply is one `message` item with one `output_text` or one `refusal`; reasoning items are dropped unread; reasoning tokens are part of `usage.output_tokens`. `incomplete` with `max_output_tokens` is a truncation and with `content_filter` a refusal; any other status, or no message, or more than one, is malformed. Written from the endpoint reference read on 2026-10-27; the fixtures are synthetic: not run against a live endpoint (no access).


#### Recorded replay (`llm/replay.py`, A619)

`ReplayTransport` stands where `UrllibTransport` stands and answers a request from a committed, SYNTHETIC recording instead of the network, so the real adapter (`openai_decisions` for a choice and a yes/no gate, or the text adapters) and the real harness run unchanged above it. The key is the SHA-256 of the exact request bytes, as the recorder stored it in the manifest (A261); one byte of difference is a miss. A request with no recording raises `ReplayMiss` (a `ProviderError` of kind REJECTED, code `UNKNOWN_REQUEST`); a recorded failure is evidence and is refused as `EVIDENCE_ONLY` (A320); nothing falls through to a live call and nothing is answered by default. The directory is given at construction and read once: a manifest and one `rec-NNNN.json` per row, regular files only, at most 1 MiB each, strict JSON, labelled SYNTHETIC (AGENT-25), no extra entry. The module imports no network, process, clock or random module and reads no credential header. Not built here: the profile switch and the refusal to start in the demo profile (UND-15's other piece), and the G1 fixtures (reduced from the next passing live run). Tests: `tests/test_replay_transport.py`.

#### Provider profile (`llm/profile.py`, UND-15, A635, A679)

`NOEMA_MODEL_PROVIDER_PROFILE` (A679) is exactly `live` or `replay`. Absent refuses the start, and so does any other value (empty, padded, upper-case, unlisted); nothing defaults to either. `NOEMA_PROFILE` stays the environment profile, a closed set (`dev`, `ci`, `bench`, `demo`, `test`; if set, any other value refuses the start) and is how the demo profile is identified.

- `live` builds the live transport (`UrllibTransport`, which still needs `NOEMA_MODEL_LLM_POOL_SIZE`). It refuses `NOEMA_MODEL_REPLAY_FIXTURES_DIR` if that is also set: a contradictory configuration (`LIVE_REFUSES_REPLAY_FIXTURES`).
- `replay` serves the recorded, SYNTHETIC set named by `NOEMA_MODEL_REPLAY_FIXTURES_DIR` (A679 does not rename it) and builds no live transport and no pool. It is allowed only when `NOEMA_PROFILE` is `bench` or `test`: the demo profile refuses it (`DEMO_REFUSES_REPLAY`, A679), `dev` and `ci` refuse it (`REPLAY_ONLY_IN_BENCH_AND_TEST`; A679 is silent on them, so the earlier bench-and-test-only rule stands), and no environment profile refuses it (`PROFILE_REQUIRED_FOR_REPLAY`). A missing fixtures setting (`REPLAY_FIXTURES_REQUIRED`) or fixtures that cannot be read (`REPLAY_FIXTURES_REFUSED`) refuse the start and never fall back to a live transport.

A refusal is a `ConfigError` carrying a closed code and no value: the harness assembly then leaves no harness, `/readyz` answers 503 with the code, and a requested compile service does not start. The check runs where the transport is chosen, that is when `NOEMA_MODEL_HARNESS_CONFIG` names a configuration; a service with no harness configuration is not ready as before. The label `Understanding: recorded replay of live output` is `REPLAY_EVIDENCE_LABEL`; a replay emits one `TRANSPORT_PROFILE_SELECTED` event (profile and `replay`, closed words). Any deployment that mounts a harness configuration must set `NOEMA_MODEL_PROVIDER_PROFILE` (the compose files do not set it yet; see the PR). Tests: `tests/test_provider_profile.py`.

## What is not done

- No live provider run exists for any adapter (fixtures are synthetic or from vendor documentation: `tests/fixtures/providers/README.md`).
- UND-15's other piece: the earlier README said the G1 fixtures (reduced from the next passing live run) were not built; tasks.csv says UND-15 is Backlog, blocked, while the profile switch and the replay transport exist in code. The task row and the code disagree.
- Decision-model adapters other than OpenAI Decisions are not built.

## Blockers and constraints

- INV-29, BD-16 and the import boundary: only the harness imports this folder.
- AGENT-16: no timeout, effort or rate is chosen here; all come from configuration.
- The demo profile refuses `replay` (A679); `http://` provider endpoints are accepted only in the `bench` and `test` profiles (A812).
- The Decisions adapter: synthetic data only, no dated snapshot, data terms unreviewed (PERD R-18).

## What it needs

Pinned model snapshots, provider keys (file-mounted), and the data-terms review.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Harness | the only caller | [services/model/noema_model/harness/README.md](../../harness/README.md) |
| Providers (parent) | import rules | [services/model/noema_model/providers/README.md](../README.md) |
| Fixtures | synthetic provider fixtures | [services/model/tests/fixtures/providers/README.md](../../../tests/fixtures/providers/README.md) |
| benchmark/evil_provider | hostile provider used through an `http://` endpoint in bench and test | [benchmark/evil_provider](../../../../../benchmark/evil_provider) |
| benchmark/replay | recording side of the replay transport | [benchmark/replay](../../../../../benchmark/replay) |
| Import rules | the lint rules that bind this package | [tools/lint/pyrules.py](../../../../../tools/lint/pyrules.py) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../../../../.github/workflows/model.yml) |

## How to run its tests

From `services/model/`: `python -m pytest` and `python -m mypy` (the `model` job in `.github/workflows/model.yml` runs both with the hash-locked `requirements-dev.lock`; `make test` and `make lint` at the repository root run them in a `.venv`).

## Sources and gaps

Read: module docstrings, the old providers README, `git log`, tasks.csv. Not recorded: any live call result.
