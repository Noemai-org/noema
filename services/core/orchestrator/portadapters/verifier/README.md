# services/core/orchestrator/portadapters/verifier

Date: 2026-12-06 · Status: built and composed in cmd/core

## What this is for

Adapts Outcome's verifier to the orchestrator's `Verifier` port. It builds the verification request for a grant through a `Requests` source, asks the verifier, and maps its four verdicts to the contract enum. Only Outcome gives a verdict; anything else is an error. Package name is `verifierport`.

## Tasks and requirements

- STM-03 – Composition and orchestrator write path for US-01 and US-06 through the core – Backlog (blocked=true) per tasks.csv. Code cites STM-03, A204, REQ-VER-001, OUT-01 (Done per tasks.csv), AGENT-21.

## What is done

- `port.go`: `Port.Verify(ctx, session, decisionID, grantID)`.
- `port_test.go`: the four verdicts map to the contract enum and the request is the grant's; anything else is an error, never a verdict.
- Used by `cmd/core/recovery_write.go` and `cmd/core/wire_outcome_requests.go`.

## What is not done

- Nothing found missing in the folder.

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- The verdict is Outcome's and only Outcome's (AGENT-21, INV-04). A request of another tenant is an error. No write path, no credential.

## What it needs

- `outcome/verifier`; a `Requests` source from the composition.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| orchestrator | the package whose port this folder fills | [services/core/orchestrator](../..) |
| outcome/verifier | the verifier it calls | [services/core/outcome/verifier](../../../outcome/verifier) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/portadapters/verifier/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: `port.go` package comment, test names.
