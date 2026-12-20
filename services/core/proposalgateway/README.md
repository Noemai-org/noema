# proposalgateway

The Mode 2 proposal routes (BEN-39 P6): `POST /v1/proposals` and `GET /v1/proposals/{proposal_id}`, for a third-party agent acting for one principal.
Written 20 Dec 2026. Mode 2 is off unless the deployment enables it (A1499); it merges only after GW1 passes.

## What it does

For each request, in this order (A1490 D3):

1. `session.AgentMiddleware` (P3) checks the agent token: one `Authorization` header, the agent role, one delegation, the key binding.
2. The gateway refuses everything while Mode 2 is off (`MODE_NOT_ENABLED`).
3. It checks the signature header, then the tenant's VALID key list (P4). The key must be in the list and be the token's key. The delegation must be the token's, must name this principal and key, and must be unexpired.
4. It checks the `Noema-Agent-Signature` over the exact method, path as sent, body bytes, token, audience and tenant (P2), with freshness.
5. Only then does it read the body: a closed `action-proposal.v1`, with no member repeated at any depth and nothing after it, held to the contract's patterns and bounds. The delegation must cover the capability (`OUT_OF_SCOPE` otherwise).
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

A status read is signed like a proposal and has no body. It answers only for the same tenant, principal and agent. Any other proposal id reads the same `NOT_AVAILABLE` as an unknown or malformed one (D15).

## Not here (BEN-39 P6b, stacked next)

- The `Runner` implementation: the orchestrator entry that runs an admitted proposal intent from the Record's `PROPOSAL_RECEIVED`, and the state read.
- The composition in `cmd/core` (settings, logins, the listener).

Until both land, the routes are not mounted, and Mode 2 stays off as A1499 requires.

## Settings (no default in code, AGENT-16)

`Routes` takes the body limit and the per-request timeout. `RecordJournal` takes its timeout. The freshness window, the skew and the key-list bounds are the agent ingress settings (`agent-ingress-settings.v1`, A1518).

There is no deduplication window: a request id once used names that proposal for as long as the Record holds it. This is the safer reading. The window is a Founder value (A1490 D16), and it is open.

## Tests

From `services/core`:

```bash
go test ./proposalgateway/
```

The `journal_db_test.go` tests need PostgreSQL with pgsodium, as CI has. The other tests use:

- the real key list (`agentkeys.Reloader` on a temporary directory);
- real ES256 signatures checked by `proposalsig.Checker` on a manual clock;
- a real agent token checked by `session.AgentVerifier`;
- the real builder and gate.
