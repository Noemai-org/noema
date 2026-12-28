# deploy/compose/bench-runner

Date: 2026-12-06 · Status: built image definition (`Dockerfile`, 8 lines)

## What this is for

The image the benchmark runner runs in: a pinned Python base with only the hash-locked dependencies of `benchmark/requirements.lock`. The benchmark code, pack and contracts are mounted read-only by `services/bench-runner.yml`; the held-out set is never mounted. It runs as user 65532.

## Tasks and requirements

- ENV-09 – Hostility proxy (the Dockerfile header names ENV-09 for the runner image) – Done (tasks.csv)
- BEN-03 – Runner skeleton – Done
- PERD REQs: REQ-ENV-002; SoT: INV-22

## What is done

- `Dockerfile` and `Dockerfile.dockerignore`.

## What is not done

- Nothing recorded as missing.

## Blockers and constraints

- INV-22: nothing here or in the service file mounts `benchmark-heldout`.
- Pinned base image by digest; dependencies by hash (`--require-hashes`).
- `deploy/` is a Tier 1 path (AGENTS.md section 11) and `/deploy/compose/` has a line in `.github/CODEOWNERS` (both founders), so a change needs SR, a founder approval and green CI.

## What it needs

- `benchmark/requirements.lock`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| services/bench-runner.yml | uses this image | [deploy/compose/services/bench-runner.yml](../services/bench-runner.yml) |
| benchmark/ | code it runs | [benchmark](../../../benchmark) |
| deploy/compose | parent | [deploy/compose](..) |

## How to run its tests

No test command found; `netcheck/profiles.py` checks the service's mounts and networks.

## Sources and gaps

- Read: the `Dockerfile`.
