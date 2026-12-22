# STM-01: compose trust.Candidates and trust.Ownership (A935)

# Session 2026-12-09 · STM-01 · IL

## Session summary
- What changed: `cmd/core` builds both adapters over one principal-scoped read port, fed by the stand-in; both adapters now accept candidates-response.v2; the bench stack names the currency table.
- Why: `/readyz` named `trust.Candidates` and `trust.Ownership`; A935 reads them over the evidence port's source.
- Risks, and how they are contained: Candidates offers nothing until the conflict below is decided (Trust then has no option to ask about, never a wrong one).
- Tests added: `cmd/core/compose_candidates_test.go` (REQ-CTX-006, REQ-AMB-003, REQ-AMB-004; INV-11, INV-12, INV-19).
- Conflicts raised: the recipient match (on the pull request).

## Pre-work for the next agent
- Exact next step: decide the conflict; then the ENV-26 source behind the same port, after G1.
- Open questions (owner): the recipient match (EL, Architect); the ownership read covers all history and is refused above 20 transactions (EL).
- Files to read first: `compose_candidates.go`, `orchestrator/portadapters/trust/candidates.go`.
- Do not touch: `synthetic/standin`.
