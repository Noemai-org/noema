# Session 2027-01-03 · ING-24 (BO2)

Task: the agent's status read (`GET /v1/proposals/{proposal_id}`): its token buckets and its 429. REQ-TRU-012, REQ-API-006; SoT §16; AGENT-16; the Founder's configuration of 2 and 3 Jan 2027 (R27).

## Audit (AGENTS §3a)

| done_when | On `main` | Missing |
|---|---|---|
| The route with its state from the Record | `proposalgateway/gateway.go` `Status`, `http.go` `RouteStatus` (BEN-39 P6) | none |
| Status read limits: per session 60/min burst 10, per agent 120/min, per tenant 1200/min, 429 with Retry-After and the words "read rate-limited, action state unchanged" | only the agent's request rate, counted from the Record (`limits.go`, `REQUEST_RATE_LIMITED`); no read bucket | built here: `readlimit.go`, `Config.Reads`, `Refusal.RetryAfter` and `Refusal.Message`, `Retry-After` in `http.go`, the settings file in `cmd/core` |
| Four outcomes and the hold state in the reply | `proposal-reply.v1` progress names six states; no hold state | NOT built: needs a new reply version (proposal-reply.v2) after the hold contract (#2138) lands; see gaps |
| Batch status read | none | NOT built: needs a new contract |

## Session summary
- What changed: `readlimit.go` (three token buckets, Allow spends from all three or none, Retry-After rounded up to whole seconds and at least one, idle buckets swept, `LoadReadLimits` with no default), the gateway refuses a status read over a bucket before the Journal or the Runner is read, and refuses every status read when no limiter is set (fail closed). `cmd/core` reads `NOEMA_AGENT_READ_LIMITS_FILE` and Mode 2 does not start without it.
- Overlap (§3b): `proposalgateway/gateway.go`, `verify.go`, `reply.go`, `http.go` are also edited on `feat/ING-21-agent-resume` ([noema#2131](https://github.com/Noemai-org/noema/pull/2131)); checked with `git diff origin/main...origin/feat/ING-21-agent-resume -- services/core/proposalgateway`. Whichever merges second merges the other's branch (no rebase).
- Tests (red commit `57ccab0d3` did not compile): bucket burst and refill; agent bucket shared by sessions, tenant bucket by agents; a refused read consumes nothing; Retry-After is the longest wait of the empty buckets; a read larger than a burst is refused; idle buckets are swept; no defaults; `LoadReadLimits` refuses missing, zero, unknown, repeated, text, empty, array and trailing input; a status read over the limit is a 429 with TRY_LATER, Retry-After and the words, and the Runner is not called; no limiter means a 503; the `cmd/core` file is read as given and has no default.
- Hand mutants, each caught: refused read takes tokens, a nil limiter allows the read, an off-by-one in the comparison.
- Existing test worlds (gateway and pool) pass `roomyReads`, a limiter with SYNTHETIC values no other test can reach; no existing assertion changed.

## Values
The Founder's (R27): session 60 per minute, burst 10; agent 120 per minute; tenant 1200 per minute. They belong in the deployment's file, not in code.

## Named gaps (not guessed)
- Burst of the agent and tenant buckets: the Founder gave none. `ReadLimits` has a field for each and no default. **Needs Founder: two numbers** (a bucket whose burst equals its per-minute count is the obvious reading, and it is not assumed).
- The words travel as the message of reason class TRY_LATER. A separate machine code for "read rate-limited" is an errors version bump (errors.v5 is pinned, AGENT-15); not done.
- Four outcomes and hold state in the reply, and the batch read: each needs a contract (proposal-reply.v2, a batch schema), stacked after [noema#2138](https://github.com/Noemai-org/noema/pull/2138); next PR.
- The per-agent window of `limits.go` (counted from the Record) is unchanged.

## Pre-work for the next agent
- Exact next step: proposal-reply.v2 with the four product outcomes and the hold state, then the batch route charging n tokens (`Allow(..., n)` already supports it).
- Do not touch: errors.v5, proposal-reply.v1.
