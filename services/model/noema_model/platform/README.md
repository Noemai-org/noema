# services/model/noema_model/platform

Date: 2026-12-06 · Status: built shared plumbing (blocking pool, clock, config, masking, redaction, telemetry, mTLS)

## What this is for

This folder holds the small pieces every other package in the model service relies on: the clock, strict configuration readers, the mandatory redactor that masks account data before a log line or a provider call, telemetry, the mutual-TLS client and a bounded pool for blocking calls. The folder is called `platform` inside the `noema_model` package so it does not shadow the standard library module of that name.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UND-12 – Async-safety check of the provider transport – tasks.csv says Done, blocked: false
- REC-02 – Correlation chain in headers, traceparent, logs and spans – tasks.csv says Ready, blocked: false
- SEC-03 – Masking and redaction on every surface – tasks.csv says In review, blocked: true
- PLT-05 – Secrets – tasks.csv says In progress, blocked: true

- PERD REQs: REQ-OBS-001, REQ-OBS-002, REQ-SEC-002, REQ-SEC-003, REQ-OPS-003, REQ-TST-010, REQ-AUD-004.
- SoT IDs cited by the code: INV-16, INV-21, INV-29, AGENT-13, AGENT-16, AGENT-21; rulings A154, A194, A231, A259, A270, A279, A308 (named in code).

## What is done

- Sub-folders, one README each: [blocking](blocking/README.md), [clock](clock/README.md), [config](config/README.md), [mtls](mtls/README.md), [redaction](redaction/README.md), [telemetry](telemetry/README.md).
- `masking.py`: reads the longest digit run allowed unmasked (4) from the pack's `masking-limits.v1` document (`NOEMA_MODEL_MASKING_LIMITS_FILE`); holds no number of its own.
- Tests for the redactor include a shared vector file, `contracts/fixtures/digit_run_vectors.json`, also used by the Record guard and the UI scan (`tests/test_digit_run_vectors.py`).

## What is not done

The Prometheus exporter and log shipping remain for REC-02 and PLT-05 per the earlier README (tasks.csv: REC-02 Ready, PLT-05 In progress blocked, SEC-03 In review blocked). The masking limit's separator set and digit alphabet are not yet in `masking-limits.v1` (earlier README).

## Blockers and constraints

No secret, full account number, raw audio or unredacted transcript may be logged (AGENT-13). Time is read only through the clock (INV-21). No threshold or provider default is set here (AGENT-16). Platform must not import any feature package.

## What it needs

The pack's `masking-limits.v1` file mounted at run time (`deploy/compose/` sets neither this variable nor `NOEMA_MODEL_HARNESS_CONFIG`, by grep on 2026-12-06).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Harness | uses masking, clock, telemetry | [services/model/noema_model/harness/README.md](../harness/README.md) |
| Contracts | digit-run vectors and masking-limits schema | [contracts/README.md](../../../../contracts/README.md) |
| Core redactor | the Go side of the same rule | [services/core](../../../core) |
| UI scan | third user of the digit-run vectors | [ui/src/privacy.ts](../../../../ui/src/privacy.ts) |
| Import rules | the lint rules that bind this package | [tools/lint/pyrules.py](../../../../tools/lint/pyrules.py) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../../../.github/workflows/model.yml) |

## How to run its tests

From `services/model/`: `python -m pytest tests/test_harness_fields.py tests/test_redactor_separators.py tests/test_redactor_digit_runs.py tests/test_digit_runs.py tests/test_digit_run_vectors.py tests/test_masking_limits.py`.

## Sources and gaps

Read: the old README, module docstrings, `git log`. tasks.csv statuses quoted above; the code cites SEC-03 and REC-02 for pieces that tasks.csv lists as not yet Done.
