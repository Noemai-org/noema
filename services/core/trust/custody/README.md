# services/core/trust/custody

Date: 2026-12-22 · Status: built (SEC-20); tested

## What this is for

The one place Trust opens its private signing keys. `Open` loads them (`trust/grants/trustkey`), writes the public half of each into the public key directory, reads that directory back as Execution does (`platform/sigverify/keydir`), and signs and verifies a probe. If the signing key is not active in that directory (absent, another key, retired or revoked in the archive) Trust does not start. It hands out a `grants.Signer` and nothing else.

## Tasks and requirements

- SEC-20. PERD REQ-SEC-005, REQ-EXE-001. SoT §47.4 (F-5), INV-03, INV-29.

## What is done

- `Open(Options{SigningDir, PublicDir, MaxActive})`, `Custody.Signer()`.
- Public files are made under a temporary name and linked into place, so a file that exists is never replaced; a file that holds another key stops the start.
- `boundary_test.go`: only package trust imports the loader; Execution and Outcome reach nothing under `trust/`; only the composition roots import the custody.

## What is not done

- Honest limit (SoT §47.4): Trust and Execution share a process and an OS user, so this guards against bugs, miswiring and a compromised module and gives attribution; it does not defend against a full compromise of the core process.
- `KEY_ROTATED` for `trust.ed25519.<N>` is not written (see `docs/security/key-management.md`, "Open").

## Blockers and constraints

- May import the standard library, `platform/sigverify`, `trust/grants` and `trust/grants/trustkey`. It returns no key.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| cmd/core | the composition calls `Open` for Trust | [../../cmd/core](../../cmd/core) |
| cmd/grantdrill | opens the three states of a rotation | [../../cmd/grantdrill](../../cmd/grantdrill) |
| platform/sigverify/keydir | reads the public directory | [../../platform/sigverify/keydir](../../platform/sigverify/keydir) |

## How to run its tests

`cd services/core && go test ./trust/custody`
