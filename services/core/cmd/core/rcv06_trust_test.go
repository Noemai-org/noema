package main

// The Trust side of the RCV-06 rig (rcv06_rig_test.go): the real intake, T1 to T15, decides every run, so what follows a verdict is Trust's own answer (REQ-RCV-001, REQ-RCV-003, PERD 30.2; INV-03).
// Real: the order of the steps, T11 with the composed governed gate, T12 with the Record's own dispatch count and postcondition flag, and the slot view the composition plugs. Doubles: the reads of
// T1 to T10 (a resolved intent of the principal, permitted, in scope and owned, whose original failed for certain), the policy's answer, one fixed plan step, no confirmation, and the Recorder, which
// issues a real signed grant as trust_rw would (rcvIssue). All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// rcvTrust answers the ports of the intake this rig does not exercise.
type rcvTrust struct{ r *rcvRig }

// intake is Trust's real service over the doubles, the composed gate and the real dispatch count.
func (r *rcvRig) intake() *intake.Service {
	d := rcvTrust{r}
	return &intake.Service{PackVersion: r.packVersion, Clock: r.clk, Runnable: d, Governed: r.gate, Ports: intake.Ports{Intents: d, Writes: d, Capabilities: d, Scope: d, Authority: d, Candidates: d,
		Ownership: d, Evidence: d, Reconciler: d, Policies: d, Clocks: d, Confirmations: d, Planner: d, Recorder: d, Dispatches: d}}
}

// Decide is the real Trust port's, over the real intake. Two switches play a defect of Trust on purpose, which the runner must refuse or a control needs: an ALLOW whatever Trust would say, and an ESCALATE
// without its governed flag.
func (r *rcvRig) Decide(ctx context.Context, s orchestrator.Session, intent string, e orchestrator.EvidenceRef) (orchestrator.Decision, error) {
	if r.forceAllow {
		g, dec, err := r.rcvIssue(ctx, 3*time.Second) // short, so that the test can wait the late grant's TTL out in real time
		if err != nil {
			return orchestrator.Decision{}, err
		}
		return r.decided(orchestrator.Decision{ID: dec, Outcome: contracts.EnumsV1DecisionOutcomeALLOW, GrantIDs: []string{g}, IntentRef: intent}), nil
	}
	d, err := trustport.Port{Evaluator: r.trust, Intents: rcvTrust{r}, Records: us18NoRecords{}, Stopped: func(outcome, at string, reasons []string, cause error) {
		r.t.Logf("Trust recorded no decision: %s at %s %v: %v", outcome, at, reasons, cause)
	}}.Decide(ctx, s, intent, e)
	if err != nil {
		return orchestrator.Decision{}, err
	}
	if r.forceUngoverned {
		d.Governed = false
	}
	if d.IntentRef == "" {
		d.IntentRef = intent
	}
	return r.decided(d), nil
}

func (r *rcvRig) decided(d orchestrator.Decision) orchestrator.Decision {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.decisions = append(r.decisions, d)
	return d
}

