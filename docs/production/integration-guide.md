# Integration guide: what a partner builds

Date: 2026-12-22 · Status: DRAFT for the Founder; the sender of the signed events is **not built** (section 2) · Task: GOV-41 (P13) · Builds on: SoT §39, §43.4a, PERD §39.5, §39.7, REQ-VER-005, REQ-API-006, OUT-05

Terms such as Record, Outcome Verdict, Outcome watch, Confirmation request and Operating mode are defined in SoT Appendix A (`docs` repository, `docs/NOEMA_SOURCE_OF_TRUTH.md`). All example data here is SYNTHETIC.

## 1. The whole integration

SoT §39 says the partner's engineers build exactly one thing: **a listener**, an HTTPS endpoint that receives typed, signed events from Noema. Everything else the partner does is configuration:

| The partner... | What it is | Contract |
|---|---|---|
| Runs one listener | One HTTPS endpoint per tenant that verifies the signature and deduplicates by `event_id`. It receives three events: `confirmation.recorded`, `case.created` and `outcome.updated` | `contracts/schemas/integration-contract.v2.json` (`listener.signed_events`); `outcome-updated.v1.json` for `outcome.updated` |
| Embeds the overlay | Loads the Noema web component or webview and passes the customer's existing session token. The overlay runs in its own sandbox; the partner's app never sees prompts, tools or evidence | `integration-contract.v2.json` (`overlay`) |
| Issues scoped credentials | One READ credential (scoped per request to the authenticated customer), one CASE_MANAGEMENT credential (create, route, log complaint references, append evidence, nothing else, cannot move money), and, where a governed write is wanted, one WRITE credential scoped per command and to the customer's own resources. A write credential can never originate a payment and is never used for verification | `integration-contract.v2.json` (`credentials`, `connector_route`) |

The partner does **not** build a policy engine, a workflow, prompt handling, an evidence store, retries, reconciliation logic or audit storage (PERD §39.5). Noema does not claim "zero integration": each pilot measures setup time, fields mapped, privileges requested, adapter code and customer-side code (PERD §39.5, §51.1).

`integration-contract.v1.json` still exists; it refuses a WRITE credential. A pilot with governed writes uses v2.

## 2. What exists today and what does not

Checked on `main` at `f60475688`, 22 Dec 2026.

- **Built:** the contracts (`outcome-updated.v1`, `integration-contract.v2`, `noema-resolution.v1`, with valid and invalid fixtures in `contracts/fixtures/`); the transactional outbox (PLT-08, Done); the egress allow-list (SEC-05, Done).
- **Not built:** the sender. `services/core/outcome/callbacks/` holds a `doc.go` only. OUT-05 ("exactly one per final verdict; deduplicated by `event_id`; signed; retried on schedule; reference partner listener") is Backlog and blocked in `tasks.csv`. **No running code delivers `outcome.updated` today.**
- **Not built:** the reference partner listener. `benchmark/partner_listener/` holds a README only.
- **No schema file exists** for `confirmation.recorded` or `case.created`. Their fields are in PERD §39.7 (a table), and the integration contract names them. Do not write a parser for either from this document until a schema is committed.

So this guide is a specification the partner can plan against, not a description of a working feed. Build the listener against `outcome-updated.v1` and its fixtures, and expect the signature details in section 4 to be settled when OUT-05 lands.

## 3. The `outcome.updated` event

When a pending outcome reaches a final verdict, or its deadline passes, Noema emits one signed `outcome.updated` to the tenant's registered callback (SoT §43.4a). Noema never messages the enterprise's customers directly; the enterprise decides how and whether to notify them.

Fields (`contracts/schemas/outcome-updated.v1.json`; no other field is allowed, and there is no `tenant_id`, because the endpoint implies the tenant):

| Field | Meaning |
|---|---|
| `schema_version` | Contract version, `"1.0"` |
| `event_id` | `evt_` plus 2 to 32 letters or digits. The stable deduplication key across retries |
| `event_type` | Always `outcome.updated` |
| `correlation_id`, `intent_id`, `verdict_id` | Ties the event to the Record. `corr_`, `int_`, `ver_` prefixes |
| `verdict` | One of `ACHIEVED`, `NOT_ACHIEVED`, `PARTIALLY_ACHIEVED`, `PENDING_EXTERNAL`, `UNKNOWN`, `COMPENSATED` (`enums.v1.json`) |
| `summary` | Plain language, 1 to 500 characters, masked, built by template from verified facts only. The contract refuses any run of five or more digits |
| `occurred_at` | UTC instant ending in `Z` |
| `sig` | `{key_id, value}`; see section 4 |

Example (SYNTHETIC; from `contracts/fixtures/valid/outcome-updated/unknown.json`):

```json
{
  "schema_version": "1.0",
  "event_id": "evt_01J9XA",
  "event_type": "outcome.updated",
  "correlation_id": "corr_4c21f9",
  "intent_id": "int_01J9X3",
  "verdict_id": "ver_9P0",
  "verdict": "UNKNOWN",
  "summary": "We could not confirm the result yet. A person will review it.",
  "occurred_at": "2026-10-01T09:48:36Z",
  "sig": { "key_id": "tenant-webhook-1", "value": "c2ln" }
}
```

**Delivery.** At least once, from the outbox. `event_id` is stable across retries, so the same event can arrive more than once. PERD REQ-VER-005 sets the retry backoff at exponential from 1 s, doubling, capped at 10 min, for at most 12 attempts [ADOPTED DEC-2026-10-17]; after that PERD REQ-VER-005 requires a failure metric and an operations alert. The contract promises no ordering between events.

