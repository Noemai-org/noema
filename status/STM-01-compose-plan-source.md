# Session 2026-12-09 WAT · STM-01 (the plan source's production readers, stacked on #1292)

## Session summary
- What changed (PR: this branch, stacked on noema#1292): `cmd/core/compose_plansource_pg.go` (the SQL reader of the plan source's pins: the decision's own pins, the plan inputs of migration 0058 and the admitted intent the decision names by its hash, read as the tenant's own Execution login) and `cmd/core/compose_plansource_facts.go` (the step facts of a capability read from its descriptor v3: adapter binding, timeout, conditional flag and the `governed_write` member, with the governed-write flag set from the member and from nothing else).
- Why: the order of 9 Dec 2026 ("wire the execution plan source on a PR stacked on #1292 from the #1224 chain, setting GovernedWrite from the descriptor"); A917 (SQL pins reader), A943 and A984 (governed write from the descriptor), A868.
- Risks, and how they are contained: both readers fail closed with fixed text and no value. A missing stored row or admitted intent is an empty member, which the plan source refuses by name; a hash that names two admitted versions, a tenant with no pool, a context with no deadline, a descriptor with no timeout and a capability with no descriptor are errors. Neither reader is composed into `buildWritePath` here (see Not done), so the write path and `/readyz` are unchanged.
- Tests added (REQ-STM-001, REQ-EXE-001, REQ-PLN-002, REQ-DATA-001, REQ-CAP-006; INV-03, INV-12, INV-17, INV-31): `compose_plansource_pg_test.go` (real Postgres, tenant logins under forced row security, no fake) and `compose_plansource_facts_test.go`. Hand mutants run: dropping the one-version count, setting the governed flag from nothing, and making an undeclared concurrency control conditional each fail a test.
- Regression cases added: none (no bug fixed).
- Debt entries: none new; DEBT-71 (the plan source refuses a step that reads an evidence packet) is unchanged.
- Conflicts raised: none.

## Not done (each needs a decision or another lane's work; none is guessed)
- The composition of the plan source into `buildWritePath`. It needs three things that do not exist: (1) the descriptors v3 from the verified pack: `trustpack.Pack` decodes `pack.v1` with `capability-descriptor.v2` members, which carry no `governed_write` and no adapter binding, and nothing loads `pack.v2`; (2) a source for the step's idempotency key fields (`controller.KeyFields`: subject, logical action, reason code, policy scope, epoch): `planStepFactsReader.StepFacts` takes only the capability ID, so the grant's own values have no way in, and an empty key would give every dispatch of a capability by a principal the same idempotency key; (3) the Execution-side graph reader (`trustport.PlanGraphs`) over the Execution pools, because the Planner of `compose_planner.go` reads through Trust's intent reader.
- Architect decision needed: who loads `pack.v2` into the verified pack and who supplies the key fields (A916), so that the composition is one PR.

## Pre-work for the next agent
- Exact next step: when a `pack.v2` accessor gives `[]contracts.CapabilityDescriptorV3`, build `stepFactsFromDescriptors` from it in `buildWritePath` (red first), and give `planSource` its Graphs and Registry from the same pack.
- Open questions (owner): the pack v2 loader and the key-fields source (Architect).
- Files to read first: `cmd/core/compose_plansource.go`, `cmd/core/compose_writepath.go`, `orchestrator/portadapters/trustpack/accessors.go`.
- Do not touch: the Evidence composition of #1292 (EL).

# Session 2026-12-09 WAT (second) · STM-01 (A1046, A1047: end to end on noema#1445)

## Session summary
- What changed (PRs: noema#1445; direct pushes to noema#1226 and noema#1161 under A1047):
  - `trustpack` loads `pack.v2` (`packdoc.go`): `Pack.DescriptorsV3()` gives the descriptors at v3 (with `governed_write` and `adapter_binding`); a v1 pack gives none; any other major is refused whole. `NodesAndProfiles(bytes)` reads the intent nodes and trust profiles at either major, and the Trust inputs use it.
  - The step facts carry the idempotency key's fields (`compose_plansource_facts.go`, PERD 27.2): subject from the admitted intent's `subject_ref`, epoch from its `logical_resolution_epoch`, policy scope the grant's policy id (not its version), logical action the capability ID, case reason the step's `reason_code` param; each field the descriptor's `idempotency.key_fields` names and the sources cannot give refuses the step; a field the key does not name is empty. `planInputs` reads `subject_ref` and the epoch in the same SQL.
  - `planSourceOver` (`compose_plansource_wire.go`) composes the plan source from a v2 pack, the Execution logins and two settings the Planner already has (`NOEMA_TRUST_DB_TIMEOUT_MS` as the read bound, `NOEMA_PLAN_TEXT_MAX_BYTES`), over Trust's own adapters (the same plan Trust planned with); `buildWritePath` fills `Plans` with it when none was given. Absent parts are named gaps; a v1 pack leaves "plan source missing".
  - Bindings (#1161): `bridge.BoundDispatcher` (EXE-16) lets the binding table of the pack's descriptors decide whether a capability is dispatched at all (no descriptor, or a param outside `param_map`, makes no call); `buildWritePath` wraps the dispatcher it was given with it when the pack has descriptors at v3.
  - Recovery (#1226): `record-event.v3.json` gains `$defs/EffectFindingPayload` (an additive minor; README note; models regenerated; fixtures from the generator); `recovery.RecordFindings` is the `Findings` port over the Record; `recoveryHandlerOver` composes the handler over the verified-chain reader, with Trust and ops alerts as named gaps.
- Why: A1046 and A1047.
- Risks, and how they are contained: P0 paths (Execution, contracts). Every new part refuses by fixed text and gives no default. The key-field readings below are the smallest safe ones; a wrong reading splits or merges logical actions, and a merge voids the second write rather than writing twice.
- Tests added (REQ-STM-001, REQ-EXE-001, REQ-EXE-011, REQ-EXE-012, REQ-VER-008, REQ-CAP-006; INV-03, INV-14, INV-37): `pack_v2_test.go`, `compose_plansource_facts_test.go`, `compose_plansource_pg_test.go` (real Postgres), `compose_plansource_wire_test.go`, `bridge/bound_test.go`, `recovery/findings_test.go`, `compose_recoveryhandler_test.go`, the `EffectFindingPayload__*` fixtures.
- Regression cases added: none (no bug fixed).
- Debt entries: none new.
- Conflicts raised: none.

## Not done (each needs a decision or another lane's work)
- [OPEN] (AGENT-02; to be entered in `docs/open-decisions.md` by the Architect's order, I made no docs change): the sources of two key fields. Missing decision: PERD 27.2 names `logical_action` and the case `reason_code` without saying where the plan finds them. Smallest safe default applied: logical action = the capability ID (the receipt's logical action is already held to it by `outcome/request`), case reason = the plan step's `reason_code` param (the fintech action graphs name it so). Evidence that would invalidate it: a pack that names the case reason or the logical action elsewhere, or two capabilities that must share one logical action.
- The read bound of the plan source reuses `NOEMA_TRUST_DB_TIMEOUT_MS` (no new setting without approval, AGENT-14); a dedicated Execution read bound is an Architect decision.
- The dispatcher below `BoundDispatcher` is still per-capability (`CaseDispatcher`) and revalidation is still `CaseRevalidator`: the generic connector port and descriptor-driven revalidation are EXE-16 after G1 (EL), with the golden-equivalence run. Nothing builds a Dispatcher, a Revalidator, Trust's recovery port or the ops alerts in `cmd/core` (other lanes), so the write path's gaps stay named.
- No writer produces the effect finding yet (OUT-06 slice 2); until one does, every recovery retry escalates (fail closed).
- Not run end to end: the plan source against a real decision, intent and pack together (the pieces are tested with the real database and the real pack; the whole needs the dispatcher seams).

## Pre-work for the next agent
- Exact next step: the Dispatcher and Revalidator seams (a connector port; EXE-16), then an end-to-end test of grant to plan step to dispatch against the synthetic case system.
- Files to read first: `cmd/core/compose_plansource_wire.go`, `compose_writepath.go`, `execution/bridge/bound.go`, `execution/recovery/findings.go`.
- Do not touch: the Evidence composition of #1292 (EL).
