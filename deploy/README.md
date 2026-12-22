# deploy

Date: 2026-12-06 · Status: container folder; the local and CI run topology, test-host scripts, spikes and the pinned reference target

## What this is for

This folder holds everything needed to run the POC stack on a machine: the Docker Compose topology and its scripts, a script that puts the webhook relay on a public host, two evaluation spikes, and the pin file for the reference target Apache Fineract. It is read by people running `make up` and `make bench-up`, and by many CI workflows. Nothing here runs in production; the POC is local, test and bench use only.

## Tasks and requirements

- PLT-04 – Docker Compose with the six networks of PERD §65.1 and the profiles dev, ci, bench and demo – Done (tasks.csv)
- PLT-05 – Secrets: file-mounted locally; the secrets manager decision for shared environments (OQ-09) – In progress, blocked true
- ENV-13 – Webhook relay – In review, blocked true (relay-host script)
- SEC-12 – W2 evaluation of PostgreSQL Ed25519 verification extensions – Done; SEC-14 – write-once anchor store evaluation – Done (spikes)
- ENV-22 – Vellum Bank on Fineract (A861) – Unassessed (pin only so far)
- VOI-05 – Voice subset recording plan (raw audio store) – In progress
- PERD REQs: REQ-OPS-001, REQ-SEC-005, REQ-API-008, REQ-AUD-006, REQ-AUD-007, REQ-VOI-004, REQ-ENV-010

## What is done

- `compose/` holds the topology and its init steps and tests (the main folder; its README is long).
- `relay-host/`, `spike/` (`pgsodium/`, `anchor-store/`) and `vellum/` each have their own README, linked below.
- Note: `spike/pgsodium` is no longer only a spike: Compose builds the Postgres image from it (see its README).

## What is not done

- No production deployment, no shared-environment secrets manager (PLT-05 In progress), no Kubernetes (excluded by PERD §36.1).
- The `vellum` Compose profile and Fineract image build are not here yet (ENV-22 is Unassessed).

## Blockers and constraints

- `deploy/` is a Tier 1 path (AGENTS.md section 11) and `/deploy/compose/` has a line in `.github/CODEOWNERS` (both founders), so a change needs SR, a founder approval and green CI.
- No secret value in any file; file names and variable names only (AGENTS.md section 10).
- Docker Compose only; Kubernetes is excluded (PERD §36.1).

## What it needs

- Docker and `make` on the machine running the stack; Founder-provided host and keys for the relay host and for Intron (never in the repository).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| compose/ | the stack | [deploy/compose](compose) |
| relay-host/ | public host script for the relay | [deploy/relay-host](relay-host) |
| spike/ | index of the two spikes | [deploy/spike](spike) |
| vellum/ | reference target pin | [deploy/vellum](vellum) |
| synthetic/ | services Compose runs | [synthetic](../synthetic) |
| Makefile | `up`, `down`, `bench-up`, `net-matrix`, `reset` call into it | [Makefile](../Makefile) |

## How to run its tests

From the repository root: `make net-matrix`, `make bench-smoke`, `make bench-tokens-test`; the CI scripts are listed per folder.

## Sources and gaps

- Read: every deploy README, all workflows that name `deploy/`, `.github/CODEOWNERS`, `Makefile`.
- Not recorded: who owns `deploy/spike` after the SEC-12 and SEC-14 evaluations.

## Which CI workflows read which folders

| Workflow | Reads these `deploy/` folders |
|---|---|
| [compose.yml](../.github/workflows/compose.yml) | `compose/netcheck/profiles.py --self-test`, `relay-host/test_setup.py`, and `make up` and `make net-matrix` over `compose/docker-compose.yml` |
| [compose-scripts.yml](../.github/workflows/compose-scripts.yml) | everything under `compose/` that has a test (postgres, secrets, tls, grant-keys, trust-dsn, core-keys, core-tls, operator-dsn, audio-store, journey tokens), and builds `spike/pgsodium` for the database tests |
| [bench-g1-stack.yml](../.github/workflows/bench-g1-stack.yml) | `compose/docker-compose.yml`, `bench-model.yml`, `bench-stack.yml`, `netcheck/profiles.py` |
| [bench-model-up.yml](../.github/workflows/bench-model-up.yml) | `compose/docker-compose.yml`, `bench-model.yml` |
| [mock-case.yml](../.github/workflows/mock-case.yml), [standin.yml](../.github/workflows/standin.yml), [webhook-relay.yml](../.github/workflows/webhook-relay.yml), [hostility-proxy.yml](../.github/workflows/hostility-proxy.yml) | their own `compose/services/*.yml` file (path filter) |
| [core.yml](../.github/workflows/core.yml), [record-verify-nightly.yml](../.github/workflows/record-verify-nightly.yml) | build the database image from `spike/pgsodium` |
| [pgsodium-spike.yml](../.github/workflows/pgsodium-spike.yml) | `spike/pgsodium` |
| [anchor-store-spike.yml](../.github/workflows/anchor-store-spike.yml), [anchor-aws.yml](../.github/workflows/anchor-aws.yml) | `spike/anchor-store` |
| [vellum-pin.yml](../.github/workflows/vellum-pin.yml) | `vellum/fineract` |
