# OUT-04 · the inbox of inbound events, and a wait that ends

# Session 2026-12-24 · OUT-04 · G2

All data is SYNTHETIC. Base: `feat/INP-01-plain-text-follow-up` (noema#1789), because this work uses its rules for who may take an investigation out of WAITING and the timer below it.

## Audit before building (AGENTS 3a)

| What the task asks | `main` and the base already have | Missing, built here |
|---|---|---|
| "Duplicate and out-of-order fixtures pass" (tasks.csv) | the contract `contracts/schemas/inbound-event.v1.json`; the relay, `synthetic/webhook_relay`, which checks the signature and the age and keeps verified deliveries for a pull | the pull, the inbox, the tests |
| One inbox row per logical event (REQ-API-008) | nothing: no table, no writer of `INBOUND_EVENT_RECEIVED` (only the type tables of `record/` name it) | migration 0104, `orchestrator/investigations/inbox.go` |
| A delivery is a trigger and never a fact (INV-19, INV-20) | nothing reads one | `evidence/notices` returns the reference alone; the evaluation reads every source again |
| A watch and a deadline (REQ-RES-005) | Trust answers WAIT with `reevaluate_at` (T10, T11), and keeps no Decision Record of it; nothing ever acts on it: the only way out of WAITING is a person's message (`cmd/core/followups.go`) | `cmd/core/wait_timer.go` on the timer of AMB-05, `cmd/core/wait_continuation.go` |
| The row moves once whoever asks (REQ-STM-001) | compare-and-swap on the version | `Store.Trigger` uses it and keeps the trigger in the same transaction |
| Late evidence after an escalation starts a fresh verification through Outcome (REQ-RCV-004) | Outcome has no caller for a second verification of a case that was handed off | **not built**: the notice is on the Record of the conversation and nothing else follows |

## Overlaps (AGENTS 3b)

`cmd/core/compose_lapses.go`, `recorder.go`, `compose_surfaces.go` and `compose.go` are also changed by the open AMB-02, AMB-05, EDG-02, EXE-19 and BEN-39 branches; the first three of those are under the base. New behaviour is in new files and the composition is one small commit. No open branch holds an inbox or a migration 0103 to 0109 at the time of the scan; `0104` is a claim (A34).
