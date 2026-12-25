# Session 2026-12-24 · EXE-18 (a handoff goes to its connector once)

## Audit and overlap
| Item | On `main` | Built here |
|---|---|---|
| A handoff is sent to the tenant's connector (A1853, A1869) | No: only the old escalation path, which opens a case | `orchestrator/handoff/delivery`: Trust's grant, Execution's one spend, Outcome's verdict |
| A lost reply, a retry, a crash or a second worker never sends a second message | The grant is spent once, but two grants could be issued for one handoff | Migration 0095: one stored grant per handoff, the only one that is ever executed |
| Failed or unknown delivery raises an ops alert and stays ESCALATING (A1852, A1881) | No: nothing in the core wrote `OPS_ALERT_RAISED` | One alert per handoff, with `handoff-alert-payload.v1` |
| A spent attempt with no answer gets a receipt | `Controller.Recover` handles every attempt of a tenant and has no production caller | `Controller.RecoverGrant` for one grant, asked for once that grant has expired |

Overlap: none of the edited files is in another open pull request's diff in the same lines, except the generated registries and `contracts/INVENTORY.md`.

## Session summary
- What changed: the contract, migration 0095, the package `delivery`, `RecoverGrant`.
- Why: the brief's items 8 and "never sends a second message". Each round asks the Record what is due and does that one thing. `delivery.Next` is the whole rule and is a pure function.
- Risks, and how they are contained:
  - Two workers are given two grants: the first row wins, and the other grant expires unused.
  - One worker says "not sent" while another sends: a choice and an end take the same lock and exclude each other.
  - A receipt written too early would call a late answer unknown: it is written only after the grant expired. If the real answer is still on its way it loses, and Outcome verifies the write by its key either way.
  - Handoffs that fail each round would fill the page: the next round starts after the last one looked at.
- A decision made in OFF or READ is not sent. It raises `NOT_CONFIGURED`, so that somebody is told.
- Tests added (REQ-TRU-010, REQ-EXE-006, REQ-SEC-004, REQ-AUD-001; INV-03, INV-04, INV-07, INV-12; EC-E09, EC-E16): `orchestrator/handoff/delivery/*_test.go`, `execution/ledger/ledger_test.go (`TestRecoverGrantWritesTheReceiptOfThatGrantAlone`)`, six contract fixtures.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## What this does not do
- Nothing calls it yet: the wiring is the next pull request. No connector is used and nothing leaves the process.
- A handoff for which Trust or a read fails each time is tried each round and shows as sending. How long before that becomes an alert needs a value, so it is an [OPEN] entry (AGENT-16).
- Who releases a held send, and how, is an [OPEN] entry: here nothing is sent again by itself.

## Pre-work for the next agent
- Exact next step: compose the courier in `cmd/core` beside the arrivals sweep.
- Files to read first: `orchestrator/handoff/delivery/next.go`, `migrations/0095_handoff_delivery.sql`.

## Adversarial QA
- Red, run locally: 13 of the 14 tests of the package and the recovery test failed on stubs. The one that passed then says that nothing is done for another setting, which a stub also satisfies.
- Hand mutants: the list and the result of each run are in the pull request.
- Boundary and fault cases: a crash after the send, a second start, four workers, a grant after the end, an end after a grant, an append that fails, a page of one, another tenant's login, another matter's grant, another receipt's verdict, a SHADOW item, a console item, a changed setting, rows changed or deleted by a superuser.
- Local database runs used PostgreSQL 16.16; the 17.11 result is CI's.

# Session 2026-12-25 19:30 WAT · EXE-18 (noema#1720, EL's review, A2209)

## Session summary
- What changed (noema#1720): when a grant was spent and Execution holds no attempt to store a receipt for, the delivery ends as `UNKNOWN` with its one alert. Before, every round asked again and nobody was told. `RecoverGrant` of the courier's port now returns its count, as the controller's always did.
- Why: EL's review, finding 1; A1881 wants one alert that ends it.
- Risks, and how they are contained: another writer may store the receipt at that moment, so `Store.End` looks once more under its lock and then raises nothing.
- Tests added (REQ-TRU-010, INV-07): `TestASpentGrantWithNoAttemptToRecoverEndsWithOneAlert`, three cases; red `e4f9a2f6c`.
- Mutants: five killed, with an unchanged control that passes; a sixth did not compile and is not counted.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after release A has merged, take in `main` and retarget. Then a decision about no capability names its mode, and `sends("")` can go.
- Open questions (owner): a send's own timeout is not bounded by the life of its grant. A recovery during such a send is safe (nothing is sent again, INV-07), but the delivery may end as `UNKNOWN` although the message arrived. A bound is a value (AGENT-16).
- Files to read first: `services/core/orchestrator/handoff/delivery/next.go`.
- Do not touch: the order of the questions in `Next`.
