# Status · RCV-04 · compensation executed through Trust as recovery (Voice Engineer, A1477)

Plan task RCV-04: owner C1 on the row, given to V by A1477; REQ-RCV-005; Needs CAP-02, RCV-01; done when "A G2 partial-failure fixture yields the declared compensation or an escalation, never a silent partial state".

## State: audit and CONFLICT block written; the G2 partial-failure fixture is the next build (test only, stacked on #1528). RCV-04 is not Done. DEBT-90 (COMPENSATED) and DEBT-92 (PARTIALLY_ACHIEVED) stay open: nothing here produces either verdict.

# Session 2026-12-18 17:38 WAT · RCV-04 · audit (A1477 rule 1)

## Audit

Read against `origin/main` `ae9161e2a` and #1528 `a87fadd2` (which holds `integ/gw1` `2ce21b3b8`).

The declared compensation of the G2 steps (`packs/fintech/graph/g2_escalate.json`: create, then evidence, then route): `create_escalation_case` NONE_REQUIRED, `record_investigation_evidence` ESCALATE_ONLY, `route_to_internal_owner` NONE_REQUIRED. No capability in any pack declares INVERSE_CAPABILITY (main and `integ/gw1`). So the only correct end of the done_when fixture is an escalation.

| done_when item or REQ-RCV-005 clause | what main (and #1528) satisfies (PR, test, file:line) | what is missing |
|---|---|---|
| Compensation declared per capability (CAP-02) | `capability-descriptor.v3.json`; `tools/packcheck/checks.py:198`; `execution/registry/registry.go:85,139` (#963) | nothing; nothing reads `compensation` at run time |
| Trust decides the compensation as a recovery (§30.2 compensation rows) | none in `trust/`; the runner's fresh evaluation (`orchestrator/runwrite.go`), and `execution/recovery/recovery.go:110-136` `Handler.Handle`, composed only in a test (DEBT-84) | all of it: **CONFLICT below** |
| Under a new ALLOW and a new grant | generic: single-use grant, execute only after an ALLOW | no compensating write exists (no INVERSE capability) |
| Outcome verifies it (COMPENSATED) | `outcome/verifier/types.go:11-21` produces ACHIEVED, NOT_ACHIEVED, PENDING_EXTERNAL, UNKNOWN only; consumers exist (`runwrite.go` COMPENSATED stop, `execution/recovery/order.go`) | **no producer (DEBT-90)**: needs an INVERSE capability (a new capability), Trust rows, and a verdict that names what it compensates (`outcome-verdict.v1` has one `receipt_id`; a link is AGENT-15) |
| PARTIALLY_ACHIEVED (§29.1) | none; the runner treats it as NOT_ACHIEVED | **no producer (DEBT-92)**: per write needs several postconditions per outcome definition (no G2 definition has them); per plan has no contract shape. Either is a contract change and a decision |
| A G2 step 3 failure after steps 1 and 2 ACHIEVED ends in compensation or escalation, never silent | `workflows/escalate.go:138-225` evidence mode: each write verified by key; route NOT_ACHIEVED stops with `ROUTE_NOT_ACHIEVED`; unit test `workflows/escalate_evidence_test.go:103` (fake activities). #1528 gap 4: every end of the case moves the investigation ESCALATING to ESCALATED (`workflows/escalate_end_test.go`) | (a) no fixture against the real stack (real Postgres, real mock-case `route_case` fault, real verifier) in evidence mode; (b) no Trust decision on the partial state: #1528's end is a state move, and no DECISION_MADE links to the failed step (REQ-RCV-005's audit clause) |

## Overlap with #1516
`workflows/escalate.go` and the `cmd/core` composition are changed by #1528; `trust/intake/*`, `outcome/verifier/*`, `cmd/core/compose.go` and `packs/fintech_v1.json` by #1516. The fixture is test-only and stacks on #1528.

## The producers (the Founder's DEBT-90 and DEBT-92 question)
Neither is built and neither is claimed. Each needs a decision first, named in the block below: a COMPENSATED producer needs a new INVERSE capability (AGENT-06; PERD §30.1 row 4 says the POC registry needs none), Trust compensation rows, and a "compensates" link on the verdict (AGENT-15); a PARTIALLY_ACHIEVED producer needs a contract shape for a partial verdict. A1435 forbids a stand-in verifier.

```
CONFLICT DETECTED
Affected IDs: REQ-RCV-005, REQ-CAP-004, REQ-VER-003, D11 (DEC-2026-10-31), SoT §35.1 (POC scope table l.1490-1491), SoT §43.4 verdict enum, INV-15, AGENT-06, AGENT-08, AGENT-15, A1399, A1432, A1433, A1435, DEBT-90, DEBT-92, OD-P-220
Statements in conflict: "When a multi-step plan leaves a partial effect that must be undone, Trust decides the compensation as a recovery; it runs under a new ALLOW and a new grant, and Outcome verifies it" (PERD v1.23 REQ-RCV-005) and "compensation declared per capability and executed through Trust for non-monetary capabilities [D11]; … verification of multi-step non-monetary compensations [D11]" (SoT §35.1) vs "compensating action verified (not in POC) → COMPENSATED" (PERD v1.23 §29.1) and "Compensate … Non-monetary compensation is not needed by the POC registry" (PERD v1.23 §30.1 row 4); and "No new case, complaint, escalation or routing features anywhere" (A1399 point 2) vs a G2 (escalate path) recovery feature.
Evidence: no capability in any pack declares INVERSE_CAPABILITY (packs/fintech_v1.json, acct_v1.json, benchmark/gwsyn_v1.json at ae9161e; fintech_v1.json at integ/gw1 2ce21b3); G2 steps declare NONE_REQUIRED (create, route) and ESCALATE_ONLY (evidence). outcome/verifier/types.go:11-21 produces neither COMPENSATED nor PARTIALLY_ACHIEVED. contracts/schemas/outcome-verdict.v1.json requires one receipt_id per verdict (no plan-level or "compensates" link). trust/ has no reader of a descriptor's compensation. workflows/escalate.go:194-195 stops with ROUTE_NOT_ACHIEVED and no Trust decision follows (DEBT-87; #1528 moves the investigation to ESCALATED but asks Trust nothing). The RecoveryRequest is written and not delivered (DEBT-84, OD-P-220, A1433).
Proposed alternatives:
 (1) Escalation only for the POC: RCV-04 proves the done_when by escalation, because every G2 step declares NONE_REQUIRED or ESCALATE_ONLY. On a G2 step that is not ACHIEVED, the workflow's end asks Trust in-process with that step's RecoveryRequest (the existing execution/recovery Handler as one activity, no outbox dispatcher, so A1433 holds) and Trust decides ESCALATE, Record-only (A1405), linking the decision to the failed step's verdict, with an ops alert; no compensation write, no new capability. DEBT-90/DEBT-92 stay open, re-scoped "no producer in the POC; compensation rows return ESCALATE". Blast radius: workflows/escalate.go (A1399 freeze: needs the Architect's reading that this is recovery, not an escalation feature), trust/intake (a compensation-row step reading the descriptor; Tier 1), cmd/core composition, a G2 fixture test; no contract change.
 (1b) As (1) but without any new Trust call: accept #1528's ESCALATING→ESCALATED end plus the Record's per-step VERDICT and RECOVERY_REQUESTED events as "an escalation, never a silent partial state"; RCV-04 is a test-only PR (the fixture). Blast radius: none in code; REQ-RCV-005's "Trust decides" and its audit-link clause are recorded as unmet.
 (2) Build the producers: register an INVERSE_CAPABILITY for a non-monetary G2 step (new capability + adapter + qualification), outcome-verdict.v2 with a "compensates" link and a plan-level or multi-postcondition PARTIALLY_ACHIEVED, Trust compensation rows, the A1432/DEBT-90 first test. Blast radius: contracts (AGENT-15), packs, adapters, Outcome verifier, Trust, Record payloads, benchmark; contradicts PERD §29.1 and §30.1 row 4 and A1399; post-freeze.
 (3) Retry the failed step per §30.2 (route NOT_ACHIEVED + QUERYABLE_BY_KEY + <2 dispatches → ALLOW, new grant, attempt 2), then escalate when spent. Blast radius: the workflow gains a Trust-gated retry loop (A1399 freeze), budget path for workflow steps.
Safer reading applied meanwhile (AGENT-20): no compensation write and no COMPENSATED or PARTIALLY_ACHIEVED producer; the existing COMPENSATED stop stays (A1435); a G2 step that is not ACHIEVED stops the case and nothing further is written; nothing claims compensation, partial-effect handling or RecoveryRequest delivery.
Decision required from: founders (PERD §29.1/§30.1 vs D11/SoT §35.1 scope, and OD-P-220 if (1) is read as delivery); Architect (A1399 freeze reading for G2 recovery, choice between (1), (1b) and (3), and whether RCV-04 is a permitted post-freeze fix)
```

## Session summary
- What changed (PR links): this file.
- Why: A1477 rule 1 and the DEBT-90 and DEBT-92 instruction ("build the producer or write the CONFLICT block with the exact decision needed").
- Risks, and how they are contained: none; no code.
- Tests added: none yet. Regression cases added: none. Debt entries: none (DEBT-90 and DEBT-92 stay open). Conflicts raised: the block above.

## Pre-work for the next agent
- Exact next step: `services/core/execution/e2e/g2_partial_test.go` (alternative 1b, needs no decision): EscalateCase in evidence mode in the Temporal test environment over real Postgres and the real mock-case, with a `route_case` fault after create and evidence are ACHIEVED. Assert on the Record: VERDICT ACHIEVED for create and evidence, NOT_ACHIEVED for route with RECOVERY_REQUESTED, the investigation ESCALATED (never left ESCALATING), no further GRANT_SPENT or DISPATCH_ATTEMPTED. The e2e stack has no Verifier, Evidence issuer or Ends today (`execution/e2e/stack_test.go:200`); they are added to the test stack only.
- Open questions (owner): the decision in the block (Founders; Architect).
- Files to read first: `workflows/escalate.go:138`, `execution/e2e/g2_test.go`, `cmd/core/compose_workeracts.go:71`.
- Do not touch: any pack `compensation` value; `outcome-verdict.v1.json`.

## Session 2026-12-19 10:20 WAT · RCV-04 · option 1b built, test only (A1550), Voice Engineer

### Scope choice for the CONFLICT block above (A1550)
- **Chosen: (1b).** In the POC a G2 partial failure ends in escalation, not compensation. This is the safer reading A1550 names.
- **Not built:** no compensation write, no Trust call, no COMPENSATED or PARTIALLY_ACHIEVED producer.
- **Recorded as unmet:**
  - REQ-RCV-005's "Trust decides the compensation";
  - REQ-RCV-005's audit link: no DECISION_MADE names the failed step.
- **DEBT-90 and DEBT-92:** both re-labelled, per A1550, "no producer in the POC; compensation returns ESCALATE". The register (`docs/poc/execution/debt.md`) belongs to the Steward, so the wording is recorded here and in the PR for the Steward to carry over.

### Session summary
- **What changed:** [noema#1545](https://github.com/Noemai-org/noema/pull/1545) adds `services/core/cmd/core/rcv04_g2_partial_test.go`, a test with no production change.
- **The test, `TestRCV04AG2PartialFailureEndsEscalatedWithNoFurtherWrite`:** `workflows.EscalateCase` runs in evidence mode in the Temporal test environment, over real Postgres and the real mock-case. A real FaultPlan makes `route_case` return HTTP 503 before commit. The test asserts:
  - the case stops with `ROUTE_NOT_ACHIEVED`;
  - Outcome's verdicts: ACHIEVED for the create and the evidence, NOT_ACHIEVED for the route; the route's receipt is OUTCOME_UNKNOWN (INV-07);
  - the investigation is ESCALATED at version 2, with one INVESTIGATION_STATE_CHANGED (never left ESCALATING);
  - 3 VERDICT, 3 DISPATCH_ATTEMPTED and 3 GRANT_SPENT events, and 3 `grant_spend` and 3 `decision_grant` rows;
  - after the route's VERDICT, only RECOVERY_REQUESTED and INVESTIGATION_STATE_CHANGED;
  - the chain verifies;
  - the target got one create, one evidence append and one uncommitted route attempt, and no compensating write.
- **What is real, and what is not:**
  - Real: the Execution side (`buildExecutionSide`), Outcome's verifier (`completeVerifierSeam`, wrapped as the worker wraps it), and the end (`newEscalationEnds` over `investigations.Store`).
  - Stand-ins: Trust and the planner, as in the `execution/e2e` pattern, because Trust's decision is not what this fixture tests; the seeded policy, intent and investigation rows; and the disposition id, a label only.
  - Two SYNTHETIC clocks: Outcome's runs one hour ahead, so the settle window has already passed.
- **Red first:** the fixture proves code that already exists, so no red exists without a code change. Hand mutants of `workflows/escalate.go` stand in for it; all were caught:
  - no EndEscalation on the route stop;
  - the route retried under a new grant;
  - the same route grant executed twice.
- **Size:** `newG2PWorld` (~125 lines, the composition) and `g2pStartTarget` (~140, the mock-case launcher; `execution/e2e`'s launcher is in another package, and `rcvStartTarget`'s `sync.Once` builds one module only) are over 60 lines.
- **Finding, not fixed here:**
  - The fixture gives Execution mock-case's runtime token. Under A1223 the narrower execution credential allows GET, create and route only, and not the evidence append (`synthetic/mock_case/internal/config/config.go:33`).
  - If production gives Execution only that credential, an evidence-mode case would be refused at the target on the evidence write. It would then stop, verified, as EVIDENCE_NOT_ACHIEVED, not silently.
  - Owner to confirm: IL (the credential) or the Architect.
- **Tests added:** REQ-RCV-005 (the done_when, through escalation), INV-07, AGENT-08, INV-30. Regression cases: none (no defect). Debt: the DEBT-90 and DEBT-92 wording above. Conflicts: the block above, with its scope now chosen.

### Pre-work for the next agent
- **Exact next step:** if the founders later choose (1) or (2), add the Trust step and the audit link. Confirm the execution-credential finding.
- **Files to read first:** `cmd/core/rcv04_g2_partial_test.go` and `workflows/escalate.go:150-240`.
- **Do not touch:** `workflows/escalate.go`, which the A1399 freeze covers.
