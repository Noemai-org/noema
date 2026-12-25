# services/core/trust/grants/trustkey

Date: 2026-12-22 · Status: built (SEC-20); tested

## What this is for

The file backend of Trust's private signing keys. It reads `trust.ed25519.<N>.key` files (64 lower-case hex characters of an Ed25519 seed, mode 0400, a regular file the core's user owns, not a link) and gives a `Ring` that signs by key ID and hands out public keys. It is the only place a private key of Trust is read, and only package `trust` may import it.

## Tasks and requirements

- SEC-20 (P2 slice 2). PERD REQ-SEC-005, REQ-SEC-009. SoT §47.4 (F-5), INV-03, INV-29.

## What is done

- `Load(dir, Options{MaxActive})`: the highest version signs; at most `MaxActive` keys; no key is an error; any `*.key` file that is not exactly `trust.ed25519.<version>.key` is an error. Other files are ignored.
- `Ring` implements `grants.Signer`. It has no method that returns a seed or a private key, and every fmt verb, JSON and slog print a redacted form (tests `TestNothingPrintsAKey`, `TestTheRingHasNoWayToHandOutAPrivateKey`).
- File checks come from `keyfiles.ReadFile`, the reader every key and DSN file of the core uses.

## What is not done

- A managed key service (another implementation of `grants.Signer`, later).
- No key is ever written here: public halves are written by `trust/custody`.

## Blockers and constraints

- Go standard library and `trust/grants/keyfiles` only. The lint rule `signing-key-import` (canary `tools/lint/canaries/signing-key-import`) fails any import from outside `trust/`.

## What it needs

- A signing directory mounted read-only to the core, with the seeds at mode 0400.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/custody | the only caller | [../../custody](../../custody) |
| grants/keyfiles | the checked file reader | [../keyfiles](../keyfiles) |
| docs/security/key-management.md | rotation, revocation and compromise | [../../../../../docs/security/key-management.md](../../../../../docs/security/key-management.md) |

## How to run its tests

`cd services/core && go test ./trust/grants/trustkey`
