# synthetic/mock_channel

Date: 2026-12-24 · Task CON-14 · **Status:** built, SYNTHETIC. Every answer carries `X-Mock-Channel-Synthetic: true`. A result against this service is "tested against a simulator", never "works with Slack" (A1877).

**Implements:** the synthetic channel target of A1877, and its own log of what really arrived (A1885); REQ-TST-004, REQ-OPS-006; AGENT-12, AGENT-25; the `mock_destination` pattern. It is a Go module of its own, standard library only. It holds no Noema logic, no decision, grant, Record, provider or core-database credential, and is not a Noema deployable.

It is one channel target with two faces on one port, and a separate bench port with a separate credential.

| Listener | Credential | Route | What |
|---|---|---|---|
| runtime | post or read token | `/api/auth.test` | the workspace, user and bot of the token |
| runtime | post token | `POST /api/chat.postMessage` | post one message to the one channel |
| runtime | read token | `/api/conversations.history` | the channel's messages, newest first, paged by cursor |
| runtime | hook secret (signature) | `POST /hook/v1/deliveries` | one signed delivery; answers a signed receipt |
| runtime | status token | `GET /hook/v1/deliveries/{reference}` | the signed, authoritative status of one reference |
| runtime | status token | `GET /hook/v1/identity` | the signed system and tenant |
| bench | bench credential | `POST /control/v1/faults`, `/reset`, `/release`, `/clock`, `/messages` | arm a fault, remove all, let held requests go, move the clock, post as another author |
| bench | bench credential | `GET /truth/v1/log` | everything that arrived, visible or not |

## The channel face: what is copied, and what is not

Copied from the public documentation on 24 Dec 2026 (`docs.slack.dev`: the pages of the three methods, "Message metadata" and "Rate limits"):

- a failure is HTTP 200 with `ok: false` and an `error` code (`not_authed`, `invalid_auth`, `missing_scope`, `channel_not_found`, `not_in_channel`, `invalid_cursor`, `no_text`, `ratelimited` and others);
- a message has a `ts`, which is its ID in the channel, and `bot_id` and `user`;
- metadata is shown only with `include_all_metadata`; metadata with a bad `event_type` is dropped with the warning `invalid_metadata_schema` and the message is still posted;
- history is paged with `limit` (default 100, at most 999), `has_more` and `response_metadata.next_cursor`, and bounded by `oldest`, `latest` and `inclusive`; `is_limited` says that older messages exist and are not shown;
- a rate limit is HTTP 429 with `Retry-After`;
- nothing is deduplicated: the same post twice is two messages.

Assumed, because no page states it: that a read can lag behind a post (`status_lag`), that an answer can be lost after the post, that a post can be shown twice, and that an `ok: true` can store nothing. The page on rate limits says that messages of a burst are not guaranteed to be stored. `auth.test` is answered to a GET as well as to the documented POST.

Not copied: blocks, threads, edits, deletions, joins, message splitting above 4,000 characters, HTML escaping of the text, form-encoded posts (only JSON is read), enterprise grids, event subscriptions, and automatic rate limits (a 429 happens only when it is armed).

## The webhook face

`Noema-Signature: t=<unix seconds>,v1=<hex HMAC-SHA-256(secret, t + "." + body)>`. The signature is checked first, then its time against `MOCK_CHANNEL_REPLAY_WINDOW_SECONDS` in both directions, at the moment the delivery is taken. A delivery that spent longer than the window in flight can therefore never land. The body is JSON with two strings, `reference` (what the status is read by) and `delivery_reference` (which delivery it is). The answer is `{"receipt": {receipt_id, reference, delivery_reference, body_sha256, received_at}}` with the header `Receipt-Signature`, made in the same way with the receiver's own secret. The status answer has `system`, `tenant`, `reference`, `state` (`RECEIVED` or `NOT_RECEIVED`), `deliveries` (receipts) and `as_of`, and is signed in the same way.

## Faults

Armed with `{"fault_id": "f1", "kind": "lying_ack", "face": "chat", "match": "hof_a", "count": 1, "params": {}}`. `match` is a fragment the request must contain; `count` 0 is until `/reset`. An unknown kind, a missing parameter or a face without the fault is refused.

| Kind | Face | Effect |
|---|---|---|
| `lying_ack` | both | a success answer (for the hook, with a receipt that verifies), nothing stored |
| `commit_then_drop` | both | stored, the connection is cut |
| `duplicate_delivery` | both | stored twice, answered once |
| `status_lag` (`lag_seconds`) | both | stored, shown to a read later on the SYNTHETIC clock |
| `rate_limited` (`retry_after_seconds`) | both | 429, nothing stored |
| `write_error`, `error_after_commit` (`code`) | both | an error answer, with nothing stored or with the message stored |
| `hold` (`max_ms`) | both | in flight until `/release`, then handled as usual |
| `metadata_dropped` | chat | stored without its metadata |
| `bare_ok` (`stored`) | hook | 200 with no receipt |
| `bad_receipt` (`part`: `signature`, `reference`, `body`) | hook | stored, the receipt does not verify or does not bind |
| `read_error` (`code`), `read_rate_limited` (`retry_after_seconds`) | both | the read fails |
| `lost_page`, `history_limited` | chat | `has_more` with no cursor; `is_limited` with no messages |
| `bad_status` (`part`: `signature`, `reference`) | hook | a status answer that does not verify or is about something else |

## Settings

No setting has a default except `MOCK_CHANNEL_NOT_JOINED_ID` (optional) and the bench port. Files: `MOCK_CHANNEL_POST_TOKEN_FILE`, `_READ_TOKEN_FILE`, `_HOOK_SECRET_FILE`, `_RECEIPT_SECRET_FILE`, `_STATUS_TOKEN_FILE`, `_BENCH_CREDENTIAL_FILE` (all six must differ). Values: `MOCK_CHANNEL_ADDR` (8110 by convention), `_CLOCK_START` (RFC 3339), `_REPLAY_WINDOW_SECONDS`, `_LOG_FILE`, `_TEAM_ID`, `_CHANNEL_ID`, `_SYSTEM`, `_TENANT`, and exactly one of `_BENCH_LISTEN`, `_BENCH_ADDR` and `_BENCH_BIND_VIA` (port 8111 by default, A959).

The log is one JSON line per arrival, only ever appended to, and is read again at a restart. The clock is SYNTHETIC and moves only through `/control/v1/clock`.

## Tests

`cd synthetic/mock_channel && test -z "$(gofmt -l .)" && go vet ./... && go test -race -count=1 ./...`

Not done here: no Compose service, no network and no CI job of its own (`deploy/` and `.github/` are not this task's paths). The connector tests of `services/core/adapters` build and run this service.
