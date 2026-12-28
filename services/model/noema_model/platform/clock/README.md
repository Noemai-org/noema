# services/model/noema_model/platform/clock

Date: 2026-12-06 · Status: built; the one place the service reads time

## What this is for

Anything that needs the wall clock or a duration takes a `Clock`, so a test can drive time and a replay gives the same result (INV-21). The lint rule `py-clock` exempts only this module.

## Tasks and requirements

No task ID found in tasks.csv, status/ or the code.

- PERD REQs: REQ-NFR-001, REQ-OBS-002.
- SoT IDs cited by the code: INV-21.

## What is done

`__init__.py`: the `Clock` interface and `SystemClock`. Used by the harness, the breaker and `main.py`.

## What is not done

No dedicated test file was found for this module; it is exercised through the harness and voice tests.

## Blockers and constraints

Must never be bypassed: no other module reads the wall clock (enforced by `tools/lint/pyrules.py`). Every clock in a benchmark is labelled SYNTHETIC (AGENTS section 10).

## What it needs

Nothing.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Harness breaker | driven by this clock | [services/model/noema_model/harness/breaker.py](../../harness/breaker.py) |
| Platform (parent) | shared plumbing overview | [services/model/noema_model/platform/README.md](../README.md) |
| Import rules | the lint rules that bind this package | [tools/lint/pyrules.py](../../../../../tools/lint/pyrules.py) |

## How to run its tests

No dedicated test command found; the harness tests (`python -m pytest tests/test_harness_call.py`) use an injected clock.

## Sources and gaps

Read: `__init__.py`. Not recorded: a test aimed only at this module.
