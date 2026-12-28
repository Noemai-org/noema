# deploy/compose/core-tls

Date: 2026-12-06 · Status: built one-shot init script with tests (`init.py`, `test_init.py`)

## What this is for

A one-shot step that makes the core's private key file for its mTLS client certificate toward the model service. The core reads it with a reader that demands a regular file it owns at mode 0400; Compose can only bind the host file at mode 0600, so this step copies it into a volume with the right owner and mode. The reader is unchanged.

## Tasks and requirements

- ENV-04 – tasks.csv title is 'Normalised adapter payloads'; `status/ENV-04.md` also records this folder's bench wiring (Compose and credentials side) under that ID – In review, blocked true (tasks.csv)
- PERD REQs: REQ-SEC-009; SoT: INV-29; ruling A667

## What is done

- `init.py` and `test_init.py` (9 test functions). Run in CI by `.github/workflows/compose-scripts.yml`.

## What is not done

- Nothing recorded as missing. A live run on a real stack is not recorded here.

## Blockers and constraints

- Runs once as root in a container with no network, `cap_drop: [ALL]` plus the few capabilities the Compose file lists, never `DAC_OVERRIDE`; prints file names only, never a value (AGENT-13, INV-29).
- `deploy/` is a Tier 1 path (AGENTS.md section 11) and `/deploy/compose/` has a line in `.github/CODEOWNERS` (both founders), so a change needs SR, a founder approval and green CI.
- SYNTHETIC local material; real certificates are the OQ-09 decision.

## What it needs

- The Compose service that runs it (`bench-stack.yml` or `docker-compose.yml`), and the secret or host file it reads.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| deploy/compose | parent; defines the service that runs this step | [deploy/compose](..) |
| netcheck | pins who mounts what for this step | [deploy/compose/netcheck](../netcheck) |
| compose-scripts workflow | CI that runs its test | [.github/workflows/compose-scripts.yml](../../../.github/workflows/compose-scripts.yml) |
| tls_local.sh | makes the throwaway CA and certificates | [deploy/compose/tls_local.sh](../tls_local.sh) |

## How to run its tests

`python3 -I deploy/compose/core-tls/test_init.py` (the line used in `.github/workflows/compose-scripts.yml`).

## Sources and gaps

- Read: `init.py` docstring, the test file name, `compose-scripts.yml`, `status/ENV-04.md` mentions.
- No test was run.
