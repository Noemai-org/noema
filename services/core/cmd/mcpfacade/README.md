# services/core/cmd/mcpfacade

Date: 2026-12-21 · Status: built as a draft (BEN-39 M2). Held: it merges only after every P task, and only after the SoT text for A1499 is applied (the CONFLICT block in `status/BEN-39.md`). Not in the core image and not in any Compose profile.

## What this is for

The scope is A1499, the Founders' decision, quoted from its committed record (`docs/decisions/DEC-2026-12-18-rulings-a1499-a1506.md`, §1.1, in the `docs` repository):

> Noema may expose its own proposal interface through MCP, but does not become an MCP gateway, a server-management platform or a tool-traffic filtering product. BEN-39 does not imply a general-purpose agent platform.

The SoT text that applies it is the Founders' to make; until it is applied this facade stays held.

An agent that speaks MCP can send a proposal to Noema through this facade. The facade is a thin, stateless transport in front of the core's two agent routes. It adds no authority: every check and every decision is the core's. It refuses no tool call of its own (A1682): a refusal is the core's, so the core records it and counts it.

- **`propose_action`** forwards the arguments to `POST /v1/proposals`.
- **`get_proposal_status`** forwards `proposal_id` to `GET /v1/proposals/{proposal_id}` (read-only).

Both run with the agent's own credentials. The facade copies the caller's `Authorization` and `Noema-Agent-Signature` header values exactly as sent (none, one or more of each, in order), and no other header of the caller's. It never signs. It holds no key, grant, token or session, and keeps nothing between requests.

## Tasks and requirements

- BEN-39 M2 (the build row in `status/BEN-39.md`; design D1, D3, D4, D8 and D11 of the Phase 0 note). M1 is the [OPEN] on the MCP library and revision, in the same file.
- PERD: REQ-TRU-011. SoT: POC-FR-16, BD-13, INV-12, AGENT-10, AGENT-09, INV-07, AGENT-07, AGENT-13, AGENT-14, AGENT-16. Rulings: A1499 (scope), A1682 (the core refuses, not the facade; the Go facade tests run in the core job).

## What is done

