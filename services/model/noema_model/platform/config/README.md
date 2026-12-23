# services/model/noema_model/platform/config

Date: 2026-12-06 · Status: built strict readers; no defaults

## What this is for

Every configuration parser in the model service uses these readers. A missing field, a wrong type or an unknown key is a `ConfigError` and the service refuses to start, so no threshold or provider default hides in code.

## Tasks and requirements

No task ID found in tasks.csv, status/ or the code.

- PERD REQs: REQ-OPS-003.
- SoT IDs cited by the code: AGENT-16, AGENT-28.

## What is done

`__init__.py`: strict readers and `ConfigError`. Used by the harness configuration, the compile configuration, the speech matrix and the profile checks.

## What is not done

No dedicated test file found; covered through `tests/test_harness_config.py`, `tests/test_compile_wiring.py` and `tests/test_pipeline_config_loader.py`.

## Blockers and constraints

Must not embed a threshold, TTL or provider default (AGENT-16, AGENT-28).

## What it needs

Nothing.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Harness config | uses the readers | [services/model/noema_model/harness/README.md](../../harness/README.md) |
| Platform (parent) | shared plumbing overview | [services/model/noema_model/platform/README.md](../README.md) |

## How to run its tests

From `services/model/`: `python -m pytest tests/test_harness_config.py tests/test_compile_wiring.py tests/test_pipeline_config_loader.py`. The full suite is `python -m pytest`; CI runs it in `.github/workflows/model.yml`.

## Sources and gaps

Read: `__init__.py`, test file names. Not recorded: a task ID for this module.
