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
