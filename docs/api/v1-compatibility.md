# The /v1 compatibility promise

Date: 2026-12-22 · Status: written (OBS-05, P15 of the Founder's report v5.3, Part 4); the mechanical part is enforced by CI; the notice period of a deprecation is a `[FOUNDER VALUE]` and is not set

## What this is for

A partner builds against `/v1`. This note says what the partner can rely on while `/v1` is served, what may change without telling them, what cannot change without a new major version, and how a version is retired. It makes no new requirement: the sources are PERD §39.1 ("Each URL carries a major version. Minor versions are additive only. Breaking changes need a new major version plus a deprecation window"), SoT PLAT-NFR-17 ("every public API, event and pack schema is versioned; breaking changes follow a deprecation window"), REQ-API-001, REQ-API-002 and AGENT-15. SDKs wait (Founder's report, P15).

Words used: a **contract** is a JSON Schema file in `contracts/schemas/`; a **major** is the `.vN` in its file name; a **route** is a method and a path.

## What /v1 is

These are the routes the public edge serves today (`edge.Protected`; the control plane has its own listeners, OD-P-79, and is not part of this promise). The pin of the routes is `contracts/v1-public-surface.json`; a test fails if the code serves a route that is not in it or stops serving one that is.

| Route | Who may call it (role of the session) | Request contract | Response contract |
|---|---|---|---|
| `POST /v1/conversations` | the end user (wire value `customer`) | `conversation-start-request.v1.json` | `conversation-response.v1.json` |
| `POST /v1/conversations/{conversation_ref}/messages` | the end user | `message-request.v1.json` | none pinned (the body of the 202 is not a contract yet) |
| `GET /v1/conversations/{conversation_ref}/events` | the end user | none | `sse-event.v1.json`, `sse-event.v2.json` (the data of each event; `customer-answer.v1.json`, `overlay-card.v1.json` and `clarification-view.v1.json` are inside them) |
| `POST /v1/confirmations/{confirmation_request_id}` | the approver, the end user | `confirmation-answer.v1.json` | none pinned |
| `GET /v1/confirmations/{confirmation_request_id}/packet` | the approver | none | `approval-packet-view.v1.json` |
| `GET /v1/investigations/{id}` | the end user | none | `investigation-response.v1.json` |
| `GET /v1/reconstructions/{correlation_id}` | audit | none | `reconstruction.v3.json`, `reconstruction.v4.json` |

Every error answer is the envelope of `errors.v2.json`, `errors.v3.json` or `errors.v4.json` (the public body is `errors.v3.json` by ruling A187; the edge still answers some refusals in the `errors.v2.json` shape, which has the same members). The two outbound event contracts of PERD §39.7 are pinned as well: `noema-resolution.v1.json` and `outcome-updated.v1.json` (their delivery is a separate task and is not promised here).

Routes that PERD §39.2 to §39.4 name and that are not served yet (`WS /v1/voice/stream`, `GET /v1/record/verify`, `GET /v1/ops/alerts`, `GET /v1/outcomes/{verdict_id}` and the rest) have no promise until they are served.

## What is stable

While a route is served under `/v1`, these do not change:

1. **Paths and methods**, including the names of path parameters' meaning (`{conversation_ref}` stays a conversation reference).
2. **Members.** A member of a request or a response keeps its name, its meaning and its type. A member a request must carry stays required; a member a response always carries stays present. A closed object (`additionalProperties: false`) stays closed.
3. **Values.** An enumeration keeps every value it has; a value keeps its meaning. A pattern, a length bound, an item bound and a numeric bound do not change (tightening a request, or loosening a response, would break a client; the check calls any change to one breaking).
4. **The error envelope** `{"error": {"code", "message", "retryable", "correlation_id", "details"?}}` and every code of the catalogue: a code is never renamed or removed, and its `retryable` flag is never flipped (a code moves between the two lists of the catalogue only by a new major). `message` is text for people: a client never matches on it, and it is never promised.
5. **Safe failures.** A missing session is 401 `UNAUTHENTICATED`; every other session failure is 401 `SESSION_INVALID` with one message, so a forged and an expired token are not told apart. A route the caller may not use, and an object the caller may not see, answer alike: 404 `NOT_FOUND_OR_NOT_AUTHORIZED` (REQ-API-002). A body that names an identity, is not one JSON document or is too large is 400 `INPUT_INVALID`, and the handler never runs.
6. **Identity** comes from the session and from nothing else (INV-12). No header, query member, cookie or body member sets or changes the tenant, the principal or the role.
7. **Correlation.** Every answer from `/v1` carries `Noema-Correlation-Id`, minted by the edge; a value the caller sends is never adopted or echoed.
8. **Idempotency.** A request that creates something carries a `request_id` in its body (PERD §39.1, REQ-INP-003). The same `request_id` with the same body returns the original result (200 for a replay where the first was 202). The same `request_id` with another body is 409 `REQUEST_ID_REUSED`, and the Record holds a security event for it. A replay never creates a second thing.
9. **Authentication.** A bearer session on every route (REQ-API-004).

## What may change without a new major (additive)

A change is additive when no client that follows the contract can be broken by it. These are allowed in a minor, with the usual contract steps (a version bump of `schema_version`, a migration note, regenerated types; AGENT-15):

- a new route;
- a new optional member of a response, or of a request that is not closed;
- a new optional member of a closed request: a client that does not send it is unaffected, and a server that reads it must treat its absence as the old behaviour;
- a new value of an enumeration, **where clients are told to expect it**: a client must treat a value it does not know as "unknown" and fall back safely. The pin records the value; the promise does not make a client's old code safe against it, so a new value of an enumeration a client switches on is announced like a deprecation (see below);
- a new error code, with its `retryable` flag fixed from the start;
- a new branch of a union;
- clearer words in a description or a message.

The check classifies these as ADDITIVE: they pass and are recorded with `python3 tools/contracts/v1_compat.py --write`.

## What needs a new major (breaking)

Each of these needs a new contract file beside the old one (`name.v2.json` next to `name.v1.json`), and for a route a new URL major (`/v2`):

- removing or renaming a route, a member or a branch of a union;
- a member that becomes required, or stops being required;
- removing an enumeration value, or changing what one means;
- changing a type, a pattern, a bound, a `const`, or opening or closing an object;
- renaming a code, flipping its `retryable` flag, or moving it between the two lists;
- changing what a status code means for a route;
- removing a contract.

The check calls all of these BREAKING and fails; there is no switch that records one. An old major stays pinned until it is retired under the rule below.

## The deprecation rule

1. **Announce.** A major is announced as deprecated before anything is removed: in this folder, in the release notes of the version that deprecates it, and to every partner that has called it. The announcement names the replacement and the date the old major stops being served.
2. **Dual-run.** The old and the new major are served side by side for the whole notice period. The old keeps every promise above; nothing in it is tightened because it is being retired.
3. **Remove only in a new major.** A route, a contract or a code is removed only with the retirement of the major that holds it, never in a minor.
4. **Notice period.** The length of the notice period is `[FOUNDER VALUE]`: the SoT gives no number, and none is written here. Until it is set, a deprecation cannot be completed: nothing is removed.

## How this is enforced

- `contracts/v1-public-surface.json` pins the surface of each contract listed above (every path through it with its type, required members, enumerations, pattern and bounds, with every `$ref` followed) and the routes. It carries no words, so a clarified description changes nothing.
- `tools/contracts/v1_compat.py` compares the committed schemas and the routes in the code with the pin. `make contracts-validate` runs its tests, and the tests run the check on the committed tree. A BREAKING difference fails; an ADDITIVE one passes, is reported, and is recorded with `--write` (which refuses to record a breaking one).
- The pin is a file under `contracts/`, a protected path (both Founders review): removing a contract or a route from it is a visible edit, and the promise above says it needs a retired major.
- `tools/contracts/test_v1_compat.py` also checks this note: it names every pinned contract and route, it states the four parts of the deprecation rule, and it contains no notice period in numbers.

What the check cannot see: the meaning of a member (a field that keeps its name and changes its meaning), the behaviour behind a status code, a change of which status a route returns, and anything that is not in a schema. Those are the reviewers' to catch.

## What is not promised

- Latency, throughput and ordering other than what a contract says; rate limits (`429` with `Retry-After`, PERD §39.1) are not built and have no promise.
- The text of any `message`, the order of members, whitespace.
- `traceparent` on every response (PERD §39.1 names it; not checked here) and `Idempotency-Key` as a request header (not read by the public API; `request_id` in the body is the mechanism).
- The control plane (`/v1/ops/...` on its own listener, the admin routes), the internal APIs (§39.3, mutual TLS), the Record's own event contracts except as they appear inside `reconstruction.v3.json` and `reconstruction.v4.json`, the benchmark contracts, pack schemas (PLAT-NFR-17 names them; they are versioned the same way and are not pinned by this check yet), and any route marked `[REC]` or not yet served.
- The body of a `202` from `POST /v1/conversations/{conversation_ref}/messages` and from `POST /v1/confirmations/{confirmation_request_id}`: no contract defines it yet.
- SDKs.

## Open questions (Founder or Architect)

1. `[FOUNDER VALUE]` the length of the deprecation notice period (SoT PLAT-NFR-17 gives none).
2. Whether pack schemas are covered by this pin (PLAT-NFR-17 says "public API, event and pack schema").
3. Which error shape the public edge answers in: `errors.v3.json` is the public body (A187) and the edge still uses the `errors.v2.json` shape for session refusals.
4. PERD §39.1 says unknown fields are "ignored-with-warning on public APIs [REC]"; the pinned request bodies are closed and refuse them. The pin keeps the closed behaviour.
5. Whether a new enumeration value is additive for a client that switches on it (see the additive list): the Architect's ruling is needed before the first one is added to a response.
