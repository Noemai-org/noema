# Session 2026-12-06 WAT · STM-01 (A935 slice 1: the Evidence adapter's stand-in source)

## Session summary
- What changed (PR in this branch): `cmd/core/compose_evidencesource.go`, the stand-in source of the Evidence adapter built from four required settings (`NOEMA_STANDIN_URL`, `NOEMA_STANDIN_TENANT_ID`, `NOEMA_STANDIN_RUNTIME_TOKEN_FILE`, `NOEMA_STANDIN_PRINCIPAL_KEY_FILE`); none given is the named gap, some given names the missing ones, an unusable one is an error that names it.
- Why: A935 (the first `/readyz` slice is the Evidence port: the evidence builder, the snapshot store and the stand-in read port).
- Risks, and how they are contained: this slice only builds the source; it is not yet plugged into `Components`, so `/readyz` is unchanged until the next commits plug `readseal.Adapter` in. No credential value appears in a gap or an error.
- Tests added (REQ-CTX-001, REQ-ENV-001; AGENT-16, INV-12): `compose_evidencesource_test.go`.
- Not done: the `readseal.Adapter` composition (Intents, portread Reader over the pack's sources, Reconciler, Sealer, Trust-login Tx, the pack's transaction slot and resource kind), the `/readyz` body from `bench-g1-stack`.

## Pre-work for the next agent
- Exact next step: build `readseal.Adapter` from `standinSource` plus the Understanding parts (`PackRef`, `RuleSet`), the reconciler input of `compose_reconciler.go` and the Trust login pools of `compose_trustinputs.go`, red first; plug it into `Components.Ports.Evidence`; dispatch `bench-g1-stack` `stack-check` on the branch.
- Files to read first: `evidence/readseal/readseal.go`, `evidence/portread/reader.go`, `cmd/core/compose_trustinputs.go`.
- Do not touch: the Trust adapters of C1 (dispatcher, revalidator, plan source, verifier).

# Session 2026-12-10 21:00 WAT · STM-01 compose-evidence (A1123, A1124, A1125)

## Session summary
- What changed (noema#1292): `make bench-audit-token` issues one audit token from the key and binary `make bench-up` made and never re-runs `bench-tokens`; the G1 workflow shows the core's last 300 log lines and the final `/readyz` text when the run is INCOMPLETE or a case errored (the job status still reads success at that step); the target entity is the one entity the outcome bound to `NOEMA_EXPLAINER_CASE_CAPABILITY` reads, and a capability with no bound outcome or an outcome reading none or several is `ErrTargetEntity`, never the first binding.
- Why: run 48608065990 answered 404 on every start. The roles sent were `customer` (the six G1 cases are customer cases; `TestEachRouteAdmitsExactlyItsRole` pins customer for the start route and audit for reconstructions) and the runner finished before the audit token step, so the token was not the cause. The edge's deny-by-default handler gives the same 404 as the role gate when a route is not mounted, and `/readyz` was not 200 after a restart: the Input Gateway was not built.
- Risks, and how they are contained: the 404's cause is not yet shown by evidence (no core log was printed); the next run prints it.
- Tests added (REQ-API-001, REQ-AUD-003, INV-12, OUT-07): `TestEachRouteAdmitsExactlyItsRole`, `TestTheTargetEntityIsTheOneEntityOfTheCaseCapabilitysBoundOutcome`, `TestAnUnsetCaseCapabilityIsANamedGapAndAnUnboundOneIsTheTypedRefusal`, `test_the_audit_token_is_one_more_token_from_the_existing_key_and_never_a_second_bench_tokens` (red first), the workflow show-step cases (written after the change).
- Regression cases added: the same. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read the next bench-g1-stack run's `readyzfinal.log` and `core.log` tail; fix the named gap or gateway branch with a red test.
- Open questions (Architect): A1127's split of pack data (manifest `explanation_templates` kind, its schema enum and test) from noema#1292: `packload` and `packcheck` on this branch require the listing, so the data cannot move without the checker and the loader.
- Files to read first: `services/core/cmd/core/compose_surfaces_gateway.go`, `.github/workflows/bench-g1-stack.yml`.
- Do not touch: the explainer gap (EXP-07: no pack member holds the fact kinds, units and formats).
