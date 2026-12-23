# benchmark/hostility_proxy/internal/numbers

Date: 2026-12-06 · Status: built Go package with tests; part of the hostility proxy

## What this is for
Rewrites the partner sandbox's test account numbers (ten digits starting 9999) to stable synthetic numbers before the system under test sees them, and back when it sends one. Otherwise the system could learn that a given test number means "will be reversed" and the environment would stop forcing a real investigation.

## Tasks and requirements
- ENV-09 – Hostility proxy – Done per tasks.csv (REQ-ENV-005, REQ-ENV-004, REQ-ENV-006).
- REQ-ENV-005; DEC-2026-10-12 D4.

## What is done
`numbers.go`: `Mapper` (`New`, `Synthetic`, `Real`, `RewriteText`), `IsTestNumber`, `ContainsTestNumber`, `Direction`, `Stats`. A keyed, stateless bijection (8-round Feistel over two five-digit halves with HMAC-SHA-256), cycle-walked off the 9999 block. `numbers_test.go`.

## What is not done
About 1 in 10,000 ordinary ten-digit numbers is also a synthetic number; this is inherent to a stateless scheme (package comment).

## Blockers and constraints
- The key comes from a file at start; nothing is generated into the repository. Only runs of exactly ten digits are touched.
- A leaked test number in a response makes the proxy refuse it (a counter that must stay 0).
- Go standard library only (AGENT-14); no `any` shortcuts in domain code (AGENTS section 7). Internal package: importable only inside this module.

## What it needs
The rest of the proxy module; no external service.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| internal/proxy | Applies the mapper in both directions | [README](../proxy/README.md) |
| internal (index) | Parent index | [README](../README.md) |
| CI | Build and test workflow | [hostility-proxy.yml](../../../../.github/workflows/hostility-proxy.yml) |

## How to run its tests
`make env-proxy-test` (Makefile), or `cd benchmark/hostility_proxy && go test -race ./internal/numbers/...`.

## Sources and gaps
Read: `numbers.go` package comment and exported names, the test file name, the proxy README. Not recorded: a test count or coverage figure.
