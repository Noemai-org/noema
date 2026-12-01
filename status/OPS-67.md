# Status · OPS-67 · re-point the vendored copies to docs 47a8747 (main red on docs-drift and contracts)

## State
- Done in this pull request: the five vendored copies re-pointed to docs commit `47a8747` (docs#259: `MISSING_SLOT` added to the state registry's core reason codes, [REC] on the terms of A795). The registry copy now lists the code the contract schema already carries, so `docs-drift` (copy equals original) and `contracts` (registry equals schema) both hold. Supersedes noema#1130, which removed the token and would have failed `contracts`.

## Messages
None.

# Session 2026-12-01 · OPS-67

## Session summary
- What changed (PR links): see the pull request that carries this file.
- Why: main red on `docs-drift` after noema#1119 edited a vendored copy; the docs original now carries the code (docs#259).
- Risks, and how they are contained: copies only; `repoint_docs.py --check`, the vendor tests and `make contracts-validate` pass locally.
- Tests added (REQ, INV, US or EC IDs): none. Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none. A vendored file is never edited in noema; change the docs original and re-point.
- Open questions (owner): whether both founders confirm `MISSING_SLOT` in the registry (the [REC] label stays until they do).
- Files to read first: `tools/vendor/README.md`.
- Do not touch: the copies' bodies by hand.
