# services/core/outcome

Date: 2026-12-10 · Status: container of the Outcome packages; verification, the effect-finding writer and the post-remedy writer built; durable watches and callbacks not built

## What this is for

Outcome independently decides whether an action achieved what it claimed. After the settle window it makes its own reads of the target, checks them against the pack's outcome definition and stores a verdict, with a recovery request if the answer is not good enough. It never trusts the receipt, the status code or Trust's evidence. Execution hands it a receipt; Trust consumes its verdict when recovering. This README indexes the packages.

## Tasks and requirements

- OUT-01 – Outcome Verifier: settle window – tasks.csv says Done
- OUT-02 – Predicate language v1 complete: case exists by key, status set, owner queue equals, attachment hash ... – tasks.csv says Done
- OUT-03 – Temporal workflows: outcome watch (schedule, time limit), confirmation expiry, recovery, callback ... – tasks.csv says Backlog
- OUT-04 – Inbound event inbox: deduplicated by event ID – built in `orchestrator/investigations`, `evidence/notices` and `cmd/core` (`status/OUT-04.md`); the fresh verification of REQ-RCV-004 is not built
- OUT-05 – outcome.updated callbacks: exactly one per final verdict – tasks.csv says Backlog (blocked: true)
- OUT-06 – Verification by read credential – tasks.csv says Unassessed (slice 1 `effectverify` and slice 2 `effectfinding` have code; slice 3 not built)
- OUT-07 – N9 · Generic target record – tasks.csv says Unassessed
- RCV-05 – Recovery on authoritative absence (INV-37). – tasks.csv says Unassessed
- STM-01 – Investigation projection: transitions.yaml (PERD §28.2), guarded commands, optimistic locking, a ... – tasks.csv says Done
- TST-05 – Crash-point matrix: kill the core before the spend commits, after it and before dispatch, after ... – tasks.csv says In progress (blocked: true)
- PERD REQs in the earlier README: REQ-VER-001, REQ-VER-002, REQ-VER-003, REQ-VER-004 (the watch row only), REQ-RCV-002. SoT: INV-04, INV-07, INV-19, INV-28; PERD §29.
- LANE-5 is cited in `request/doc.go` and has `status/LANE-5*.md` files but no row in tasks.csv.

## What is done

- OUT-07 / A7 (PCK-07): the verifier reads through `TargetReader` and names no case term; the entity it serves comes from `Config.TargetEntity`. The stored by-subject read kind keeps its value `BY_TRANSACTION`, because events already in the Record carry it.

- OUT-06 slice 1 (`effectverify`: the pure decision from a `find_effect` answer to a verdict, with the answer Outcome believes in `Decision.Answer`) and slice 2 (A1091; `effectfinding`: the writer that reads `find_effect` through a port, appends the `VERIFICATION_READ` of record-event.v4 minor 4.2 (`EffectFindingPayload`) and records the slot finding in the same transaction, the event first; `store.FindingStore` is its Postgres side). Recovery reads that finding from a real chain (`adapters/outcome_e2e`, `effect_finding_recovery_test.go`). See [effectfinding](effectfinding/README.md).
- OUT-06 slice 3 (A1113 Outcome row; `postremedy`: `OpenWatch`, `OpenIn`, `OpenIncident` and `CloseWatch` write `POST_REMEDY_WATCH_OPENED`, `INCIDENT_OPENED`, `POST_REMEDY_WATCH_CLOSED` and the watch's first read of the original as `core-outcome`, each with its table row in one transaction through the functions of migration 0064; the watch opens in the transaction that stores the remedy's ACHIEVED verdict or FOUND finding, and a first read that finds the original opens the incident at once, A1129 to A1147). Trust reads them from the Record. Composed by nothing yet; an incident's close is not decided. See [postremedy](postremedy/README.md).
- EXE-18 (A1869, A1879, A1891, A2048; `handoff`): `Verifier.SweepDue` says that a handoff arrived, by one of two proofs. OPENED: an operator opened it in the console, Outcome read the opening back and wrote one `VERDICT` event about the handoff (`handoff-verdict-payload.v1`). STEP_VERIFIED: a receipt of the step that hands the matter over has an ACHIEVED verdict, whatever the tenant's setting. Either way one row of `handoff_verified` (migration 0207), which the database holds to the Record. The Outcome watch of `cmd/core` runs it (`compose_handoff_arrivals.go`).
- `verifier` (verify by key, settle window, read budget, fail closed), `request` (builds the verification request), `predicate` (binds success predicates to the pack), `receiptsig` (checks a receipt's signature) and `store` (Postgres, as the `outcome_rw` role) have Go code and tests.
- The verifier fails closed on the receipt's signature (a Founder decision of 4 Nov 2026, as recorded in the earlier README): only a VALID receipt goes on; `NOT_CHECKED` can never give ACHIEVED.
- A crash-point hook `verifier.Config.Boundary` exists for the crash harness (TST-05, ruling A40).

## What is not done

- **Composed after G1 (A970, 6 Dec 2026):** `verifier.New` has no production caller and none is expected before G1; Outcome's verifier is composed afterwards (A970). `/readyz` names the gap as "execution: verifier not built" (`cmd/core/execution_side.go`). Details: [outcome/verifier](verifier/README.md).

- `watch` and `callbacks` are empty boundary packages (`doc.go` only). Durable outcome watches (OUT-03) and signed `outcome.updated` callbacks (OUT-05) are Backlog in tasks.csv.
- `verifier.New` has no non-test caller in `services/core` (grep): `cmd/core` imports the verifier types and the request builder, but no production construction of a `Verifier` was found, and `receiptsig.Checker` is imported only by `adapters/outcome_e2e`. How verification runs in production is therefore not shown by the code read here.
- Not built per the earlier README: the reader of Execution's public keys from the `signing_key` table (W4; `receiptsig.PublicKeys` is the interface), Outcome's own Ed25519 signer, and the fresh verification a late notice asks for after an escalation (REQ-RCV-004).
- OUT-06 slice 3 is built in part (`postremedy`, above): the post-remedy watch, the incident and their three events. `EXPOSURE_RECORDED` and `EXPOSURE_RELEASED` are Trust's (`trust/exposure`, TRU-17). Not built: the close of an incident (no event is named) and the composition in `cmd/core` (what supplies the remedy's watch and its first read of the original). The watch opens in the transaction of the remedy's ACHIEVED verdict or FOUND finding (`store`, A1132, A1147). The effect-finding writer is composed by nothing yet, and a FOUND finding does not settle the slot (the payload of `EFFECT_SLOT_APPLIED` is defined in 4.4, its writer is not built).
- OUT-07 (generic target record) is Unassessed.

