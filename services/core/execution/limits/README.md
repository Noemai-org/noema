# services/core/execution/limits

Date: 2026-12-06 · Status: built: loader for the breaker policy and dispatch budget (no caller yet)

## What this is for

The circuit-breaker policy and the dispatch budget are numbers that must come from pack data, never from code. This package loads a document that is exactly `execution-limits.v1` and refuses anything else. It is the loader only: it enforces nothing itself.

## Tasks and requirements

- CAP-01 – Per-capability limits, timeouts and circuit breakers from descriptor data – tasks.csv says In progress (blocked: true)
- RCV-02 – Recovery budget (2 dispatches) and escalation when spent – tasks.csv says In progress (blocked: true)
- PERD REQs in `doc.go`: REQ-CAP-003, REQ-RCV-003. SoT: INV-07, AGENT-16. Architect ruling A3 (named in `doc.go`).

## What is done

- `Load(r io.Reader) (Limits, error)` in `limits.go`; a document that is not exactly the v1 shape is refused with a typed error.
- Contract: `contracts/schemas/execution-limits.v1.json` with valid and invalid fixtures; a pack file exists under `packs/`.
- The breaker supports one half-open probe, so `half_open_probes` must be 1.

## What is not done

- **Composed after G1 (A970, 6 Dec 2026):** no production caller of `execution/limits` is expected before G1; it is composed afterwards. No `/readyz` line names it today (grep of non-test code in `cmd/core`), so its absence is not yet visible there.

- No importer in `services/core` (grep): nothing loads the pack's limits at start. The budget gate in `execution/recovery` and the breaker take their numbers from their callers.
- Ceilings: `Load` accepts `min_samples` and `max_dispatches` up to 2147483647. The earlier README states the POC pack ceilings are `max_dispatches` at most 2 and `min_samples` at most 20 per the Founders' instruction of 8 Nov 2026, to be committed as a decision record, and that pack review must enforce them. No check for these ceilings was found in `tools/`, `packs/` or `contracts/` by grep.

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- The loader invents no number: choosing a ceiling is a policy decision (REQ-AGT-005, AGENT-16). Contract changes follow AGENT-15 (version bump, migration note, regenerated models).
- `contracts/` and `packs/` are protected paths (CODEOWNERS).

## What it needs

- A decision record for the ceilings (the earlier README says it is to be committed; not found here); a pack-review check that enforces them; a caller in the composition root.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| execution/breaker | consumes `Limits` | [services/core/execution/breaker/README.md](../breaker/README.md) |
| execution/recovery | uses the dispatch budget value | [services/core/execution/recovery/README.md](../recovery/README.md) |
| contracts | the v1 schema and fixtures | [contracts](../../../../contracts) |
| packs | the pack's limits file | [packs](../../../../packs) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./execution/limits/` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). 

## Sources and gaps

- Read: earlier README (kept, shortened), `doc.go`, `limits.go` heads, importer grep, contract and pack file presence.
- Not recorded: whether the Founders' 8 Nov instruction is now a decision record.
