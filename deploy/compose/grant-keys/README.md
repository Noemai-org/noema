# deploy/compose/grant-keys

Date: 2026-12-06 · Status: built one-shot init script with tests (`init.py`, `test_init.py`)

## What this is for

A one-shot step that makes the two Decision Grant key files the core loads. Compose cannot give a file secret a mode or owner, and the grant-key loader refuses a key that is not mode 0400 and owned by its process user, so this step writes them once with the right owner and checks them by opening them as that user. Any problem exits non-zero and leaves no key file behind.

## Tasks and requirements

- SEC-09 – Key management drill: HMAC key rotation with two active keys; signing keys ... – In progress, blocked true (tasks.csv)
- PERD REQs: REQ-SEC-005; SoT: INV-29, INV-03 (grant keys)

## What is done

- `init.py` and `test_init.py` (5 test functions). Run in CI by `.github/workflows/compose-scripts.yml`.

## What is not done

- Nothing recorded as missing. A live run on a real stack is not recorded here.

## Blockers and constraints

- Runs once as root in a container with no network, `cap_drop: [ALL]` plus the few capabilities the Compose file lists, never `DAC_OVERRIDE`; prints file names only, never a value (AGENT-13, INV-29).
- `deploy/` is a Tier 1 path (AGENTS.md section 11) and `/deploy/compose/` has a line in `.github/CODEOWNERS` (both founders), so a change needs SR, a founder approval and green CI.
- Two key versions, 64 hexadecimal characters each, must differ; the highest version signs.

## What it needs

- The Compose service that runs it (`bench-stack.yml` or `docker-compose.yml`), and the secret or host file it reads.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| deploy/compose | parent; defines the service that runs this step | [deploy/compose](..) |
| netcheck | pins who mounts what for this step | [deploy/compose/netcheck](../netcheck) |
| compose-scripts workflow | CI that runs its test | [.github/workflows/compose-scripts.yml](../../../.github/workflows/compose-scripts.yml) |
| services/core grant keys | the loader that reads the files | [services/core](../../../services/core) |

## How to run its tests

`python3 -I deploy/compose/grant-keys/test_init.py` (the line used in `.github/workflows/compose-scripts.yml`).

## Sources and gaps

- Read: `init.py` docstring, the test file name, `compose-scripts.yml`, `status/ENV-04.md` mentions.
- No test was run.
