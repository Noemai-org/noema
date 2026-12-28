# services/core/cmd/tenantinit

Date: 2026-12-06 · Status: built one-shot command with tests against a real PostgreSQL; interface marked proposed

## What this is for

Registers the public halves of a signing identity's keys (default `core-trust`) once, before the stack serves, in one transaction. It creates no tenant row: tenant rows keep one creator, `deploy/compose/postgres/create-tenants.sh` (A353, A489). It reads two files and three flags and prints one line of counts.

## Tasks and requirements

- TRU-02 – Gate order and policy publication – Done (tasks.csv); PLT-09 – static-analysis gates – In progress, blocked; EXE-08 – database receipt verification – In progress, blocked
- PERD: REQ-SEC-005, REQ-AUD-006. SoT: INV-12, AGENT-13. Rulings A347, A484, A489, A810.

## What is done

- Flags: `--dsn-file` (checked file, no group or other bits, at most 8 KiB), `--key-dir` (`<identity>.ed25519.<version>.key`, mode 0400, read by `execution/signing.LoadRing`; only the public half is derived), `--key-max-active` (1 to 16, no default), optional `--identity` (closed list: `admin`, `evidence`, `execution`, `outcome`, `edge`, `workflows`, `explainer`; absent means `core-trust`).
- Output on success: `{"keys_registered":N,"keys_existing":M}`; on failure a fixed sentence on stderr. Exit 0 done or already done; 1 refused (a key version with a different public key, not ACTIVE, not newer, a third ACTIVE key, a login that may not call `key_register`); 2 usage; 3 could not run.
- One transaction, keys in ascending version order; a refusal rolls back everything. Idempotent. `key_register` derives the key ID.
- Built into the core image. Tests: `tenants_test.go`, `keys_test.go`, `secrets_test.go`, `args_*_test.go`, `dsn_file_test.go`, `diagnostic_write_test.go`.

## What is not done

The flag interface is `[PROPOSED, AGENT-02]`: A484 names the command and what it registers but no flags; the Architect confirms or changes it (`status/TRU-02-tenantinit.md`). It applies no migration, creates no login or `tenant_login` mapping, retires or revokes no key and adds no Record event. Which login the Compose one-shot uses is IL's choice (OQ-09).

## Blockers and constraints

Protected CODEOWNERS path (both founders); Tier 1. `key_register` is executable only by its owner and the superuser (migration 0013); the command does not check the role, the database does.

## What it needs

An operator DSN file, the key directory, and the Architect's confirmation of the interface.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `execution/signing` | key loader | [signing](../../execution/signing/) |
| `cmd/policypublish` | needs the key registered | [policypublish](../policypublish/) |
| Compose Postgres scripts | create tenants, logins | [deploy/compose/postgres](../../../../deploy/compose/postgres/) |
| `migrations` | 0013 `key_register` | [migrations](../../migrations/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./cmd/tenantinit/...`.

## Sources and gaps

Read: old README (condensed), file list, Dockerfile. Not run: tests. Whether the identity list matches the current migrations: not re-checked.
