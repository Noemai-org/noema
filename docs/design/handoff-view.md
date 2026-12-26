# The operator console's handoff view: what exists, what is missing, and the response shape to agree

**Update 24 Dec 2026 (phase 1): the Architect answered Q1 to Q12 and the CONFLICT block below is closed (section 8). The console's architecture is in [operator-console.md](operator-console.md); the metrics in [console-metrics.md](console-metrics.md); the response contracts are `contracts/schemas/console-*.v1.json`. This note's sections 0 to 7 are the discovery as it stood and are left as written, except where section 8 says a finding changed.**

Date: 2026-12-24 · Task: UI-08, phase (a), discovery and the shape request (plan v1.54 row UI-08; the Architect's instruction A1876 lifts the A1797 hold on UI-08 for the handoff view only; both rulings are Interim, relayed, and I could not find either in a committed document, so I cite them as the instruction I was given, not as authority) · Status: **design note. No route, contract, migration or UI code is written or proposed for merge by this PR.** · Authored by: IO slice agent (Claude) · Needs: the handoff builder (none identified, see section 1.9), EL, SR, the Architect

Requirements: REQ-UI-003, REQ-TRU-017, REQ-EXP-004 (the UI-08 row); SoT v1.18 §39, PLAT-FR-18, INV-12, INV-25, AGENT-02, AGENT-15; A1399, A1405 (committed in docs `DEC-2026-12-17-ruling-a1399`, `DEC-2026-12-17-rulings-a1405-a1411`); TRU-20 (`docs/design/operator-role.md`).

**Everything under "PROPOSED" below is a proposal for the handoff builder and EL to accept, change or refuse. It is NOT AGREED. No endpoint named in section 3 exists.**

## 0. The finding in four lines

1. **There is no handoff record to list.** Today a governed (GOVERNED mode) handoff is the ESCALATE decision and the ESCALATING state on the Record, and nothing else (A1405; `orchestrator/escalation.go:56`). There is no handoff table, no delivery step for it, no channel, and no `opened` fact.
2. **There is no read route** that lists handoffs, or anything else, for a tenant. The only operator-facing HTTP routes are `POST`s on the ops listener (`cmd/ops/opslistener/listener.go:169-175`). The `ui/` has no operator host.
3. **There is no handoff builder.** No open pull request, branch, task row or status file builds the exception handoff the SoT describes. Only a design proposal exists (`status/NEU-08.md` section 5; OD-P-215, OPEN) and it is held by the freeze of A1399.
4. **So there is no existing response shape to agree to.** Section 3 is the shape this view needs, offered so that whoever builds the handoff record can accept or change it before any route is written. Section 4 lists what blocks the build.

## 1. What exists (evidence)

Read at `origin/feat/TRU-22-mode-operability` head `b0448182b` (this note's base, noema#1628) and at the 112 open pull requests of 24 Dec 2026 (the file list of every one searched for handoff, escalat, console, `ui/` and `docs/design`; GitHub returns at most 100 files per PR, so five PRs, #1568, #1594, #1622, #1625 and #1637, were read only in part; none of their first 100 files matches).

### 1.1 What a handoff is today

| Fact | Where | Evidence |
|---|---|---|
| A Trust ESCALATE decision is a signed `decision_record` row: `tenant_id`, `decision_id`, `outcome = 'ESCALATE'`, the signed JSON, `created_at`. | `services/core/migrations/0012_decision_record.sql:5-17` | The tenant key is `tenant_id`, with a foreign key to `tenant`. |
| The decision carries `reason_codes`, `intent_id`, `intent_hash`, `correlation_id`, `evidence_snapshot_id`, `policy_version`, `pack_version`, `issued_at`. It carries no mode, no "would have", no target reference, no label, no channel. | `contracts/schemas/decision-record.v3.json` (properties) | Listed by reading the schema. |
| A governed ESCALATE is a **Record-only handoff**: no escalation workflow, no write; "the ESCALATE decision and the ESCALATING state on the Record are the handoff record". The ruling's amendment: the Record carries the reason code, the evidence reference, the intent reference, the correlation id and the policy version, and "No new queue, resume API or list". | `orchestrator/escalation.go:56`; `trust/intake/steps_governed.go:63`; ruling A1405 §1.1 (docs `DEC-2026-12-17-rulings-a1405-a1411`) | |
| A non-governed ESCALATE (G1's, with an SLA clock) starts the `EscalateCase` workflow: create a case, record evidence, route it, each a connector write with its own grant, verified by key. This is a **case in the enterprise's case system**, not a Noema-owned handoff record. | `workflows/escalate.go:93-205`; `cmd/core/compose_escalation.go`; `orchestrator/escalation.go:51-78` | The case's `owner_queue` comes from the pack's priority routing. A1399 freezes new case, escalation and routing features. |
| The pack's `handoff_routes` map a core reason code to an owner queue (for `NO_RUNNABLE_CAPABILITY`). They are routing data, not delivery. | `orchestrator/portadapters/trustpack/handoffs.go:11-93` | |
| The state machine has ESCALATING and ESCALATED (`EVALUATING -> ESCALATING` on `DECISION_MADE ESCALATE`; ESCALATED on case verified or handoff). | `orchestrator/transitions.yaml:27` | |
| The audit of 17 Dec found that a governed ESCALATE "leaves **no handoff record at all**" beyond the decision and the state, and that this "falls short of A1399 item 1". Its smallest design (a pack-named `handoff_graph`, one generic handoff workflow) is "Design only; not implemented". | `status/NEU-08.md` section 4 (last paragraphs) and section 5 (on `main`); OD-P-215 (OPEN, Interim) | |
| The SoT's "exception handoff": "the Record entry and the evidence and reason codes, sent to the enterprise's own channel. Noema never holds the case." | SoT v1.18 §39 GOVERNED row and Appendix A "Exception handoff" (docs branch `docs/IO-01-founder-decisions-sot-v1-18`); `DEC-2026-12-22-founder-decisions-io` | Nothing in `noema` sends it. |
| OD-P-24 (closed): "a durable Noema-owned handoff record (reason, urgency, evidence references, target queue if known, correlation ID) shown in the ops inspector; ... nothing claims a person accepted it without an acknowledgement; no external `escalation.handoff` event in the POC". | docs `open-decisions.md` OD-P-24; `DEC-2026-10-17-open-decisions-closure` §3 | This is the only committed statement that a handoff record is shown to operators. No code builds it. |

### 1.2 Read routes

| Question | Answer | Evidence |
|---|---|---|
| Is there any HTTP route that lists handoffs? | **No.** | `grep` of every `GET /v1`, `POST /v1` route pattern in `services/core` (non-test): `edge/events` (a customer's conversation stream), `record/reconstruct` (`GET /v1/reconstructions/{correlation_id}`, one action), `cmd/core/investigation.go` (`GET /v1/investigations/{id}`), `approval_packet_route.go`, `confirmations_route.go`, `messages_route.go`, the input gateway, and the ops listener's `POST`s. No list route of any kind, per tenant. |
| Does the ops listener serve a console route other than the mode route? | It serves only `POST` actions: kill switch set and clear, freeze resolve, brakes, connector qualifications, and (TRU-22) `POST /v1/ops/tenants/{tenant}/modes`. No `GET`. | `cmd/ops/opslistener/listener.go:169-175`; README of the same folder. |
| Can a browser call the ops listener? | Not directly: it requires a client certificate chaining to the operator CA (mutual TLS) from "the console's backend", and the mode route also takes the operator token as a Bearer. | `opslistener/README.md`; `docs/design/operator-role.md` section 5 (last paragraph). **No console backend exists in `noema`.** |
| Is a record of an action readable per action? | Yes: `GET /v1/reconstructions/{correlation_id}` (reconstruction.v3, role-gated, one correlation). It is not a list. | `record/reconstruct/handler.go:17` |

### 1.3 Channel delivery status (not configured, sending, delivered and verified, failed, unknown)

**No such status exists anywhere for a handoff.** What exists, and is not that:

- `CALLBACK_DELIVERY_ATTEMPTED`, `CALLBACK_DELIVERED`, `CALLBACK_FAILED` are Record event types (`record-event.v4` and `v5`; `record/chain/types.go:62`) with a reconstruction mapping (`record/reconstruct/project.go:109`) and a payload allow-list. No non-test code writes them (grep of `services/core` finds them only in types, the reconstruction table, the export table and generated code). They concern the enterprise callback, not a handoff, and carry no `not configured` or `unknown` state.
- The case workflow's own result (`workflows/escalate.go`: `AWAITING_VERIFICATION`, `VERIFIED`, `STOPPED` with a reason) is a Temporal result, "a convenience: the authoritative state is in Postgres (INV-30)". The verdicts of its writes are `VERDICT` Record events. For a case-system handoff, "delivered and verified" is therefore derivable from the Outcome verdict ACHIEVED of the route write (A1255 item 2e), and "unknown" from `OUTCOME_UNKNOWN`/an unverified write. That is a case-system handoff only.
- Slack and webhook: nothing in `noema` sends to Slack or a customer webhook. The only webhook code is the synthetic relay that receives Tushe's webhooks (`synthetic/webhook_relay`). **No channel concept, no channel configuration, no connector command for a handoff exists.** `status/TRU-21.md` CONFLICT 1 notes that a handoff write is a gated write: with no mode setting for the handoff capability, nothing is sent.

### 1.4 A "seen" or "opened" fact

**None.** No table, no Record event type (the v4 and v5 type lists hold no `HANDOFF*`, `*OPENED` for a handoff, `*SEEN`, `*ACKNOWLEDGED`; `INCIDENT_OPENED` and `POST_REMEDY_WATCH_OPENED` are different things). No route records anything an operator did except the ops POSTs. A1405's amendment ("no new queue, resume API or list") is in tension with adding one (section 4, CONFLICT).

### 1.5 SHADOW

- The mode data model exists (TRU-21, `trust/modes`): `Behaviour.RecordsWouldHave` is true for SHADOW (`trust/modes/mode.go:155,168`).
- **The record of "would have" is not built.** `status/TRU-21.md` finding 4: "the record of 'would have' needs a member `decision-record.v3` does not have. Today a write step in SHADOW or READ is refused with `ErrModeRefused` and no decision is recorded." TRU-22 lists "SHADOW and READ at intake" as not built.
- So a SHADOW item "Would have handed off" does not exist as a stored fact. The view cannot show one until a record of it exists and says it is SHADOW.

### 1.6 Tenant scope, role and authentication that exist

- The public edge verifies a signed session token and takes `tenant_id`, principal and role from it only (INV-12); a role a route does not list is `404 NOT_FOUND_OR_NOT_AUTHORIZED`, one message for a missing and a forbidden resource (`edge/edge.go:92-110`, `edge/README.md`). Session roles: `customer`, `ops`, `approver`, `audit` (`edge/session/session.go:40-43`). `ops` is "reads on the operator surfaces its routes allow"; `audit` reads the Record, the reconstruction and the mode history (TRU-20 section 5).
- The TRU-20 **operator token** (audience `operator`, permission `mode.change`, `action_hash` bound to one exact mode change, a once-only `jti` spent in the change's transaction) is verified by `trust/operator` (`verify.go:122-128,215`; noema#1628). It authenticates **one mode change**. It is not a login for reading a list or opening an item: its `action_hash` binds one request and its `jti` is single-use. TRU-20 defines no read permission and no "open an item" permission. Section 4, question Q1.
- Tenant isolation is database-enforced by row security and per-tenant pools (`record` readers by tenant: `edge/README.md` item 7). A tenant's decisions are `decision_record.tenant_id`.

### 1.7 The pack's words (what "why" and "label" can come from)

The pack carries `reason_catalogue[].{code, meaning}` and `intent_nodes[].display_name` and `description` (`contracts/schemas/pack.v3.json`, `reason-catalogue-entry.v1.json`, `intent-node.v2.json`). PERD §40.1 forbids showing internal reason codes ("mapped to plain language instead"). So a plain-language reason and a label for the intent's target kind exist as **pack data**, read by the core. A "target reference" (the account, transaction or customer the intent was about) is a slot value of the Intent Object; it is not on the decision record. How it reaches a list row, masked, is not built.

### 1.8 The `ui/` today

- React 19 and TypeScript, built with esbuild; Playwright (`@playwright/test` 1.64.1) with `@axe-core/playwright` 4.14.0 and a DOM privacy scanner (`ui/package.json`; `ui/browser/accessibility.spec.mjs`, `flow-a11y.mjs`, `src/privacy.ts`). Playwright runs in `ui/browser/*.spec.mjs` against a fixture server (`ui/test-support/contract-server.mjs`, `ui-failure-server.mjs`) or the built page.
- The page is the customer overlay. `ui/inspector/` is an empty placeholder (UI-05). The evidence panel (`evidence-panel.ts`, UI-03) and the approval packet panel are built and **not mounted**; `approval-packet-panel.ts` says "Unmounted until the operator host and authenticated route are composed". **There is no operator host, no operator session handling and no operator route in `ui/`.**
- Auth in the UI today: the host supplies a Bearer session token and a base URL; fetches use `Authorization: Bearer`, `credentials: "omit"`, `cache: "no-store"`, `redirect: "error"`, an HTTPS-only target check (`approval-packet-fetch.ts`, `investigation-client.ts`); the UI never stores or logs the token (`ui/README.md`).
- Data layer: pure parsers generated from the contracts (`ui/src/contract_types`, the `operator` entry point holds `reconstruction.v3` and the approval packet; no handoff contract exists); a bounded body reader (65,536 bytes, `transport-limits.ts`).
- Live updates today: SSE for a customer's conversation (`sse-reader.ts`, `reconnect.ts`: on a lost stream, refetch authoritative state, then open a replacement) and bounded polling (`polling.ts`, which returns "Connection lost." when the deadline passes). Both are written for the customer overlay, not for an operator list. They are reusable patterns, not reusable wiring.
- Open UI pull requests that touch `ui/` (none is a console or a handoff view): #680 and #803 (benchmark inspector, UI-05 and UI-06; `scorecard-inspector.ts`, a read-only aggregate view), #957 and #1358 (UI-01 journeys against the real core), #1078 (UI-02 card flow), #1397 (an SSE emitter for the clarification view). The build phase must check them again for overlap.
- Tokens: `ui/src/tokens.css` (one palette: surface, text, action, warning; one type scale; touch target 3 rem). No colour for "failed" or "unknown" exists; "colour carries meaning only: state, action or warning" (AGENTS §7).

### 1.9 Who the handoff builder is

**Not identifiable.** I read: all 112 open pull requests (titles, bodies, file lists), the open and merged PRs with "handoff" in them (noema#902, #985, #1142, #1521 NEU-08, #1528 RCV-06), the branches `docs/NEU-08-escalation-audit`, `feat/PCK-07-handoff-route`, the plan v1.54 task rows (NEU-08, NEU-09, RCV-06, TRU-21, TRU-22, UI-08) and OD-P-215/216. None is a task to build the exception handoff record, its channel delivery or its read model. NEU-08 (owner V, Voice) wrote the only design, held by A1399. RCV-06 (also V) built the Record-only governed path (A1405) and the escalation end. NEU-09 is a CI ratchet. TRU-14 `Handoffs` is routing. I name no person or agent as "the handoff builder".

## 2. What the handoff view needs from the backend

Each row is a fact the view shows. "MISSING" means no stored source exists today; the owner is "the handoff builder" (whoever is named; section 1.9).

| # | Fact | Stored today? | Source today, or what is needed |
|---|---|---|---|
| F1 | The tenant's handoffs, listed | **MISSING** (as a list). The ESCALATE decisions exist per tenant. | `decision_record WHERE tenant_id = session tenant AND outcome = 'ESCALATE'` is the nearest set. A governed one is identified by `ESCALATE` with no workflow; the decision does not say it is governed (the flag is in memory: `Decision.Governed`, `orchestrator/ports.go:66`). Needs a handoff record. |
| F2 | A stable item id the console can open | **MISSING** | The decision id could serve; a handoff-record id is the builder's choice. |
| F3 | What is unresolved | **MISSING** as text. | The intent node's `display_name` (pack data) and the recorded intent reference. The builder must say which. |
| F4 | Why, in plain language | PARTLY | `decision_record.reason_codes` + the pack's `reason_catalogue[].meaning`. The core resolves it; the UI never maps a code. |
| F5 | The target reference with the pack's label | **MISSING** | The label is `intent_nodes[].display_name` or a resource-kind label; the reference is a slot value of the Intent Object, not on the decision. The backend must supply it already masked (last four digits; AGENTS §10). |
| F6 | Masked evidence | PARTLY | `evidence_snapshot_id`, `policy_version`; the sealed context snapshot (`context-snapshot.v1`) holds the evidence. A list row needs a short masked summary or reference list from the backend. The UI never receives a raw payload (PERD §40.1). |
| F7 | Mode of the decision (OFF/READ/SHADOW/ASSISTED/GOVERNED) | **MISSING** on the decision. | The setting version bound to a grant is in `grant_mode_binding` (migration 0081), and only for decisions that issue a grant. An ESCALATE issues none. The handoff record must carry the effective mode. |
| F8 | SHADOW "would have handed off" | **MISSING** | Not built (section 1.5). |
| F9 | Time | YES | `decision_record.created_at` / `issued_at`; Record event time. |
| F10 | Channel kind (console only, Slack, webhook, case system, none) | **MISSING** | No channel concept (section 1.3). |
| F11 | Channel status: not configured, sending, delivered and verified, failed, unknown | **MISSING** for a handoff. | A case-system handoff: derivable from the write's receipt and verdict (section 1.3). Otherwise nothing. "Delivered and verified" must come from a verdict-like backend fact, never from an HTTP 200 (AGENT-21, INV-04). |
| F12 | Opened: who (the operator's identity) and when, once | **MISSING** | No store, no event (section 1.4). |
| F13 | The tenant's kill switch state | STORED, not readable by HTTP | The switch and `KILL_SWITCH_CHANGED` events exist (`execution/controlplane`); no read route. |
| F14 | Freshness of the list (a server time or version) and a way to tell updates were lost | **MISSING** | Needs the live-update contract (section 3.4). |

## 3. PROPOSED read-route response shape (NOT AGREED; no endpoint exists)

Rules the shape follows: tenant and operator come from the verified session only (INV-12); no field the UI could write; no assignment, queue, priority, category or close; every status is a fixed backend value the UI shows as plain words; no internal reason code, raw payload, full number or model confidence (PERD §40.1); no new vocabulary where an existing value fits (AGENT-15: additive, a new contract file or an additive minor, decided by the builder).

### 3.1 List

`GET <route to be agreed>` (path, role and host are Q1, Q2; it must not be named as agreed). No `tenant` in the path or query as an input; the tenant is the session's. Response (a new contract, name for the builder to choose, for example `handoff-list.v1`):

```json
{
  "schema_version": "1.0",
  "tenant_id": "ten_...",
  "as_of": "2026-12-24T09:00:00Z",
  "list_version": "opaque-cursor",
  "kill_switch": { "on": false, "since": null },
  "items": [
    {
      "handoff_id": "hof_...",
      "created_at": "2026-12-24T08:58:12Z",
      "mode": "GOVERNED",
      "would_have": false,
      "unresolved": { "label": "pack label of the intent", "text": "plain words" },
      "why": { "text": "plain words from the pack's reason catalogue" },
      "target": { "pack_label": "pack label", "reference_masked": "••••1234" },
      "evidence": [ { "label": "pack label", "value_masked": "••••1234" } ],
      "channel": { "kind": "CONSOLE_ONLY", "status": "WAITING_TO_BE_OPENED", "status_at": "2026-12-24T08:58:12Z" },
      "opened": null
    }
  ]
}
```

Notes on each part, with what is new:

- `mode` is one of `OFF, READ, SHADOW, ASSISTED, GOVERNED` (the existing five states, SoT §39). `would_have` is true for SHADOW only; the view then says **"Would have handed off"** and shows no channel status as a delivery (a SHADOW item delivers nothing). Needs F7, F8. **Needs the handoff builder.**
- `unresolved.text`, `why.text`, `target.*`, `evidence[]`: backend-resolved plain words and masked values. The UI shows them and does no mapping, no masking and no choice. Needs F3 to F6. **Needs the handoff builder.**
- `channel.status` is **the five values the instruction names**: `NOT_CONFIGURED`, `SENDING`, `DELIVERED_VERIFIED`, `FAILED`, `UNKNOWN`. They are shown separately from the item's own state and never merged with `opened`. **Needs the handoff builder.** For `kind: CONSOLE_ONLY` the instruction wants "Waiting to be opened" until opened and "Delivered" after. Because the UI may not derive that from `opened` (business logic), the backend must send it: either two console values in the same field (`WAITING_TO_BE_OPENED`, `DELIVERED_VERIFIED`) as drawn above, or a separate field. This is Q6; the drawing is one option, not a decision.
- `opened` is `null` or `{ "at": "...", "by": "<operator display reference>" }`. It is set only by the backend, once, when an authenticated operator opens the item (section 3.2). Listing never sets it. For Slack or webhook the `channel.status` and `opened` are two separate facts: a delivered item can have `opened: null`, and an opened item can have `channel.status: FAILED`.
- `by` must be an operator reference the console may show (not a raw token subject); Q7.
- There is nothing to write: no `assigned_to`, `queue`, `priority`, `category`, `status` to set, and no `closed`. A handoff leaving the list is a backend fact (the action resolved, a fresh request through Trust per A1405), not a console action.
- `kill_switch`: the tenant's switch state from the backend. With it on, the view shows a plain banner and keeps the list (Q8: what happens to the delivery of a handoff while writes are stopped).

### 3.2 Opening an item (separate from listing): the OPEN question

A `GET` that lists must not count as opening. Opening is a distinct request that the backend records once, with the operator's identity from the session. Whether it is `POST /…/handoffs/{handoff_id}/open`, a `GET` of one item whose first successful read records it, or something else is **not decided and not proposed as agreed**. Constraints any choice must meet:

- The item is addressed by an id; the tenant is the session's; a foreign id is the same 404 as a missing one.
- The identity recorded is the verified principal, never a body member (the edge's body guard already refuses an identity in a body).
- **Once**: a second open by the same or another operator changes nothing and returns the first `opened`; the store enforces it (a unique key on the handoff id), not the UI.
- The recording and its Record event commit in one transaction, or neither does (the pattern of A1896 and `modestore`); a failed append means the item is not opened.
- Playwright and the UI show "opened" only from the response, never optimistically.

### 3.3 Errors

The edge's one envelope (`errors.v3`). A role a route does not list, a foreign tenant and a missing item are one `404 NOT_FOUND_OR_NOT_AUTHORIZED`; the UI says "This is unavailable." (as `EvidenceResult` does) and never distinguishes them.

### 3.4 Live updates (PROPOSED mechanism)

- **Preferred:** a server-sent events stream for the tenant's handoffs, on the pattern of `edge/events` (a stream never outlives the token; limits are configuration; a cursor and `Last-Event-ID` resume): each message is an item upsert or a `kill_switch` change plus the `list_version`, and the server sends a periodic heartbeat so the page can tell silence from quiet. The UI keeps one verified list in memory.
- **When the stream is lost** (an error, a closed connection, no heartbeat within the backend-stated interval): the page shows, as plain text in a polite live region, "Live updates are lost. This list is as of <as_of from the last verified message>." It keeps the last verified list on screen, marks it as not live, and retries; on reconnect it refetches the whole list first and replaces it (the `reconnect.ts` rule: refetch authoritative state, then reopen). It never shows an item as updated that the backend did not say.
- **Fallback if no stream is built:** bounded polling of the list with `list_version`, with the same lost-connection text when a poll fails. The interval is a number and is the Founders' (AGENT-16): the backend states it in the response, the UI invents none.
- The heartbeat interval and the maximum stream life are configuration with no default (as `NOEMA_EVENTS_*`).

### 3.5 What the page never does

No assignment, queue, priority, category, close, resolve, retry or resend button (a retry would need a new grant, AGENT-08; resend is prohibited). The only action on the page is "Open" for an item (3.2). No colour for a state the backend did not send.

## 4. Questions that block the build

### CONFLICT DETECTED (for the Architect): **CLOSED on 24 Dec 2026, conditional on docs#432 merging** (see section 8). The block is kept as it was written, for the record.

```
CONFLICT DETECTED
Affected IDs: UI-08 (plan v1.54), A1399 point 2, A1405 (amended), A1876 and A1797 (not found in a committed document), AGENT-02, AGENT-14, AGENT-27
Statements in conflict: "No new case, complaint, escalation or routing features anywhere." (A1399 §1.1 point 2) and "No new queue, resume API or list. Recovery is a fresh request through Trust." (A1405 amended) vs the instruction to list every handoff for a tenant, store "opened" in the backend, and show a channel delivery status (A1876 as given to me; UI-08 row: "inspect emitted exception handoffs (A1399 checked first; no case management)")
Evidence: no handoff record, list, read route, channel or opened store exists (sections 1.1 to 1.4); the only handoff design (status/NEU-08.md section 5; OD-P-215) is Design-only and OPEN, held by the freeze
Proposed alternatives: (1) the Architect names a builder and lifts the freeze for a Noema-owned handoff record, its read model and the one `opened` fact; blast radius: a new contract and migration (Tier 1), the Record event type list, NEU-08's design, this note's shape. (2) the view lists only what the Record already holds (ESCALATE decisions by reconstruction, per action), with no channel status and no `opened`; blast radius: the instruction's channel, "seen", SHADOW and console-only handoffs cannot be built or tested. (3) wait for the handoff redesign (OD-P-215 and the contract decisions of A1406)
Safer reading applied meanwhile (AGENT-20): build nothing; write this note only
Decision required from: the Architect
```

### Questions

For the handoff builder (to be named) and EL:

1. **Q1, authentication of a read and of "open".** TRU-20's operator token is for one `mode.change` (action-bound, single-use `jti`). It cannot log an operator into a list or an "open" without changing its meaning. Which credential authenticates the list and the open: the session token with role `ops` (identity from the session, INV-12; the roles already exist), or a new operator permission and token audience? "Use operator authentication as TRU-20 defines it" is satisfiable for the mode segment; for a read the note defines nothing. Safer reading: session role `ops` for the list and the open, the operator token only for mode changes. Decision: Architect, with SR.
2. **Q2, where the route lives.** The ops listener is mTLS and `POST`-only; a browser cannot reach it; no console backend exists. A route on the public edge with role `ops` needs a matrix row (`edge/authz_matrix_test.go`), the Architect's decision for a new public area (`edge/README.md`), and the first path segment `ops` is already in the public edge's allow-list. Decision: Architect and EL.
3. **Q3, the handoff record.** What is the stored fact a list reads: a new table (migration, tenant-isolated, forced row security, a migration number outside the blocks held by other slices) or a projection of the Record (the ESCALATE decision plus new events)? Does the governed Record-only ESCALATE stay the handoff record (A1405) with a read model over it, or does a record with mode, label, masked target and channel get written (NEU-08 section 5)? Decision: Architect.
4. **Q4, the contract.** Is the response a new contract (`handoff-list.v1`, with a generated TypeScript entry point; AGENT-15), and which Record event types are added (an `opened` event, a delivery result, a SHADOW "would have")? Each is an additive minor or a new file; the builder and EL decide, SR reads (Tier 1).
5. **Q5, where "opened" is stored.** A table with a unique key per item, written with its Record event in one transaction (the `modestore` pattern), or the Record event alone with the list reading it? Either way "once" must be enforced by the store.
6. **Q6, console-only.** Is "Waiting to be opened" and then "Delivered" two values of `channel.status`, or the five values plus a console-only field? Is "Delivered" for console-only the same word as "delivered and verified" (it is verified by the operator's authenticated opening, not by a target's receipt)?
7. **Q7, the operator reference.** What of the operator's identity may the console show (a name from the identity provider, the `sub`, a masked form)? Nothing in Noema holds a display name today.
8. **Q8, kill switch.** A handoff delivered through a connector is a gated write (`status/TRU-21.md` CONFLICT 1). With the switch on, is channel status `NOT_CONFIGURED`, `FAILED`, or a held `SENDING`? And does a console-only handoff keep being created? The list shows the switch state beside the items either way.
9. **Q9, SHADOW.** What record says "would have handed off", and does a SHADOW item have a channel at all? (`status/TRU-21.md` finding 4; the intake path for SHADOW is not built.) Until it exists the SHADOW Playwright case can run only against a fixture server, not the real route.
10. **Q10, scope of the list.** Every handoff ever, or those unresolved? The instruction says "list every handoff for the operator's tenant" and "what is unresolved"; the backend must say what ends an item's life in the list, because the console has no close button. Paging and a size bound are numbers: not mine.
11. **Q11, case-system handoffs.** The non-governed ESCALATE makes a case in the enterprise's system. Does the view list those too (with the case write's verdict as `channel.status`)? A1399 point 2 says the three `fin` capabilities stay as connector writes.
12. **Q12, the ruling numbers.** A1876 and A1797 are not in any committed document I could read (docs `main` and the three IO branches). Under AGENTS §2.3 an uncommitted instruction does not override a committed document; I have applied the safer reading above.

## 5. Playwright test plan (nine cases; for the build phase, not run here)

All run in `ui/browser/` against a fixture server in `ui/test-support/` that serves SYNTHETIC responses of the agreed shape (the real route does not exist). Each test names REQ-UI-003 (and REQ-TRU-017 for the console segment, INV-12 for tenant). Every test also runs the axe scan (WCAG 2.2 AA tags) and the DOM privacy scan (`privacy.ts`: no run of five or more digits, no internal code).

| # | Case | Fixture | Asserts |
|---|---|---|---|
| 1 | delivered | item with `DELIVERED_VERIFIED` and `opened: null`, and one opened | status text "Delivered and verified" shown separately from "Not opened yet"/"Opened by <ref> at <time>"; no write control. |
| 2 | failed | `FAILED` | "Delivery failed"; no retry or resend control; the unresolved and why text still shown. |
| 3 | unknown | `UNKNOWN` | "Delivery unknown"; never styled as success; no verified wording. |
| 4 | SHADOW | `mode: SHADOW`, `would_have: true` | text "Would have handed off"; no channel delivery status presented as delivered; no "Delivered". |
| 5 | console-only | `CONSOLE_ONLY`, `WAITING_TO_BE_OPENED` then after Open | "Waiting to be opened" until the server answers the open request; then "Delivered" and `opened` from the response only; listing again (a reload) never changes it; a second open shows the first opener. |
| 6 | wrong tenant | server answers `404` for a foreign item id | "This is unavailable."; no item text; no distinction from a missing item. |
| 7 | wrong role | session role `customer` | `404`, same "unavailable" page; no list rendered; no console chrome shows state. |
| 8 | lost connection | the stream is cut after the first message | "Live updates are lost" with the last `as_of`; the last verified list stays; no item changes; on reconnect the list is refetched and the notice clears; announced once in a polite live region. |
| 9 | kill switch on | `kill_switch.on: true` | the banner states writes are stopped; the list stays; no control to clear it on this page. |

Also: no assignment, queue, priority, category or close control anywhere (a DOM assertion on roles and names); listing sends no open request (the fixture server counts them); the token is never in the DOM, storage or console; a response over the byte bound is refused.

## 6. WCAG 2.2 AA checklist (to be met and tested at build)

- Page title and one `h1`; headings in order; landmarks (`header`, `main`, `nav` only if used); a skip link if more than one block precedes the list.
- The list as a semantic list or table with named columns; each item a labelled group; keyboard order follows reading order (2.4.3, 1.3.2).
- Status never by colour alone: each status has a text and, where an icon is used, a text alternative (1.4.1, 1.1.1). Contrast 4.5:1 for text and 3:1 for UI components (1.4.3, 1.4.11) from the tokens file only; new tokens (for failed and unknown states) are added to `tokens.css`, not inlined.
- "Open" and every control: a visible name, at least 24 by 24 CSS pixels (2.5.8; the file's `--noema-touch-target` is larger), a visible focus indicator not hidden by sticky headers (2.4.7, 2.4.11), no drag-only action (2.5.7).
- Updates and the lost-connection notice in `role="status"` / `aria-live="polite"` regions, not moving focus (4.1.3); no timeouts that remove content; no auto-refresh that reorders the list under the user's focus: updates apply without moving focus (2.2.2, 3.2.2).
- Opening an item does not change context unexpectedly; the result is announced (3.2.2, 4.1.3).
- Reflow at 320 CSS pixels and 400 percent zoom without two-dimensional scrolling (1.4.10); text spacing and resize (1.4.4, 1.4.12); works on a mid-range Android webview (AGENTS §7).
- Language attribute on the page (3.1.1); times in a readable form with the time zone stated; no reliance on hover (1.4.13).
- Consistent help and identification (3.2.6, 3.2.4): the same words for the same states on every screen.
- Authentication: no cognitive-function test; the page takes the token from the host and shows no secret (3.3.8).
- Test evidence: axe (`wcag2a`, `wcag2aa`, `wcag21aa`, `wcag22aa` tags) clean in each of the nine cases; keyboard-only run of the open flow; a manual screen-reader pass recorded as such (automation does not cover all of 2.2 AA, and I claim no compliance from it: SoT §50.2).

## 7. What this note does not do

It adds no route, contract, migration, event type, table or UI code. It names no endpoint as existing. It records no decision. It does not edit the SoT, the PERD, the plan, `tasks.csv` or the shared index files. Rows I would add to the shared indexes are in `status/UI-08.md`.

## 8. Update of 24 Dec 2026: the answers, and what changed in this note's findings

The Architect's specification and answers to Q1 to Q12 (interim until the Steward commits them) and docs#432 (A1850 to A1900, interim until it merges) arrived after sections 0 to 7 were written. Nothing below is committed authority until #432 merges (AGENTS §2, item 3).

**The CONFLICT block of section 4 is closed, conditional on docs#432 merging:** A1405 is replaced by A1851; A1876 is sourced from the decision record in docs#432; the instruction's list, `opened` fact and channel status are the ruled design (A1855, A1875, A1879, A1891).

| Question | Answer (Architect, 24 Dec 2026) | Where applied |
|---|---|---|
| Q1 | the signed-in ops session for reads; an action-bound operator token with `handoff.open` to open | operator-console.md sections 6, 7 |
| Q2 | `cmd/console` for reads; `cmd/ops` for the open action | operator-console.md section 3, 11.3 |
| Q3 | a read-only projection of the ESCALATE decision, the delivery verdict and `HANDOFF_OPENED`; no second handoff record | operator-console.md section 11.2 |
| Q4 | a new handoff-list contract; HO owns `HANDOFF_OPENED`, IO owns the response | `console-handoff-list.v1` |
| Q5 | one row per handoff, a unique key, written in one transaction with `HANDOFF_OPENED` | operator-console.md section 11.2, 11.3 |
| Q6 | delivery status and opened are separate fields; console-only: "Waiting to be opened", then "Delivered: opened by an operator" | `delivery.status` and `opened` |
| Q7 | "You" or a masked operator reference | `OperatorLabel` |
| Q8 | kill switch on: items still created; external delivery "Held: sending is stopped"; clearing sends nothing | `HELD_SENDING_STOPPED` |
| Q9 | a SHADOW ESCALATE decision with its recorded mode; add the recorded mode in the TRU-21 work | not built here; question 14 of operator-console.md |
| Q10 | every handoff, default unopened, paging; nothing closed or removed | `filter`, `page` |
| Q11 | every `DELIVER_HANDOFF` destination, including case systems | `destination.kind` |
| Q12 | the committed source for A1876 is docs#432; A1405 is replaced by A1851 | this section |

**Findings of sections 0 and 1 that changed:**

- "There is no handoff builder" (section 0, item 3; section 1.9) is **superseded**: A1886 names HO as the handoff builder (EXE-18, CON-14, CON-15, TRU-25). No handoff code exists yet; the findings about what is missing stand.
- "A1876 and A1797 are not in any committed document" (Q12) is **answered**: A1876 is in docs#432 (interim until it merges).
- Section 3's proposed JSON shape is **replaced** by `contracts/schemas/console-handoff-list.v1.json`: a destination (`CONSOLE_ONLY` or `CONNECTOR`, with the tenant's label, never a product name, A1900), nine delivery statuses, `opened` as `{at, by}` or null, SHADOW rows as `would_have`, and a page. The "opened" fact and the read model are stored by the open route's own table (operator-console.md section 11.3).
- Section 3.4's live-update proposal is **replaced** by the notice stream of operator-console.md section 9 (the page refetches; the server never streams list data).
- Sections 5 and 6 (the nine Playwright cases and the WCAG 2.2 AA checklist) stand and are extended by operator-console.md section 18.

## Sources

`AGENTS.md` §2, §3, §5, §7, §10, §11; `docs/design/operator-role.md` sections 3, 5, 10; `status/NEU-08.md`; `status/TRU-21.md`; `status/TRU-22.md`; `status/RCV-06.md`; docs `DEC-2026-12-17-ruling-a1399`, `DEC-2026-12-17-rulings-a1405-a1411`, `DEC-2026-12-22-founder-decisions-io`, `DEC-2026-10-17-open-decisions-closure`, OD-P-24, OD-P-215; SoT v1.18 §39 and Appendix A; PERD v1.41 §40.1; plan v1.54 rows UI-08, NEU-08, RCV-06, TRU-21, TRU-22; the code paths cited in each row.
