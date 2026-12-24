# services/core/execution/connector/qualsig

Date: 2026-12-08 · Status: built: the signature of a connector qualification record, verify and sign halves (EXE-15; A1024)

## What this is for

A connector qualification record places one connector command in tier A, B or C. The tier gate may act on a record only if its signature verifies, so the caller verifies it before `connector.FromRecord` reads the tier (`connector.FromSigned` does both). This package holds the key ring and the signed message. The signature is HMAC-SHA-256 over the label `noema/connector-qualification/v1`, one 0x00 byte and the RFC 8785 form of the record without its `sig` member (A1040); the stored bytes (`Seal`) include `sig`, the signature does not cover it.

## Tasks and requirements

- EXE-15 – connector runtime and tier gate – in progress (tasks.csv is the Steward's)
- PERD: REQ-EXE-010, REQ-OPS-006, REQ-SEC-005. SoT: INV-33, INV-34, INV-29. Rulings A953, A1024.

## What is done

- `qualsig` (this package): `Load`, `FromEnv`, `Verifier.Verify`. It can verify and cannot sign.
- `qualsig/sign`: `Signer.Sign` and `Signer.Seal` (the bytes the table stores). Only the ops/admin path may import it; `boundary_test.go` pins the importers (only `cmd/ops`: `qualifications.go`), that this package declares no `Sign*` or `Seal*` function, and that no file outside `services/core`, `docs` and `status` names the key settings, except the four listed in the test with their reasons (the ops overlay that signs; the bench stack, its local secret and the netcheck pins, which give the core its verifying half), so the bench runner and the model service never hold them.
- `qualsig/internal/ring`: the key files and the message, shared by both halves and by nothing else.
- Key ring: files `qualification.hmac.<version>.key` (64 lower-case hex characters, mode 0400, owned by the process user, not a link) in `NOEMA_QUALIFICATION_KEY_DIR`, at most `NOEMA_QUALIFICATION_KEY_MAX_ACTIVE` of them. Neither setting has a default; with either missing nothing loads. The highest version signs; any verifies; a retired key is absent.
- The database stores the sealed bytes and their hash and ties its columns to them (migration 0050).

## What is not done

- No process loads the ring yet: the ops route that signs and provisions a record, and the core's start-up that verifies, wait for the composed core (G1, A859).
- The key-file reader repeats the one in `trust/grants/keyfiles` and `execution/signing`, because Execution may not import Trust. A shared reader in `platform` would be a refactor of its own.

## Blockers and constraints

- Tier 1 (keys, signing). The label, the algorithm and the setting names are A1024's; nothing here chooses a threshold, TTL or default.

## How to run its tests

`cd services/core && go test ./execution/connector/...`
