# deploy/compose/services

Date: 2026-12-06 · Status: built; Compose files included by the main file, one per component

## What this is for

Each file here defines the Compose services of one test-environment component, so the owner of that component can change it without touching the main file. `docker-compose.yml` includes all of them. They add themselves to the profiles named in each file.

## Tasks and requirements

- PLT-04 – Docker Compose with the six networks of PERD §65.1 and the profiles dev, ci, bench and demo – Done (tasks.csv)
- ENV-08 – mock-case – Done; ENV-09 – Hostility proxy – Done; ENV-13 – Webhook relay – In review, blocked true; ENV-05 – stand-in – In progress, blocked true; BEN-03 – Runner skeleton – Done (tasks.csv)
- PERD REQs: REQ-OPS-001, REQ-ENV-002, REQ-ENV-005, REQ-API-008

## What is done

- `mock-case.yml` (profiles ci, bench, demo, netcheck), `standin.yml` (ci, bench, netcheck), `hostility-proxy.yml` (ci, bench, netcheck), `webhook-relay.yml` (relay, ci, bench, netcheck), `evil-provider.yml` (bench), `bench-runner.yml` (bench); the `mock-case/` sub-folder holds the database role bootstrap.

## What is not done

- No file for a reference partner listener or for the tool facade.

## Blockers and constraints

- Every service here must be added to `netcheck/profiles.py` or its check fails; no privileged container, host network or Docker socket mount.
- The evil provider and hostility proxy exist only in bench and test profiles (PERD §65.1).
- `deploy/` is a Tier 1 path (AGENTS.md section 11) and `/deploy/compose/` has a line in `.github/CODEOWNERS` (both founders), so a change needs SR, a founder approval and green CI.

## What it needs

- Images built from `../../synthetic`, `../../benchmark/*` folders.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| deploy/compose | parent | [deploy/compose](..) |
| mock-case/ | database bootstrap | [deploy/compose/services/mock-case](mock-case) |
| synthetic/mock_case | built by `mock-case.yml` | [synthetic/mock_case](../../../synthetic/mock_case) |
| synthetic/standin | built by `standin.yml` | [synthetic/standin](../../../synthetic/standin) |
| synthetic/webhook_relay | built by `webhook-relay.yml` | [synthetic/webhook_relay](../../../synthetic/webhook_relay) |
| benchmark/hostility_proxy | built by `hostility-proxy.yml` | [benchmark/hostility_proxy](../../../benchmark/hostility_proxy) |
| benchmark/evil_provider | built by `evil-provider.yml` | [benchmark/evil_provider](../../../benchmark/evil_provider) |
| netcheck | checks them | [deploy/compose/netcheck](../netcheck) |

## How to run its tests

No test command found in this folder; `make net-matrix` and the compose workflow check the resolved files.

## Sources and gaps

- Read: profile lines and header comments of each file, `docker-compose.yml` include list.
- No test was run.
