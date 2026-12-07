# synthetic/mock_case/internal

Date: 2026-12-06 · Status: container folder; Go packages private to mock-case

## What this is for

Holds the packages mock-case is built from. Go's `internal/` rule means nothing outside the module can import them.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)

## What is done

- Thirteen packages; the index below links each.

## What is not done

- Nothing recorded.

## Blockers and constraints

- Go `internal/` visibility; SYNTHETIC.

## What it needs

- Nothing.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| api | HTTP handlers, OpenAPI files | [synthetic/mock_case/internal/api](api) |
| auth | the two credentials | [synthetic/mock_case/internal/auth](auth) |
| clock | SYNTHETIC clock | [synthetic/mock_case/internal/clock](clock) |
| config | settings | [synthetic/mock_case/internal/config](config) |
| faultplan | FaultPlan engine | [synthetic/mock_case/internal/faultplan](faultplan) |
| ids | seeded identifiers | [synthetic/mock_case/internal/ids](ids) |
| lincheck | linearizability checker | [synthetic/mock_case/internal/lincheck](lincheck) |
| listen | bench-only listener | [synthetic/mock_case/internal/listen](listen) |
| scope | tenant scope middleware | [synthetic/mock_case/internal/scope](scope) |
| store | PostgreSQL layer | [synthetic/mock_case/internal/store](store) |
| testpg | test database helper | [synthetic/mock_case/internal/testpg](testpg) |
| webhook | signed webhook delivery | [synthetic/mock_case/internal/webhook](webhook) |

## How to run its tests

Run from [synthetic/mock_case](../README.md): `make env-mock-case-test`.

## Sources and gaps

- Read: package listing and doc comments. `store/migrations` has its own README.