func (d rcvTrust) Get(_ context.Context, tenant, id string, version int) (intake.AdmittedIntent, error) {
	if tenant != rcvTenant || id+"@1" != rcvIntent || version != 1 {
		return intake.AdmittedIntent{}, intake.ErrNotFound
	}
	return intake.AdmittedIntent{TenantID: rcvTenant, IntentID: id, Version: 1, IntentNode: d.r.intentNode, IntentHash: rcvIntentHash, CorrelationID: rcvCorr, PrincipalID: rcvUser, TargetRef: d.r.subject,
		RequestedCapability: d.r.cap, LogicalResolutionEpoch: 1, View: decide.IntentView{Version: 1}}, nil
}
func (rcvTrust) LatestVersion(context.Context, string, string) (int, error)        { return 1, nil }
func (rcvTrust) Verify(context.Context, intake.AdmittedIntent) error               { return nil }
func (rcvTrust) NeedsWrite(context.Context, intake.AdmittedIntent) (bool, error)   { return true, nil }
func (rcvTrust) Enabled(context.Context, string) (bool, error)                     { return true, nil }
func (rcvTrust) InScope(context.Context, string, string) (bool, error)             { return true, nil }
func (rcvTrust) RoleAllowed(context.Context, string, string, string) (bool, error) { return true, nil }
func (d rcvTrust) Requested(context.Context, intake.AdmittedIntent) (intake.Capability, bool, error) {
	return intake.Capability{ID: d.r.cap, Registered: true}, true, nil
}
func (rcvTrust) Check(_ context.Context, _, id, _ string) (intake.Capability, error) {
	return intake.Capability{ID: id, Registered: true, RoleAllowed: true}, nil
}
func (d rcvTrust) Authorized(context.Context, intake.AdmittedIntent) ([]string, error) {
	return []string{d.r.cap}, nil
}
func (d rcvTrust) Runnable(context.Context, intake.RunnableQuery) ([]string, error) {
	return []string{d.r.cap}, nil
}
func (rcvTrust) ScopedCandidates(context.Context, string, string, intake.AdmittedIntent) (intake.TargetCandidates, error) {
	return intake.TargetCandidates{}, errors.New("the intent is resolved: no candidate read")
}
func (rcvTrust) OwnsTarget(context.Context, string, string, intake.AdmittedIntent) (bool, error) {
	return true, nil
}
func (rcvTrust) SnapshotFreshness(context.Context, string, string) (intake.SnapshotEvidence, error) {
	h := "sha256:" + strings.Repeat("2", 64)
	id, _, _ := strings.Cut(rcvIntent, "@")
	return intake.SnapshotEvidence{IntentID: id, IntentVersion: 1, Items: []intake.SourceItem{{Freshness: decide.Freshness{EvidenceID: "evi_rcvsix", EffectiveAt: memStart.Unix() - 7200, Source: "synthetic", AgeSeconds: 1, EffectiveLimitSeconds: 600, LimitSetBy: decide.LimitBySource}, Status: contracts.EnumsV1FactStatusKNOWN}},
		EvidenceSetHash: h, ConfirmationBindingEvidenceHash: h}, nil
}
func (d rcvTrust) magnitude() *intake.PlanMagnitude {
	if !d.r.remedy {
		return nil
	}
	return &intake.PlanMagnitude{Value: d.r.write.amount, Unit: d.r.gate.limits.Limits.Unit}
}
func (d rcvTrust) Reconcile(context.Context, string, string) (intake.Reconciliation, error) {
	out := intake.Reconciliation{Classification: reconcile.RejectedConfirmed, OriginalMagnitude: d.magnitude()}
	if out.OriginalMagnitude != nil {
		out.OriginalMagnitude.Ref = &intake.OriginalRef{Key: "idem_rcvorig", CorrelationID: "corr_rcvorig", Capability: d.r.cap, TargetRef: d.r.subject, Finality: "IRREVOCABLE"}
	}
	return out, nil
}
func (rcvTrust) Evaluate(context.Context, intake.PolicyQuery) (intake.PolicyEvaluation, error) {
	return intake.PolicyEvaluation{Effect: policy.Permit, PermitMatched: true, Rules: []decide.PolicyRuleVersion{{RuleID: rcvPolicy + ".synthetic_permit", PolicyID: rcvPolicy, Version: "1.0"}},
		Versions: []decide.PolicyVersionRef{{PolicyID: rcvPolicy, Version: "1.0"}}}, nil
}
func (rcvTrust) Applicable(context.Context, intake.ClockQuery) (intake.ClockSet, error) {
	return intake.ClockSet{}, nil
}
func (rcvTrust) Route(context.Context, intake.ClockQuery, []clocks.Status) (intake.ClockRouting, error) {
	return intake.ClockRouting{}, nil
}
func (rcvTrust) Status(context.Context, intake.AdmittedIntent, intake.FreshBinding) (intake.Confirmation, error) {
	return intake.Confirmation{Status: intake.ConfirmationNotRequired}, nil
}
func (d rcvTrust) Plan(context.Context, intake.PlanRequest) (intake.Plan, error) {
	return intake.Plan{Hash: "sha256:" + strings.Repeat("3", 64), Steps: []intake.PlanStep{{CapabilityID: d.r.cap, TargetRef: d.r.subject, ParamsHash: "sha256:" + strings.Repeat("5", 64), Magnitude: d.magnitude()}},
		Path: &intake.PlanPath{GraphVersion: "1.0.0", IntentNode: d.r.intentNode, Nodes: []string{"synthetic_write"}}}, nil
}

// Count is the Record's own count and postcondition flag (trustpg behind trustport.Dispatches), kept for the tests.
func (d rcvTrust) Count(ctx context.Context, k intake.DispatchKey) (intake.DispatchCount, error) {
	c, err := d.r.dispatches.Count(ctx, k)
	if err == nil {
		d.r.mu.Lock()
		d.r.counts, d.r.countKey = append(d.r.counts, c), k
		d.r.mu.Unlock()
	}
	return c, err
}

// Record stores an ALLOW with its real signed grant, and names any other decision.
func (d rcvTrust) Record(ctx context.Context, req intake.RecordRequest) (intake.RecordResult, error) {
	if req.Decision.Outcome() != decide.Allow {
		d.r.mu.Lock()
		defer d.r.mu.Unlock()
		return intake.RecordResult{DecisionID: fmt.Sprintf("dec_rcvesc%c", rune('a'+len(d.r.decisions)))}, nil
	}
	g, dec, err := d.r.rcvIssue(ctx, time.Hour)
	return intake.RecordResult{DecisionID: dec, GrantIDs: []string{g}}, err
}
