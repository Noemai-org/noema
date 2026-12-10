# deploy/spike/anchor-store/silo

Date: 2026-12-06 · Status: image definition (SEC-14 spike)

## What this is for

Holds the Dockerfile for the Silo candidate store (an AGPL-3.0-or-later community fork of MinIO, per the Dockerfile comment). Its bundled client is used by `run.sh` to create the restricted users and policies.

## Tasks and requirements

- SEC-14 – Evaluation of the write-once anchor store – Done (tasks.csv)

## What is done

- `Dockerfile` pinned by digest (trust-on-first-use from the registry on 2 Nov 2026).

## What is not done

- Nothing adopted.

## Blockers and constraints

- Licence note: AGPL-3.0-or-later (Dockerfile comment); a reason it is evaluation only.

## What it needs

- `run.sh`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| anchor-store | parent | [deploy/spike/anchor-store](..) |
| seaweedfs/ | the other candidate | [deploy/spike/anchor-store/seaweedfs](../seaweedfs) |

## How to run its tests

No test command found for this folder alone; `run.sh silo` in the parent.

## Sources and gaps

- Read: `Dockerfile` header.
