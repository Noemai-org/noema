# Session 2026-12-05 · PCK-07 · the neutrality guards (IL)

## Session summary
- What changed (PR links): `tools/ci/neutrality_guard.py` with its config `tools/ci/neutrality_guard.json` and 11 behaviour tests; two steps in `safeguards.yml` (the tests, and the guard itself). Red first: commit `19e355eb` holds the tests and no guard.
- Why: REQ-TST-011, INV-14, A850, A860: report-only from Sat 5 Dec, blocking from Tue 8 Dec.
- What it checks, by behaviour (it keeps no list of domain words; a test fails if its source names one): its vocabulary is every pack id and every namespaced identifier the packs of the scanned tree hold. Findings: a pack-id literal in non-test code (Go, Python); a classification set (three or more different pack identifiers within eight lines); a domain enum (an `enum` of a contract or an `IN (...)` of a migration with two or more pack identifiers); a forbidden import (a Go file outside the composition and the connector layer imports a connector-layer package); an executable file in a pack. Comments, docstrings, tests, `testdata` and generated files are not code.
- The mode is a date in the config, `blocking_from` (2026-12-08): before it the guard exits 0, from it a finding exits 1. Moving that date is a data change. The plan row says the blocking switch is "a dated change on Wed 23 Dec"; the Founder's order of 5 Dec and A860 say Tue 8 Dec; I set 8 Dec as ordered and the Steward reconciles the plan text.
- Today on `main` (report-only): 16 findings, 11 forbidden imports (the evidence and execution packages import `services/core/adapters`), 4 pack-id literals and 1 classification set (`execution/bridge/dispatch.go`).
- Tests added (REQ-TST-011; INV-14): 11 in `tools/ci/test_neutrality_guard.py` (the vocabulary from the packs, a neutral tree, each finding kind, the exemptions, the import rule and its allowed importers, packs as data, no word list in the guard, the mode and the exit codes); 13 hand mutants of the guard, all killed.
- Debt entries: none. Conflicts raised: none.
- Open (AGENT-02): the PERD names "a forbidden import of an L3 package" and no document I can read defines L3. I read it as the connector layer, `services/core/adapters` (INV-14: "domain connectors sit in their own layer and are reached through generic ports"), importable only from the composition (`cmd/`) and itself. EL or the Architect confirms or replaces the layer paths in the config; the 11 findings depend on it.

## Pre-work for the next agent
- Exact next step: EL reads the 16 findings and says which are real (the evidence and execution packages, the dispatch table) and which the config should exempt; the fixes are the N-packages (A850), not this PR.
- Do not touch: `neutrality_guard.json`'s `blocking_from` without the Founder's order.
