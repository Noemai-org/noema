# Status · INP-01 slice 4 · INVESTIGATION_RESUMED (Core Engineer 2), STACKED ON noema#1074 (slice 3, which stacks on noema#1053)

Updated 2026-11-28. All data is SYNTHETIC. PR noema#1076.

## Built
- **A816 (1 Dec 2026, interim, relayed): the resume is appended INSIDE the save transaction**, like CLARIFICATION_ANSWERED (A795 item 3). `intentstore.Store.SaveResuming` appends `INVESTIGATION_RESUMED`, then `INTENT_ADMITTED`, then stores the row, in one transaction; if any part fails none stands. The event names the investigation by the intent id and the version before the saved one, both derived from the saved version itself (version 2 or more, `supersedes` = `<id>@<version-1>`, else refused before anything is written), so it cannot disagree with the row; the payload is `prior_intent_id` and `prior_version` only (AGENT-13).
- `interpreter.ResumingSaver`: a follow-up (an `Input` with a `Prior`) is saved only through it; a first turn through `Save`; a follow-up refused at the gate through neither. A Saver that cannot record the resume does not save a follow-up (`ErrSave`), so a follow-up is never stored without its event. `intentstore.Store` implements it (compile-time check). A failure of the one transaction, the Record's included, is `ErrSave` (it was `ErrRecord` when the append was a separate step).
- **Removed** (superseded by A816, nothing used them outside this PR): `Config.Resumed`, `interpreter.Resumes` and `RecordRecorder.Resumed` with their tests.
- **Red first:** `73b82c6d` (the port type and a stub; three interpreter tests fail locally on the call order and the refused Saver; the four `SaveResuming` DB tests run only in CI because `pgsodium` is not available to a local run). The earlier slice's red was `8bd0e069c`.

## Not done
| Item | Owner |
|---|---|
| passing `*intentstore.Store` as the `Saver` (it is one already, `cmd/core/wire_understanding.go`: nothing to wire for the resume) and `RecordRecorder` as the resolver's `Denials` | EL |
| slice 6: the `States` and `Denials` over the Record, the edge call, PUS-08 end to end, US-11 and the concurrent follow-up on real Postgres | C2 with EL's read |

## Added later the same day (slice 6b): the denial event
`RecordRecorder.Denied(ctx, tenantID, actor, correlationID)` appends `SECURITY_EVENT` of kind `CROSS_SCOPE_ATTEMPT` for a follow-up that named another principal's investigation (`understanding/resume.Denials`, #1075): the session's tenant and the asking actor, the chain asked for as the subject, and the payload `{"scope":"PRINCIPAL"}` only (no principal or reference of the other customer, AGENT-13). A missing tenant, actor or chain is refused and nothing is appended. Red `241f4910a` (stub and two database tests, CI only); green after it.
