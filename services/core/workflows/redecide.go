package workflows

// redecide.go: what the handoff does after a grant was voided (TRU-05; US-08, US-20, EC-T04, EC-T07; REQ-TRU-005, REQ-RCV-001; INV-03, INV-07, INV-26, INV-30, AGENT-08). A void before the
// spend sends the step back to Trust, as it does for an ordinary write (orchestrator.RunWrite): Trust decides the same step again and a new grant, if it issues one, is presented once. The workflow
// decides nothing about the step, and reads nothing: the budget is in its input, so a history gives the same steps every time.

import (
	"context"
	"errors"

	"go.temporal.io/sdk/workflow"
)

// StepCreate is the first step of the case, the one whose first grant comes with the input.
const StepCreate = "create_escalation_case"

// CreateGrantIssuer asks Trust for a new grant for the case's first write, after the first one was voided with nothing dispatched. Trust decides; the port carries the answer.
type CreateGrantIssuer interface {
	IssueCreateGrant(ctx context.Context, req RouteGrantRequest) (grantID string, err error)
}

// IssueCreateGrant asks Trust to decide the case's first write again. It never retries (D8).
func (a *EscalateActivities) IssueCreateGrant(ctx context.Context, req RouteGrantRequest) (string, error) {
	if a.Create == nil {
		return "", errors.New("workflows: no create grant issuer")
	}
	return a.Create.IssueCreateGrant(ctx, req)
}

// redecidable are the void reasons a new decision of the same step can answer. Each is found before the spend and says that what Trust decided on is out of date, not that the grant is wrong:
//   - POLICY_SUPERSEDED: another version is in force; the step is decided under it (US-08, US-20).
//   - EXPIRED: the grant waited too long; it goes back to Trust (EC-T07).
//   - STATE_CHANGED: a revalidated fact changed; the step is decided on a fresh snapshot (REQ-RCV-001).
//   - REVALIDATION_UNAVAILABLE: the facts could not be read; Trust decides next (REQ-EXE-003). A read that still fails is Trust's refusal.
//
// Every other reason, an unknown one included, stops the case. SIGNATURE_INVALID and BINDING_MISMATCH are defects or tampering, which a new grant would hide. WRITES_DISABLED is the kill switch: it is
// not asked around. INTENT_SUPERSEDED: the disposition the case follows was made for the earlier intent. REJECTED_STALE_VERSION: the grant was spent and the target refused it (US-19, no automatic retry).
var redecidable = map[string]bool{
	"POLICY_SUPERSEDED":        true,
	"EXPIRED":                  true,
	"STATE_CHANGED":            true,
	"REVALIDATION_UNAVAILABLE": true,
}

// mayRedecide is true for a run that only voided its grant. Any sign that the grant was spent (a replay, a lost race, a receipt, a state, an attempt) makes it false: an effect may exist, and it is
// verified by its key, never written again (INV-07, AGENT-08).
func mayRedecide(g GrantRun) bool {
	return redecidable[g.Void] && !g.Replayed && !g.Raced && g.ReceiptID == "" && g.State == "" && g.Attempt == 0
}

// runDecided presents a step's grant and, after a void that a new decision can answer, asks Trust for the step again through the named activity and presents the new grant. Each void counts against
// the configured budget, as in the ordinary write: at MaxDispatchesPerKey grants the last void stands. Trust's refusal, an error and an answer that is no new grant leave the void standing too, and
// the case stops with the reason the void always had.
func runDecided(ctx workflow.Context, in EscalateInput, grantID, activity string, req RouteGrantRequest) (GrantRun, error) {
	run, err := runGrant(ctx, in, grantID)
	for voids := 1; err == nil && voids < in.MaxDispatchesPerKey && mayRedecide(run); voids++ {
		var next string
		if asked := workflow.ExecuteActivity(writeOptions(ctx, in.ActivityTimeout), activity, req).Get(ctx, &next); asked != nil || next == "" || next == grantID {
			return run, nil
		}
		grantID = next
		run, err = runGrant(ctx, in, grantID)
	}
	return run, err
}
