# services/core/internal/sigfixture

Date: 2026-12-06 · Status: test-only helper (one Go file, no tests of its own)

## What this is for

Makes SYNTHETIC Ed25519 keys and signed Execution receipts for tests that must not import Execution's own signer (Outcome's tests, because the verifier is independent of Execution, SoT 13.1). It signs the way DEC-2026-11-01 D6 says (a domain tag, then the RFC 8785 bytes of the document without `sig`) using the standard library and `platform/crypto` only, and stores through `receipt_insert`, the only path to `execution_receipt`. Used by 6 files.

## Tasks and requirements

- EXE-08 – database-side verification of receipts – In progress, blocked=true (tasks.csv; inferred from the receipt path, not cited in the code)
- No task ID is cited in this package's code. DEC-2026-11-01 D2 and D6. SoT: AGENT-25, SoT 13.1.

## What is done

`sigfixture.go`: `Identity` (`core-execution`), `NewKey`, `Register`, `MapSession`, `InsertReceipt`. The no-production-import check in `internal/recordsig/boundary_test.go` covers test aids.

## What is not done

No tests in this folder; callers exercise it. Whether the boundary test covers this package: not verified.

## Blockers and constraints

Test-only; no key it makes is a secret. Must not import Execution (independence of the verifier).

## What it needs

A test database from `internal/testpg`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `outcome/verifier`, `outcome/store` tests | callers | [outcome](../../outcome/) |
| `internal/recordsig` | sibling helper | [recordsig](../recordsig/) |
| `internal/testpg` | database | [testpg](../testpg/) |
| `platform/crypto` | canonical JSON | [crypto](../../platform/crypto/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

No test command found (no test files here); run `go test ./outcome/...` from `services/core` for its callers.

## Sources and gaps

Read: `sigfixture.go` header and signatures. Caller list taken from an import grep (6 files), not enumerated.
