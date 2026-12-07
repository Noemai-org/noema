# ENV-26: Vellum read path and standin retirement (owner IL; EL composes into cmd/core; A913, A914)

State: started 5 Dec 2026. Merges after G1. `standin` is unchanged and nothing new is built on it.

# Session 2026-12-06 · ENV-26 · IL

## Session summary
- What changed: this file only.
- Why: the targets cannot yet express what one scenario data set must put into them, so a generator or an adapter would have to invent meanings (AGENT-20).
- Evidence: `benchmark/fixtures/standin.py`; `synthetic/mock_{switch,destination}/internal/store/store.go` and `synthetic/mock_customer/internal/store/commands.go` at noema#1199.

| Read | The scenario data and the core's ports hold | The Vellum target holds |
|---|---|---|
| switch | APPROVED, DECLINED, TIMED_OUT, PENDING, UNAVAILABLE; switch_ref, raw code, destination_ack | PENDING, SETTLED, FAILED; amount, currency, final, effective time |
| destination | credit CREDITED, NOT_CREDITED, PENDING, UNAVAILABLE; settlement SETTLED, PENDING, REVERSAL_PENDING, REVERSED, UNAVAILABLE | NOT_RECEIVED, RECEIVED; no settlement state |
| identity | display name, roles, accounts, beneficiaries | email, phone, verified email and phone |
| ledger, candidates | entries with type and posting status; counterparty | Fineract savings transactions (mapping not yet written) |

## Pre-work for the next agent
- Exact next step: after the decision below, one scenario data set that generates both the standin fixture and the Vellum SYNTHETIC seed, then the read adapter, the proxy routes it needs (noema#1211 already serves the record, event, account, transaction and client reads), and the one-G1-case test.
- Open questions (owner): see the CONFLICT block on the pull request (Architect; ENV-23 and ENV-24 owners).
- Files to read first: the four named above; `services/core/adapters/fin.go`; `services/core/adapters/synthetic_tushe/standin_client.go`.
- Do not touch: `synthetic/standin`.

# Session 2026-12-07 · ENV-26 · IL

## Session summary
- What changed: `services/core/adapters/targetread` (noema#1273, now stacked on noema#1199): the `Switch` and `Destination` ports over the widened record services (A927, A975).
- Why: A927 answered the vocabulary conflict above; V's `d97f32eb` widened the switch and destination.
- Risks, and how they are contained: the record services know no principal, so the rail requires an ownership check before it sends anything (INV-12). Nothing composes it yet.
- Tests added (REQ, INV): `rail_test.go` (REQ-ENV-012, INV-07, INV-12, AGENT-25).
- Conflicts raised: ledger entries and candidates from Fineract (the CONFLICT block on the pull request).

## Pre-work for the next agent
- Exact next step: the `Ledger`, `Transactions` and identity reads (the last needs the principal route of noema#1198 and its proxy route on noema#1211), the one scenario data set, then the same-verdict test.
- Files to read first: `services/core/adapters/targetread/README.md`, `benchmark/fixtures/standin.py`.
- Do not touch: `synthetic/standin`.

# Session 2026-12-07 15:00 WAT · ENV-26

## Session summary
- What changed: noema#1273: the rail reads the core's `<kind>:<id>` reference (it refused every real one); `NewAccounts` (candidates, ledger, ownership); `benchmark/fixtures/vellum.py` (the seed of one fixture, from the stand-in payload); the parity test. noema#1377: the field probe, extended to record what an undo leaves.
- Why: A989, A913.
- Risks, and how they are contained: nothing composes the adapter, so no run changes. Unknown stays unknown.
- Tests added: INV-07, INV-12, INV-14, AGENT-25, REQ-ENV-009, REQ-ENV-012.
- Regression cases added: the reference form (`ref_test.go`).
- Debt entries: none.
- Conflicts raised: `NOT_POSTED` against A913's "Fineract for accounts and transactions" (on noema#1273).

## Pre-work for the next agent
- Exact next step: a loader that runs `vellum.derive` output against Fineract and the mocks, once the mocks accept a case's records (V); then the same-verdict test on the composed core (EL).
- Open questions (owner): the `NOT_POSTED` representation (Architect); the mocks' load route (V).
- Files to read first: `services/core/adapters/targetread/README.md`, `benchmark/fixtures/vellum.py`.
- Do not touch: `synthetic/mock_*` (V).

## 2026-12-07 · IL · A1018, never-posted transactions
- Probe on the live stack (noema#1393, run 47893376363): `holdAmount` refuses `note` (400); a hold placed without it keeps its external id and `reasonForBlock`, is flagged `amountHold` and changes the on-hold amount.
- So the hold option fails A1018's condition. `vellum.manifest(suite)` marks those cases "not on Fineract": 7 of 327 in the dev suite (generator 1.4.0, seed 20261020).
- The mark is not in `benchmark-suite-manifest.v1`: that schema is closed and has no field for a target.
- Closes the `NOT_POSTED` question above. Still open: the mocks' load route (V).
