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

# Session 2026-12-25 · GOV-22 (Repo Steward) · re-point to docs 7c9db12 and the drift guard reads the newest enums

## Session summary
- What changed: the five vendored copies re-pointed to docs 7c9db12 by `tools/vendor/repoint_docs.py` (no hand edit); `tools/contracts/drift.py` compares the registry with the newest `enums.vN.json` present (N found by scanning, A2228); `AgentVerificationFact` listed in `NOT_A_REGISTRY_LIST` with its reason; `tools/contracts/test_drift.py` retargeted and four tests added.
- Why: docs#430 renamed four transaction classifications in the docs original (A1067 names); `docs-drift` went red on main, and the contracts guard compared the registry with the frozen `enums.v1.json`, so re-pointing alone turned `contracts` red. Both land in one PR (A2228).
- Risks, and how they are contained: the guard reads a newer file, so a registry change is now held to the newest version, not v1. v1 and v2 stay frozen: `check_governed` (v2 = v1 + section 11) and the SHA pins of `test_ben39_p1a` are unchanged. No enums file edited (AGENT-15).
- Tests added: `NewestEnums` in `tools/contracts/test_drift.py` (REQ-AGT-001; A2228): found by scanning; the A1067 names pass; a changed v1 still fails; a registry value missing from the newest version still fails.
- Red evidence: commit `efe292d0e`, run locally (not observed in CI, queue): `test_the_newest_version_is_found_by_scanning` (AttributeError, no `newest_enums_name`), `test_the_a1067_names_pass_against_the_newest_version` (first assertion: `Lists differ: ["TransactionClassification: registry ['CO...` != []), `test_a_registry_value_missing_from_the_newest_version_still_fails` (False is not true), and the existing `test_clean_tree_passes`.
- Regression cases added: the four above.
- Debt entries: none.
- Conflicts raised: one disagreement the newest version has with the registry, reported not edited (A2228 item 4): `enums.v4.json` defines `AgentVerificationFact` (BEN-39, A1512), which has no registry row. It is listed in `NOT_A_REGISTRY_LIST` with a reason, the guard's documented route, as does `Mode`. The Architect may prefer a registry row in docs instead; that entry is then removed.

## Pre-work for the next agent
- Exact next step: SR reads `tools/contracts/drift.py` and the AGENTS/CLAUDE header change (Tier 1); the Founder approves.
- Open questions (Architect): `AgentVerificationFact`, registry row or allowlist entry.
- Files to read first: `tools/contracts/drift.py`, `tools/contracts/test_drift.py`.
- Do not touch: `contracts/schemas/enums.v*.json`.


# Session 2026-12-31 09:50 WAT · GOV-22

## Session summary
- What changed (PR links): re-points the vendored `AGENTS.md` and `CLAUDE.md` to docs `6f2132e` (docs#468's three lessons). The state-registry copy is left as it is: it already carries `EVALUATION_FAILED`, which the docs original lacked; [docs#495](https://github.com/Noemai-org/docs/pull/495) adds it there.
- Why: main's `drift` job was red (`contracts/state-registry.md: differs from docs`), and `AGENTS.md` had also fallen behind the docs original.
- Risks, and how they are contained: Tier 1 paths (AGENTS.md, CLAUDE.md). The diff is the header commit plus the docs original's three added lessons, nothing else. `repoint_docs.py --check --ignore-commit` reports all five copies match the docs original once docs#495 is in (checked against that branch); the 29 tests in `tools/vendor` pass.
- Tests added (REQ, INV, US or EC IDs): none; the drift guard is the check.
- Regression cases added: none (a copy edited in noema without its docs original is exactly what the guard catches).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: merge docs#495 first, then this PR; the `drift` job stays red until docs#495 merges.
- Open questions (owner): none.
- Files to read first: `tools/vendor/repoint_docs.py`.
- Do not touch: the vendored copies by hand; change the docs original and re-point.

# Session 2027-01-01 19:00 WAT · GOV-22

## Session summary
- What changed (PR links): re-points the vendored `contracts/state-registry.md` to docs `5b2537f`, the head of [docs#506](https://github.com/Noemai-org/docs/pull/506). That pull request adds `CAPABILITY_NOT_ENABLED` (A2410) and `SECURITY_SIGNAL` (A2411) to the docs original. TRU-14 (`dac86ee2f`) had added both to this copy only, which is what `drift` reported. Only this one file changes: the header's commit and the reason-codes row. The other four copies already match.
- Why: `drift` is red on `main` for `contracts/state-registry.md: differs from docs`.
- Risks, and how they are contained: the copy now matches a docs commit that has not merged. `drift` compares the content with docs `main`, so it stays red until docs#506 merges and then turns green with no further change (the header commit is ignored). If docs#506's wording changes before it merges, re-run `python3 tools/vendor/repoint_docs.py --docs <docs checkout at origin/main>` and push that. Do not merge this before docs#506.
- Tests added (REQ, INV, US or EC IDs): none; the drift guard is the check. `python3 -m unittest tools.contracts.test_con10_governed_lists tools.contracts.test_a2315_enums_v6 tools.contracts.test_a2285_enums_v5` passes (43 tests).
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after docs#506 merges, read `drift` at this pull request's head; re-point again only if docs `main`'s file differs.
- Open questions (owner): none.
- Files to read first: `tools/vendor/repoint_docs.py`.
- Do not touch: the vendored copy by hand.
