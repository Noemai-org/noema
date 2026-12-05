# orchestrator/verdictlifecycle

**What it does.** One table from an Outcome Verdict to the investigation lifecycle (REC-14, N10, OD-P-157). It adds no state: every state is a state of `transitions.yaml`, every verdict one of `enums.v1` `Verdict`. A derived page, not a state machine; the SoT's states stay the only ones.

**REQs.** REQ-AUD-001 (PERD v1.32). SoT: INV-04 (only a verified outcome is success), INV-07 (UNKNOWN is never success).

| Verdict | Arrives in | Moves to | Success |
|---|---|---|---|
| ACHIEVED | AWAITING_VERIFICATION (all verdicts) | EXPLAINING | yes |
| ACHIEVED | AWAITING_EXTERNAL_OUTCOME | COMPLETED | yes |
| PENDING_EXTERNAL | AWAITING_VERIFICATION | AWAITING_EXTERNAL_OUTCOME | no |
| NOT_ACHIEVED, PARTIALLY_ACHIEVED, COMPENSATED | AWAITING_VERIFICATION | RECOVERING | no |
| UNKNOWN | AWAITING_VERIFICATION | RECOVERING | no |
| UNKNOWN (deadline, no verdict) | AWAITING_EXTERNAL_OUTCOME | RECOVERING | no |

CONTRADICTORY is a fact status (`enums.v1` `FactStatus`), not a verdict: Trust never decides on it as success (T7 to T9). The reconstruction-level test of that side is slice 2.

**Tests.** `cd services/core && go test -count=1 ./orchestrator/verdictlifecycle`.
