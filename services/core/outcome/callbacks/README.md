# services/core/outcome/callbacks

Date: 2026-12-06 · Status: empty boundary package (`doc.go` only)

## What this is for

This package is reserved for signed `outcome.updated` callbacks: one per final verdict, deduplicated by event ID, with bounded retry, sent only to allow-listed targets. Nothing is built in it.

## Tasks and requirements

- OUT-05 – outcome.updated callbacks: exactly one per final verdict – tasks.csv says Backlog (blocked: true)
- SEC-05 – Egress control and callback safety: allowlisted callback hosts, HMAC-signed bodies, no redirects followed – tasks.csv says Done
- PERD REQs in `doc.go`: REQ-VER-005, REQ-API-006, REQ-SEC-009.

## What is done

- `doc.go` states the boundary: may import `platform/*` and `internal/contracts`; must never call a host that is not on the allow-list, send an unsigned event, retry beyond the budget or leak unmasked data.
- The egress allow-list lives in `platform/egress` (SEC-05 is Done in tasks.csv).

## What is not done

- No Go code beyond `doc.go`. OUT-05 is Backlog (blocked true) in tasks.csv. No importer.

## Blockers and constraints

- The import rules in `outcome/doc.go`: Outcome may import `platform/*`, `internal/contracts` and `evidence` for its own reads; it must never import `trust` or `execution` internals, a model or provider client (INV-01, SoT §51). The verifier must not import anything under `trust/` or `evidence/` (the verifier-independence lint, INV-04). The CI check is `arch-lint.yml`.
- Callback bodies are HMAC-signed and hosts are allow-listed (REQ-SEC-009). Mask account data in every payload (AGENT-13).

## What it needs

- OUT-05 to start; a decision on the callback signing key handling.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| platform/egress | allow-list and egress control | [services/core/platform/egress](../../platform/egress) |
| outcome/verifier | produces the final verdicts | [services/core/outcome/verifier/README.md](../verifier/README.md) |
| Outcome root | parent | [services/core/outcome/README.md](../README.md) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

No test command found (no tests in this package).

## Sources and gaps

- Read: `doc.go`, importer grep, tasks.csv.
- Not recorded: a schedule for OUT-05.
