# PCK-07 pack handoff route (A531): state

State: PR open; see the session sections below (the neutrality session of 2026-12-10 is the latest).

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

# Session 2026-12-10 01:30 WAT · PCK-07 (neutrality findings A1, A3, A4, D7; A1077)

## Session summary
- What changed (PR links): the PR of branch `feat/PCK-07-neutrality-a1-a3-a4-d7`, STACKED ON #1169. (A1) `execution/bridge` dispatches and revalidates by archetype: `Dispatcher` and `Revalidator` resolve the capability id through the pack's `ports.Bindings` and name no capability id, parameter or fact; `cmd/core` takes the route capability from the bindings (ROUTE_WORK_ITEM). (A3, A4) the new `services/core/ports` holds the generic vocabulary and ports (`ActionConnector`, `TargetRecordReader`, `SourceReader`, `Scope`, `Provenance`, `ReadError`, the transport classes); the mock-case parameters, revalidation reads and read-back move into `adapters/synthetic_tushe.CaseConnector`; the evidence layer imports `ports` for the generic read vocabulary. The grantdrill identifiers are data (`cmd/grantdrill/neutral_fixture.json`). (D7) `integration-contract.v3` carries the consequence classes; `ports.ClassTable` and `ports.NewBindings` make a capability with no class, or of class ORIGINATES_VALUE_TRANSFER, unbindable.
- Why: DEC-2026-12-09-horizontal-neutrality, rulings A1050, A1051, A1052, A1071 (D5), A1073 (D7), A1076, A1077.
- Risks, and how they are contained: the case-handling code moved without a change of behaviour; the bridge tests of before the move run unchanged in their assertions over the new composition (`execution/bridge/*_test.go`), and `archetype_test.go` proves the new dispatch with a pack that has other ids. The domain read types (`adapters/fin.go`, the case and evidence record types) stay in package `adapters` for now: `evidence/portread` and `evidence/candidates_api` still consume them, and moving them is A5 (EL, #1169), which gives the evidence layer `SourceReader`. Moving them first would only rename the import that the neutrality guard counts.
- Tests added (REQ-CAP-002, REQ-EXE-003, REQ-EXE-006; INV-05, INV-14): `ports/ports_test.go`, `ports/classes_test.go`, `execution/bridge/archetype_test.go`, `cmd/core/wire_worker_ports_test.go` (route capability), `tools/contracts/test_pck07_integration_contract_v3.py`.
- Regression cases added: the equivalence guard is the existing bridge, adapter and end-to-end tests, unchanged in assertion.
- Debt entries: none new. The domain read types still in `adapters` are named in the PR body, with the owner (EL, A5).
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: (1) EL (A5): move `evidence/portread` and `evidence/candidates_api` onto `ports.SourceReader`, then move `adapters/fin.go` and the case and evidence record types of `adapters/case.go` into `adapters/synthetic_tushe` (a mechanical move once nothing outside the connector layer names them). (2) IL: the neutrality guard's baseline file, then take the findings this PR closed out of it. (3) The pack binds its capability ids to archetypes in `pack.v3` (IL): replace `synthetic_tushe.FixtureBindings` in the composition with the pack's own binding, and build the bindings from the class table of the partner's `integration-contract.v3`. (4) Wire `bridge.ConnectorSite` in `cmd/core` (the Dispatcher and Revalidator composition is still the named gap EXE-16).
- Open questions (Founders): the [OPEN] entries listed in the PR body: where the archetype binding lives until `pack.v3`; the third class NO_VALUE_TRANSFER; the three renamed members of `integration-contract.v3`; the `ports` package name.
- Files to read first: `services/core/ports/`, `services/core/adapters/synthetic_tushe/connector.go`, `services/core/execution/bridge/`, `contracts/schemas/integration-contract.v3.json`.
- Do not touch: `record/anchor/config.go` (REC owner; one pack id literal remains there, not in this PR's allowlist).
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

# Session 2026-12-10 18:05 WAT · PCK-07 (merge of main into #1464, A1122 item 3)

## Session summary
- What changed (PR links): noemai-org/noema#1464 merged `origin/main` (c119ef2c4) with a merge commit, no rebase. The 42 MB `services/core/core` binary that came in with #1466 (STM-01 `22198efd`) is removed; the PR is squash-merge only.
- Why: main moved the verifier to `TargetReader` (OUT-07) and the explanation facts to pack-sourced units, formats and `string` locales (PCK-07 · E).
- What the merge changed in code: `evidence/caseread` implements `verifier.TargetReader` and names its entity (`caseread.Entity`), which `cmd/core` gives the verifier as `TargetEntity` (the core names none; the verifier refuses a pack whose scope lacks it). The explainer composition takes units and the locale formats from pack.v2 (`units`, `locale_formats`); the fact kinds and the suffix word have no pack member yet, so they are a named gap (`explainer: fact kinds and suffix word`) until a `Words` seam or the pack.v3 binding gives them (AGENT-16).
- Risks, and how they are contained: the production pack (schema 1.0) has no `units` or `locale_formats`, so the explainer is a named gap in /readyz (`explainer: pack units and locale formats`), never a default.
- Tests added (REQ, INV, US or EC IDs): updated `TestTheExplainerIsBuiltWhenEveryInputIsGiven`, `TestEveryMissingInputIsNamedAndNothingStandsInForIt`, the caseread query/page tests (REQ-VER-001, INV-19, INV-14).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after #1467 (pack.v3) merges, bind the fact kinds and the suffix word from the pack and drop the `Words` seam; after #1466 merges, move caseread under `adapters/<target>/` (A1085).
- Files to read first: `cmd/core/compose_explainer.go`, `cmd/core/compose_verifier.go`, `evidence/caseread/caseread.go`.
- Do not touch: record-event v4 (#1474).
