# understanding/proposal

The deterministic builder of an Intent Object from a third-party agent's verified ActionProposal (BEN-39 P5, Mode 2).

- **REQs:** REQ-TRU-011, REQ-INT-001, REQ-INT-002.
- **SoT IDs:** POC-FR-16, BD-13, INV-01, INV-02, INV-12, AGENT-09.
- **Rulings:** A1490 (D1, D2), A1499, A1512.

## What it does
- `NewBuilder` reads, from the pack's data, each capability's expected outcome and the one intent node that names that outcome. A capability that no node answers, or that more than one node answers, maps to none, and its proposals are refused. A repeated capability, node or slot is refused at load.
- `Build` returns the canonical bytes (RFC 8785) of an `intent-object.v5`:
  - source MODE_2, channel `proposal`, no detected locale, no ASR confidence, `raw_ref` the PROPOSAL_RECEIVED event;
  - the principal is the verified agent session's, with actor_kind AGENT, the delegation, the agent, assurance SESSION and all nine verification facts (A1512);
  - the target fills the node's subject slot (the declared one, or the node's one Resource slot), and must be of that slot's resource kind;
  - a string parameter fills the Reference slot of its name, inside its vocabulary when the slot has one; a capability slot holds the proposal's capability, inside that slot's vocabulary when it has one;
  - a required slot with no parameter is left out, so Trust clarifies, as for any intent;
  - version 1, no ambiguity flag, status VALIDATED, the gate's unsigned marker.
- No model is called (INV-01). The proposal's stated reasoning never enters the intent (AGENT-09).
- Whatever cannot be mapped exactly is refused with a typed `*Error` whose reason carries none of the proposal's text: an unknown capability, no node, a target of another kind, a parameter the node lacks or that names the subject, a non-string value, a slot type other than Reference, a value outside the vocabulary, another capability in a capability slot, a node with no capability slot (Trust would otherwise ask for the node's own write, not the capability the agent named; SR on #1585).

The schema gate's proposal rule is `understanding.Gate.AdmitProposal`; the stored-intent adapter's reading of a v5 document is in `orchestrator/portadapters/trust`.

## Not done
- Parameters of type Quantity, Party and TimeRef, and integer or boolean values, are refused, not mapped: no rule maps them exactly yet.

## How to test
```bash
cd services/core && go test ./understanding/proposal/
```
