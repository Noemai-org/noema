# services/core/outcome/receiptsig

Date: 2026-12-06 · Status: built: verify-only check of an Execution receipt signature; not wired in production code

## What this is for

Outcome must not trust a receipt just because it exists. This package checks that a receipt is genuine: Ed25519 over a domain tag and the canonical receipt without its `sig`, with the key ID of the one identity allowed to sign receipts, and the signed document equal to the stored row. It holds no private key. It answers INVALID for a receipt that is not genuine and returns an error when it cannot tell.

## Tasks and requirements

- EXE-07 – W3: Ed25519 receipt signing in core-execution: private key outside PostgreSQL from the secret store – tasks.csv says In progress (blocked: true)
- EXE-08 – W4: database-side verification of receipts with the approved extension – tasks.csv says In progress (blocked: true)
- OUT-01 – Outcome Verifier: settle window – tasks.csv says Done
- No dedicated task row. The source decision named in the code is DEC-2026-11-01-receipt-and-record-signing (D2, D4, D6, D7); REQ-AUD-006 per `docs/architecture.md`. This package has no `doc.go`.

## What is done

- `Checker.Check(ctx, receipt)` over the verify-only `PublicKeys` interface (`receiptsig.go`); tests `receiptsig_test.go` and `step_params_test.go`.

## What is not done

- Importers: only `adapters/outcome_e2e` (grep). No production reader of Execution's public keys from the `signing_key` table exists (the earlier outcome README calls it W4, EXE-08, tasks.csv In progress).
- The clause for a key revoked with `compromised_since` waits for that reader (earlier README).

## Blockers and constraints

- The import rules in `outcome/doc.go`: Outcome may import `platform/*`, `internal/contracts` and `evidence` for its own reads; it must never import `trust` or `execution` internals, a model or provider client (INV-01, SoT §51). The verifier must not import anything under `trust/` or `evidence/` (the verifier-independence lint, INV-04). The CI check is `arch-lint.yml`.
- Outcome decides success from its own reads. A receipt, an HTTP status, a workflow completion or Trust's snapshot is never proof (INV-04, AGENT-21). A timeout, a 5xx or silence is UNKNOWN or pending, never achieved (INV-07). No float.
- `/services/core/outcome/` is a protected path in `.github/CODEOWNERS` and a Tier 1 path for review (AGENTS.md section 11): SR READY, green CI, a Founder approval.
- Key IDs are `<identity>.ed25519.<version>`; only the execution identity may sign receipts (D2, D7). No secret in the repository.

## What it needs

- The `PublicKeys` implementation reading the trusted key table; EXE-08 completion.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| outcome/verifier | uses it as `ReceiptAuthenticity` | [services/core/outcome/verifier/README.md](../verifier/README.md) |
| execution/signing | signs the receipts | [services/core/execution/signing/README.md](../../execution/signing/README.md) |
| platform/crypto | crypto helpers | [services/core/platform/crypto/README.md](../../platform/crypto/README.md) |
| adapters/outcome_e2e | uses it end to end | [services/core/adapters/outcome_e2e](../../adapters/outcome_e2e) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test ./outcome/receiptsig/` (the command in the earlier `outcome/README.md`, which runs against a real PostgreSQL through `internal/testpg`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). No database needed.

## Sources and gaps

- Read: `receiptsig.go` head and function list, importer grep, the earlier outcome README.
- Not recorded: the receipt document shape (see `receipt-*` contracts).
