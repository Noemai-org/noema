# services/model/noema_model/platform/redaction

Date: 2026-12-06 · Status: built mandatory redactor and the one digit-run definition

## What this is for

Before any log line or provider call, account-like numbers must be masked to the last four digits. This package is the model service's single definition of a run of digits (digits of any script joined by separators, matching the core's Record guard) and the redactor built on it. A string that is wholly an amount rendered from integer minor units is left alone.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- SEC-03 – Masking and redaction on every surface – tasks.csv says In review, blocked: true

- PERD REQs: REQ-SEC-003, REQ-OBS-002.
- SoT IDs cited by the code: AGENT-13; rulings A194, A231, A259, A270, A279, A308 (interim, named in the code).

## What is done

`digit_runs.py` (the definition), `money.py` (the amount exemption), `__init__.py` (`Redactor`: account numbers to the last four digits, secrets by key name). Tests: `test_redactor_separators.py`, `test_redactor_digit_runs.py`, `test_digit_runs.py`, `test_digit_run_vectors.py` against the shared vector file.

## What is not done

tasks.csv says SEC-03 (masking and redaction on every surface) is In review, blocked; the leak-scan and trace-attribute parts are other surfaces and not in this folder. The rulings cited are interim.

## Blockers and constraints

The longest unmasked run is the pack's value, not a number here (AGENT-16). The vector file `contracts/fixtures/digit_run_vectors.json` keeps this, the core guard and the UI scan together; a change must keep all three green.

## What it needs

Final rulings replacing the interim ones (A194, A231, A259, A270, A279, A308).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Vectors | shared digit-run vectors | [contracts/fixtures/digit_run_vectors.json](../../../../../contracts/fixtures/digit_run_vectors.json) |
| UI scanner | third implementation | [ui/src/privacy.ts](../../../../../ui/src/privacy.ts) |
| Masking limit | pack value read by `masking.py` | [services/model/noema_model/platform/masking.py](../masking.py) |
| Platform (parent) | shared plumbing overview | [services/model/noema_model/platform/README.md](../README.md) |

## How to run its tests

From `services/model/`: `python -m pytest tests/test_redactor_separators.py tests/test_redactor_digit_runs.py tests/test_digit_runs.py tests/test_digit_run_vectors.py`.

## Sources and gaps

Read: three module docstrings, the old platform README, tasks.csv SEC-03.
