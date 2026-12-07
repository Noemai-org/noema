# deploy/spike/anchor-store/seaweedfs

Date: 2026-12-06 · Status: image definition and a config template (SEC-14 spike)

## What this is for

Holds the Dockerfile for the SeaweedFS candidate store and `s3.json.tmpl`, the template of its identities (an admin, a write-only writer and a read-only verifier) which `run.sh` fills with random per-run keys.

## Tasks and requirements

- SEC-14 – Evaluation of the write-once anchor store – Done (tasks.csv)

## What is done

- `Dockerfile`, `s3.json.tmpl` (placeholders `@ADMIN_AK@`, `@ADMIN_SK@` and the like; no key values).

## What is not done

- Nothing adopted.

## Blockers and constraints

- Image pinned by digest, trust-on-first-use; no signature verified (parent README).

## What it needs

- `run.sh` to fill the template.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| anchor-store | parent | [deploy/spike/anchor-store](..) |
| silo/ | the other candidate | [deploy/spike/anchor-store/silo](../silo) |

## How to run its tests

No test command found for this folder alone; `run.sh seaweedfs` in the parent.

## Sources and gaps

- Read: `s3.json.tmpl` head.
