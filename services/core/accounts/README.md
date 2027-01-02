# services/core/accounts

Date: 2026-12-31 · Status: slice 2 of ACC-01, the service logic and its ports, built; no routes, no database tables and no pages yet

## What this is for

The accounts service of the enterprise's own team: sign-in, sessions bound to one origin, the fresh-sign-in proof and password recovery. It is a package inside the core service (design v3.2 section 12B), not a third deployable. It says who a person is and never approves anything, never sees a decision and never mints a grant (BD-05, AGENT-22). The Principal's page does not use it; that page uses the enterprise's own sign-in provider (A2305).

## Tasks and requirements

- ACC-01 (CR-2026-12-31-product-design-v3-1, in `docs`): REQ-ACC-001, REQ-ACC-002.
- SoT: INV-12 (identity only from the authenticated session), INV-21 (injected clock), BD-05, AGENT-16 (no defaults), AGENT-22, §47.4 (signing per power).
- Contracts it reads and writes: `account-session.v1` and `fresh-sign-in-proof.v1` ([noema#2085](https://github.com/Noemai-org/noema/pull/2085)).

## What is done

- `Settings`: eight Founder values, all required, none with a default (`Validate` refuses the zero value).
- `SignIn`, `Session`: a session bound to one origin (E18); one answer, `ErrRefused`, for an unknown address, a wrong password, a locked account, a missing second factor, another origin, an ended session and an unknown token; the same password work is done whether or not the account exists.
- `FreshSignIn`, `VerifyProof`: a proof bound to one session, one origin and one action hash, signed under `accounts.ed25519.N`, single use (E24). `New` refuses any signer that is not an accounts identity, so Trust's key can never sign one.
- `RequestRecovery`, `CompleteRecovery`: one reply for found and not found, and the same work: every request stores one reset record and queues one message (a decoy for an unknown or unverified address, never sent). A single-use, expiring link; a password outside the length limits is refused before the link is used; the new password, the end of every session and the reset of the failures are one transaction (`ReplacePassword`). A proof is also checked against its session, so it does not outlive it.
- Ports: `AccountStore`, `FailureStore`, `SessionStore`, `SpentStore`, `ResetStore`, `PasswordHasher`, `SecondFactor`, `Mailer` (it only queues), and `signer.Signer`. The in-memory doubles are in `doubles_test.go`, a test file, so no production package can import them and none builds the simulated clock (TEN-05).
- `boundary_test.go`: the package imports no power, and no power imports it.

## What is not done

- Postgres tables, a database role, migrations and the real stores (next slice; Tier 1, independent migration read). Until they exist, `SpentStore.Spend` and `ResetStore.TakeReset` are specified as atomic and are tested only against the in-memory double.
- HTTP routes, cookies, CSRF and per-route rate limits; wire error codes (no code of `errors.v1.json` fits yet; adding one is a contract change).
- A password library and a second-factor library (OD-P-363; argon2id from `golang.org/x/crypto` is the recommendation, to be proposed in an [OPEN] entry with a vulnerability scan), a mail tool and the key file backend of the signer.
- Trust-side acceptance of a proof: none exists and none may ship until the Steward records the signing identity `accounts.ed25519.N`.
- Timing: the service does the same port calls for a known and an unknown address. The store's own latency for a hit and a miss on `ByEmail` is the store's to keep equal (the Postgres slice). A link is used up when taken; if the password write then fails the person asks again.

## Blockers and constraints

- No authentication dependency without an [OPEN] entry (AGENT-14). The package imports only the standard library and `platform/` helpers.
- `trust/`, `execution/`, `outcome/`, `record/` never import this package.

## What it needs

- Founder values for every field of `Settings` (the proposal is in `status/ACC-01.md`).
- The Steward's decision entry for `accounts.ed25519.N`.

## Works with

| Component | Relationship |
|---|---|
| `contracts/schemas/account-session.v1.json`, `fresh-sign-in-proof.v1.json` | the shapes it returns |
| `platform/signer` | the signing interface; the accounts key behind it |
| `platform/clock`, `platform/ids`, `platform/crypto` | time, IDs, canonical JSON and the signing message |

## How to run its tests

```bash
cd services/core && go test -race ./accounts/...
```
