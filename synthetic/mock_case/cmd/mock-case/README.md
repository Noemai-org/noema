# synthetic/mock_case/cmd/mock-case

Date: 2026-12-06 · Status: built entry point (`main.go`, 178 lines)

## What this is for

The `main` package that starts mock-case. It reads settings, opens the case listener and the bench listener, and wires the handlers. It also has two small modes used by containers: a health check and a credential initialiser. The Dockerfile in the module builds this package.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- PERD REQs: REQ-ENV-008, REQ-ENV-002

## What is done

- `mock-case` serves both APIs; `mock-case -healthcheck` exits 0 if the case listener answers `/healthz`; `mock-case init-credentials -file PATH ...` creates each missing credential file with a random value (never replaces one). From the command comment in `main.go`.

## What is not done

- No test file in this package; its behaviour is covered through `internal/api` tests.

## Blockers and constraints

- Secrets come from `*_FILE` paths only; credentials are never printed (AGENTS.md section 10).
- The bench listener refuses to start if its bench-only address is not found (`internal/listen`).

## What it needs

- Settings from `internal/config`; a database to talk to.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| internal/api | handlers it mounts | [synthetic/mock_case/internal/api](../../internal/api) |
| internal/config | settings | [synthetic/mock_case/internal/config](../../internal/config) |
| internal/listen | bench-only listener | [synthetic/mock_case/internal/listen](../../internal/listen) |
| Dockerfile | builds this package | [synthetic/mock_case/Dockerfile](../../Dockerfile) |
| Compose service | runs it | [deploy/compose/services/mock-case.yml](../../../../deploy/compose/services/mock-case.yml) |

## How to run its tests

No test command found for this package alone; see [synthetic/mock_case](../../README.md) (`make env-mock-case-test`).

## Sources and gaps

- Read: `main.go` header and imports. Not recorded: which exact flags `init-credentials` accepts beyond `-file`.
