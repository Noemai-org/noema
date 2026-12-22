# services/core/record/keyannounce

Date: 2026-12-06 · Status: built and tested library; not called by `cmd/core`

## What this is for

Public signing keys are registered at deploy time, which writes no Record event. At start-up the core is meant to call `Announcer.Announce` once per tenant: for every `signing_key` version with no `KEY_ROTATED` event by `admin` on that tenant's chain it appends one (payload `{"key_id": "<identity>.ed25519.<version>"}` only), signed by `admin`. This lets an auditor see key registrations on the Record.

## Tasks and requirements

- SEC-KEY-ROTATED start-up announcement – No task ID found in tasks.csv; `status/SEC-KEY-ROTATED-startup.md` records it (Founders' order A317 to A328, relayed)
- DEC-2026-11-01-receipt-and-record-signing (D2a, D3a, D4) is the decision cited.
- PERD REQs: REQ-SEC-005, REQ-AUD-001, REQ-AUD-006. SoT: INV-11. DEBT-04 is a debt entry.

## What is done

- `Announce` appends exactly once per key and chain: reads the registry and chain, and only when something is missing takes a per-tenant advisory lock, reads again, appends and commits. A concurrent second start appends nothing.
- Fail closed: any error rolls back and is returned; the caller must refuse to start. Errors leave the package with a fixed text (A347) and the cause is reachable with `errors.Is`/`errors.As` (`errors_test.go`).
- It holds no key; the admin signer is passed in through `chain.Appender`.

## What is not done

- Not wired into `cmd/core`: grep finds no import of this package outside this folder. The composition root has no admin signer, admin emitter login or key-registry login (`status/SEC-KEY-ROTATED-startup.md`).
- The assumption that every tenant's chain announces every key is awaiting Founder confirmation (same status file).

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS), Tier 1. Never reads a key file. INV-11.
- Needs three connections per tenant: the admin emitter login (`provision_emitter_login`, migration 0011), the tenant's `record_read` login and a login with SELECT on `signing_key`.

## What it needs

EL to wire it in `cmd/core` after building the components and before serving; the admin key file and logins provisioned; a Founder answer on the per-tenant assumption.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | `Appender`, `ReadChain` | [../chain](../chain/README.md) |
| `record/verify` | imported by this package's tests only | [../verify](../verify/README.md) |
| `cmd/core` | would call it at start-up | [../../cmd/core](../../cmd/core/) |
| Status note | state and exact call | [SEC-KEY-ROTATED-startup](../../../../status/SEC-KEY-ROTATED-startup.md) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./record/keyannounce/`. Needs PostgreSQL. All keys and data are synthetic.

## Sources and gaps

Read: old README, `keyannounce.go` header, `status/SEC-KEY-ROTATED-startup.md`, grep of importers. The old error-site table was dropped: read `keyannounce.go` and `errors_test.go` for it.
