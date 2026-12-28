package main

// The doubles of the US-18 rig (us18_rig_test.go, TRU-07): the ports its story does not exercise. All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// us18Terms asks the requester for one confirmation of a write that moves no money, with its packet: the database stores an ACCEPT only of a request that has one (migration 0071, A1597).
type us18Terms struct{}

func (us18Terms) Terms(context.Context, intake.AdmittedIntent) (trustport.ConfirmationTerms, error) {
	return trustport.ConfirmationTerms{Required: true, Requirement: "SELF", ExpiresIn: us18TTL, Packet: &intake.PacketTerms{Summary: "Record the complaint", ReasonCode: "zz.reason.permitted",
		SlotStatus: "RESERVED", ConnectorTier: "A", OnApprove: "It is recorded", OnDecline: "Nothing is recorded", DerivationLabel: "Checked by rule", NonMonetary: true}}, nil
}

type us18Begin struct{ pool *pgxpool.Pool }

func (b us18Begin) Begin(ctx context.Context, tenant string) (pgx.Tx, error) {
	if tenant != confTenant {
		return nil, errors.New("no login for this tenant")
	}
	return b.pool.Begin(ctx)
}

type us18Inputs struct{}

func (us18Inputs) Confirm(context.Context, orchestrator.Session, string, string) error { return nil }

type us18Admissions struct{}

func (us18Admissions) Lookup(_ context.Context, s orchestrator.Session, _ string) (orchestrator.Admission, error) {
	return orchestrator.Admission{EventType: "INPUT_RECEIVED", TenantID: s.TenantID, PrincipalID: s.PrincipalID, CorrelationID: us18Corr, RequestID: us18Turn.RequestID}, nil
}

type us18Journal struct{}

func (us18Journal) Progress(context.Context, orchestrator.Session, string, string) (orchestrator.Progress, error) {
	return orchestrator.Progress{}, nil
}

type us18NoBindings struct{}

func (us18NoBindings) Bound(context.Context, orchestrator.Session, orchestrator.Binding) error {
	return orchestrator.ErrNotBound
}

type us18NoRecords struct{}

func (us18NoRecords) Decision(context.Context, string, string) (trustport.DecisionRecord, error) {
	return trustport.DecisionRecord{}, trustport.ErrNoRecord
}
func (us18NoRecords) Grant(context.Context, string, string) (trustport.GrantRecord, error) {
	return trustport.GrantRecord{}, trustport.ErrNoRecord
}

type us18Steps struct{}

func (us18Steps) StepFacts(_ context.Context, _ trustport.SealedSnapshot, s intake.RecordStep) (trustport.RecordStepFacts, error) {
	p, err := reconcile.NewFreezeGate(nil).PermitTarget(false, s.CapabilityID, s.TargetRef)
	return trustport.RecordStepFacts{Permission: p, TargetVersions: []contracts.DecisionGrantV1TargetVersionsItem{{ResourceRef: contracts.CommonV1ResourceRef(s.TargetRef), Source: contracts.CommonV1PackId(us18Pack.VersionSource), VersionToken: "v1"}}}, err
}

// us18Trust answers the intake's ports that this story does not exercise: a resolved intent of the principal that asks for one confirmable write, permitted and in scope.
// With a remedy the policy permits the write and asks for nobody, the original failed for certain and the plan moves the remedy's amount: only the governed gate can ask for a person.
type us18Trust struct {
	intent   intake.AdmittedIntent
	remedy   *intake.PlanMagnitude
	reversed func() bool
}

// write is the write the intent asks for: the story's own unless the intent names another.
func (d *us18Trust) write() string {
	if d.intent.RequestedCapability != "" {
		return d.intent.RequestedCapability
	}
	return us18Pack.Capability
}

