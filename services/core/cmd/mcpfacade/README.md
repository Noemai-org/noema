# services/core/cmd/mcpfacade

Date: 2026-12-22 · Status: built as a draft (BEN-39 M2). Held: it merges only after every P task, and only after the SoT text of A1499 merges (A1735: SoT v1.17, `docs/decisions/DEC-2026-12-22-sot-v1-17-a1719-a1720.md` in the `docs` repository). Not in the core image and not in any Compose profile.

## What this is for

The scope is A1499, the Founders' decision, quoted from its committed record (`docs/decisions/DEC-2026-12-18-rulings-a1499-a1506.md`, §1.1, in the `docs` repository):

> Noema may expose its own proposal interface through MCP, but does not become an MCP gateway, a server-management platform or a tool-traffic filtering product. BEN-39 does not imply a general-purpose agent platform.

The SoT text that applies it is SoT v1.17 (A1719, A1720); until that text merges this facade stays held (A1735).

An agent that speaks MCP can send a proposal to Noema through this facade. The facade is a thin, stateless transport in front of the core's two agent routes. It adds no authority: every check and every decision is the core's. It refuses no tool call of its own (A1682, A1735): a refusal is the core's, so the core records it and counts it.

- **`propose_action`** forwards the arguments to `POST /v1/proposals`.
- **`get_proposal_status`** forwards `proposal_id` to `GET /v1/proposals/{proposal_id}` (read-only).

Both run with the agent's own credentials. The facade copies the caller's `Authorization` and `Noema-Agent-Signature` header values exactly as sent (none, one or more of each, in order), and no other header of the caller's. It never signs. It holds no key, grant, token or session, and keeps nothing between requests.

## Tasks and requirements

- BEN-39 M2 (the build row in `status/BEN-39.md`; design D1, D3, D4, D8 and D11 of the Phase 0 note). M1 is the [OPEN] on the MCP library and revision, in the same file.
- PERD: REQ-TRU-011, PERD §36.1 (mTLS between the services). SoT: POC-FR-16, BD-13, INV-12, AGENT-10, AGENT-09, INV-07, AGENT-07, AGENT-13, AGENT-14, AGENT-16. Rulings: A1499 (scope), A1682 (the core refuses, not the facade; the Go facade tests run in the core job), A1735 (the transport cases forward), A1742 (the intake's bounds), A1743 (the hop is mTLS), the Architect's ruling of 22 Dec 2026 on SR's condition (1) (the facade's own listener is mTLS too), A1783 (the reply bound has no default; unset, no core reply is passed on).

## What is done

