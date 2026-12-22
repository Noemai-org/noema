# edge/agentkeys

What the edge trusts about third-party agents (BEN-39, Mode 2): the Founder-owned settings of the agent routes, and each tenant's list of agent keys and the one-link delegations bound to them.

- **REQs:** REQ-SEC-001, REQ-SEC-003, REQ-API-001.
- **Rulings:** A1490 (D3 step 5, D13), OD-P-228 as decided by A1507, A1508, A1509 as amended, A1515, A1556, and A1518.

## What it does
- `LoadSettings` reads one `agent-ingress-settings.v1` document and refuses to start unless A1518's invariants hold:
  - every value is supplied and positive;
  - 0 < skew < freshness window < agent token lifetime < the human ceiling;
  - the replay retention is above the window plus 2 skews;
  - the delegation depth is 1.

  There is no default. The deployment's file with the Founders' values is added after the GW1 pass (A1518).
- `Parse` and `ReadFile` read one tenant's `agent-key-list.v1` file whole or not at all.
  - The size cap is enforced by reading at most the cap plus one byte, never by `stat`.
  - A member repeated at any depth is refused.
  - So are a duplicate kid or delegation id, a delegation naming an absent key, a key that is not P-256, more keys or delegations than the bounds, and another tenant's file.
  - Each refusal is an `*InvalidError` with one reason of record-event.v6's `AgentKeyListInvalidReason`. It carries nothing of the document.
- `KeySource` is the key-verifier seam. `Static` reads each served tenant's `<dir>/<tenant>.json` once, at start. A tenant whose file is wrong is INVALID with its reason; it is never served from an earlier list.
- `Reloader` is the synchronous reload of OD-P-228 (BEN-39 P4), behind the same `KeySource` interface.
  - Every check reads the tenant's file through the size cap and hashes it. It parses only when the digest differs from the state it holds, so a same-second replacement of equal size is seen. There is no timer and no mtime test.
  - The state is VALID(list) or INVALID(reason), behind one atomic pointer, swapped whole. The unchanged path takes no lock; a transition takes the tenant's lock and reads the file again under it.
  - The previous list is never a fallback. A broken, deleted, unreadable, oversized or foreign file makes the tenant INVALID at the next check.
  - The generation is monotonic (A1556): other bytes at or below the highest generation held are INVALID with `GENERATION_NOT_HIGHER`. The very bytes of the last VALID list, restored after a fault, are accepted. After a restart, `SeedFromRecord` (the composition calls it before the first check, through the tenant's `record_read` login) restores both the generation and the digest of the Record's last VALID `AGENT_KEY_LIST_STATE_CHANGED` (A1674): the unchanged file is served at that generation, and no other bytes at or below it are, so a revoked key cannot return. `Seed` refuses after the first check and refuses a second digest at the seeded generation.
  - Record first: a VALID transition is used only after its `AGENT_KEY_LIST_STATE_CHANGED` event is appended. If the append fails, the list is held back and nothing is served (`ErrRecordFirst`). An INVALID transition stands whatever the append does; a failed append is counted.
  - One event per change: unchanged bytes make none, and refused bytes that change for the same reason make none.
  - `DelegationStatus` is the check at the E8 spend: the list must be VALID, and the delegation present, unexpired, covering the capability, with its one key present. It runs inside the spend transaction, which holds the Record's chain head, so it has no side effect (A1674, SR B1): it appends nothing and takes no transition lock. It answers from the recorded VALID list held and the file as it is now; a changed file can revoke but never authorise alone (Record first), and bytes that are broken or not higher are INVALID. The spend calls `Settle` after its transaction to record the transition.
- `RecordChanges` appends the transition event as `core-edge`, per tenant, one transaction per event; `Payload` builds the contract's payload and refuses any shape the contract forbids.
- Metrics (in-process; the core has no exporter yet, A722): `noema_agent_key_list_state` (tenants per state, from `States`), `noema_agent_key_list_transitions_total` (labels from, to, reason; all enums), `noema_agent_key_list_record_failures_total`.

## Replacing a tenant's key list (operator procedure)
1. Write the new list to a temporary file in the same directory, with a `generation` above the live one.
2. Sync it and rename it over `<tenant>.json` (an atomic rename; never edit the live file in place).
3. The next check of that tenant reads it. Look for one `AGENT_KEY_LIST_STATE_CHANGED` event, VALID to VALID, with the new digest and generation.
4. To revoke a key or a delegation, remove its entry and raise the generation. Spends of grants already issued under it are refused at E8 and voided with `SECURITY_EVENT CREDENTIAL_REVOKED`.
5. If the tenant goes INVALID, every agent spend is refused and nothing is retried. Fix the file the same way; there is no restart and no rollback to an earlier list.

Not yet wired: the composition root builds no `Reloader` until the proposal routes exist (BEN-39 P6) and the deployment's settings file is committed after GW1 (A1518).

## How to test
```bash
cd services/core && go test ./edge/agentkeys/
```
