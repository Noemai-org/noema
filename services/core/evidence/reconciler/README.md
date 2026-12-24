# services/core/evidence/reconciler

Date: 2026-12-06 · Status: built and tested with the real pack rules; wired into `cmd/core`

## What this is for

Several evidence items about one transaction can agree or disagree. `Classify(ctx, tenant, items)` reads each item's verified payload, maps it through the pack into rows, hands them to the pure reconciliation engine (`reconcile.Reconcile`) and returns a reconciliation ID and a classification. `Facts` gives the mapped, normalised facts of one item so a confirmation can bind them. Trust uses the result; this package decides nothing itself.

## Tasks and requirements

- ENV-04 – Normalised adapter payloads (slice 2b; rulings A208, A245, A260) – In review, blocked=true (tasks.csv)
- RES-01 – Reconciliation engine (pure function), rules R1 and R2 – Done
- TRU-07 – Confirmation contract (`Facts`, A365) – In progress, blocked=true
- RES-05 – convergence windows – Backlog, blocked=true
- PERD REQs: REQ-RES-001, REQ-CTX-001 (primary), REQ-TRU-009, REQ-RES-005, REQ-CTX-005. SoT: INV-19, INV-21, INV-23, INV-25; AGENT-13.

## What is done

- Per item in ID order: validity checks, payload read through `payloadread` as the call's tenant and verified against the hash, pack mapping to rows. A row with no field, a payload that is not the sealed one and any non-KNOWN item are UNKNOWN or their own status: evidence that cannot satisfy a rule. A store or context failure refuses the whole call (`ErrRead`).
- `pending.go` (RES-05): the payload of an UNKNOWN item is read too, but only when its source feeds an entity whose pending marker carries `wait_seconds`. What it showed goes to `reconcile.Evidence.Shown`, which no rule reads, and never into `Facts`: it can make the answer wait and nothing else.
- The reconciliation ID is `rec_` plus 26 letters from a SHA-256 over the rule set, mapping, clock reading and each sorted item's identity, hash, status and times: the same inputs give the same ID.
- An item whose read time is after the clock's reading is refused whole. `Facts` refuses a payload that is not the sealed, object, canonical one (`ErrPayload`).
- `cmd/core/compose_reconciler.go`, `compose_recorder_facts.go` and `compose_trustinputs.go` use it. Tests: `reconciler_test.go`, `facts_test.go`, `mappingscope_test.go`, internal tests.

## What is not done

- A payload that is not the sealed one becomes UNKNOWN silently; no Record event or metric for it (a possible tamper signal; owners REC and SEC, open question in `status/ENV-04.md`).
- Expiry and the clock reading are not observable through the answer (`readseal` does not take `ValidUntil`).

## Blockers and constraints

- Protected path (CODEOWNERS), Tier 1. Never a negative fact from an absence (INV-19); no payload, error text or connection string in an error; no default for anything not given.
- The freshness limit has no upper bound here; the Evidence layer owns it.

## What it needs

The pack's mapping and rule set (`packs/fintech/recon_rules/rules.v1.json`); a payload reader.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `evidence/payloadread` | verified payloads | [../payloadread](../payloadread/README.md) |
| `evidence/snapshot` | `FactsDigest` | [../snapshot](../snapshot/README.md) |
| `evidence/readseal` | the `Classified` type it returns | [../readseal](../readseal/README.md) |
| Trust reconciler adapter | caller | [../../orchestrator/portadapters/trust/reconciler](../../orchestrator/portadapters/trust/reconciler/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./evidence/reconciler/`.

## Sources and gaps

Read: old README, `reconciler.go` header, cmd/core grep, tasks.csv. Not recorded: the A245/A260 text itself.
