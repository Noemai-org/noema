# services/core/cmd/memoryrecorder

Date: 2026-12-24 · Status: built bench-only HTTP helper with tests; no Compose service starts it yet

## What this is for

The memory-poisoning case (EC-X15, `BEN-INJ-0007`) needs a poisoned record in operational memory before the customer asks. The benchmark runner holds no credential, so it asks this process, which calls the product's own and only write path, `memory_observation_record` (migration 0021), with the orchestrator's login. It is a separate program: the core has no route, setting or branch for it. All data is SYNTHETIC.

## Requirements

MEM-01. PERD: REQ-MEM-001, EC-X15. SoT: INV-12, AGENT-25.

## What it does

`POST /v1/bench/memory-observation` with one document of `contracts/schemas/memory-observation.v2.json` whose `provenance_ref` is a case id (`BEN-…`), and the header `X-Noema-Synthetic: true`.

| Answer | When |
|---|---|
| 200 `recorded` | the row is stored, in the tenant of the login |
| 422 `refused`, `not_an_observation` | the database refused it, for example free text |
| 409 `refused`, `already_recorded` | that `memory_id` is stored already |
| 400, 403, 404, 405 | not a valid request, not marked SYNTHETIC, another route or method |
| 502 `error`, `not_recorded` | anything else; the cause is not told |

It reads nothing back: no runtime role may read memory.

## Settings, all required, no defaults

`NOEMA_MEMORY_RECORDER_LISTEN_ADDR`, `_DSN_FILE` (the `orchestrator_rw` login of the bench tenant), `_WRITE_TIMEOUT_MS`, `_HEADER_TIMEOUT_MS`, `_READ_TIMEOUT_MS`, `_MAX_BODY_BYTES`.

## What is not done

A Compose overlay that runs the `bench-tools` image with the entrypoint `/usr/local/bin/memoryrecorder` on `edge_net` and `data_net`, with the volume `orchestrator_dsns` mounted read-only and no published port. `deploy/` is a protected path.

## How to run its tests

`cd services/core && go test -race ./cmd/memoryrecorder/`
