# services/core/cmd

Date: 2026-12-06 · Status: container folder of 9 Go commands (one long-running service, one listener, several one-shot tools)

## What this is for

Each sub-folder is a `main` package: a program that is built from the core module. `core` is the service itself. `migrate`, `tenantinit` and `policypublish` are one-shot set-up commands that run before the stack serves. `ops` is the operator listener for the tenant kill switch. `record-verify` and `grantdrill` are checking jobs. `policypublisher` and `synthetic-idp` exist only for the benchmark and development.

## Tasks and requirements

- PLT-01 – skeleton (created `cmd/core`) – Done (tasks.csv)
- EDG-01 – Core edge – In progress, blocked=true; EDG-02 – events route – In progress, blocked; STM-01 – Investigation projection and main composition – Done
- TRU-02 – Gate order and policy publication – Done; EXE-08 – database receipt verification and migrate one-shot – In progress, blocked; EXE-06 – tenant kill switch – Backlog; REC-06 – Chain verifier job – Ready; SEC-09 – key management drill – In progress, blocked; BEN-03 – runner skeleton – Done; ENV-04 – normalised adapter payloads – In review, blocked.
- Details per command below. SoT: INV-12, INV-22 (bench commands never touch the oracle).

## What is done

| Command | What it does | README |
|---|---|---|
| core | the service: composition root, HTTP routes, worker | [core](core/) |
| migrate | applies SQL migrations once | [migrate](migrate/) |
| tenantinit | registers signing public keys | [tenantinit](tenantinit/) |
| policypublish | publishes one tenant's policy version | [policypublish](policypublish/) |
| policypublisher | bench-only HTTP wrapper around policypublish | [policypublisher](policypublisher/) |
| memoryrecorder | bench-only HTTP writer of one operational-memory observation | [memoryrecorder](memoryrecorder/) |
| ops | operator listener for the kill switch and freeze resolution | [ops](ops/) (listener package: [opslistener](ops/opslistener/)) |
| record-verify | chain verifier job | [record-verify](record-verify/) |
| grantdrill | key rotation drill for grant keys | [grantdrill](grantdrill/) |
| synthetic-idp | synthetic identity provider tool | [synthetic-idp](synthetic-idp/) |
| synthetic-operator-idp | synthetic identity provider of the benchmark's operator; opens handoffs and signs the bench's initial modes | [synthetic-operator-idp](synthetic-operator-idp/) |

`services/core/Dockerfile` builds `core`, `grantdrill`, `policypublish`, `policypublisher`, `tenantinit` and `migrate`; the final image holds `policypublisher` only in the `bench-tools` stage. It does not build `ops`, `record-verify`, `synthetic-idp` or `synthetic-operator-idp`.

## What is not done

`ops` is not yet in the image (the compose overlay `bench-ops.yml` waits for it). `record-verify` has no persistent database to verify. See each README.

## Blockers and constraints

- Protected in `.github/CODEOWNERS` (both founders): `cmd/record-verify`, `cmd/policypublish`, `cmd/policypublisher`, `cmd/tenantinit`, `cmd/ops`. Not listed there: `cmd/core`, `cmd/migrate`, `cmd/grantdrill`, `cmd/synthetic-idp`, `cmd/synthetic-operator-idp`.
- Secrets are read from 0400 files, never flags or environment values, and never printed (AGENT-13). No setting has a default (AGENT-16).
- No industry or country term in core code (INV-14).

## What it needs

Compose wiring by IL (`deploy/compose`); founders' decisions listed in each README.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Core packages | composed by `cmd/core` | [services/core](../) |
| Platform helpers | shared libraries | [platform](../platform/) |
| Compose stack | runs these binaries | [deploy/compose](../../../deploy/compose/) |
| CI | `core`, `record-verify-nightly`, `compose` workflows | [core.yml](../../../.github/workflows/core.yml), [record-verify-nightly.yml](../../../.github/workflows/record-verify-nightly.yml), [compose.yml](../../../.github/workflows/compose.yml) |

## How to run its tests

`cd services/core && go test ./cmd/...` (the `core` workflow runs sharded `go test -race`).

## Sources and gaps

Read: each command's source headers, the Dockerfile, `.github/CODEOWNERS`, tasks.csv. Run: nothing.
