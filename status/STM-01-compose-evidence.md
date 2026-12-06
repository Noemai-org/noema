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
