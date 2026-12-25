# services/core/cmd/policypublish

Date: 2026-12-06 · Status: built one-shot command with tests against a real PostgreSQL

## What this is for

Publishes the policy version of a pack for one tenant, so the Trust intake finds a policy in force. It reads the pack's `policy` document, checks it with the Trust policy loader (`trust/policy.Parse`) against the vocabulary the same pack declares, computes the document hash (`trust/policy.DocumentHash`), and calls `policystore.Publish` as the tenant's admin emitter login (the operations path; the database refuses every other login, SEC-04, A1963, migration 0124), signed as `admin`, in one transaction with the `POLICY_PUBLISHED` Record event. The policy ID and version are the document's own; no flag sets them.

## Tasks and requirements

- TRU-02 – Gate order T1 to T15 with evaluation trace – Done (tasks.csv)
- PLT-09 – Static-analysis gates – In progress, blocked=true
- DEBT-23 – documents are not stored; debt register id, not in tasks.csv
- PERD: REQ-TRU-005, REQ-TRU-004, REQ-OPS-003, REQ-AUD-001. SoT: INV-09, INV-12, INV-21. Rulings A474, A488; interim record `DEC-2026-11-20-architect-rulings-a469-a485`.

## What is done

- Flags: `--tenant`, `--pack-dir`, `--pack-file` (read inside the directory only), `--dsn-file` (checked 0400 file, at most 8 KiB, read by `trust/grants/keyfiles.ReadFile`), `--key-dir`, `--key-max-active`. No `--published-by` (it is a usage refusal): the publisher is the authenticated database role, taken from `session_user` by the database (A474).
- Document hash: SHA-256 of the domain tag `noema/policy-document/v1`, a 0x00 byte and the RFC 8785 form of the `policy` member; stored on the publication row and in the event payload (interim).
- Output: one JSON line (`published`, `already_published`, `refused`, `error`), never a DSN, login, key or driver text. Exit 0 published or already active with the same document; 1 refused (`login_not_for_tenant`, `not_newer`, `invalid_policy`, `invalid_request`, `document_changed`, `document_unknown`); 2 could not run.
- Idempotent; two runs at once give one publication.
- Tests: `publish_test.go`, `dsnfile_test.go`, `diagnostic_write_test.go`, `helpers_test.go`.

## What is not done

Documents themselves are not stored (DEBT-23). The commit SHA is not recorded in the event (A488: the payload guard refuses most 40-hex values; a typed field is a follow-up). It creates no tenant, login, mapping or key.

## Blockers and constraints

Protected CODEOWNERS path (both founders); Tier 1. Identity only from the authenticated role (INV-12). The hash-in-payload and the publisher identity rest on interim rulings, not yet committed (AGENTS section 2.3).

## What it needs

A tenant's admin emitter login DSN file, the `admin` signing keys registered with `key_register` (see `cmd/tenantinit`), the pack file.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `trust/policy`, `trust/policystore` | parse, hash and publish | [trust](../../trust/) |
| `execution/signing` | loads the `admin` key ring | [signing](../../execution/signing/) |
| `cmd/policypublisher` | bench wrapper that runs this | [policypublisher](../policypublisher/) |
| `cmd/tenantinit` | registers the public key first | [tenantinit](../tenantinit/) |
| Packs | the pack file | [packs](../../../../packs/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./cmd/policypublish/...` (real PostgreSQL via `internal/testpg`).

## Sources and gaps

Read: old README (condensed; its pack-specific names were generalised to "the pack"), file list. Not run: tests.
