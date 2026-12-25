# services/core/adapters/handoffs

Date: 2026-12-24 · Task: EXE-18 · Status: built and tested against a simulator only; wired to nothing

## What this is for

`Builders()` is the only list of the kinds of handoff connector a build has. A kind is named as its directory under `adapters/`. `execution/handoffconn` takes the list as an argument, so the core names no kind. Requirements: REQ-CAP-007, REQ-EXE-010; INV-12, INV-14, INV-38; AGENT-13, AGENT-16.

## Adding a kind

1. Write the connector on `platform/connectorsdk`, in its own directory.
2. Add a builder here that reads its own closed configuration, and one line in `Builders`.
3. Add its simulated target to `handoffs_test.go`. The core's shared table runs over it unchanged; the test fails if a kind has no target.

## The `config` of a target

Every member is required, has no default and may not be null. An unknown or repeated member, or another letter case, is refused. A member that ends in `_file` is the path of a file that holds one credential; the file must hold something at start-up and is read again at each use. A refusal never holds a value.

| Member | Kinds | What |
|---|---|---|
| `base_url`, `host` | both | the root of the routes, and the one host it may be on |
| `synthetic` | both | `true` only for a simulator: it allows plain http |
| `timeout_ms`, `max_answer_bytes` | both | bounds of one call; the values need a decision |
| `team`, `channel`, `bot_id`, `bot_user` | chat | the one workspace, channel and author |
| `post_token_file`, `read_token_file` | chat | one credential that may only post, one that may only read |
| `page_limit`, `max_pages`, `lookback_seconds` | chat | how far one lookup reads; the values need a decision |
| `system`, `account` | webhook | what the receiver says it is |
| `signing_secret_file`, `receipt_secret_file`, `status_token_file` | webhook | signs a delivery, verifies an answer, reads the status |
| `absence` | webhook | `false`, or `{"replay_window_seconds", "status_lag_seconds", "sole_sender"}` as the enterprise declares it. With `false`, nothing is ever proven absent |

## Tests

`cd services/core && go test -race ./adapters/handoffs` builds and runs `synthetic/mock_channel` on loopback.
