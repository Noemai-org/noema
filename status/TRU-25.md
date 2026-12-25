# Session 2026-12-24 · TRU-25 (a tenant's handoffs stay in the operator console)

The console is the only destination (A2043). Adding another later is a new minor of the three contracts.

## Audit and overlap
| Item (tasks.csv, TRU-25; A2043, A2046) | On `main` | Built here |
|---|---|---|
| A stored, versioned setting for each tenant, for a capability if wanted | No | `handoff-setting.v1` and two more contracts, migration 0091, `orchestrator/handoff/settings`. The only value is `CONSOLE_ONLY` |
| Every tenant gets it at set-up, as a recorded change | No | `cmd/modeinit/handoffs.go`: the same `CONFIG_CHANGED` event, by the operator whose token was verified for the first setting, once; before any mode |
| A tenant with none is safe | No | `settings.InForce` returns `ErrNone`; its handoffs stay `ESCALATING` and are listed as `NOT_CONFIGURED` |
| An operator route that changes the setting | No | Not built: there is one value, so there is nothing to change |

## Session summary
- What changed: noema#1738, on the release branch `release/EXE-18-handoff-core`.
- Red `4b645b57b`, green `d949b241e`. CI read the red: core run 51599412383 (`undefined: settings.InForce`) and contracts run 51599412170 (the fixtures).
- Risks, and how they are contained: a set-up run twice, or after an operator's change, keeps what is there. A set-up that cannot record the setting sets no mode either.
- Tests (REQ-TRU-010, REQ-TRU-017, REQ-SEC-004, REQ-AUD-001, INV-12, EC-E16): `orchestrator/handoff/settings/settings_test.go`, `cmd/modeinit/run_test.go`, 29 contract fixtures.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants of this change, 3, each caught: set-up overrides an operator; set-up leaves the setting out; set-up is not committed. The earlier 15 mutants of the store were run before the trim and not again.
- Boundary and fault cases: another tenant's login; markup in the label; a stale version; six changes at once; the Record refuses the event.
- What this does not prove: a tenant set up before this change, by a `modeinit` that did not know it, has no setting until `modeinit` runs for it again. That run is safe to repeat.

## Pre-work for the next agent
- Exact next step: run the bench with `NOEMA_BENCH_MODES` set, so that each bench tenant is set up.
- Files to read first: `services/core/orchestrator/handoff/README.md`. Do not touch: `record-event.v3.json`.