| Part | Behaviour |
|---|---|
| Listener | Mutual TLS only (SR's condition (1) on noema#1595; the Architect's ruling of 22 Dec 2026: "mTLS on the facade hop"). TLS 1.2 or later, the facade's own certificate, and a client certificate of the configured client CA required and verified in the handshake (`listener.go`). Plain HTTP, TLS with no client certificate and a certificate of another CA never reach the handler. There is no plain-HTTP mode and no flag allows one, so the agent's token and signature never cross this hop in clear. |
| Transport | JSON-RPC 2.0, one message per HTTP POST, one JSON reply. GET, DELETE and every other HTTP method get 405. No session id, no SSE stream. A notification gets 202 with no body, and nothing is done with it. A batch, a response message, a non-object `params`, a null or fractional `id` and any extra envelope member are invalid requests. |
| Strict JSON | The message is one JSON value, valid UTF-8, and no object repeats a member, at any depth, except inside the value of `params.arguments` (`strictMessage`, `strictjson.go`). The arguments are the proposal: they are forwarded as sent, and a repeated member or bad UTF-8 in them is the core's to refuse (case 28). A repeated member of the message itself, `arguments` included, is a parse error: before a tool is chosen, the call is ambiguous. `encoding/json` would keep the last of two repeated members silently. |
| Methods | `initialize`, `ping`, `tools/list` and `tools/call` only. Anything else is method-not-found (-32601): no resources, prompts, sampling, elicitation, completion, logging or discovery. |
| `initialize` | Answers the configured revision and the capability `tools` only (no `listChanged`). The revision is a setting, not chosen here (M1). |
| Tools | Exactly two. An unknown tool name, or a params member other than `name`, `arguments` and `_meta`, is invalid params (-32602): a protocol error, with no proposal to forward (forwarding the arguments alone would hide the other member from the core). A `tools/call` with no `arguments` is forwarded with no argument bytes: an empty body to `POST /v1/proposals`, an empty segment to `GET /v1/proposals/` (A1735). The descriptions are fixed text: the reply is a decision, ALLOW is not completion, and OUTCOME_UNKNOWN (or progress EFFECT_NOT_ESTABLISHED) is not success. |
| `propose_action` | The arguments are forwarded to `POST /v1/proposals` whatever they hold. The facade does not check them: an identity member (case 13), a repeated member (case 28), a missing member or a value that is not an object reaches the core, which refuses and records it. |
| Exact bytes | The arguments are forwarded as the bytes the caller sent, never re-serialised (see "The signature" below). |
| `get_proposal_status` | A `GET /v1/proposals/{segment}` with no body. The segment is the `proposal_id` when the arguments are exactly `{"proposal_id": <string>}` in strict JSON, and otherwise the arguments' own bytes. It is escaped as one path segment, so it can add no segment, query or fragment. The core judges the handle; the tool's input schema shows common.v3 `ProposalId` (a test holds the pattern equal to the contract). |
| Credentials | Copied as sent: a missing, empty or repeated `Authorization` or `Noema-Agent-Signature` header reaches the core as it came (cases 2 and 27), and the core refuses it. |
| Reply bound unset (A1783) | The call is forwarded exactly as with the bound set (A1682), but no byte of the core's reply is read or passed on: the agent gets the facade's own tool error, "Noema's reply cannot be passed on: the facade's reply bound is not configured. The proposal's state is not known; this is not success." (no number, nothing of the reply). `initialize`, `ping` and `tools/list` read no core reply and are unchanged. |
| Reply | A 2xx JSON object from the core is the tool result unchanged: `structuredContent` is the core's bytes, and the one text item is the same reply as a string. A 4xx or 5xx JSON object is a tool error (`isError: true`) carrying the core's error envelope unchanged. Both carry `_meta: {"noema/coreHttpStatus": N}`, the status the core answered with, so a caller can check it (case 11's 200 or 409). Anything else is a tool error saying the state is not known and this is not success: no reply by the deadline, a redirect (never followed), a reply over the bound, or a reply that is not a JSON object. |
| Transport cases (A1735) | Only a missing or duplicate credential header may be refused, and the core refuses those (A1682). Of the five transport-level local answers: (1) an `Origin` header, (2) a `Content-Type` other than JSON and (4) an `MCP-Protocol-Version` other than the configured revision, or more than one, do not stop a `tools/call`: it is forwarded as any other. They keep their local answer (403, 415, 400) only on `initialize`, `ping` and `tools/list`, which have no core route and which the core would record nothing of. (3) A body over the bound gets 413 and (5) a repeated `arguments` member is a parse error, both local: past the bound there is no tool call to read (and the core refuses an over-bound body before its Record too), and with two `arguments` members which proposal the caller meant cannot be expressed to the core. |
| Logging | None. No header value or body is ever written anywhere. |

### The signature (checked against BEN-39 P2)

P2's `edge/proposalsig` (branch `claude/ben-39-p2-keyverifier`) signs `body_sha256`, the SHA-256 of the **exact body bytes**, not of a canonical form. It also signs the method, the path, the audience, the tenant and the SHA-256 of the exact bearer token.

- So the agent signs the bytes of its `arguments` value exactly as it writes them in the JSON-RPC request.
- The facade forwards those bytes unchanged: `json.RawMessage` copies the literal, without the whitespace around it.
- The signed method and path are the core's: `POST /v1/proposals`, and `GET /v1/proposals/{proposal_id}` with an empty body.
- That is why the base URL may carry no path.

## Settings

No setting has a default (AGENT-16). Every one is required, and the facade refuses to start without it, except `NOEMA_MCP_MAX_REPLY_BYTES` (A1783, below). An error names the setting, never its value.

| Setting | Meaning |
|---|---|
| `NOEMA_MCP_LISTEN_ADDR` | host:port the facade listens on (mutual TLS only) |
| `NOEMA_MCP_LISTEN_TLS_CERT_FILE`, `NOEMA_MCP_LISTEN_TLS_KEY_FILE` | the facade listener's server certificate and key (PEM). Required; no plain-HTTP fallback. |
| `NOEMA_MCP_LISTEN_TLS_CLIENT_CA_FILE` | the CA (PEM) every agent's client certificate must chain to; the system's roots are not used. Required. |
| `NOEMA_MCP_CORE_BASE_URL` | the core edge's origin, `https` only, with no path, query, fragment or user info. The agent's token and signature cross this hop, so `http` is refused, and no flag allows it. |
| `NOEMA_MCP_TLS_CERT_FILE`, `NOEMA_MCP_TLS_KEY_FILE` | the facade's client certificate and key (PEM) for the mTLS hop to the core (A1743). |
| `NOEMA_MCP_TLS_CA_FILE` | the CA (PEM) the core's certificate must chain to; the system's roots are not used. |
| `NOEMA_INPUT_RECORD_TIMEOUT` | the public intake routes' timeout, a Go duration, read unchanged (A1742, A1718: the same setting the core reads for the intake and the agent routes). It is the deadline of one call to the core (and of its dial, TLS handshake, reply header and idle connection) and the bound on reading one incoming request; the reply's write is bounded by twice it, derived. |
| `NOEMA_MAX_BODY_BYTES` | the public intake routes' body limit, read unchanged (A1742; `edge.EnvMaxBody`, a test holds the names equal). The bound on one incoming request body; it is read through the bound plus one byte and no further. |
| `NOEMA_MCP_MAX_REPLY_BYTES` | the bound on one reply read from the core. A1783: no default and no number chosen here; it joins the Founders' list of values. **Optional**: unset, the facade starts and forwards every call but passes no core reply on (fail closed, as the Limits are); a present value that is not a whole positive number refuses start. |
| `NOEMA_MCP_PROTOCOL_VERSION` | the MCP revision answered by `initialize` (YYYY-MM-DD) |

The client of the core uses no proxy from the environment, follows no redirect and asks for no compression. Every connection is mutual TLS (A1743; PERD §36.1, never a shared bearer token): TLS 1.2 or later, the core checked against the configured CA, the facade's certificate presented, and a core that completes the handshake without asking for a client certificate refused before anything is sent. The per-agent request rate is the packs' hourly rate, which the core applies (`REQUEST_RATE_LIMITED`); the facade forwards every call and adds no rate (A1742).

## How to test

```bash
cd services/core && go test ./cmd/mcpfacade/
```

The core is stood in by a `net/http/httptest` server over mTLS, with a SYNTHETIC CA, server and client certificate made at run time in a temporary directory (`a1743_test.go`); no key is committed. `listener_mtls_test.go` serves the facade's own listener as `run` does (`serve`) and connects to it as an agent; `a1783_test.go` covers the unset reply bound. These are the transport's own tests, and they run in the core CI job (every package of `services/core` is sharded there). `realfacade_test.go` serves the facade as `run` builds it on a loopback socket; it ports the six real-facade tests of M3 (`benchmark/third_party_agent/scripted/test_mcp_facade.py`), which need a facade binary and are skipped in the benchmark job, which has no Go.

## What is not done

- Not composed into any image or Compose profile, and not run against a live core.
- M3 (the cases re-run through the facade) is not done.
- The body limit and timeout are the intake's settings (A1742). The reply bound (`NOEMA_MCP_MAX_REPLY_BYTES`) is one of the Founders' values (A1783) and has no committed value: until it is set, no core reply reaches an agent. The MCP revision has no committed value: [OPEN], the facade refuses to start without it. Neither number is in the code.
- The agents' client certificates and the client CA are not issued anywhere: no image, profile or runbook provides them yet.
- Both sides of the mTLS hop are built (A1743). The core's side is `cmd/core/facade_hop_listener.go`: with `NOEMA_FACADE_HOP_ADDR`, `NOEMA_FACADE_HOP_TLS_CERT_FILE`, `NOEMA_FACADE_HOP_TLS_KEY_FILE` and `NOEMA_FACADE_HOP_TLS_CA_FILE` (all four or none; some only refuses start) it serves the two agent routes only, requiring and verifying a client certificate of that CA (`facade_hop_listener_test.go` fails if a connection without one is accepted). With none set there is no hop and the facade reaches no core. Point `NOEMA_MCP_CORE_BASE_URL` at that listener, not at the public one.
- Rate limiting is the core's (D9; the packs' hourly rate, A1742); the facade adds none.
- No off-the-shelf MCP agent is shown to work through this facade: each request needs the agent's per-request signature over the exact argument bytes (M4-1, open).

## Blockers and constraints

- Held on A1499's SoT text and on every P task merging first (build breakdown).
- Standard library only. No MCP library: that choice is the M1 [OPEN].
- No industry or country term (INV-14).
