# benchmark/model_cost

Date: 2026-12-06 · Status: built; bench-only writer for model-call cost files

## What this is for
The benchmark needs to know what each model call cost. The model service already reports a record for each call; this folder writes those records to files that the benchmark reads, without the service itself knowing about the benchmark. Per ruling A55 (noema#293, 8 Nov 2026), the writer lives here and is handed to the service from outside: the service's runtime code reads no benchmark variable and holds no writer.

## Tasks and requirements
- REQ-NFR-007 (cost). Ruling A55. INV-22 (nothing written through a symbolic link).
- TST-04 (ruling A969, 6 Dec 2026, from git history; tasks.csv says Done). REQ-NFR-007 (cost). Ruling A55. INV-22 (nothing written through a symbolic link). The runner's `--cost-dir` flag in the Makefile uses this folder; BEN-03 is the runner row, Done per tasks.csv.

## What is done
- `cost_files.py`: `CostFileTelemetry` wraps a telemetry object and also writes each `MODEL_CALL_RECORDED` record to `<out>/cost/<correlation_id>-<NNN>.json`. Standard library only. An id outside `[A-Za-z0-9_-]` is refused, 999 calls per id, files created exclusively, and nothing is written through a symbolic link at `<out>` or `<out>/cost`.
- `model_app.py`: the entry point the bench compose override starts (`model_cost.model_app:app`). It needs `BENCH_OUT` and refuses to start without it. It imports the model service's package, so `benchmark/pyproject.toml` has a mypy override for the missing `noema_model` import.
- `test_cost_files.py`: the writer tests. Service-side tests are in `services/model/tests/test_main_telemetry.py`.

## What is not done
`model_app.py` itself is only exercised by the service-side tests (the benchmark environment does not install the service). No end-to-end cost report is recorded here.

## Blockers and constraints
The service ignores `BENCH_OUT` and holds no writer (A55). The compose override mounts only benchmark output and this directory, read-only, never held-out custody (INV-22). Standard library only (AGENT-14).

## What it needs
The model service installed (for `model_app.py`); the compose override that starts it.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| services/model | The service this wraps | [README](../../services/model/README.md) |
| benchmark/runner | Reads cost files (`--cost-dir`) | [README](../runner/README.md) |
| deploy/compose | Bench model override | [bench-model.yml](../../deploy/compose/bench-model.yml) |
| CI | Bench model workflow | [bench-model-up.yml](../../.github/workflows/bench-model-up.yml) |

## How to run its tests
`python -m unittest benchmark.model_cost.test_cost_files` (old README); `make bench-test` also runs it.

## Sources and gaps
Read: the old README, folder listing, Makefile references. Not recorded: a task ID; whether `bench-model-up.yml` starts `model_app` (not read).
