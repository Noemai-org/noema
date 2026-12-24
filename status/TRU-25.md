# Session 2026-12-24 · TRU-25 (where a tenant's handoffs go)

## Audit and overlap
| Item (tasks.csv, TRU-25) | On `main` | Built here |
|---|---|---|
| The tenant's versioned settings choose the handoff channel, per capability if wanted (A1867) | No | `handoff-setting.v1` and two more contracts, migration 0091, `orchestrator/handoff/settings` |
| An authenticated operator changes them and each change is recorded | No | The store and its CONFIG_CHANGED event. The route that verifies the operator's token is not here |
| A missing setting fails closed | No | `settings.At` returns `ErrNone` |
| GOVERNED with no chosen destination is refused | No | Not here: the mode rules are in noema#1622 and noema#1628 |
| The channel network, core only, closed | No | Not here: its own pull request, which IL reviews |

Overlap: generated registries (`internal/contracts/registry_gen.go`, `contracts/registry.py`) are changed by every contract pull request; the later to merge regenerates. Stacked on noema#1699.

## Session summary
- What changed: three new contracts, the migration, the store, tests, README.
- Why: the enterprise, not the pack or the core, decides where its handoffs go (A1867, A1900).
- Risks, and how they are contained: a changed channel could redirect a handoff that is already decided. `At` reads the version that held at an instant, so a send can be bound to the version it was decided under; the workflow that does so is a later pull request.
- Tests added (REQ-TRU-017, REQ-SEC-004, REQ-AUD-001, INV-12, INV-30, EC-E16): `orchestrator/handoff/settings/settings_test.go`, 25 fixtures.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants, 15, each caught: a stale version accepted; the tenant comparison dropped; the request's rules skipped in `Set`; half a connector accepted; the default wins over the capability's own; the oldest version read; the instant ignored; `before` left out of the event; no lock; the version chain unchecked; the row not bound to the event's content, kind, time or operator; the read policy opened to every tenant. Two of them survived at first, because the version chain refused those rows for another reason; the test now offers rows that only the mutated check would refuse.
- Boundary and fault cases: empty, half-named and address-shaped choices; markup in the label; six operators at once; the Record refuses the event; another tenant's login; an event written past the store, with a skipped version and of another kind.
- What this does not prove: that the connector id names a qualified connector. The setting may name one that does not exist; Execution reads the signed qualification before any send.
- Local database runs used PostgreSQL 16.16 with the repository's vendored pgsodium; the 17.11 result is CI's.

## Pre-work for the next agent
- Exact next step: the delivery status and the list read (HO); the operator route, stacked on noema#1628.
- Files to read first: `services/core/orchestrator/handoff/README.md`. Do not touch: `record-event.v3.json`.
