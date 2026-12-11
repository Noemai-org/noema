# EVD-07 · N2 and N3 built generic inside G1

State: In review (A5 built: noema#1466; this card carries the start card of noema#1169, moved here on A1084).

# Session 2026-12-04 WAT · EVD-07

## Session summary
- What changed: this status card, the plan of the task in the form AGENTS §3 step 6 asks for. No code in this commit.
- Why: A859 (start every task now, build against the contract or pack field as the plan specifies it, stack on the branch that holds an input).
- Risks, and how they are contained: documents only in this commit; the PR is a draft; it merges after its blockers below.
- Tests added: none yet. Regression cases: none. Debt entries: none. Conflicts raised: none.

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `services/core/evidence/**` (generic, pack-driven), `services/core/cmd/core` composition (G1 path).
- Tests first (seen failing before the code): US-01 and US-06 run through the composed core with the generic N2 and N3 and reach `/readyz` 200; golden equality before and after.
- Faults: the G1 composition fault families of PERD §37.2.
- Record events asserted: unchanged events asserted before and after.
- Requirement IDs: REQ-CTX-001, REQ-AUD-001; SoT: INV-14, INV-12.

## Blocker and input
- CON-10 (#1162, stacked): the additive contract versions; G1 is Wed 9 Dec, so this is the path to the gate.

## Pre-work for the next agent
- Exact next step: write the red tests above against the contract or pack field as the plan specifies it, push the red alone, and push the green 20 minutes later (A770).
- Open questions (owner): any contract member the plan row does not specify is an [OPEN] entry before it is built (AGENT-02).
- Files to read first: the PERD REQ blocks REQ-CTX-001, REQ-AUD-001; the plan row of EVD-07 in `docs/poc/execution/tasks.csv` in the docs repository.
- Do not touch: code the G1 path composes, before G1 passes (merge order, A849, A859).

# Session 2026-12-10 · EVD-07 (A5: SourceReader port)

## Session summary
- What changed: evidence reads through a generic `sourceread.SourceReader` port (`platform/sourceread`). The ledger, switch, destination, case-list and complaint-list topology is pack-declared (`adapters.Topology`, `adapters.ReadSources`); `portread` takes `Sources` and `ListSources` as data. `portread`, `layer/classify`, `candidates_api`, `epochport`, `readseal` and `standinsource` no longer import `adapters`. PR into `feat/STM-01-compose-evidence` (A1046).
- Why: A5 of #1169; shrink the PCK-07 baseline (report-only guard, #1185). REQ-CTX-001, REQ-EVD-001; INV-12, INV-14.
- Baseline delta (PCK-07 guard, report-only): 21 → 14 findings (forbidden_import 15 → 8; pack_id_literal 5, classification_set 1 unchanged).
- Risks: `Provenance`/`Scope` raw-code prefix changed from `FIN:` to `SOURCE:` (no test asserts it). NextEpoch strictness preserved. "No case port"/"no records port" refusals became "no source reader" (a nil port is `ErrUnknownTarget` from `ReadSources`).
- Tests added: `platform/sourceread`, `adapters/sources_test.go`. Existing portread, epochport, candidates_api, readhostility, standinsource tests rewired; no assertion weakened.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: remaining forbidden imports are connector builders (`evidence/caseread` ×2, `evidence/standinsource`, `execution/casesource`) and `execution/bridge` ×4; they need a guard-config decision in #1185 or a separate task.
- Do not touch: the 5 `pack_id_literal` and the `classification_set` finding (not EVD-07).

# Session 2026-12-11 · EVD-07 (the gwsyn read source)

- What changed: `adapters/gwsyn/source.go`: gwsyn's read source behind `sourceread.SourceReader`. It takes an ownership check and is not built without one. SYNTHETIC.
- Why: the core reads gwsyn evidence through the generic port; C1 composes it in `cmd/core`.
- Tests added (REQ-CTX-001, INV-11, INV-12, INV-19): `adapters/gwsyn/source_test.go`. Red 113164e2.
- Not done: nothing composes it; the ownership data comes with that composition (C1).
