# services/core/trust/grants

Date: 2026-12-06 · Status: built: grant issuing and signing; key loading in `keyfiles`

## What this is for

A Decision Grant is the signed permission that lets Execution write once. This is the only package that may construct one, from an ALLOW decision with a complete basis. It signs with HMAC-SHA-256 over the canonical JSON, with one or two active keys during rotation, and also signs and verifies the Decision Record. Single use is enforced by the database, not here.

## Tasks and requirements

- TRU-05 – Decision Records written durably before grants – tasks.csv says Done
- SEC-09 – Key management drill: HMAC key rotation with two active keys – tasks.csv says In progress (blocked: true)
- PERD REQs in `doc.go`: REQ-TRU-008, REQ-TRU-005, REQ-SEC-005, REQ-RES-002. SoT: INV-03, INV-17.
- Subfolder: `keyfiles` (see its README).

## What is done

- `Keys` (`NewKeys`, `Verify`, `VerifyBytes`) and `Issuer` (`NewIssuer`, `Issue`) in `grants.go`.
- `Issuer.IssueV2` and `Keys.VerifyV2` in `issue_v2.go` (A1086): a decision-grant.v2 that carries the slot key platform/slotkey forms from the descriptor's slot family and the evidence-resolved subject reference, and the slot epoch; signed over the v2 label. The Writer (`trust/recorder`) calls it for a step that carries a `Slot`, and the composition gives a governed capability's step its slot family from the pack (A1116).
- `SignRecord`, `VerifyRecord`, `VerifyRecordAt` and `BoundPolicy` in `record.go`.
- `Issuer.IssueStepV2` (BEN-39 P5b; A1490 D5 and D13): the v2 grant of a step that needs one, a governed step (`Slot`) or an agent's step (`Agent`), or both. An agent's grant signs the actor kind AGENT, the delegation (`dlg_...`) and the SESSION assurance, so Execution's last check before the commit reads it as an agent's. `Issue` refuses an agent's step: a v1 grant cannot carry the actor and would read as a person's.
- `Signer` and `Verifier` in `signer.go` (SEC-19, P2 slice 1): `Keys` implements both; `Issuer` and `IssueV2` sign through a `Signer` and refuse one with no key ID or another algorithm than HMAC-SHA-256; `NewKeys` refuses a key ID that names another algorithm (`<id>.ed25519.<N>`); `IsHMACKeyID` is the `grant.hmac.<N>` form that `keyfiles` mounts. No change to any signed byte.
- Tests: `grants_test.go`, `record_null_basis_test.go`, `rotation_drill_test.go`, `issue_v2_test.go`, `issue_agent_test.go`, `signer_test.go`.
- A frozen target needs a `reconcile.Permission`; the grant refuses a non-ALLOW decision (`doc.go`).

## What is not done

- `doc.go` lists as not built: persistence of the Decision Record before any grant, the grant events in the same transaction, and the `KEY_ROTATED` event. The first two are done in `trust/recorder` (`Write`); `KEY_ROTATED` appears in `record/keyannounce`. The doc text is stale on this point.
- Per-power Ed25519 signing is now (SoT v1.18 §47.4, F-5): SEC-20 adds the Ed25519 `Signer` and removes the HMAC path, SEC-21 the other signers. This folder keeps HMAC only until then; the replay-only verifier for old HMAC material is `platform/sigverify` (SEC-18).

## Blockers and constraints

- The import rules in `trust/doc.go`: Trust may import `platform/*`, `internal/contracts` and read-only `evidence`; it must never import `execution`, `outcome`, a model, a provider or an explanation package (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Only this package constructs a Decision Grant (the construct-decision-grant lint in `tools/lint`); keys are held only through `platform/crypto`.
- INV-03: no write without a valid grant; INV-29 for keys.
- `/services/core/trust/` is protected in CODEOWNERS (Tier 1). Keys and secrets are Tier 1 paths.

## What it needs

- Key files mounted by the deploy step (see `keyfiles`).
- A decision on the rotation overlap (`MaxActive` has no default).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| grants/keyfiles | loads the key ring | [services/core/trust/grants/keyfiles/README.md](keyfiles/README.md) |
| platform/slotkey | forms the slot key `IssueV2` binds (A1086) | [services/core/platform/slotkey/README.md](../../platform/slotkey/README.md) |
| trust/recorder | calls Issue (v1) or IssueV2 (a governed step, A1116) inside the decision transaction | [services/core/trust/recorder/README.md](../recorder/README.md) |
| execution/controller | verifies grants at spend | [services/core/execution/controller/README.md](../../execution/controller/README.md) |
| cmd/grantdrill | key rotation drill | [services/core/cmd/grantdrill/README.md](../../cmd/grantdrill/README.md) |
| record/keyannounce | KEY_ROTATED announcement | [services/core/record](../../record) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test -race ./trust/grants/...` (the command in the earlier `trust/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). The rotation drill test is `rotation_drill_test.go`.

## Sources and gaps

- Read: `doc.go`, function lists, tests, importers; `grants` `doc.go` vs `recorder`.
- Contradiction: `doc.go` 'not built here yet' vs `trust/recorder` (built).