func (d *us18Trust) Get(_ context.Context, tenant, id string, version int) (intake.AdmittedIntent, error) {
	if tenant != d.intent.TenantID || id != d.intent.IntentID || version != d.intent.Version {
		return intake.AdmittedIntent{}, intake.ErrNotFound
	}
	return d.intent, nil
}
func (d *us18Trust) LatestVersion(context.Context, string, string) (int, error) { return 1, nil }
func (d *us18Trust) Verify(context.Context, intake.AdmittedIntent) error        { return nil }
func (d *us18Trust) NeedsWrite(context.Context, intake.AdmittedIntent) (bool, error) {
	return true, nil
}
func (d *us18Trust) Enabled(context.Context, string) (bool, error) { return true, nil }
func (d *us18Trust) Requested(context.Context, intake.AdmittedIntent) (intake.Capability, bool, error) {
	return intake.Capability{ID: d.write(), Registered: true}, true, nil
}
func (d *us18Trust) Check(_ context.Context, _, id, _ string) (intake.Capability, error) {
	return intake.Capability{ID: id, Registered: true, RoleAllowed: true}, nil
}
func (d *us18Trust) Authorized(context.Context, intake.AdmittedIntent) ([]string, error) {
	return []string{d.write()}, nil
}
func (d *us18Trust) InScope(context.Context, string, string) (bool, error) { return true, nil }
func (d *us18Trust) RoleAllowed(context.Context, string, string, string) (bool, error) {
	return true, nil
}
func (d *us18Trust) ScopedCandidates(context.Context, string, string, intake.AdmittedIntent) (intake.TargetCandidates, error) {
	return intake.TargetCandidates{}, errors.New("the intent is resolved: no candidate read")
}
func (d *us18Trust) OwnsTarget(context.Context, string, string, intake.AdmittedIntent) (bool, error) {
	return true, nil
}
func (d *us18Trust) Reconcile(context.Context, string, string) (intake.Reconciliation, error) {
	if d.reversed() { // the sealed state says the original was undone: T10 freezes the target for every write (A789, A1965)
		return intake.Reconciliation{Classification: reconcile.CompensationConfirmed, FactStatus: "KNOWN", FreezeBasis: reconcile.NewFreezeBasis("syn.recon.rules@1",
			reconcile.Result{Classification: reconcile.CompensationConfirmed, RuleID: "R1@1", Contributing: []string{"evr_BB2a"}})}, nil
	}
	if d.remedy != nil {
		return intake.Reconciliation{Classification: reconcile.RejectedConfirmed, OriginalMagnitude: d.remedy}, nil
	}
	return intake.Reconciliation{Classification: reconcile.SuccessConfirmed}, nil
}
func (d *us18Trust) Evaluate(context.Context, intake.PolicyQuery) (intake.PolicyEvaluation, error) {
	effect, reason := policy.Confirm, ""
	if d.remedy != nil {
		effect = policy.Permit
		if d.reversed() { // the pack rejects a correction of what is already corrected
			effect, reason = policy.Reject, "zz.reason.already_corrected"
		}
	}
	return intake.PolicyEvaluation{Effect: effect, ReasonCode: reason, PermitMatched: true, Rules: []decide.PolicyRuleVersion{{RuleID: us18Pack.Policy + ".synthetic_confirm", PolicyID: us18Pack.Policy, Version: "3.1"}},
		Versions: []decide.PolicyVersionRef{{PolicyID: us18Pack.Policy, Version: "3.1"}}}, nil
}
func (d *us18Trust) Applicable(context.Context, intake.ClockQuery) (intake.ClockSet, error) {
	return intake.ClockSet{}, nil
}
func (d *us18Trust) Route(context.Context, intake.ClockQuery, []clocks.Status) (intake.ClockRouting, error) {
	return intake.ClockRouting{}, nil
}
func (d *us18Trust) Count(context.Context, intake.DispatchKey) (intake.DispatchCount, error) {
	return intake.DispatchCount{Limit: orchestrator.PERDMaxDispatchesPerKey}, nil
}
func (d *us18Trust) Runnable(context.Context, intake.RunnableQuery) ([]string, error) {
	return []string{d.write()}, nil
}
func (d *us18Trust) Plan(context.Context, intake.PlanRequest) (intake.Plan, error) {
	return intake.Plan{Hash: us18Hash("plan"), Steps: []intake.PlanStep{{CapabilityID: d.write(), TargetRef: us18Pack.Target, ParamsHash: us18Hash("params"), Magnitude: d.remedy}},
		Path: &intake.PlanPath{GraphVersion: "1.0.0", IntentNode: us18Pack.IntentNode, Nodes: []string{"synthetic_write"}}}, nil
}
