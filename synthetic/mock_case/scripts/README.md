# synthetic/mock_case/scripts

Date: 2026-12-06 · Status: one shell script

## What this is for

Holds `test.sh`, the runner for the module's tests. It uses a database you point it at, or starts a throwaway PostgreSQL on a private socket and removes it afterwards.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- REQ-TST-004 (tests run against a real PostgreSQL)

## What is done

- `test.sh`: uses `MOCK_CASE_TEST_DATABASE_URL` if set; otherwise finds PostgreSQL server binaries, picks a free port and runs `go test`. Exits 2 if no server binaries are found.

## What is not done

- Nothing recorded as missing.

## Blockers and constraints

- Runs `initdb` as another user when started as root (`runuser`).

## What it needs

- PostgreSQL server binaries or a database URL.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| module README | test overview | [synthetic/mock_case](..) |
| Makefile | `env-mock-case-test` calls it | [Makefile](../../../Makefile) |
| mock-case workflow | CI points the URL at a service container instead | [.github/workflows/mock-case.yml](../../../.github/workflows/mock-case.yml) |

## How to run its tests

`synthetic/mock_case/scripts/test.sh -race ./...` (as in `make env-mock-case-test`).

## Sources and gaps

- Read: `test.sh`, `Makefile`. I did not run it.
