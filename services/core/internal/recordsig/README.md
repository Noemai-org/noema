# services/core/internal/recordsig

Date: 2026-12-06 · Status: test-only helper (two Go files and one boundary test)

## What this is for

Makes SYNTHETIC Ed25519 signers for the Record appender in tests: one key per signing identity (`core-execution`, `core-outcome`, `core-trust`, `core-evidence`, `core-explainer`, `core-workflows`, `core-edge`, `core-record`, `admin`), registered in the database through `key_register` as the deploy step does. No key it makes is a secret (AGENT-25). Used by 43 files.

## Tasks and requirements

- REC-08 – Authenticated Record writers – Done (tasks.csv)
- TST-05 – Crash-point matrix – In progress, blocked=true (cited in a comment)
- PERD: REQ-AUD-006. DEC-2026-11-01 D2 and D6. SoT: AGENT-25.

## What is done

`recordsig.go`: `Identities`, `All`, `For`, `Local`. `unguarded.go`: `AppendUnguarded` appends without the digit-run guard, so a test can prove a reader masks a long number. `boundary_test.go`: `TestNoProductionFileImportsTheTestAids` fails if production code imports this package.

## What is not done

Nothing stubbed found.

## Blockers and constraints

Test-only. `AppendUnguarded` must be paired with `testpg.AllowUnguardedRecord`. The identity list must follow migration 0013 and later (0044 added `core-explainer`).

## What it needs

A test database with the signing-key table (`internal/testpg`, `migrations`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | the appender being signed for | [chain](../../record/chain/) |
| `platform/crypto` | key checks | [crypto](../../platform/crypto/) |
| `internal/testpg` | database and scan | [testpg](../testpg/) |
| `internal/sigfixture` | receipt-signing counterpart | [sigfixture](../sigfixture/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./internal/recordsig/`.

## Sources and gaps

Read: both source headers, `boundary_test.go` name, importer grep. Not run: tests.
