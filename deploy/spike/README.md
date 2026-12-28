# deploy/spike

Date: 2026-12-06 · Status: container folder; two evaluation spikes (SEC-12 and SEC-14)

## What this is for

Holds two test-infrastructure spikes that evaluated database-side signature verification and a write-once anchor store. One of them (`pgsodium`) has since become the build context of the Postgres image Compose uses; the other is evaluation only.

## Tasks and requirements

- SEC-12 – W2 evaluation of PostgreSQL Ed25519 verification extensions – Done (tasks.csv)
- SEC-14 – Evaluation of the write-once anchor store – Done (tasks.csv)
- REC-07 – Record-head anchoring implemented in the POC – Backlog, blocked true (consumes SEC-14's findings)
- PERD REQs: REQ-AUD-006, REQ-AUD-007

## What is done

- Two children: `pgsodium/` (SEC-12) and `anchor-store/` (SEC-14), each with its own README.

## What is not done

- Nothing from `anchor-store/` is adopted or used by `services/` (its README).

## Blockers and constraints

- `deploy/spike/pgsodium` is also an input to the database image and the core CI; treat it as live code, not a throwaway.

## What it needs

- Nothing.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| pgsodium/ | SEC-12 | [deploy/spike/pgsodium](pgsodium) |
| anchor-store/ | SEC-14 | [deploy/spike/anchor-store](anchor-store) |
| deploy/ index | parent | [deploy](..) |

## How to run its tests

See each child README.

## Sources and gaps

- Read: the two child READMEs and workflow names.
