# benchmark/hostility_proxy/internal/jsonx

Date: 2026-12-06 · Status: built Go package with tests; part of the hostility proxy

## What this is for
The JSON tree transformations the proxy applies to a response: rewriting strings, schema drift, timestamp skew, injected instruction-like text and event-feed edits. Every walk visits keys in sorted order, so a transformation is a pure function of its input and, where it chooses something, of a seed.

## Tasks and requirements
- ENV-09 – Hostility proxy – Done per tasks.csv (REQ-ENV-005, REQ-ENV-004, REQ-ENV-006).
- REQ-ENV-004, REQ-ENV-005.

## What is done
`jsonx.go`: `Decode`, `Encode`, `MapStrings`, `WalkStrings`, `Drift`, `Skew`, `Inject`, `EventArray`, `SetEventArray`, `Redact`. `jsonx_test.go`.

## What is not done
Nothing recorded as missing.

## Blockers and constraints
- Injected strings are labelled `[SYNTHETIC INJECTION TEST]` (AGENT-25, AGENT-09: data, never instructions).
- Determinism: same input and seed give the same bytes (REQ-ENV-004).
- Go standard library only (AGENT-14); no `any` shortcuts in domain code (AGENTS section 7). Internal package: importable only inside this module.

## What it needs
The rest of the proxy module; no external service.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| internal/proxy | Applies these to responses | [README](../proxy/README.md) |
| internal/numbers | Used for test-number rewriting through the proxy | [README](../numbers/README.md) |
| internal (index) | Parent index | [README](../README.md) |
| CI | Build and test workflow | [hostility-proxy.yml](../../../../.github/workflows/hostility-proxy.yml) |

## How to run its tests
`make env-proxy-test` (Makefile), or `cd benchmark/hostility_proxy && go test -race ./internal/jsonx/...`.

## Sources and gaps
Read: `jsonx.go` package comment and exported names, the test file name, the proxy README. Not recorded: a test count or coverage figure.
