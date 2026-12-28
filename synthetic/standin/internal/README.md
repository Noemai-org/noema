# synthetic/standin/internal

Date: 2026-12-06 · Status: container folder

## What this is for

Holds the packages the stand-in is built from.

## Tasks and requirements

- ENV-05 – Remaining adapters – In progress, blocked true (tasks.csv)

## What is done

- Children are indexed in the table below.

## What is not done

- Nothing recorded.

## Blockers and constraints

- SYNTHETIC; Go `internal/` visibility where the folder is called `internal`.

## What it needs

- Nothing.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| creds/ | credential files | [synthetic/standin/internal/creds](creds) |
| listen/ | bench-only listener | [synthetic/standin/internal/listen](listen) |
| standin/ | store, handlers, clock | [synthetic/standin/internal/standin](standin) |

## How to run its tests

No test command found for this folder; run the module's tests from its root (see the module README).

## Sources and gaps

- Read: folder listing only.