## Blockers and constraints

- The import rules in `outcome/doc.go`: Outcome may import `platform/*`, `internal/contracts` and `evidence` for its own reads; it must never import `trust` or `execution` internals, a model or provider client (INV-01, SoT §51). The verifier must not import anything under `trust/` or `evidence/` (the verifier-independence lint, INV-04). The CI check is `arch-lint.yml`.
- Outcome decides success from its own reads. A receipt, an HTTP status, a workflow completion or Trust's snapshot is never proof (INV-04, AGENT-21). A timeout, a 5xx or silence is UNKNOWN or pending, never achieved (INV-07). No float.
- `/services/core/outcome/` is a protected path in `.github/CODEOWNERS` and a Tier 1 path for review (AGENTS.md section 11): SR READY, green CI, a Founder approval.
- INV-14 / AGENT-04: no industry or country term and no hard-coded pack identifier in core code. Outcome definitions and predicates are pack data.

## What it needs

- The Temporal workflow task OUT-03 and the callback allow-list work (SEC-05 is Done in tasks.csv for allow-listed hosts).
- A decision on how the verifier is constructed in the composition root.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| effectverify | the decision from a find_effect answer to a verdict | [services/core/outcome/effectverify/README.md](effectverify/README.md) |
| effectfinding | reads find_effect and writes the finding on the Record (A1091) | [services/core/outcome/effectfinding/README.md](effectfinding/README.md) |
| postremedy | writes the post-remedy watch and incident events, the watch's first read of the original, and their rows (A1113 Outcome row, A1115, A1129, A1132, A1133, A1134, A1147) | [services/core/outcome/postremedy/README.md](postremedy/README.md) |
| verifier | settle window, reads, verdict | [services/core/outcome/verifier/README.md](verifier/README.md) |
| request | builds the verification request | [services/core/outcome/request/README.md](request/README.md) |
| predicate | predicate binding | [services/core/outcome/predicate/README.md](predicate/README.md) |
| receiptsig | receipt signature check | [services/core/outcome/receiptsig/README.md](receiptsig/README.md) |
| store | Postgres adapter | [services/core/outcome/store/README.md](store/README.md) |
| watch | empty boundary | [services/core/outcome/watch/README.md](watch/README.md) |
| callbacks | empty boundary | [services/core/outcome/callbacks/README.md](callbacks/README.md) |
| Execution | produces the receipt | [services/core/execution/README.md](../execution/README.md) |
| Trust | consumes recovery requests | [services/core/trust/README.md](../trust/README.md) |
| adapters/outcome_e2e | end-to-end tests against the real mock-ledger | [services/core/adapters/outcome_e2e](../adapters/outcome_e2e) |
| orchestrator verifier port | calls the verifier | [services/core/orchestrator/portadapters/verifier](../orchestrator/portadapters/verifier) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test ./outcome/...` (the command in the earlier `outcome/README.md`, which runs against a real PostgreSQL through `internal/testpg`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). Tests that need PostgreSQL build a throwaway database through `internal/testpg`; they need a reachable PostgreSQL server. 

## Sources and gaps

- Read: the earlier `outcome/README.md`, `doc.go`, importer greps, tasks.csv.
- Not recorded: how the verifier is started in production.
