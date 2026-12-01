# Status · OPS-62 · re-point the vendored copies to docs 59b29f2 (main red on docs-drift)

## State
- Done in this pull request: the five vendored copies re-pointed to docs commit `59b29f2` (docs#256: A794 to A798, the AGENTS §15 lesson on rapid `.fail` files) with `tools/vendor/repoint_docs.py`.

## Messages
None.

# Session 2026-11-29 · OPS-62

## Session summary
- What changed (PR links): see the pull request that carries this file.
- Why: main red on `docs-drift` after docs#256 merged (the docs original wins on any difference).
- Risks, and how they are contained: copies only; the vendor tests pass.
- Tests added (REQ, INV, US or EC IDs): none. Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none. Re-point again whenever a docs pull request changes a vendored file.
- Open questions (owner): none.
- Files to read first: `tools/vendor/repoint_docs.py`.
- Do not touch: the copies' bodies by hand.
