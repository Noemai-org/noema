# PGE-02 · the Principal's page, connecting an agent (design v3.3 sections 8.3 and 8.6)

# Session 2026-12-31 · HO · the five contracts

## Audit (AGENTS 3a, 3b)
| Item | On `main` or an open branch | Missing |
|---|---|---|
| Connection request, consent view and choice, connection state, control | none (searched `contracts/schemas` and open pull requests by title) | built here (stacked on [noema#2091](https://github.com/Noemai-org/noema/pull/2091)) |
| Standing permission narrow or withdraw | `standing-permission-change.v1` in noema#2091 | merged into this branch, not rebuilt |
| Routes, storage, Record event of a connection | none | not built yet |
| Pages (consent screen, My agents) | registry and copy in noema#2074; design pack in [noema#2064](https://github.com/Noemai-org/noema/pull/2064) | not rendered yet |
Overlap: only noema#2091 (same contracts folder, different files). Stacked on it.

## Session summary
- What changed: five schemas, 22 fixtures (valid and invalid), regenerated models, INVENTORY rows, README section.
- Checks run: contract validator (all pass), `codegen --check`, `shape_refusals --check`.
- Hand mutants of the schemas (each caught by an invalid fixture): preselected choice, Change not asking every time, Sensitive without stronger sign-in, a delegation member, agent text, resume without proof, pause with proof, a principal in the body.
- Not done: routes, the Record event, pages, E5, E8, E10, E19, E26, E27 and the journey. Two [OPEN] entries (subject mapping; reconnect after a key change) go in a `docs` PR.

## Pre-work for the next agent
- Exact next step: the routes under the person origin, test first; the session supplies identity only (INV-12).
- Do not touch: `confirmation-answer.v1`, `approval-packet*`.
