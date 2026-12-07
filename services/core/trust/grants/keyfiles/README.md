# services/core/trust/grants/keyfiles

Date: 2026-12-06 · Status: built: loads the grant key ring from mounted files

## What this is for

The Decision Grant signing keys are files that the deploy step mounts. This package reads them into a key ring: the highest version signs, either of at most two verifies, and a retired key is simply absent. It refuses anything that is not a regular file owned by the process user with mode 0400. The core's start-up code and the key rotation drill use it.

## Tasks and requirements

- SEC-09 – Key management drill: HMAC key rotation with two active keys – tasks.csv says In progress (blocked: true)
- PERD REQ: REQ-SEC-005 (rotation with two active keys), REQ-SEC-001. SoT: INV-03, INV-29.

## What is done

- `Load(dir, Options{MaxActive})` in `keyfiles.go`; unix file checks in `read_unix.go`; `ErrUnsupported` elsewhere (`read_other.go`).
- An error names the file and never its content; a parsed key prints as redacted.
- Tests: `keyfiles_test.go`, `read_unix_test.go`; every key is synthetic.
- Importers: `cmd/core`, `cmd/grantdrill`, `cmd/migrate`, `cmd/ops`, `cmd/policypublish`.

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
