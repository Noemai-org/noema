# services/model/tests

Date: 2026-12-06 · Status: built pytest suite for the model service (about 100 test files)

## What this is for

These are the model service's tests. They prove behaviour against requirement IDs named in each file, using synthetic data only. Property tests use Hypothesis. A few tests start the real service or a real local socket (mTLS listener, transport) rather than mocking the wire.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UND-05 – Intent Compiler on the pack – tasks.csv says In progress, blocked: true
- UND-16 – The live compile acceptance run (A198) – tasks.csv says In review, blocked: true
- UND-13 – Model-drift canary – tasks.csv says In progress, blocked: true
- UND-12 – Async-safety check of the provider transport – tasks.csv says Done, blocked: false
- VOI-01 – SpeechProvider interface (audio in – tasks.csv says In progress, blocked: true
- VOI-02 – Streaming pipeline – tasks.csv says Done, blocked: false
- VOI-04 – TTS options per provider for all five locales – tasks.csv says In progress, blocked: true
- VOI-10 – Barge-in and provider failover in the voice path – tasks.csv says In progress, blocked: true
- VOI-16 – Voice latency in isolation – tasks.csv says In progress, blocked: true
- SEC-03 – Masking and redaction on every surface – tasks.csv says In review, blocked: true
- CON-03 – Codegen to Go and Pydantic – tasks.csv says Done, blocked: false
- TST-04 – Audit of the test suite – tasks.csv says Done, blocked: false

- PERD REQs: REQ-TST-001, REQ-TST-003, REQ-TST-004, REQ-TST-006, REQ-TST-010 and those of the code under test.
- SoT IDs cited by the code: INV and AGENT IDs named in each test's docstring.

## What is done

- Families (by file prefix): `test_harness_*`, `test_compile_*` and `test_assemble*`, `test_pipeline*`, `test_ranking*`, `test_matcher*`, `test_lexicon*`, `test_intent_gate`, `test_input_gateway`, `test_voice_*`, `test_intron_*`, `test_speech_*`, `test_qualification_*`, `test_transport*`, `test_openai_*`, `test_provider_*`, `test_contracts_*`, `test_redactor_*` and `test_digit_run*`, `test_mtls_listener`, `test_health`.
- `support*.py`: shared builders and doubles (`support_voice.py`, `support_contract.py`, `support_pipeline.py`, `support_swap.py`).
- `fixtures/` is data only (no README of its own): synthetic provider responses (`fixtures/providers/`, which has its own README written earlier), canned proposer-swap outputs, golden qualification files, a lexicon golden, one recorded compile replay set (`fixtures/replay/`) and a strict-schema record. `test_proposer_swap.py` writes proposals to `synthetic/proposer_swap/` (no network).
- Setting `NOEMA_REQUIRE_MODEL_DEPS=1` makes a missing dependency a failure instead of a skip in the benchmark-side test the model job also runs.

## What is not done

Provider contract tests have not been run against a live endpoint (no access). The voice tests use scripted stand-in providers, a recorded exception to AGENT-12 (noema#412, Security Reviewer). tasks.csv: TST-04 (audit of the test suite) is Done and TST-03 (deep property run of all invariants) is Backlog.

## Blockers and constraints

Failing test first, seen failing in CI (AGENT-11); never weaken a test to go green. No mocked failure modes (AGENT-12). The interim red-to-green waiver of A770 is in AGENTS section 11.

## What it needs

Dependencies from `requirements-dev.lock`; `openssl` and `sh` for the mTLS listener test.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| services/model | code under test | [services/model/README.md](../README.md) |
| noema_model | the package | [services/model/noema_model/README.md](../noema_model/README.md) |
| Fixtures README | provider fixtures | [services/model/tests/fixtures/providers/README.md](fixtures/providers/README.md) |
| CI `model` | runs the suite | [.github/workflows/model.yml](../../../.github/workflows/model.yml) |
| Test audit | audit of the suite | [docs/audits/TST-04-test-suite-audit.md](../../../docs/audits/TST-04-test-suite-audit.md) |

## How to run its tests

From `services/model/`: `python -m pytest` and `python -m mypy` (the `model` job in `.github/workflows/model.yml` runs both with the hash-locked `requirements-dev.lock`; `make test` and `make lint` at the repository root run them in a `.venv`).

## Sources and gaps

Read: directory listing, docstrings of a sample of files, `.github/workflows/model.yml`. Not recorded: the current pass count (not run here).
