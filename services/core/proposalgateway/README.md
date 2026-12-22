# proposalgateway

The Mode 2 proposal routes (BEN-39 P6): `POST /v1/proposals` and `GET /v1/proposals/{proposal_id}`, for a third-party agent acting for one principal.
Written 20 Dec 2026. Mode 2 is off unless the deployment enables it (A1499); it merges only after GW1 passes.

## What it does

For each request, in this order (A1490 D3):

1. `session.AgentMiddleware` (P3) checks the agent token: one `Authorization` header, the agent role, one delegation, the key binding.
2. The gateway refuses everything while Mode 2 is off (`MODE_NOT_ENABLED`).
3. It checks the signature header, then the tenant's VALID key list (P4). The key must be in the list and be the token's key.
4. It checks the `Noema-Agent-Signature` over the exact method, path as sent, body bytes, token, audience and tenant (P2), with freshness. Then the delegation: the token's, naming this principal and key, unexpired.
5. Only then does it read the body: a closed `action-proposal.v1`, with no member repeated at any depth and nothing after it, held to the contract's patterns and bounds. The delegation must cover the capability: a capability outside it is answered exactly as a body outside the contract (A1679, no oracle), and the Record keeps `OUT_OF_SCOPE`.
6. It records `PROPOSAL_RECEIVED` before anything else (EC-E16). The payload holds ids and hashes only; the stated reasoning is kept as a hash.
7. It deduplicates (layer 1) from the Record alone. There is no proposal table (INV-30).
   - A repeat of the same request id with the same body appends `PROPOSAL_DEDUPLICATED` and answers the original. It is never evaluated again, so no second grant can exist.
   - The same request id with another body is `IDEMPOTENCY_CONFLICT`.
   - A key whose first request is still being admitted is `PROPOSAL_IN_FLIGHT` (`TRY_LATER`).
   - A recorded signature on a new request is `REQUEST_ID_REUSED`.
8. The deterministic builder (P5) makes an `intent-object.v5`, with no model. The gate admits it, and the intent store records `INTENT_ADMITTED`. The subject's epoch is asked, never assumed. A builder or gate refusal is recorded as `INTENT_REJECTED_AT_GATE`, codes only, before it is answered.
9. The run (the `Runner` port) evaluates the admitted intent through Trust. The reply is `proposal-reply.v1`, holding progress, the decision id, the outcome and coarse reason classes only. A reply never claims more than the Record holds: ALLOW is never completion (D4).

Every refusal is `errors.v5`'s `AgentErrorEnvelope`. It carries the class and one fixed message, never the internal code. The class is the contract's partition of the code (`classOf`, generated from `errors.v5`), and an unknown code is `UNDETERMINED`.

Every credential fault reads the same `CREDENTIALS_REFUSED` (`SESSION_INVALID`):

- a bad token or signature;
- an unknown key, or another agent's key;
- a revoked, expired or foreign delegation;
- an INVALID list (D13 point 5).

A status read is signed like a proposal and has no body. It answers only for the same tenant, principal and agent, under the delegation the proposal was received under: the handle expires with that delegation (A1490 (h), A1679). Any other proposal id reads the same `NOT_AVAILABLE` as an unknown or malformed one (D15), and is recorded as `CROSS_SCOPE_ATTEMPT`.

**Every refusal after a valid agent session is in the Record before it is answered** (A1679, A1518, A1510 item 2; `settle.go`, `security.go`). A body outside the contract is the gate's `INTENT_REJECTED_AT_GATE` (`SHAPE`); every other refusal is a `SECURITY_EVENT` of its record-event.v6 kind, with the signature's hash and the internal code in its payload. If the Record cannot take it the answer is `UNDETERMINED`. A signature the Record already refused is answered with that refusal and never evaluated again. A refusal of the `Authorization` header itself (no session) is not recorded.

**A stuck receipt resolves** (A1679). Propose holds the request's key (a session advisory lock, `hold|` plus the layer-1 key, distinct from Receive's transaction lock) over the receipt and the admission. A repeat reads what the Record holds of the proposal (`Progress`): a recorded gate refusal is answered again; an admitted intent whose run never started is run; a receipt with nothing after it is admitted and run from the recorded receipt. A second request on a held key is `PROPOSAL_IN_FLIGHT`.

Every reply passes the core's redactor (`platform/redaction`, A1490 (c)).

## Mounting (A1679)

