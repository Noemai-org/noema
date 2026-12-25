# adapters/slack

Date: 2026-12-24 · Task CON-14 · **Status:** built, not wired. **Tested against a simulator** (`synthetic/mock_channel`), never against a real workspace (A1877).

**Implements:** the handoff delivery to one channel (A1870 to A1873, A1881); REQ-CAP-007, REQ-EXE-010, REQ-OPS-006; INV-07, INV-37, INV-38; AGENT-07, AGENT-08, AGENT-13, AGENT-21. It is a Target of the connector SDK (`platform/connectorsdk`). `net/http` only; no package of the vendor, and never an incoming webhook, which cannot be read back.

## What it does

Command `deliver_handoff`, subject `noema.handoff:<handoff_ref>`. It posts one message with `chat.postMessage`: fixed wording around six closed parameters, with markup, mentions and link previews turned off, and one opaque reference in the message metadata. The reference holds the handoff, the idempotency key and the digest of the payload. It then reads the history of the one configured channel (`conversations.history`) and answers APPLIED only when it finds that reference on a message of its own bot.

| What happens | Answer |
|---|---|
| The message is found | APPLIED, or DUPLICATE for the same key again |
| `ok: true`, and the message is not found | TRANSPORT_UNKNOWN; `find_effect` is NOT_YET_KNOWN |
| No answer, a timeout, a 429, a 5xx, an undocumented error code | the read-back decides; not found is TRANSPORT_UNKNOWN |
| A documented error that comes before the store (`channel_not_found` and others in `message.go`) | REFUSED |
| A refused credential | REFUSED, and nothing more is sent until `Bind` succeeds again |
| Another tenant, subject, command, parameter name or shape | REFUSED, nothing sent |
| A message by any other author, whatever metadata it carries | not evidence |

**It cannot prove absence.** "Not found" is never "not there". Each of these leaves the answer unknown: a history that lags; a page that fails or is rate limited; `has_more` without a cursor; `is_limited`; more pages than `MaxPages`; a message older than `Lookback`; a message whose metadata was dropped; a message that was deleted. An apply that cannot read the history first sends nothing (STATE_UNREADABLE).

**Nothing is resent.** Within one process, a handoff that was posted and is not visible is not posted again: the same request is TRANSPORT_UNKNOWN and another key is REFUSED. That memory is lost at a restart. After a restart, a message that is visible is found by its reference. A message that is not visible after a restart is the one gap: a new apply for it would post again, so the caller must keep to AGENT-07 and AGENT-08 and send no second apply while the outcome is unknown. Two processes that apply the same handoff at the same instant have the same gap.

## Guarantees, as the conformance suite measured them on the simulator

All 23 safety checks pass; tier C. Missing: `NO_ATOMIC_APPLY`, `NO_DEDUP_WINDOW`, `NO_PER_ORIGINAL_RULE`, `UNFENCED_OTHER_WRITERS`, `NO_AUTHORITATIVE_ABSENCE`, `FINALITY_UNKNOWN`. `NO_INDEPENDENT_VERIFICATION` is not missing: the read uses another credential and another method than the post. The simulator shows a post at once, so the suite measures read-your-writes as held; the connector still declares EVENTUAL, because the documentation promises nothing.

## Configuration

`Config` has no defaults; a missing value is refused.

- Identity: `Tenant`, `Team`, `Channel` (an ID, not a name), `BotID`, `BotUser`. `Bind` checks the author with `auth.test`.
- Address: `BaseURL` and `Host`. https only, except with `Synthetic`. No redirect is followed and no proxy of the environment is used.
- Credentials: `PostTokenFile` and `ReadTokenFile`, two mounted files with different tokens. The posting one needs `chat:write`, the reading one the history scope of the channel. One app has one bot token, so this means two apps in the workspace.
- Limits, each to be decided by its owner: `Timeout`, `MaxAnswerBytes`, `PageLimit` (at most 999), `MaxPages`, `Lookback`.

## To confirm on a real workspace (CON-16)

`auth.test` is documented as a POST; it is called with GET, so that a check of the credential is never counted as a write. The rate limits of history depend on how the app is distributed. Metadata is readable by every member and app of the workspace, which is why the reference is opaque.

## Tests

`cd services/core && go test ./adapters/slack` builds and runs the simulator. The conformance report is printed with `-v -run Conformance`.
