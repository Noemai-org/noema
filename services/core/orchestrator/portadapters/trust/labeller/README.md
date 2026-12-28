# services/core/orchestrator/portadapters/trust/labeller

Date: 2026-12-06 · Status: built, tested; not imported by non-test code outside its folder

## What this is for

The candidate labelling port of the Trust Candidates adapter. It renders the pack's own text templates over the fields a candidate has, and shows the recipient by its ordinal (for example "cp_2" is 2), never by name. The words, order and currency exponents come from the pack; the package holds none, and an unknown placeholder is a refusal.

## Tasks and requirements

- No task ID found in tasks.csv, status/ or the code for this folder. The package comment cites REQ-AMB-004, AGENT-13, AGENT-16, INV-14 and rulings A676, A778 D1.

## What is done

- `labeller.go`: `New(Config)` and `Labeller.Label(candidate)`. Allowed attributes: amount_minor, currency, occurred_at, account_last4, direction, counterparty_ordinal. A time is written in the pack's zone and layout (the year only when it is not this year's) and an amount with the pack's grouping, without a minor part of zero (`Config.Local`, A1972). A candidate without the other party's last four digits gets `FallbackTemplate` and no such attribute; a display that shows them with no fallback is refused at start (AMB-03).
- `labeller_test.go`: recipient shown by ordinal and no long digit run; configuration with an unknown placeholder or no exponent is refused; a candidate the templates cannot render is refused.

## What is not done

- No non-test import found outside this folder (search in `services/core`); it is not wired into the composition. The Candidates section of [`../README.md`](../README.md) (folded in from the former `README-candidates.md`, A973) still says the labelling port is "not built"; that text dates from 2026-11-18.

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- No digit run over the configured limit and no name in a label (AGENT-13); no default for a setting (AGENT-16).

## What it needs

- Pack templates and exponents passed in `Config`; a composition step; the Candidates adapter to call it.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust adapters | the Candidates adapter that needs a labeller | [services/core/orchestrator/portadapters/trust](..) |
| ranker | sibling port: scores candidates | [services/core/orchestrator/portadapters/trust/ranker](../ranker) |
| candidates notes | the Candidates adapter's notes, now the last section of the parent README (A973) | [services/core/orchestrator/portadapters/trust/README.md](../README.md) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/portadapters/trust/labeller/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: `labeller.go` package comment, test names.