`cmd/core` mounts both routes whenever the edge is served, in the `proposals` public area, which holds agent routes only (`edge.Route.Agent`). Until Mode 2 is composed they answer every request with `Disabled` (`MODE_NOT_ENABLED`). Mode 2's settings are `NOEMA_AGENT_INGRESS_SETTINGS_FILE` and `NOEMA_AGENT_KEY_LIST_DIR` (`cmd/core/wire_proposals_mount.go`); its body limit and timeout are the intake's `NOEMA_MAX_BODY_BYTES` and `NOEMA_INPUT_RECORD_TIMEOUT` (A1685).

## The agent-edge limits (BEN-39 P7)

These sit beside T11's per-principal rate (REQ-TRU-012), which production applies to agents' writes only (A1726: a Mode 2 pull request does not change Mode 1). They come from A1490 §1.3 ("No probing"), D9 and the A1512 threat table. The `RecordJournal` reads them from the Record inside `Receive`'s transaction, in this order:

1. **The agent's rate (case 33).** It holds a per-agent advisory lock to the commit and counts again what the gateway's first check counts (below). At the limit the request is refused with `REQUEST_RATE_LIMITED` (`TRY_LATER`, 429), and nothing is appended.
2. **Layer 1 and the replay check, as in P6.** A repeat of an earlier proposal is answered with the original and is never throttled.
3. **The denial throttle (case 32).** It counts the principal's received proposals for the same target (the reference as sent) whose correlation holds a `DECISION_MADE` REJECT or an `INTENT_REJECTED_AT_GATE`, from any of its agents, in the window, together with its received proposals on the target that hold neither a decision nor a gate refusal yet (each counts as the refusal it may become, so the limit is hard, A1675). The count runs under `pg_advisory_xact_lock` keyed by the tenant, the principal (the Record actor) and the target, held through the append to the commit. At the limit the new proposal is refused with `RATE_LIMITED` (`NOT_PERMITTED`, 403, the class T11's REJECT has), and nothing is appended.

**The agent's rate is asked first (A1725).** After a valid agent session, before `settle` reads or appends anything, `Propose` and `Status` ask `Journal.AgentRate`. It counts what the agent's requests appended in the window: each `PROPOSAL_RECEIVED` and `PROPOSAL_DEDUPLICATED` of the agent; each correlation holding a `SECURITY_EVENT` the edge wrote for the agent in the signed class; and each gate refusal (`INTENT_REJECTED_AT_GATE`) of the represented principal on a correlation with no receipt and no Mode 1 `INPUT_RECEIVED`, which is a body that failed the contract on the agent route. The gate's refusal names no agent, so that last part is the principal's across its agents (the stricter reading). Refusals of the unsigned class (`SIGNATURE_INVALID`, `CREDENTIAL_REVOKED`) are not counted, so a stolen token alone cannot use up the rate (A1683). At the limit every request of the agent, a status read included, is `REQUEST_RATE_LIMITED` and nothing is appended (A1510); below it the request goes on and its recorded refusal stands. A request whose `Authorization` header fails has no session and is not asked. This first check takes no lock: a burst of refused requests can pass it together, and only the receipt's count (step 1) is under the agent's lock.

The values are `Limits` (`limits.go`): `AgentRequests` with `AgentWindow`, and `TargetDenials` with `DenialWindow`. They are the Founders' and are **not set yet** (A1490 D16; none is in A1518). Each is required and positive, and none has a default: without them every receipt is refused (fail closed). A status read does not need them.

The windows count back from `Received.At`, the gateway's clock. There is no counter table and no in-process count (INV-30).

**Not counted here:** status reads that are answered (they append nothing to count), and requests refused before the session.

## The SECURITY_EVENT of a refusal (BEN-39 P7b)

A1510 item 2 (narrowing A1497 item 1): a refusal of an agent route after the agent session is valid appends one `SECURITY_EVENT`, rate limited per agent. That covers `POST /v1/proposals` and the status read `GET /v1/proposals/{proposal_id}`, which is signed like every agent route (A1515 item 1; A1683). Nothing is appended for a request refused before the session: the middleware's refusals (no token, a token that does not verify, two `Authorization` headers) stay out of the Record.

Which kind each refusal writes (`security.go`, `verify.go`), from record-event.v6's `SecurityKind`:

