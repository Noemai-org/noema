# services/core/orchestrator/portadapters/trust/ranker

Date: 2026-12-06 · Status: built, tested; not imported by non-test code outside its folder

## What this is for

The candidate ranking port of the Trust Candidates adapter. `New(pack)` reads the ranking weights, amount tolerance and time tolerance from the verified pack bytes; `Rank` scores candidates of `candidates-response.v2` in basis points, over `platform/candidaterank` (one definition of the score).

## Tasks and requirements

- The old README names STM-01 as the task (Done per tasks.csv). `status/TRU-15-candidate-ranker.md` describes the ranker as "TRU-15", but tasks.csv TRU-15 is "N2 · Approval evidence" (Unassessed), a different item.
- REQ-AMB-003, REQ-AMB-002; INV-01, INV-14, INV-21, AGENT-16.

## What is done

- `ranker.go`, `ranker_test.go`.

## What is not done

- `type_direction` scores 0 because the candidate search carries no expected direction; whether it should is a decision listed in the PR (old note).
- Not wired: no non-test import outside the folder.

## Blockers and constraints

- No industry or country term in code in `services/core` (INV-14, AGENT-04). The four powers stay separate (BD-05, AGENT-22); `trust`, `execution` and `outcome` internals are not imported across (SoT section 51, `arch-lint.yml`). Tenant and principal come only from the authenticated session (INV-12). `.github/CODEOWNERS` has no line for this folder; a PR that also touches `contracts/`, `packs/` or `AGENTS.md` is Tier 1 (AGENTS.md section 11).

## What it needs

- A decision on `type_direction`; a composition step in the Candidates adapter.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| platform/candidaterank | the score definition | [services/core/platform/candidaterank](../../../../platform/candidaterank) |
| trust adapters | Candidates adapter | [services/core/orchestrator/portadapters/trust](..) |
| labeller | sibling labelling port | [services/core/orchestrator/portadapters/trust/labeller](../labeller) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test -race ./orchestrator/portadapters/trust/ranker/`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: old README, `status/TRU-15-candidate-ranker.md` head, importer search.
- Contradiction: the ID TRU-15 in status/ and in tasks.csv name different things.

## Earlier notes (kept from earlier sessions)

The candidate ranking port of the Trust Candidates adapter. `New(pack)` reads `understanding.ranking` (exact decimal weights, the amount tolerance ratio, the time tolerance in seconds) from the
verified pack's bytes; `Rank` scores candidates of `candidates-response.v2` in basis points over `platform/candidaterank` (one definition of the score, A797), with the temporal gap rounded up to whole seconds.

- `type_direction` scores 0 because `trustport.CandidateSearch` carries no expected direction: a feature with nothing to compare can only lower a score. Whether the search should carry one is a decision (listed in the PR).
- Tests: `cd services/core && go test -race ./orchestrator/portadapters/trust/ranker/`
