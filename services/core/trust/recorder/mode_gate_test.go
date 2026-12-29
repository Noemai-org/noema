package recorder_test

// TRU-21 (REQ-TRU-017, REQ-EXE-008; INV-03, INV-17; SoT v1.18 §39 "Mode config is versioned data"): grant issuance asks the mode gate for every write step before the first statement that writes, and binds each issued
// grant to the setting it was issued under in the same transaction. A refusal leaves nothing behind, as the kill switch does. Real PostgreSQL and the real hash chain. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// fakeModes is a ModeGate whose answers the test sets. It records what it was asked and what it was told to bind.
type fakeModes struct {
	mu       sync.Mutex
	refuse   map[int]error // by the order of the Authorize call (0 is the first step)
	bindErr  error
	authed   []recorder.ModeStep
	bound    []string // grant IDs
	bindings []modes.Binding
}

func (f *fakeModes) Authorize(_ context.Context, _ pgx.Tx, s recorder.ModeStep) (modes.Binding, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := len(f.authed)
	f.authed = append(f.authed, s)
	if err := f.refuse[i]; err != nil {
		return modes.Binding{}, err
	}
	return modes.Binding{TenantID: s.TenantID, CapabilityID: s.CapabilityID, ConfigVersion: int64(7 + i), Effective: modes.Governed}, nil
}

func (f *fakeModes) Bind(_ context.Context, _ pgx.Tx, tenantID, grantID string, b modes.Binding) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.bindErr != nil {
		return f.bindErr
	}
	f.bound, f.bindings = append(f.bound, grantID), append(f.bindings, b)
	return nil
}

func (f *fakeModes) calls() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.authed), len(f.bound)
}

func refusal(c modes.Code) error { return &modes.Refusal{Code: c, Reason: "synthetic"} }

// commitAlways writes through the Writer and commits whatever it returned: a careless caller must not be able to persist a refused decision.
func (w *world) commitAlways(t *testing.T, r recorder.Request) (recorder.Result, error) {
	t.Helper()
	tx, err := w.trust.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	res, werr := w.w.Write(ctx(t), tx, r)
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return res, werr
}

func modeSteps(t *testing.T) []grants.Step {
	t.Helper()
	a, b := twoSteps(t)
	return []grants.Step{a, b}
}

// An ALLOW with steps asks the gate once for each step, in order, with the tenant, the capability and the confirmation the request carries, and binds each grant it issues to what the gate answered.
func TestEachIssuedGrantIsBoundToTheSettingTheGateAnswered(t *testing.T) {
	w := newWorld(t)
	f := &fakeModes{}
	w.w.Modes = f
	b := evaluated(t)
	res, err := w.write(t, request(t, decision(t, decide.Allow, b), b, modeSteps(t)...), true)
	if err != nil || len(res.Grants) != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	if len(f.authed) != 2 || f.authed[0].TenantID != tenant || f.authed[0].CapabilityID != capability {
		t.Fatalf("asked %+v", f.authed)
	}
	for i, g := range res.Grants {
		if f.bound[i] != string(g.GrantId) || f.bindings[i].ConfigVersion != int64(7+i) {
			t.Errorf("grant %d: bound %q to %+v", i, f.bound[i], f.bindings[i])
		}
	}
}

// The gate is asked before the first statement that writes: a refusal of the second step leaves nothing, even for a caller that commits what the Writer returned.
func TestARefusedStepLeavesNothingBehind(t *testing.T) {
	for name, refuseAt := range map[string]int{"the first step": 0, "the second step": 1} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			f := &fakeModes{refuse: map[int]error{refuseAt: refusal(modes.CodeModeInsufficient)}}
			w.w.Modes = f
			b := evaluated(t)
			res, err := w.commitAlways(t, request(t, decision(t, decide.Allow, b), b, modeSteps(t)...))
			if !errors.Is(err, recorder.ErrModeRefused) || modes.CodeOf(err) != modes.CodeModeInsufficient {
				t.Fatalf("err %v (code %q)", err, modes.CodeOf(err))
			}
			if len(res.Grants) != 0 {
				t.Errorf("%d grants returned", len(res.Grants))
			}
			if _, bound := f.calls(); bound != 0 {
				t.Errorf("%d grants bound", bound)
			}
			for q, name := range map[string]string{`SELECT count(*) FROM decision_grant`: "grants", `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_ISSUED'`: "GRANT_ISSUED events", recordsQ: "decisions"} {
				if n := w.count(t, q); n != 0 {
					t.Errorf("%d %s after a refused step", n, name)
				}
			}
		})
	}
}

// A refusal of every code of the gate is a refusal of the write, and an error the gate returns that is not a refusal (the setting cannot be read) is a fault of the write, never an issue.
func TestAGateFaultIsNeverAnIssue(t *testing.T) {
	for _, e := range []error{refusal(modes.CodeNoConfig), refusal(modes.CodeApprovalRequired), refusal(modes.CodeModeInsufficient), errors.New("synthetic: the setting cannot be read")} {
		w := newWorld(t)
		w.w.Modes = &fakeModes{refuse: map[int]error{0: e}}
		b := evaluated(t)
		res, err := w.commitAlways(t, request(t, decision(t, decide.Allow, b), b, step(t)))
		if err == nil || len(res.Grants) != 0 || w.count(t, `SELECT count(*) FROM decision_grant`) != 0 {
			t.Errorf("%v: err %v grants %d", e, err, len(res.Grants))
		}
	}
}

// PERD 32.4: a binding that cannot be written fails the whole write: no grant stands without its binding. The Writer never commits or rolls back, so this is the contract with its caller (RecorderAdapter rolls
// back on any error): the write returns the error, and the caller's rollback leaves no grant.
func TestAGrantWithNoBindingDoesNotStand(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = &fakeModes{bindErr: errors.New("synthetic: the binding could not be stored")}
	b := evaluated(t)
	res, err := w.write(t, request(t, decision(t, decide.Allow, b), b, step(t)), true)
	if err == nil || len(res.Grants) != 0 {
		t.Fatalf("%v %d", err, len(res.Grants))
	}
	if n := w.count(t, `SELECT count(*) FROM decision_grant`); n != 0 {
		t.Errorf("%d grants stand without a binding", n)
	}
}

// Only a decision with steps asks the gate: a refusal, a clarification or a read issues no grant and records as before.
func TestADecisionWithNoStepDoesNotAskTheGate(t *testing.T) {
	w := newWorld(t)
	f := &fakeModes{refuse: map[int]error{0: refusal(modes.CodeNoConfig)}}
	w.w.Modes = f
	b := evaluated(t)
	if _, err := w.write(t, request(t, decision(t, decide.Reject, b), b), true); err != nil {
		t.Fatalf("%v", err)
	}
	if a, _ := f.calls(); a != 0 {
		t.Errorf("the gate was asked %d times", a)
	}
}

// With no gate the Writer behaves as before (the gate is the composition's; a test of another rule needs none).
func TestWithNoGateTheWriterIsAsBefore(t *testing.T) {
	w := newWorld(t)
	b := evaluated(t)
	res, err := w.write(t, request(t, decision(t, decide.Allow, b), b, step(t)), true)
	if err != nil || len(res.Grants) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}
