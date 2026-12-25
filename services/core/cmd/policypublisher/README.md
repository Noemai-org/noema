# services/core/cmd/policypublisher

Date: 2026-12-06 · Status: built bench-only HTTP helper with tests; not in the production image

## What this is for

The benchmark runner holds no credential and cannot publish a policy. It asks this process, which runs `policypublish` (TRU-02) with its own credentials: a database login's DSN file and the `admin` key directory, both read-only mounts. It never runs outside the bench profile and publishes no port. All data is SYNTHETIC.

## Tasks and requirements

- BEN-03 – Runner skeleton – Done (tasks.csv); ENV-04 – Normalised adapter payloads – In review, blocked=true; TRU-02 – Done
- DEBT-63 – its login is an admin emitter login of the operations path, not a Trust login (SEC-04, A1963, migration 0078); debt register id, not in tasks.csv
- PERD: REQ-TRU-005, REQ-OPS-003, REQ-TST-004. SoT: INV-09, INV-12, INV-22, AGENT-25. Rulings A791, A796, A799, A813.

## What is done

- `POST /v1/bench/policy-publish` with `{"document_id","run_id","case_id"}`; only `published` and `already_published` count, and each names the `correlation_id` of the Record that holds the publication (one that names none is `not_published`); refusals and errors have fixed reasons; no other route.
- One approved document id; the pack file is pinned by SHA-256 and copied to a private directory before use (a file swapped after the check cannot reach the command).
- One execution per run ID (in memory, bounded by `NOEMA_POLICY_PUBLISHER_MAX_RUNS`); the request must carry the header `X-Noema-Synthetic: true` or it gets 403.
- Built into the `bench-tools` Dockerfile stage only; `tools/ci/test_core_image_has_no_publisher.py` pins that the core image does not hold it.
- All settings required with no defaults (`NOEMA_POLICY_PUBLISHER_*`: listen address, document id, tenant, pack dir, file and SHA-256, DSN file, key dir, key overlap, binary path, timeouts, body bound, max runs). Tests: `main_test.go` (fake runner; the exec path with a script).

## What is not done

The second pack policy version file and its hash are not in `packs/` yet (the hash is supplied when it exists, never invented). A narrower login needs a migration (DEBT-63).

## Blockers and constraints

Protected CODEOWNERS path; bench profile only (PERD 65.1). The oracle and held-out set stay unreachable (INV-22). State is in memory: a restart gives a run its one execution again.

## What it needs

The bench Compose overlay (`bench-policy-publisher.yml`), the pinned pack file, BO's runner client sending the synthetic header.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `cmd/policypublish` | the command it runs | [policypublish](../policypublish/) |
| Benchmark runner | the caller | [benchmark/runner](../../../../benchmark/runner/) |
| Compose overlay | bench stack | [bench-policy-publisher.yml](../../../../deploy/compose/bench-policy-publisher.yml) |
| Image guard | keeps it out of the core image | [tools/ci](../../../../tools/ci/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race ./cmd/policypublisher/`.

## Sources and gaps

Read: old README, Dockerfile, file list. Not run: tests.