## 4. What the listener must do

1. **Be HTTPS on a public address.** The registered URL must be HTTPS and resolve to a public address; private, loopback and link-local ranges are refused, and the address is re-resolved on every delivery. Noema calls it only through an egress proxy that allows registered hosts [REC, PERD §39.4].
2. **Verify the signature before reading the body.** PERD §39.7 and `integration-contract.v2.json` specify `Noema-Signature: t=<ts>,v1=<hex HMAC-SHA-256(secret, ts + "." + body)>`, with a per-tenant secret distinct from any grant key. REQ-VER-005 adds the headers `Noema-Timestamp` and `Noema-Event-Id` and says the receiver rejects a payload more than 5 minutes off its clock [REC]. Compare in constant time. Reject on any mismatch.
3. **Validate the body** against `outcome-updated.v1.json`. Refuse an unknown field.
4. **Deduplicate by `event_id`.** Store the id durably before acting on the event. A repeat is acknowledged and ignored.
5. **Acknowledge quickly and process afterwards.** What status Noema counts as delivered is set by OUT-05, which is not built; answer 2xx once the event id is stored.
6. **Treat `UNKNOWN` and `PENDING_EXTERNAL` as real states.** `UNKNOWN` means Noema could not confirm the result and has escalated to a person; it is not an error and not a reason to retry the action. Never infer success from silence, from a 200 or from the absence of an event (INV-04, INV-07).
7. **Treat the payload as data.** It carries no tool call, no raw evidence and nothing to execute (PERD §39.5). Do not parse the `summary` for logic; use `verdict`.
8. **Log the identifiers, not the secret.** Keep `event_id`, `correlation_id` and `verdict_id`; never log the signing secret or the full header.

**Open point: two signature places.** `outcome-updated.v1` requires a `sig` member in the body (`key_id`, `value`; "HMAC-SHA-256 in the POC", `common.v1.json`), while PERD §39.7 and the integration contract put the signature in a header over the raw body. The documents do not say how the two relate (a header over a body that contains its own signature cannot sign itself unless one is computed over the body without `sig`). Neither the sender nor a reference listener exists to show the intended form. The fixtures use a placeholder `sig.value`. **Do not code the check from this guide alone; ask for the settled scheme when OUT-05 is scheduled.** Separately, SoT §47.4 (v1.18) moves Noema's own signing to per-power Ed25519 and removes HMAC from grant issuance, execution and dispatch; it does not name outbound callbacks, and whether the callback scheme changes is a Founder question. Neither is decided here.

## 5. The other two events

PERD §39.7 lists them, with fields only; no schema file exists.

| Event | When | Fields (PERD §39.7) |
|---|---|---|
| `confirmation.recorded` | An approver responded | `event_id`, `correlation_id`, `confirmation_request_id`, `response`, `occurred_at` |
| `case.created` | A case-opened verdict is ACHIEVED | `event_id`, `correlation_id`, `case_ref`, `owner_queue`, `priority`, `clock` with `deadline_at` and `phase` |

Both are signed the same way and deduplicated by `event_id`.

## 6. The message the overlay posts to the host page

When an interaction finishes, the overlay posts one typed message, `noema.resolution` (`contracts/schemas/noema-resolution.v1.json`): `type`, `schema_version`, `correlation_id`, `investigation_id`, `disposition`, `verdicts` (a list of `outcome` and `verdict`), `customer_message`, `verified`, and optionally `case_ref` and `owner_queue`. `verified` is true only when at least one verdict is listed and every listed verdict is `ACHIEVED`. The host page treats it as data. The same facts arrive at the listener as signed events.

## 7. The calls the overlay makes (for a partner that renders its own screens)

A partner that uses the overlay does not call these. PERD §39.2 lists them; the contract files exist for the bodies named.

| Call | Body or answer contract |
|---|---|
| `POST /v1/conversations` | `conversation-start-request.v1`; answers `conversation-response.v1` (202 for a new input, 200 for a retry of the same input) |
| `POST /v1/conversations/{conversation_ref}/messages` | `message-request.v1` |
| `GET /v1/conversations/{conversation_ref}/events` (server-sent events) | `sse-event.v2` |
| `POST /v1/confirmations/{confirmation_request_id}` | `confirmation-answer.v1` (the approver's identity comes from the authenticated session, never from the body) |
| `GET /v1/investigations/{investigation_id}` | `investigation-response.v1` |

Every creating POST takes an idempotency key or `request_id`; a replay returns the original answer, and the same key with a different body is refused. Errors use one envelope with a stable code from `errors.v4.json`; messages never carry personal data or policy thresholds (PERD §39.1).

## 8. Checklist for the partner's engineers

- [ ] HTTPS endpoint on a public address, registered for the tenant by the Noema operator.
- [ ] Signature verification written and tested against the settled scheme (section 4, open point).
- [ ] Body validated against `outcome-updated.v1.json`.
- [ ] Durable deduplication by `event_id`, tested with the same event delivered twice.
- [ ] `UNKNOWN` and `PENDING_EXTERNAL` handled as states, tested with `unknown.json`.
- [ ] The three scoped credentials issued; no credential that can originate a payment.
- [ ] Overlay embedded with the customer's existing session token.

## Sources

SoT §39, §43.4a; PERD §39.1 to §39.7, REQ-VER-005, REQ-API-006 (docs repository); `contracts/schemas/` files named above and `contracts/fixtures/{valid,invalid}/outcome-updated/`; `services/core/outcome/callbacks/README.md`; `benchmark/partner_listener/README.md`; `docs/poc/execution/tasks.csv` rows OUT-05 and PLT-08 (docs repository).
