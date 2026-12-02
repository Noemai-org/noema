# orchestrator/lapse

**Implements:** REQ-AMB-006 (US-11; EC-T06, EC-C03 in part). **Owning task:** AMB-05.

The pure rule of the clarification timers: `Config.Next(Investigation, now)` says which lapse is due, if any. All durations are configuration with no default (AGENT-16; `[ADOPTED DEC-2026-10-17]`: 10 minutes, 30 minutes, 72 hours). It reads no clock, no store and no timer: a Temporal timer asks it and Postgres stays the authority (INV-30).

| State | Due | Action |
|---|---|---|
| `AWAITING_CLARIFICATION` | options issued at least `OptionsTTL` ago, not yet expired | `EXPIRE_OPTIONS` (append `CLARIFICATION_EXPIRED`; no state change) |
| `AWAITING_CLARIFICATION` | last activity at least `DormantAfter` ago | `GO_DORMANT` (to `DORMANT`) |
| `DORMANT` | last activity at least `ExpireAfter` ago | `EXPIRE` (to `EXPIRED`, terminal) |
| any other | never | none |

Tests: `go test ./orchestrator/lapse/`. Not here: the Temporal timer, the Postgres read of the facts, the resume with its re-reads (see `status/AMB-05.md`).

`due.go`: `NextDue`, the time of the next lapse (the instant at which `Next` first answers something). `pgread/`: the Postgres read behind the timer (`Facts`, `NextLapse`, `Waiting`); the timer itself is `workflows.ClarificationLapse` (AMB-05, second slice).
