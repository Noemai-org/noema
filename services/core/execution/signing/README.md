# services/core/execution/signing

Date: 2026-12-06 · Status: built: Ed25519 signing for core-execution; wired into controller and ledger

## What this is for

Receipts are signed with an Ed25519 key that lives outside the database. This package loads that key ring from the secrets directory the deploy step mounts and signs the canonical (RFC 8785) form of a document under a domain tag. Anyone with the public key can verify. The controller, the ledger and several commands use it. Tags: `ReceiptTag` and `RecordEventTag` (core-execution), and `OutcomeVerdictTag` (`noema/outcome-verdict/v1\n`, A1047), under which core-outcome's ring signs verdicts; a signature under one tag never verifies under another.

## Tasks and requirements

- EXE-07 – W3: Ed25519 receipt signing in core-execution: private key outside PostgreSQL from the secret store – tasks.csv says In progress (blocked: true)
- EXE-08 – W4: database-side verification of receipts with the approved extension – tasks.csv says In progress (blocked: true)
- SEC-12 – W2: evaluation of PostgreSQL Ed25519 verification extensions from primary sources: pinned version ... – tasks.csv says Done
- SEC-13 – DEBT-01 closure evidence: failing-first bypass test on the held code – tasks.csv says Backlog (blocked: true)
- REC-08 – Authenticated Record writers: each power signs each event (Ed25519, JCS, including the previous hash) – tasks.csv says Done
- PERD REQs in code: REQ-AUD-006, REQ-SEC-005. Source decision cited in `doc.go`: DEC-2026-11-01-receipt-and-record-signing (Proposed when written; its current state is not re-checked here).

## What is done

- `LoadRing(identity, dir, Options{MaxActive})`, `Sign`, `SignJCS`, `Verify`, `Ring.PublicKeys` (`signing.go`); keys print as redacted through every formatter.
- Key files must be regular, mode 0400, named `<identity>.ed25519.<version>.key`; at most `MaxActive` keys.
- Tests: `signing_test.go`, `owner_internal_test.go`; keys are synthetic.
- Wiring: imported by `execution/controller`, `execution/ledger`, `cmd/core`, `cmd/ops`, `cmd/policypublish`, `cmd/tenantinit`, `record/bundle`, `record/verify`. The earlier README said it was not wired; that is stale.

## What is not done

- tasks.csv: EXE-07 and EXE-08 In progress (blocked true), SEC-13 (closure evidence) Backlog.
- Not found by grep in this folder: the golden-vector family `ed25519_signing_vectors`, and the lint rule that stops `execution` and `outcome` importing each other's signer (the earlier README listed them as not done; not re-checked in `tools/lint`).

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Private keys are never in PostgreSQL and never printed; no secret value in the repository (AGENTS.md section 10).
- Keys and secrets are Tier 1 paths.

## What it needs

- Deploy mount of the signing directory; the decision record DEC-2026-11-01 in force (GOV-28 per the earlier README).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| signing/signingtest | test key maker | [services/core/execution/signing/signingtest/README.md](signingtest/README.md) |
| execution/controller | signs receipts through `ReceiptSigner` | [services/core/execution/controller/README.md](../controller/README.md) |
| execution/ledger | stores signed bytes | [services/core/execution/ledger/README.md](../ledger/README.md) |
| outcome/receiptsig | verifies receipts | [services/core/outcome/receiptsig/README.md](../../outcome/receiptsig/README.md) |
| trust/grants/keyfiles | same mounting convention for grant keys | [services/core/trust/grants/keyfiles/README.md](../../trust/grants/keyfiles/README.md) |
| record/verify | verifies signatures offline | [services/core/record](../../record) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./execution/signing/...` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). 

## Sources and gaps

- Read: earlier README, `doc.go`, function list, importer grep, tasks.csv.
- Not recorded: the current state of DEC-2026-11-01.

## Tag-bound signer (SEC-21 qualsig, A2390b)

`Ring.SignerFor(tag)` returns the `platform/signer.Signer` of the ring's newest key, bound to one tag: it signs a message only if the message begins with that tag and carries more than the tag, and it is
refused for an unknown tag, a tag no identity owns and a ring whose identity does not own the tag. The key-hiding `Key` is not a `Signer`, so the one caller that needs one (the ops process, `qualsig/sign.New`) gets this.
Tests: `tag_signer_test.go`.
