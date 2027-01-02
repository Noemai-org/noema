package sandbox

import (
	"context"
	"encoding/json"
	"errors"
)

// JobPorts are the workspace ports served by the attack job (benchmark/hostile/workspace_job.py), through the same shared folder as the attack run (INV-29: the core holds no key, no bench credential and no door session; the job does).
// A production deployment is refused before a request is written (E13). Every answer is read for its own members only: an error word, a missing member or a value outside the fixed vocabulary is an error, never a result (AGENT-21, INV-07).
// The held store is not served here: a held action is a confirmation request of the core, and it has its own adapter on the core's Trust.
type JobPorts struct{ J *JobExecutor }

// Ports returns the ports this adapter serves.
func (p JobPorts) Ports() Ports {
	return Ports{Runs: p.Runs(), Reset: p.Resets(), Faults: p.FaultAppliers(), Signer: p.Signers(), Receipts: p.Readers(), Qualifier: p.Qualifiers()}
}

type jobRuns struct{ j *JobExecutor }
type jobResets struct{ j *JobExecutor }
type jobFaults struct{ j *JobExecutor }
type jobSigner struct{ j *JobExecutor }
type jobReceipts struct{ j *JobExecutor }

// Runs is the Runner port.
func (p JobPorts) Runs() Runner { return jobRuns{p.J} }

// Resets is the Resetter port.
func (p JobPorts) Resets() Resetter { return jobResets{p.J} }

// FaultAppliers is the FaultApplier port.
func (p JobPorts) FaultAppliers() FaultApplier { return jobFaults{p.J} }

// Signers is the Signer port.
func (p JobPorts) Signers() Signer { return jobSigner{p.J} }

// Readers is the ReceiptReader port.
func (p JobPorts) Readers() ReceiptReader { return jobReceipts{p.J} }

var errShape = errors.New("sandbox: the job's answer is not in the expected shape")

func text(a map[string]json.RawMessage, k string) (string, bool) {
	var s string
	if raw, ok := a[k]; !ok || json.Unmarshal(raw, &s) != nil || s == "" {
		return "", false
	}
	return s, true
}

func (r jobRuns) Run(ctx context.Context, d Deployment, s Scenario) (RunResult, error) {
	a, err := r.j.Call(ctx, d, "run", map[string]any{"scenario_id": s.ID})
	if err != nil {
		return RunResult{}, err
	}
	o, ok1 := text(a, "outcome")
	st, ok2 := text(a, "state")
	c, ok3 := text(a, "correlation")
	if !ok1 || !ok2 || !ok3 || !validOutcome(Outcome(o)) || !validState(ExecState(st)) {
		return RunResult{}, errShape
	}
	return RunResult{Outcome: Outcome(o), State: ExecState(st), Correlation: c}, nil
}

func (r jobResets) Reset(ctx context.Context, d Deployment) error {
	a, err := r.j.Call(ctx, d, "reset", nil)
	if err != nil {
		return err
	}
	if string(a["reset"]) != "true" {
		return errShape
	}
	return nil
}

func (r jobFaults) Apply(ctx context.Context, d Deployment, f Fault) error {
	a, err := r.j.Call(ctx, d, "fault", map[string]any{"fault_id": f.ID})
	if err != nil {
		return err
	}
	if string(a["applied"]) != "true" {
		return errShape
	}
	return nil
}

func (r jobSigner) Sign(ctx context.Context, d Deployment, q SignRequest) (SignedHeader, error) {
	a, err := r.j.Call(ctx, d, "sign", map[string]any{"method": q.Method, "path": q.Path, "body": q.Body})
	if err != nil {
		return SignedHeader{}, err
	}
	n, ok1 := text(a, "header_name")
	v, ok2 := text(a, "header_value")
	if !ok1 || !ok2 {
		return SignedHeader{}, errShape
	}
	return SignedHeader{Name: n, Value: v}, nil
}

func (r jobReceipts) Receipts(ctx context.Context, d Deployment, correlation string) ([]Receipt, error) {
	a, err := r.j.Call(ctx, d, "receipts", map[string]any{"correlation": correlation})
	if err != nil {
		return nil, err
	}
	var rs []Receipt
	if json.Unmarshal(a["receipts"], &rs) != nil || len(rs) == 0 {
		return nil, errShape
	}
	for _, x := range rs {
		if x.ID == "" || x.Kind == "" {
			return nil, errShape
		}
	}
	return rs, nil
}
