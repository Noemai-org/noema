# services/core/cmd/mcpfacade

Date: 2026-12-20 · Status: built as a draft (BEN-39 M2). Held: it merges only after every P task, and only after the SoT text for A1499 is applied (the CONFLICT block in `status/BEN-39.md`). Not in the core image and not in any Compose profile.

## What this is for

An agent that speaks MCP can send a proposal to Noema through this facade. The facade is a thin, stateless transport in front of the core's two agent routes. It adds no authority: every check and every decision is the core's.

- **`propose_action`** forwards the arguments to `POST /v1/proposals`.
- **`get_proposal_status`** forwards `proposal_id` to `GET /v1/proposals/{proposal_id}` (read-only).

Both run with the agent's own credentials. The facade copies the caller's `Authorization` header and its `Noema-Agent-Signature` header exactly, and no other header of the caller's. It never signs. It holds no key, grant, token or session, and keeps nothing between requests.

## Tasks and requirements

- BEN-39 M2 (the build row in `status/BEN-39.md`; design D1, D3, D4, D8 and D11 of the Phase 0 note). M1 is the [OPEN] on the MCP library and revision, in the same file.
- PERD: REQ-TRU-011. SoT: POC-FR-16, BD-13, INV-12, AGENT-10, AGENT-09, INV-07, AGENT-07, AGENT-13, AGENT-14, AGENT-16.

## What is done

| Part | Behaviour |
|---|---|
| Transport | JSON-RPC 2.0, one message per HTTP POST, one JSON reply. GET, DELETE and every other method get 405. No session id, no SSE stream. A notification gets 202 with no body, and nothing is done with it. A batch, a response message, a non-object `params`, a null or fractional `id` and any extra envelope member are invalid requests. |
| Strict JSON | The body is valid UTF-8 and one JSON value, and no object repeats a member, at any depth (`strictjson.go`). `encoding/json` would keep the last of two repeated members silently. |
| Methods | `initialize`, `ping`, `tools/list` and `tools/call` only. Anything else is method-not-found (-32601): no resources, prompts, sampling, elicitation, completion, logging or discovery. |
| `initialize` | Answers the configured revision and the capability `tools` only (no `listChanged`). The revision is a setting, not chosen here (M1). |
| Tools | Exactly two. An unknown tool name is invalid params (-32602). The descriptions are fixed text: the reply is a decision, ALLOW is not completion, and OUTCOME_UNKNOWN (or progress EFFECT_NOT_ESTABLISHED) is not success. |
| `propose_action` | The arguments must be one closed `action-proposal.v1` object. It is checked with the generated `contracts.ActionProposalV1`: closed, required members, scalar `params`. Any other member is refused, an identity member included. The core checks the full contract. |
| Exact bytes | The arguments are forwarded as the bytes the caller sent, never re-serialised (see "The signature" below). |
| `get_proposal_status` | The arguments must be exactly `{"proposal_id": …}` matching common.v3 `ProposalId` (a test holds the pattern equal to the contract). |
| Credentials | Exactly one non-empty `Authorization` header and exactly one non-empty `Noema-Agent-Signature` header. Otherwise the call is refused before anything is sent. |
| Reply | A 2xx JSON object from the core is the tool result unchanged: `structuredContent` is the core's bytes, and the one text item is the same reply as a string. A 4xx or 5xx JSON object is a tool error (`isError: true`) carrying the core's error envelope unchanged. Anything else is a tool error saying the state is not known and this is not success: no reply by the deadline, a redirect (never followed), a reply over the bound, or a reply that is not a JSON object. |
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
| `NOEMA_MCP_CORE_BASE_URL` | the core edge's origin, `http` or `https`, with no path, query, fragment or user info |
| `NOEMA_MCP_CALL_TIMEOUT_MS` | the deadline of one call to the core |
| `NOEMA_MCP_READ_TIMEOUT_MS` | the bound on reading one incoming request |
| `NOEMA_MCP_MAX_BODY_BYTES` | the bound on one incoming request body. It is read through the bound plus one byte and no further. |
| `NOEMA_MCP_MAX_REPLY_BYTES` | the bound on one reply read from the core |
| `NOEMA_MCP_PROTOCOL_VERSION` | the MCP revision answered by `initialize` (YYYY-MM-DD) |

The client of the core uses no proxy from the environment, follows no redirect and asks for no compression.

## How to test

```bash
cd services/core && go test ./cmd/mcpfacade/
```

The core is stood in by `net/http/httptest`. These are the transport's own tests; the core's routes (P6) are not built on this branch.

## What is not done

- Not composed into any image or Compose profile, and not run against a live core.
- M3 (the cases re-run through the facade) is not done.
- No write timeout is set on the listener; a value would be invented. It is open, with the other values above, for the Founders (D16).
- Rate limiting is the core's (D9); the facade adds none.
- The header name `Noema-Agent-Signature` is copied here from P2, which is not merged. When this branch stacks on P2, the constant should use `proposalsig.Header`.

## Blockers and constraints

- Held on A1499's SoT text and on every P task merging first (build breakdown).
- Standard library only. No MCP library: that choice is the M1 [OPEN].
- No industry or country term (INV-14).
