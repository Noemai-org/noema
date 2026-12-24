# services/core/edge/events

Date: 2026-12-06 · Status: built and tested; the route is mounted by `cmd/core` when its feed is configured

## What this is for

It streams a customer's conversation progress to their app as server-sent events: `GET /v1/conversations/{conversation_ref}/events` sends `sse-event.v1` payloads (`progress`, `clarification`, `confirmation`, `answer`, `error`). It writes only what its `Feed` returned as committed state, asked as the verified session's principal and tenant. The customer app depends on it.

## Tasks and requirements

- EDG-02 – Core edge: the server-sent events route – In progress, blocked=true (tasks.csv; `status/EDG-02-wire-events.md` says in review noema#726)
- EDG-01 – session (role and principal) – In progress, blocked=true
- PERD REQs: REQ-API-001, REQ-API-002, REQ-SEC-003. SoT: INV-12, AGENT-13. Ruling A170, A154.

## What is done

- `events.go`: an `Event` holds a cursor and exactly one payload; the handler sets `event` and `schema_version` itself, round-trips through the generated strict decoder, requires canonical UTC instants, and refuses any text the injected masker would change (no run of five or more digits). A conversation that is not the caller's is the same 404 as one that does not exist. `Last-Event-ID` resumes; a malformed one is 400. A feed failure mid-stream is a retryable error event `DEPENDENCY_UNAVAILABLE`; keepalive comments are sent when idle; pre-stream errors use the `errors.v3` envelope.
- Limits: a stream never outlives the token (smaller of `MaxStream` and remaining token life); each write has a deadline; open streams are capped overall and per principal; a feed answer over `MaxBatch` is a bad answer; the handler checks the end-user role (`session.RoleEndUser`); the response carries `X-Accel-Buffering: no`. Every limit is configuration with no default (`NOEMA_EVENTS_*` settings in `cmd/core/wire_events.go`).
- The Feed over the Record is `cmd/core/wire_events.go`; the route is mounted in `cmd/core/compose.go`. Tests: `events_test.go`, `frame_limit_test.go`, `payload_ownership_test.go` (no database).

## What is not done

- The feed emits progress, the confirmation card and, since EDG-02's clarification step, the card of the one open question about candidates (`cmd/core/wire_events_clarification.go`). It emits no `answer` event: that needs decisions.
- A question for one slot's value (`clarification-view.v1`, A998) is built by the feed and not sent: `Event` has no member for it until noema#1397 merges. Until then it is withheld and counted.
- Stated limits: the generated decoders check shape, not patterns or bounds; a session revoked mid-stream is not noticed; `MaxBatch` bounds what is written, not what the feed builds.

## Blockers and constraints

- INV-12: principal and tenant from the session. Writes only committed state (PERD 40). A writer that cannot take a write deadline gets 500 `INTERNAL_SAFETY_BLOCK` and no stream.

## What it needs

The per-tenant Record reader and the `NOEMA_EVENTS_*` settings, all required once the reader is set.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `edge` and `edge/session` | role gate and principal | [../README.md](../README.md) |
| `cmd/core` | the feed and the mount | [../../cmd/core](../../cmd/core/) |
| `record/chain` | the feed reads and verifies the chain | [../../record/chain](../../record/chain/README.md) |
| Contract | `sse-event.v1` | [../../../../contracts/schemas](../../../../contracts/schemas/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./edge/events/` (no database).

## Sources and gaps

Read: old README, `cmd/core/compose.go` and `wire_events.go` greps, `status/EDG-02-wire-events.md`, tasks.csv. The old line "the mount line is a later PR" is replaced by the grep result. Not recorded: how an answer event gets its content.