| Refusal | Kind |
|---|---|
| Signature header absent, repeated or malformed; the signature does not verify or is stale; the key is another agent's or not the token's key; any request the agent's key did not sign, whatever else is wrong with it (the signature is checked before the delegation, A1683) | `SIGNATURE_INVALID` |
| The tenant's list is INVALID, is not the tenant's, or does not hold the key | `CREDENTIAL_REVOKED` |
| On a request the agent's key signed: the token's delegation is absent, expired, bound to another key, of another principal, or does not cover the capability (`OUT_OF_SCOPE`) | `DELEGATION_INVALID` |
| A JSON document of the body names an identity (the edge body guard's member names, `session.NamesIdentity`, read for each document in order, so trailing data does not hide one): the body-identity refusal; also a status read whose body names one | `PRINCIPAL_OVERRIDE_ATTEMPT` |
| The request id was used for another body (`IDEMPOTENCY_CONFLICT`) | `REQUEST_ID_REUSED` |
| A recorded signature arrived on another request (A1518) | `PROPOSAL_REPLAYED` |
| A status handle that is not this agent's, principal's and delegation's, unknown, malformed or expired with its delegation (case 31, P6) | `CROSS_SCOPE_ATTEMPT` |
| Mode 2 off; any other body fault (a status read's body included; it is the gate's `SHAPE` refusal); the body over the route's limit; a key in flight; the agent's rate; the denial throttle; missing limits; a Record failure | none: no kind covers it (open readings in `status/BEN-39.md`, P7b) |

The event: actor the represented principal, object the agent (`agt_`), the request's correlation, the kind, and a payload of the agent's id, the internal code and the signature's hash (A1518: the replay key; P6's payload, the BO2 merge decision under AGENTS §3b; no token, signature, key, body or reasoning, AGENT-13). The three Mode 2 kinds are written at major 6; every other kind at the contract table's version, with the actor as that version stores it (as Execution does for CREDENTIAL_REVOKED, P4).

The limit is `Limits.SecurityEvents` in `Limits.SecurityWindow`: required, positive, no default, and not set yet (a Founder value). Without it every receipt is refused, as for the other limits. The limit is counted for two classes of the agent's events apart, so a stolen token cannot exhaust the agent's budget (A1683): the **unsigned** class (`SIGNATURE_INVALID`, `CREDENTIAL_REVOKED`), which anyone holding the session token can cause, and the **signed** class (`DELEGATION_INVALID`, `PRINCIPAL_OVERRIDE_ATTEMPT`, `REQUEST_ID_REUSED`, `PROPOSAL_REPLAYED`, `CROSS_SCOPE_ATTEMPT`), which needs a request the agent's key signed. Each class has the configured limit. `RecordJournal.Security` holds the per-agent lock of the event's class to the commit, counts the agent's `SECURITY_EVENT`s of that class (object the agent, `body.kind` in the class) in the window from the Record, and appends only below the limit. Over the limit, nothing is appended and a log line (correlation and kind only) says so.

While the agent's **signed** class is over its limit, every request the agent's key signed is refused before it is evaluated, as the agent's rate (`REQUEST_RATE_LIMITED`, `TRY_LATER`), and nothing is received, admitted or run (`settle.go`, `RecordJournal.SecurityLimited`; the BO2 merge decision 4, the safer reading of A1510 item 2 against A1518). A signed refusal whose event the limit drops is answered the same way, so no signed request is answered with an evaluated result the Record does not hold. A signature the Record already refused keeps its recorded answer. The unsigned class is never read for this, so a stolen token that fills it blocks none of the agent's signed requests (A1683). A suppressed event of the unsigned class leaves its refusal as it was. An event the Record could not take, or missing limits, make the answer `UNDETERMINED` (`RECORD_INTEGRITY_FAILURE`): never a refusal the Record does not hold (A1679, EC-E16; the BO2 merge decision). Neither is ever an acceptance. There is no metric yet (the package has no metric facility).

## Not here (BEN-39 P6b, stacked next)

- The `Runner` implementation and the composition of the admission in `cmd/core`. Until they are composed, Mode 2 stays refused even with its settings.

## Settings (no default in code, AGENT-16)

`Routes` takes the body limit and the per-request timeout. `RecordJournal` takes its timeout and the agent-edge `Limits` (P7 and P7b; not set yet). The freshness window, the skew and the key-list bounds are the agent ingress settings (`agent-ingress-settings.v1`, A1518).

There is no deduplication window: a request id once used names that proposal for as long as the Record holds it. This is the safer reading. The window is a Founder value (A1490 D16), and it is open.

## Tests

From `services/core`:

```bash
go test ./proposalgateway/
```

The database tests (`journal_db_test.go`, `journal_limits_db_test.go`, `journal_security_db_test.go`) need PostgreSQL; the ones that append need pgsodium, as CI has. The other tests use:

- the real key list (`agentkeys.Reloader` on a temporary directory);
- real ES256 signatures checked by `proposalsig.Checker` on a manual clock;
- a real agent token checked by `session.AgentVerifier`;
- the real builder and gate.
