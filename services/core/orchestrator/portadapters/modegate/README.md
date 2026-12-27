# orchestrator/portadapters/modegate

Date: 2026-12-25 · Status: built (TRU-21, P1)

The production mode gates (REQ-TRU-017, REQ-EXE-008; INV-03, INV-12, INV-17), in the composition layer so that `trust` and `execution` import neither each other nor `trust/modes` from Execution.

- `TrustGate` (`recorder.ModeGate`): `Authorize` reads the capability's setting, the caps and how the step was confirmed (SQL over the tenant's own confirmation rows: `SELF` is the customer's confirmation of intent, `ROLE:<role>` and `MAKER_CHECKER` are the named approver's) and calls `modes.AuthorizeStep`; `Bind` stores the grant's binding (`grant_mode_binding`, migration 0201).
- `TrustGate` (`recorder.HandoffModes`): `ModeInForce` is the mode an ESCALATE names. For a capability it is the setting now under its caps. For none it is `ASSISTED` when at least one of the tenant's capabilities is in force at `ASSISTED` or `GOVERNED`, else `SHADOW`, never `GOVERNED`: HO's safer reading of A1891, which A2121 confirmed. A setting that cannot be read is an error.
- `Settings` (`intake.ModeSettings`, A2285): says whether the capability has a setting at all, over the tenant's own Trust login. The intake asks it at the end of T11, so a write whose capability nobody enabled is a recorded REJECT with the closed reason `CAPABILITY_MODE_NOT_SET`, and the user is not asked to confirm it. A mode set to OFF is a setting. What cannot be read is an error, never "not set". It permits nothing: `TrustGate` still reads the setting in the transaction that issues the grant.
- `ExecutionGate` (`controller.ModeGate`, E6b): reads the grant's binding and the setting now and calls `modes.RevalidateDispatch`. No binding, another capability or another version: changed; no setting or a closed window: inactive; an unreadable one: an error. `CheckIn` (`ledger.ModeReader`) asks the same inside the spend transaction (E8), because the target is read between the two and an operator may turn the capability off meanwhile.
- `PackCaps`: the pack registers or prohibits; a governed write is capped by its connector's newest qualification (read unverified at issuance, verified by Execution at E7); the policy cap is the composition's explicit value. A capability that nobody can be handed a matter of (the pack does not hand over to the console, or the tenant chose no destination) is held at `ASSISTED`, and `Caps.Hold` says which.
- `HoldRecorder` (A2121 (a)): a stored `GOVERNED` that is held is on the Record (`OPS_ALERT_RAISED`, `mode-held-payload.v1`) before the first decision it applies to, once for each version of the setting, reason and pack version. The gate answers `modes.UnrecordedHold`; the Recorder's adapter writes the event in a transaction of its own and asks again. If it cannot be written, nothing is decided. Example: the pack no longer declares a handoff; the next decision writes one event and is made in `ASSISTED`.

Recovery, read-back and the verdict never ask a gate: `boundary_test.go` fails if their code mentions one.

Tests: `cd services/core && go test ./orchestrator/portadapters/modegate/` (real PostgreSQL).
