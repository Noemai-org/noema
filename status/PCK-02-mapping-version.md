# PCK-02: the core's tests read the mapping's version from the pack

## State
In review. Tests and one tests-only helper; no production code changes. SYNTHETIC data only.

# Session 2026-12-24 17:35 WAT · PCK-02

## Session summary
- What changed: nine core test files wrote or assumed the pack's mapping version down (`fin.map.v1@5`). They now read it from the pack's own manifest through `services/core/internal/packpin`. One content hash was over the shipped mapping; it is now over a frozen copy (`orchestrator/portadapters/trust/testdata/mapping_golden.json`, byte for byte version 5), so the hash itself does not change.
- Why: a pull request may not change a pack and the core together (A1053), and any new version of the mapping made these tests fail. The proposed values (A1965's reversal row) need a new version.
- Risks, and how they are contained: a wrong version in the pack is still caught, because `tools/packcheck` pins the version and the digest of the file and of the manifest.
- Tests added: `packpin_test.go` (REQ-PCK-001, INV-21): the identity is the manifest's own; a missing, broken or silent manifest gives none.
- Regression cases added: none. No behaviour changes, so there is no red commit; the proof is the run on a version 6 pack below.
- Debt entries: none.
- Conflicts raised: none.

## Adversarial QA
- With the shipped pack (version 5) and with a scratch copy that carries the proposed version 6: the changed packages pass on both. Before this change they fail on version 6.
- Weakened test: none. The two refusals that spelled the identity with a space before or after now build it from the manifest's identity; every other wrong identity is still a literal.

## Pre-work for the next agent
- Exact next step: merge before the pull request of the proposed pack values.
- Open questions (owner): none.
- Files to read first: `services/core/internal/packpin/packpin.go`.
- Do not touch: the frozen copy; it changes only with the hash.
- 25 Dec 2026: the full run of the combined copy (pack rule set 4) found two more places tied to version 3: the corpus test pinned `R1@3`, and the evidence database test read the live rule set beside a frozen mapping. The first takes the version from the rule set; the second reads a frozen copy of both (`testdata/rules_golden.json`).
