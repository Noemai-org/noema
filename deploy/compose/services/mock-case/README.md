# deploy/compose/services/mock-case

Date: 2026-12-06 · Status: one script (`db-init.sh`)

## What this is for

Holds the first-start script of mock-case's own PostgreSQL. It creates two roles (`mock_case_admin`, which owns the database and runs migrations, and `mock_case_app`, which serves the API with no DDL) and the database `mock_case`. mock-case shares nothing with the core's Postgres.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- PERD REQs: REQ-ENV-008

## What is done

- `db-init.sh` runs once on an empty data volume and reads two password files from `MOCK_CASE_DB_CREDENTIALS_DIR`.

## What is not done

- No test file for this script.

## Blockers and constraints

- Passwords come from files, never printed; SYNTHETIC.
- `deploy/` is a Tier 1 path (AGENTS.md section 11) and `/deploy/compose/` has a line in `.github/CODEOWNERS` (both founders), so a change needs SR, a founder approval and green CI.

## What it needs

- The credentials volume written by `mock-case-credentials` in `../mock-case.yml`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| mock-case.yml | mounts the script | [deploy/compose/services/mock-case.yml](../mock-case.yml) |
| synthetic/mock_case | the service | [synthetic/mock_case](../../../../synthetic/mock_case) |

## How to run its tests

No test command found.

## Sources and gaps

- Read: `db-init.sh` head.
