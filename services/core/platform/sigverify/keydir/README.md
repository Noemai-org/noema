# services/core/platform/sigverify/keydir

Date: 2026-12-22 · Status: built (SEC-20); tested

## What this is for

Builds the verifying registry of one signing identity from a directory of public keys: the `<identity>.ed25519.<N>.pub` files of its active keys and `archive.jsonl`, the append-only archive of retired and revoked public keys. It is all Execution and Outcome hold of Trust's identity.

## Tasks and requirements

- SEC-20. PERD REQ-SEC-005, REQ-AUD-006, REQ-EXE-001. SoT §47.4 (F-5), INV-03.

## What is done

- `Load(identity, dir, Options{MaxActive})`. At most `MaxActive` active files and at least one. A key named in the archive is never active, even if its file is still mounted; an archive line that names another public key under a mounted key's ID is refused. Retired keys stay in the registry (replay), revoked keys are untrusted from `compromised_since`.
- Every file: regular, not a link, owned by the process's user or root, not writable by group or world, bounded in size. A `*.key` file is refused, not skipped. The archive is read whole or refused whole (format and transitions in `docs/security/key-management.md`).
- Refusals are by test: bad names, small-order keys, repeated and unknown members, blank lines, CR and NUL, a huge file.

## What is not done

- Nothing here signs, appends to the archive or checks that history was not rewritten (the Record's KEY_ROTATED is the history; see key-management.md "Open").

## Blockers and constraints

- Go standard library, `platform/crypto` and `platform/sigverify` only.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| platform/sigverify | the registry it builds | [..](..) |
| trust/custody | publishes the `.pub` files and reads them back | [../../../trust/custody](../../../trust/custody) |

## How to run its tests

`cd services/core && go test ./platform/sigverify/...`
