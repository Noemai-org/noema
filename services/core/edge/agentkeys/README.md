# edge/agentkeys

What the edge trusts about third-party agents (BEN-39, Mode 2): the Founder-owned settings of the agent routes, and each tenant's list of agent keys and the one-link delegations bound to them.

- **REQs:** REQ-SEC-001, REQ-SEC-003, REQ-API-001.
- **Rulings:** A1490 (D3 step 5, D13), OD-P-228 as decided by A1507, A1508, A1515, A1556, and A1518.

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
- The synchronous reload is BEN-39 P4, behind the same interface: the digest compare on every check, the atomic swap, the monotonic generation and the transition event.

## How to test
```bash
cd services/core && go test ./edge/agentkeys/
```
