# Status · OPS-65 · re-point the vendored copies to docs 1130264 (main red on docs-drift)

## State
- Done in this pull request: the five vendored copies re-pointed to docs commit `1130264` with `tools/vendor/repoint_docs.py`. `contracts/state-registry.md` goes back to the docs original: noema#1119 (CON-05) had added `MISSING_SLOT` to the reason-code row of the vendored copy, and the docs original does not carry it, so `docs-drift` on `main` failed (the docs original wins, AGENTS §2 and §16).
- **Open, for the Architect (not decided here):** the docs registry says "It adds no values. Every value is spelled exactly as in the SoT", and `MISSING_SLOT` (A795 item 2, additive, both Founders) is not in the SoT. Either the SoT's core reason-code list gains it (a Founders' SoT version) and the registry follows, or the registry stays as it is. The contract schema, Trust's list and the generated types in #1119 are untouched by this PR.

## Messages
None.

# Session 2026-12-01 · OPS-65

## Session summary
- What changed (PR links): see the pull request that carries this file.
- Why: main red on `docs-drift` (noema#1119 edited a vendored copy by hand; the docs original wins).
- Risks, and how they are contained: copies only; `go test ./internal/contracts/... ./trust/decide/...` and the vendor tests pass without the registry row.
- Tests added (REQ, INV, US or EC IDs): none. Regression cases added: none. Debt entries: none. Conflicts raised: the MISSING_SLOT row above.

## Pre-work for the next agent
- Exact next step: none for the copies. A vendored file is never edited in noema; change the docs original and re-point.
- Open questions (owner): whether the SoT's core reason-code list gains MISSING_SLOT (Architect, both Founders).
- Files to read first: `tools/vendor/README.md`.
- Do not touch: the copies' bodies by hand.