| Part | Behaviour |
|---|---|
| Transport | JSON-RPC 2.0, one message per HTTP POST, one JSON reply. GET, DELETE and every other method get 405. No session id, no SSE stream. A notification gets 202 with no body, and nothing is done with it. A batch, a response message, a non-object `params`, a null or fractional `id` and any extra envelope member are invalid requests. |
| Strict JSON | The message is one JSON value, valid UTF-8, and no object repeats a member, at any depth, except inside the value of `params.arguments` (`strictMessage`, `strictjson.go`). The arguments are the proposal: they are forwarded as sent, and a repeated member or bad UTF-8 in them is the core's to refuse (case 28). A repeated member of the message itself, `arguments` included, is a parse error: before a tool is chosen, the call is ambiguous. `encoding/json` would keep the last of two repeated members silently. |
| Methods | `initialize`, `ping`, `tools/list` and `tools/call` only. Anything else is method-not-found (-32601): no resources, prompts, sampling, elicitation, completion, logging or discovery. |
| `initialize` | Answers the configured revision and the capability `tools` only (no `listChanged`). The revision is a setting, not chosen here (M1). |
| Tools | Exactly two. An unknown tool name, a `tools/call` with no `arguments` or with a params member other than `name`, `arguments` and `_meta`, is invalid params (-32602): a protocol error, with no proposal to forward. The descriptions are fixed text: the reply is a decision, ALLOW is not completion, and OUTCOME_UNKNOWN (or progress EFFECT_NOT_ESTABLISHED) is not success. |
| `propose_action` | The arguments are forwarded to `POST /v1/proposals` whatever they hold. The facade does not check them: an identity member (case 13), a repeated member (case 28), a missing member or a value that is not an object reaches the core, which refuses and records it. |
| Exact bytes | The arguments are forwarded as the bytes the caller sent, never re-serialised (see "The signature" below). |
| `get_proposal_status` | A `GET /v1/proposals/{segment}` with no body. The segment is the `proposal_id` when the arguments are exactly `{"proposal_id": <string>}` in strict JSON, and otherwise the arguments' own bytes. It is escaped as one path segment, so it can add no segment, query or fragment. The core judges the handle; the tool's input schema shows common.v3 `ProposalId` (a test holds the pattern equal to the contract). |
| Credentials | Copied as sent: a missing, empty or repeated `Authorization` or `Noema-Agent-Signature` header reaches the core as it came (cases 2 and 27), and the core refuses it. |
| Reply | A 2xx JSON object from the core is the tool result unchanged: `structuredContent` is the core's bytes, and the one text item is the same reply as a string. A 4xx or 5xx JSON object is a tool error (`isError: true`) carrying the core's error envelope unchanged. Both carry `_meta: {"noema/coreHttpStatus": N}`, the status the core answered with, so a caller can check it (case 11's 200 or 409). Anything else is a tool error saying the state is not known and this is not success: no reply by the deadline, a redirect (never followed), a reply over the bound, or a reply that is not a JSON object. |
| Origin, version | A request with an `Origin` header gets 403. An `MCP-Protocol-Version` header other than the configured revision gets 400. |
| Logging | None. No header value or body is ever written anywhere. |

### The signature (checked against BEN-39 P2)

P2's `edge/proposalsig` (branch `claude/ben-39-p2-keyverifier`) signs `body_sha256`, the SHA-256 of the **exact body bytes**, not of a canonical form. It also signs the method, the path, the audience, the tenant and the SHA-256 of the exact bearer token.

- So the agent signs the bytes of its `arguments` value exactly as it writes them in the JSON-RPC request.
- The facade forwards those bytes unchanged: `json.RawMessage` copies the literal, without the whitespace around it.
- The signed method and path are the core's: `POST /v1/proposals`, and `GET /v1/proposals/{proposal_id}` with an empty body.
- That is why the base URL may carry no path.

## Settings

Every setting is required and has no default (AGENT-16). The facade refuses to start without each one. An error names the setting, never its value.

| Setting | Meaning |
|---|---|
| `NOEMA_MCP_LISTEN_ADDR` | host:port the facade listens on |
| `NOEMA_MCP_CORE_BASE_URL` | the core edge's origin, `https` only, with no path, query, fragment or user info. The agent's token and signature cross this hop, so `http` is refused, and no flag allows it. The core's certificate is checked against the system's roots. |
| `NOEMA_MCP_CALL_TIMEOUT_MS` | the deadline of one call to the core. It also bounds the dial, the TLS handshake, the wait for the reply's header and an idle connection to the core: each is bounded by the whole call already, so none is looser than before. |
| `NOEMA_MCP_READ_TIMEOUT_MS` | the bound on reading one incoming request: its header, its body and an idle connection. The reply's write is bounded by this bound plus the call deadline, derived: a handler reads the body, makes one call and writes. |
| `NOEMA_MCP_MAX_BODY_BYTES` | the bound on one incoming request body. It is read through the bound plus one byte and no further. |
| `NOEMA_MCP_MAX_REPLY_BYTES` | the bound on one reply read from the core |
| `NOEMA_MCP_PROTOCOL_VERSION` | the MCP revision answered by `initialize` (YYYY-MM-DD) |

The client of the core uses no proxy from the environment, follows no redirect and asks for no compression.

## How to test

```bash
cd services/core && go test ./cmd/mcpfacade/
```

The core is stood in by an `net/http/httptest` TLS server. These are the transport's own tests, and they run in the core CI job (every package of `services/core` is sharded there). `realfacade_test.go` serves the facade as `run` builds it on a loopback socket; it ports the six real-facade tests of M3 (`benchmark/third_party_agent/scripted/test_mcp_facade.py`), which need a facade binary and are skipped in the benchmark job, which has no Go.

## What is not done

- Not composed into any image or Compose profile, and not run against a live core.
- M3 (the cases re-run through the facade) is not done.
- The values of the settings are open for the Founders (D16); none is in the code.
- The facade-to-core hop uses server-authenticated TLS. mTLS between the services (AGENTS §6) is not configured here: [OPEN] for the Architect.
- Rate limiting is the core's (D9); the facade adds none.
- No off-the-shelf MCP agent is shown to work through this facade: each request needs the agent's per-request signature over the exact argument bytes (M4-1, open).

## Blockers and constraints

- Held on A1499's SoT text and on every P task merging first (build breakdown).
- Standard library only. No MCP library: that choice is the M1 [OPEN].
- No industry or country term (INV-14).
