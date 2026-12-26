# orchestrator/portadapters/modegate

Date: 2026-12-22 · Status: built (TRU-21, P1)

The production mode gates (REQ-TRU-017, REQ-EXE-008; INV-03, INV-12, INV-17), in the composition layer so that `trust` and `execution` import neither each other nor `trust/modes` from Execution.

- `TrustGate` (`recorder.ModeGate`): `Authorize` reads the capability's setting, the caps and how the step was confirmed (SQL over the tenant's own confirmation rows: `SELF` is the customer's confirmation of intent, `ROLE:<role>` and `MAKER_CHECKER` are the named approver's) and calls `modes.AuthorizeStep`; `Bind` stores the grant's binding (`grant_mode_binding`, migration 0201).
- `TrustGate` (`recorder.HandoffModes`): `ModeInForce` is the mode an ESCALATE names. For a capability it is the setting now under its caps. For none it is `ASSISTED` when at least one of the tenant's capabilities is in force at `ASSISTED` or `GOVERNED`, else `SHADOW`, never `GOVERNED`: HO's safer reading of A1891, which A2121 confirmed. A setting that cannot be read is an error.
- `ExecutionGate` (`controller.ModeGate`, E6b): reads the grant's binding and the setting now and calls `modes.RevalidateDispatch`. No binding, another capability or another version: changed; no setting or a closed window: inactive; an unreadable one: an error. `CheckIn` (`ledger.ModeReader`) asks the same inside the spend transaction (E8), because the target is read between the two and an operator may turn the capability off meanwhile.
- `PackCaps`: the pack registers or prohibits; a governed write is capped by its connector's newest qualification (read unverified at issuance, verified by Execution at E7); the policy cap is the composition's explicit value.

Recovery, read-back and the verdict never ask a gate: `boundary_test.go` fails if their code mentions one.

Tests: `cd services/core && go test ./orchestrator/portadapters/modegate/` (real PostgreSQL).
