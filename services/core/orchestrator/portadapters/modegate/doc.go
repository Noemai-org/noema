// Package modegate is the production mode gate of Trust and Execution (TRU-21, P1; REQ-TRU-017, REQ-EXE-008, REQ-SEC-004; INV-03, INV-12, INV-17; SoT v1.18 §39). It sits in the composition layer, which
// may import both powers; trust/recorder and execution/controller each define their own port and import neither.
//
//   - TrustGate implements recorder.ModeGate on the Writer's own transaction (the tenant's trust login): Authorize reads the capability's current setting, asks trust/modes.AuthorizeStep with the caps and
//     with how the step was confirmed, and returns the binding; Bind stores it in grant_mode_binding in the same transaction.
//   - ExecutionGate implements controller.ModeGate (E6b) on the tenant's execution login: it reads the grant's binding and the capability's setting now and asks trust/modes.RevalidateDispatch.
//   - PackCaps is the one CapSource of the composition: the pack caps a capability at what the pack registers (not registered or prohibited: OFF), the connector qualification tier caps a governed write,
//     and the policy cap is the composition's explicit value.
//
// Every read is the tenant's own, through the tenant's own login, and a read that cannot be made is an error, never a pass (fail closed).
package modegate
