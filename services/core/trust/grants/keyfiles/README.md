# services/core/trust/grants/keyfiles

Date: 2026-12-22 · Status: built: the checked reader of secret files (the HMAC grant-key loader that was here is removed, SEC-20)

## What this is for

Every secret file the core reads (DSN files, the model client's private key, the input-hash key, and Trust's Ed25519 signing seeds in `trust/grants/trustkey`) is read through `ReadFile`: a regular file, not a link, owned by the process user, mode 0400, no larger than a stated limit, opened without blocking on a special file. The HMAC key ring loader (`Load`, `Parse`, `Ring`) is gone: grants are signed with Ed25519 and nothing in the live path reads an HMAC key.

## Tasks and requirements

- SEC-09 – Key management drill: HMAC key rotation with two active keys – tasks.csv says In progress (blocked: true)
- PERD REQ: REQ-SEC-005 (rotation with two active keys), REQ-SEC-001. SoT: INV-03, INV-29.

## What is done

- `ReadFile(path, maxBytes)` in `keyfiles.go`; unix file checks in `read_unix.go`; `ErrUnsupported` elsewhere (`read_other.go`).
- An error names the file and never its content.
- Tests: `read_unix_test.go`, `readfile_unix_test.go`; every value is synthetic.
- Importers: `cmd/core`, `cmd/migrate`, `cmd/ops`, `cmd/policypublish`, `trust/grants/trustkey`.

## What is not done

- The earlier README said wiring into `cmd/core` was not done; `cmd/core` imports this package now. How the setting names the directory is not re-checked here (not recorded).
- tasks.csv says SEC-09 is In progress with blocked true.

## Blockers and constraints

- `MaxActive` has no default: the rotation overlap is a decision (AGENT-16).
- Keys and secrets are Tier 1 paths; `/services/core/trust/` is in CODEOWNERS. No secret value appears in the repository (AGENTS.md section 10).

## What it needs

- The Compose mount of the key directory (a protected `deploy/` path) and the environment setting.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/grants | consumes the ring | [services/core/trust/grants/README.md](../README.md) |
| cmd/core | loads keys at start | [services/core/cmd/core](../../../cmd/core) |
| cmd/grantdrill | rotation drill | [services/core/cmd/grantdrill/README.md](../../../cmd/grantdrill/README.md) |
| execution/signing | same mounting convention for receipts | [services/core/execution/signing/README.md](../../../execution/signing/README.md) |
| deploy/compose | mounts secrets | [deploy/compose](../../../../../deploy/compose) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test ./trust/grants/keyfiles/...` (the command in the earlier README). `read_unix_test.go` runs on unix only.

## Sources and gaps

- Read: earlier README, `keyfiles.go`, importers, tasks.csv.
- Not recorded: whether the deploy mount is present.
