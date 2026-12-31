# services/core/trust/grants

Date: 2026-12-22 · Status: built: grant issuing and signing with Trust's Ed25519 key (SEC-20); the file backend is `trustkey`

## What this is for

A Decision Grant is the signed permission that lets Execution write once. This is the only package that may construct one, from an ALLOW decision with a complete basis. It signs, through a `Signer`, with Ed25519 under the key ID `trust.ed25519.<N>` over the domain label, a 0x00 byte and the canonical JSON, and also signs the Decision Record (v2 and v3). Verification is by public key only (`Verifier`, over the registry of `platform/sigverify`). There is no HMAC signing or verifying here since SEC-20. Single use is enforced by the database, not here.

## Tasks and requirements

- TRU-05 – Decision Records written durably before grants – tasks.csv says Done
- SEC-09 – Key management drill – tasks.csv says In progress (blocked: true); SEC-19 (Signer interface), SEC-20 (Ed25519, HMAC removed)
- PERD REQs in `doc.go`: REQ-TRU-008, REQ-TRU-005, REQ-SEC-005, REQ-RES-002. SoT: INV-03, INV-17.
- Subfolders: `trustkey` (the private-key file backend), `granttest` (synthetic keys for tests), `keyfiles` (the checked secret-file reader).

## What is done

- `Issuer` (`NewIssuer`, `Issue`) in `grants.go`. `NewIssuer` starts only with a signer that is Ed25519 and has a `trust.ed25519.<N>` key ID (`IsTrustKeyID`).
- `Issuer.IssueV2` in `issue_v2.go` (verified by `Verifier.VerifyGrantV2`) (A1086): a decision-grant.v2 that carries the slot key platform/slotkey forms from the descriptor's slot family and the evidence-resolved subject reference, and the slot epoch; signed over the v2 label. The Writer (`trust/recorder`) calls it for a step that carries a `Slot`, and the composition gives a governed capability's step its slot family from the pack (A1116).
- `SignRecordV2`, `SignedRecordV2` and `BoundPolicy` in `record.go`; `SignRecordV3` and `SignedRecordV3` in `record_v3.go`; `Verifier` (`VerifyGrant`, `VerifyGrantV2`, `VerifyRecord`, `VerifyRecordV3` and their `At` forms) in `ed25519.go`. A record under an old HMAC key replays through `platform/sigverify` with `SignedRecordV2` and `PurposeReplay`.
- `Issuer.IssueStepV2` (BEN-39 P5b; A1490 D5 and D13): the v2 grant of a step that needs one, a governed step (`Slot`) or an agent's step (`Agent`), or both. An agent's grant signs the actor kind AGENT, the delegation (`dlg_...`) and the SESSION assurance, so Execution's last check before the commit reads it as an agent's. `Issue` refuses an agent's step: a v1 grant cannot carry the actor and would read as a person's.
- `Signer` and `IsTrustKeyID` in `signer.go` (SEC-19, SEC-20): the KMS-shaped interface (key ID, algorithm, sign); no method returns a key. The message form is `crypto.SigningMessage(label, JCS)`, unchanged from the HMAC era: the label separates the object type and version, and the key ID stays out of a grant's signed bytes (the algorithm is pinned per key ID by the registry, so a signature cannot be re-attributed) and inside a Decision Record's (ruling A13).
- `SignApprovalEvidence` and `Verifier.VerifyApprovalEvidence` in `approval_evidence.go` (TRU-15): the evidence of an approval in CONFIRMATION_RECEIVED, under its own label `noema/confirmation-approval/v1`. It is not the signature of a confirmation request (SEC-21-1), which has another label and signs another document.
- Tests: `grants_test.go`, `record_null_basis_test.go`, `rotation_drill_test.go`, `issue_v2_test.go`, `issue_agent_test.go`, `signer_test.go`.
- A frozen target needs a `reconcile.Permission`; the grant refuses a non-ALLOW decision (`doc.go`).

## What is not done

- `doc.go` lists as not built: persistence of the Decision Record before any grant, the grant events in the same transaction, and the `KEY_ROTATED` event. The first two are done in `trust/recorder` (`Write`); `KEY_ROTATED` appears in `record/keyannounce`. The doc text is stale on this point.
- Confirmation requests: nothing in the live path signs one (the contract carries a `sig` and `crypto` has the label, but no code creates a signed confirmation request and the table has no signature column). The kind and its label are in `platform/sigverify` so that when one is signed it is Trust's, under the same key. The approval token (TRU-15) is an identity provider's token, verified with the provider's keys, not signed here.
- The other signers (receipts, verdicts, Record events) are SEC-21. The replay-only verifier for old HMAC material is `platform/sigverify` (SEC-18).

## Blockers and constraints

- The import rules in `trust/doc.go`: Trust may import `platform/*`, `internal/contracts` and read-only `evidence`; it must never import `execution`, `outcome`, a model, a provider or an explanation package (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Only this package constructs a Decision Grant (the construct-decision-grant lint in `tools/lint`); keys are held only through `platform/crypto`.
- INV-03: no write without a valid grant; INV-29 for keys.
- `/services/core/trust/` is protected in CODEOWNERS (Tier 1). Keys and secrets are Tier 1 paths.

## What it needs

- Trust's key files mounted by the deploy step and opened by `trust/custody` (see `docs/security/key-management.md`).
- A decision on the rotation overlap (`MaxActive` has no default).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| grants/trustkey | the file backend of the private keys; only package trust imports it | [trustkey/README.md](trustkey/README.md) |
| trust/custody | opens the keys, publishes the public halves | [../custody/README.md](../custody/README.md) |
| platform/sigverify | the verifier; keydir builds its registry from the public directory | [../../platform/sigverify/README.md](../../platform/sigverify/README.md) |
| grants/keyfiles | the checked secret-file reader | [services/core/trust/grants/keyfiles/README.md](keyfiles/README.md) |
| platform/slotkey | forms the slot key `IssueV2` binds (A1086) | [services/core/platform/slotkey/README.md](../../platform/slotkey/README.md) |
| trust/recorder | calls Issue (v1) or IssueV2 (a governed step, A1116) inside the decision transaction | [services/core/trust/recorder/README.md](../recorder/README.md) |
| execution/controller | verifies grants at spend | [services/core/execution/controller/README.md](../../execution/controller/README.md) |
| cmd/grantdrill | key rotation drill | [services/core/cmd/grantdrill/README.md](../../cmd/grantdrill/README.md) |
| record/keyannounce | KEY_ROTATED announcement | [services/core/record](../../record) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test -race ./trust/grants/...` (the command in the earlier `trust/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). The rotation drill test is `rotation_drill_test.go`; the Ed25519 tests are `ed25519_test.go`.

## Sources and gaps

- Read: `doc.go`, function lists, tests, importers; `grants` `doc.go` vs `recorder`.
- Contradiction: `doc.go` 'not built here yet' vs `trust/recorder` (built).
- `SignRecordV4`, `SignedRecordV4` and `VerifyRecordV4`/`VerifyRecordV4At` in `record_v4.go` and `ed25519.go` (OUT-04, A2315): a Decision Record v4 is signed with the same Trust key over its own label `noema/decision-record/v4`, as v3 is over its own. Nothing signs a v4 record in the running core yet: the wiring that writes v4 records is a separate change.
