# PCK-07 pack handoff route (A531): state

State: PR open; see the session section below.

# Session 2026-11-23 WAT · PCK-07

## Session summary
- What changed (PR links): the PR of branch `feat/PCK-07-handoff-route`. `pack.v1` optional `handoff_routes`; the fintech pack routes `NO_RUNNABLE_CAPABILITY` to `PAYMENTS_OPERATIONS` for every node; packcheck check `routing` covers it; manifest pin re-pinned.
- Why: A531 (interim, relayed, not yet committed): the pack declares the handoff route that `Handoffs.Routed` (noema#896) answers from.
- Risks, and how they are contained: additive and optional; a pack without the member routes nothing and Trust answers UNKNOWN as before. The queue choice is a default (see the PR), not derived from a document.
- Tests added (REQ-TRU-004, REQ-AG-002; INV-16): `HandoffRoutes` in `tools/packcheck/test_packcheck.py`; contract fixtures for the schema.
- Regression cases added: the same tests.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: EL's adapter answers `Routed(tenant, node, reason)` from `pack.handoff_routes` (a route matches when its `reason_code` equals the reason and its `intent_nodes` is absent or holds the node); the orchestrator raises the alert on the reason.
- Open questions (Founders): the queue for `NO_RUNNABLE_CAPABILITY` (PAYMENTS_OPERATIONS chosen as the smallest safe default).
- Files to read first: `contracts/schemas/pack.v1.json`, `tools/packcheck/checks.py` (`check_handoff_routes`).
- Do not touch: `trust/intake`.

## 10 Dec 2026, Voice Engineer (V): PCK-07 · E, model service domain-blind (noema#1470)
- What changed: `NormalisedSlots` and `CandidateQuery` are maps keyed by the pack's slot names; the normaliser reads the proposed node's slots from the catalogue; the one-slot-per-type limit in the assembler is gone; voice, study and noise parameters are in `benchmark/voice/`, speech provider data in `deploy/speech/`, no value changed; comments and docstrings reworded.
- Neutrality guard (noema#1185's script and baseline), `services/model`: 53 files / 283 hits before, 44 / 250 after.
- Not done: prompt strings that still say "customer" (changing them changes model behaviour and the recordings); resolution features and `account_last4` from the pack (a contract field); `explanation-facts.v3` (separate PR, A1079); the acct pack run (after noema#1170 merges).
- Next: shrink the baseline once noema#1185 merges.

# Session 2026-12-10 11:00 WAT · PCK-07 (C2 neutrality PR: A2, A8/D1, B, C, D)

## Session summary
- What changed (PR links): the PR of branch `feat/PCK-07-neutrality-c2`, stacked on #1183 (A7). A2: `anchor.LoadConfig(data, packID)` takes the pack id from the caller. A8/D1: `enums.v3` and the four classification names in `trust/reconcile`, with one alias table for the old names. B: `MaskAccountNumbers` becomes `MaskIdentifiers`; the session principal kind is `end_user` with one Record mapping (`record/chain/principal_kind.go`); `evidence/recipientmatch` becomes `evidence/partymatch`; finality and exposure are a magnitude in a unit. C: migration 0063 adds `unit` to the exposure tables. D: `record-event.v5`, `scorecard-view.v2`, and characterization tests that pin the currency gates to `contracts/currencies.json`.
- Why: A1048 to A1077 (DEC-2026-12-09-horizontal-neutrality); register rows A2, A8, B, C, D; no behaviour change.
- Risks, and how they are contained: the write paths still emit the old stored names where a merged contract lists only them (`StoredName`, `StoredKind`), so no hashed byte changes. 0063 drops and recreates five SQL functions with neutral names (an independent role reads it, A685); an upgrade test seeds rows at 0062 and checks every one after 0063.
- Tests added (INV-14, REQ-STM-002, REQ-EXE-009, REQ-AUD-001): see the PR body.
- Regression cases added: the alias, `StoredName`, `StoredKind` and 0063 upgrade tests.
- Debt entries: none. Conflicts raised: five, in the PR body (v5 signing label; the currency source of truth, A905 against A1068; the write path held at old names; the role wire value `customer`; `scoped_to_authenticated_customer`).

## Pre-work for the next agent
- Exact next step: renumber 0063 to the next free number at merge time (file name, migrations README, the test pin); retarget the PR to `main` after #1183 merges.
- Open questions (Architect): the five conflicts; the owners of `context-snapshot.v2`, `recon-rule-set.v2`, `trust-limits.v4`, `reconstruction.v4`, `pack.v3`, `integration-contract.v3`, and of the `actors.json` mock names.
- Files to read first: `trust/reconcile/legacy_names.go`, `record/chain/principal_kind.go`, `migrations/0063_exposure_unit.sql` (header), `contracts/README.md` (the 10 Dec 2026 sections).
- Do not touch: merged migrations, record-event v1 to v4, enums v1 and v2, money v1 and v2, `packs/`.
