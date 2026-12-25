# deploy/compose/core-keys

Date: 2026-12-06 · Status: built one-shot init script with tests (`init.py`, `test_init.py`)

## What this is for

A one-shot step that writes the core's key files: the orchestrator signing key, the gateway signing key, the input hash key, and the Execution and Outcome signers, each in its own directory. Each is 64 lower-case hex characters, mode 0400, owned by the core's user. Every value is checked before anything is written; all must differ; a directory with anything else is refused.

## Tasks and requirements

- ENV-04 – tasks.csv title is 'Normalised adapter payloads'; `status/ENV-04.md` also records this folder's bench wiring (Compose and credentials side) under that ID – In review, blocked true (tasks.csv)
- PERD REQs: REQ-SEC-005; SoT: INV-29, AGENT-16, AGENT-13; rulings A506, A469, A554, A564

## What is done

- `init.py` and `test_init.py` (10 test functions, 4 of them for `CORE_KEYS_OWN_DIRS`, A2010). Run in CI by `.github/workflows/compose-scripts.yml`.

## What is not done

- Nothing recorded as missing. A live run on a real stack is not recorded here.

## Blockers and constraints

- Runs once as root in a container with no network, `cap_drop: [ALL]` plus the few capabilities the Compose file lists, never `DAC_OVERRIDE`; prints file names only, never a value (AGENT-13, INV-29).
- `deploy/` is a Tier 1 path (AGENTS.md section 11) and `/deploy/compose/` has a line in `.github/CODEOWNERS` (both founders), so a change needs SR, a founder approval and green CI.
- Seeds come from file secrets made by `secrets_local.sh`.

## What it needs

- The Compose service that runs it (`bench-stack.yml` or `docker-compose.yml`), and the secret or host file it reads.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| deploy/compose | parent; defines the service that runs this step | [deploy/compose](..) |
| netcheck | pins who mounts what for this step | [deploy/compose/netcheck](../netcheck) |
| compose-scripts workflow | CI that runs its test | [.github/workflows/compose-scripts.yml](../../../.github/workflows/compose-scripts.yml) |
| bench-stack.yml | defines `core-keys-init` | [deploy/compose/bench-stack.yml](../bench-stack.yml) |

## How to run its tests

`python3 -I deploy/compose/core-keys/test_init.py` (the line used in `.github/workflows/compose-scripts.yml`).

## Sources and gaps

- Read: `init.py` docstring, the test file name, `compose-scripts.yml`, `status/ENV-04.md` mentions.
- No test was run.
