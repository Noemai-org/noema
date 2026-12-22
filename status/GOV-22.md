# Status · GOV-22 (Session A) · vendored-copy drift guard

> **Note, 31 Oct 2026 (Repo Steward; founder decision: the plan ID is the authority).** Plan row GOV-22 is branch protection, which this file does not describe. The work described here (the `docs-drift` guard and `repoint_docs.py`, REQ-OPS-005) is the current task OPS-07. The text below is unchanged.

Updated 2026-10-24.

## State
- Merged: the daily `docs-drift` workflow (read-only `DOCS_READ_TOKEN`), the secret-name check, `repoint_docs.py` (header and body), and `test_repoint_bodies.py` (#56). `docs-drift` is green at `48f93f7`.
- Governing requirement: REQ-OPS-005 (PERD v1.15).

## Open
- OD-P-68: automating the re-point (proposal, not built).

## Messages
See `status/OPS-07.md`.

# Session 2026-12-22 18:00 WAT · GOV-22 (re-point for docs IO-03)

Done by the Integration Owner for `Noemai-org/docs` PR IO-03 (stacked on docs#417), because REQ-OPS-005 says a docs change touching vendored text carries the matching re-point in the same change set.

## 3a audit

| done_when item (re-point of vendored copies) | `main` | Missing |
|---|---|---|
| `AGENTS.md` copy equals the docs original | Copy of docs commit `a3da205` | Re-point to docs `1322d38` (arms line removed, signing bullet, key row, voice row) |
| `CLAUDE.md`, `contracts/state-registry.md`, `contracts/perd-32-2-event-types.md`, `perd-28-2-state-machine.md` | Match their originals | Header commit only |

## 3b overlap check

`git diff origin/main...origin/<branch>` for the five paths across the open noema PRs: none of the BEN-39 stack (#1575 to #1597) or other open PRs lists these five files. No overlap.

## Session summary

- What changed: ran `python3 tools/vendor/repoint_docs.py --docs /home/user/docs` on docs branch `docs/IO-03-agents-md-v5-1` (clean checkout, head `1322d38`). No hand edit.
- Why: REQ-OPS-005; the docs original wins.
- Risks: the docs commit is on an unmerged branch. The daily `docs-drift` check uses `--ignore-commit`, so the header commit alone is not drift. Do not merge this before the docs PR merges; after it merges, re-run the script if the header must name the merge commit.
- Tests: `python3 -m unittest tools.vendor.test_repoint_docs tools.vendor.test_drift_guard`.
- Debt entries: none. Conflicts raised: the A111 block of docs#417 applies.

## Pre-work for the next agent

- Exact next step: after docs IO-03 merges, re-run `repoint_docs.py` against docs `main` and push only if it reports a difference.
- Do not touch: the BEN-39 stack.
