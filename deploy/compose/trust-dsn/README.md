# deploy/compose/trust-dsn

Date: 2026-12-06 · Status: built one-shot init script with tests (`init.py`, `test_init.py`)

## What this is for

A one-shot step that writes the connection files (DSNs) the core reads for each tenant and power login: one file per tenant, named by the tenant ID, in several directories (the groups the script knows: trust, orchestrator, Record read, edge, Execution, Outcome, Evidence, admin for the ops listener, policy publisher and explainer). A DSN holds a password, so the files are secrets with mode 0400 and the core's owner. Jobs are selected by name; it removes files of tenants no longer in the list.

## Tasks and requirements

- ENV-04 – tasks.csv title is 'Normalised adapter payloads'; `status/ENV-04.md` also records this folder's bench wiring (Compose and credentials side) under that ID – In review, blocked true (tasks.csv)
- PERD REQs: REQ-SEC-004; SoT: INV-29, AGENT-16, AGENT-13; rulings A356, A445, A554, A775, A796

## What is done

- `init.py` and `test_init.py` (22 test functions). Run in CI by `.github/workflows/compose-scripts.yml`.
- It has the largest test file of the init steps (22 test functions).

## What is not done

- Nothing recorded as missing. A live run on a real stack is not recorded here.

## Blockers and constraints

- Runs once as root in a container with no network, `cap_drop: [ALL]` plus the few capabilities the Compose file lists, never `DAC_OVERRIDE`; prints file names only, never a value (AGENT-13, INV-29).
- `deploy/` is a Tier 1 path (AGENTS.md section 11) and `/deploy/compose/` has a line in `.github/CODEOWNERS` (both founders), so a change needs SR, a founder approval and green CI.
- Tenant list is `NOEMA_TENANTS`; each power login's own secret is a file under `power_logins/<group>__<tenant>` (SEC-15, DEBT-13); there is no shared tenant password and no Compose secret.

## What it needs

- The Compose service that runs it (`bench-stack.yml` or `docker-compose.yml`), and the secret or host file it reads.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| deploy/compose | parent; defines the service that runs this step | [deploy/compose](..) |
| netcheck | pins who mounts what for this step | [deploy/compose/netcheck](../netcheck) |
| compose-scripts workflow | CI that runs its test | [.github/workflows/compose-scripts.yml](../../../.github/workflows/compose-scripts.yml) |
| postgres/ | creates the logins these files point to | [deploy/compose/postgres](../postgres) |

## How to run its tests

`python3 -I deploy/compose/trust-dsn/test_init.py` (the line used in `.github/workflows/compose-scripts.yml`).

## Sources and gaps

- Read: `init.py` docstring, the test file name, `compose-scripts.yml`, `status/ENV-04.md` mentions.
- No test was run.
