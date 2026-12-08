# tools/lint/golint

Date: 2026-12-06 · Status: built; the Go half of the architecture lint (a small Go command, no external modules)

## What this is for

`golint` reads the Go sources under `services/core` of a tree and prints a JSON list of rule violations. It parses with `go/parser` and walks with `go/ast`, so it needs no module download and works on a canary tree that is not a buildable module. It always exits 0; the Python harness [`../run.py`](../run.py) reads the JSON and decides pass or fail. You rarely run it by hand: `make arch-lint` does.

## Tasks and requirements

- PLT-03 – tools/lint: import boundaries, clock, money, mocks, benchmark branches, manifests – tasks.csv says Done
- CON-05 – Money lint – tasks.csv says In review
- SoT section 51 and REQ-OPS-003 (cited in `main.go`); DEC-2026-10-20 (sub-package rules, cited in `subpackages.go`); noema#553 and noema#628 (crash hook, in the rule table of the parent README).
- No other task ID found in tasks.csv, status/ or the code for the sub-package rules.

## What is done

| File | What it holds |
|---|---|
| `main.go` | Command entry; walks the tree, parses files, prints violations as JSON |
| `rules.go` | Core rules (clock, money, benchmark branches, imports of the decision areas, and so on) |
| `subpackages.go` | Sub-package rules (verifier independence, predicate purity, candidates API shape, decision and grant construction, crash hook) |
| `imports.go` | In-module import graph, followed transitively |
| `manifests.go` | `go.mod` checks (provider SDK in the core manifest) |
| `terms.go` | Forbidden-term matching on identifiers and string literals, comments excluded |
| `terms_test.go`, `crash_hook_test.go` | Go unit tests |

The rule list and their wording are in the parent [README](../README.md).

## What is not done

No TODO found in the Go files. Rules the Python side owns (model service, SQL, Dockerfile) are not here.

## Blockers and constraints

- `tools/lint/` is a protected path (`.github/CODEOWNERS`, both founders).
- Standard library only; no new dependency without an [OPEN] entry (AGENT-14). `go.mod` names Go 1.24.
- Comments are never scanned for forbidden terms.

## What it needs

Nothing outstanding.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `tools/lint/run.py` | Calls this command and decides the result | [run.py](../run.py) |
| `tools/lint` | Parent: rule table and decisions | [README](../README.md) |
| Canaries | Trees it must fail on | [canaries/README.md](../canaries/README.md) |
| `services/core` | The tree it lints | [services/core](../../../services/core) |
| `arch-lint.yml` | CI that runs the Go tests and the lint | [arch-lint.yml](../../../.github/workflows/arch-lint.yml) |

## How to run its tests

`(cd tools/lint/golint && go vet ./... && go test ./...)` (from `arch-lint.yml`). I did not run it.

## Sources and gaps

Read: `main.go` header and `subpackages.go` header, the file list, the parent README, `arch-lint.yml`. I did not read every rule body; the per-file descriptions above come from file names and headers.
