package main

// BEN-39 P6b (REQ-API-001, REQ-INP-002, REQ-AUD-003; INV-12, INV-30, AGENT-10; A161 for Mode 2; SYNTHETIC): an admitted proposal's run is started like a Mode 1
// turn's, on the same one bounded pool: the investigation is made (or found) for the Record's PROPOSAL_RECEIVED through the tenant's proposal store, as the
// verified agent session's principal with the end-user role, and RunProposal is run once; the reply is RECEIVED at once and the agent reads the rest by
// status. The state is read from the verified Record of the proposal's own correlation. No time.Now: the only waiting is on channels.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/proposalgateway"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
)

type fakeProposalRunner struct {
	mu      sync.Mutex
	turns   []orchestrator.ProposalTurn
	sess    []orchestrator.Session
	hadDL   bool
	started chan struct{}
	block   chan struct{}
	err     error
}

func (r *fakeProposalRunner) RunProposal(ctx context.Context, s orchestrator.Session, t orchestrator.ProposalTurn) (orchestrator.Result, error) {
	r.mu.Lock()
	r.turns, r.sess = append(r.turns, t), append(r.sess, s)
	_, r.hadDL = ctx.Deadline()
	r.mu.Unlock()
	if r.started != nil {
		r.started <- struct{}{}
	}
	if r.block != nil {
		<-r.block
	}
	return orchestrator.Result{}, r.err
}

type fakeRows struct {
	rows        []chain.Row
	err         error
	tenant, cor string
	hadDL       bool
}

func (f *fakeRows) Rows(ctx context.Context, tenantID, correlationID string) ([]chain.Row, error) {
	f.tenant, f.cor = tenantID, correlationID
	_, f.hadDL = ctx.Deadline()
	return f.rows, f.err
}

func agentOf(tenant string) understanding.AgentSession {
	return understanding.AgentSession{Session: understanding.Session{TenantID: tenant, PrincipalID: "usr_synth1", AuthnRef: "ses_" + strings.Repeat("b", 32),
		PrincipalType: "end_user", AssertedBy: "noema-poc-idp"}, AgentID: "agt_SYNTH01", DelegationRef: "dlg_SYNTH01", Facts: understanding.AllAgentFacts()}
}

func runOf(corr string) proposalgateway.RunRequest {
	return proposalgateway.RunRequest{CorrelationID: corr, ProposalID: "prp_SYNTH01", ProposalReceivedRef: "recev_01ARZ3NDEKTSV4RRFFQ69G5FAV", RequestID: reqUID, IntentRef: "int_SYNTH01@1"}
}

type proposalWorld struct {
	st   *fakeStarter
	pr   *fakeProposalRunner
	rows *fakeRows
	f    *failures
	s    *turnStarter
	runs *proposalRuns
}

func newProposalWorld(t *testing.T, c startConfig) *proposalWorld {
	t.Helper()
	w := &proposalWorld{st: &fakeStarter{created: true}, pr: &fakeProposalRunner{}, rows: &fakeRows{}, f: &failures{}}
	w.s = newStarter(t, c, &fakeStarter{}, &fakeRunner{}, w.f) // the Mode 1 store is never asked for a proposal
	runs, err := newProposalRuns(w.s, fakeStores{by: map[string]*fakeStarter{tenA: w.st}}, w.pr, w.rows, c.Start)
	if err != nil {
		t.Fatal(err)
	}
	w.runs = runs
	return w
}

func TestAProposalRunsOnceAsTheAgentSessionsPrincipal(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.pr.started = make(chan struct{}, 1)
	v, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA))
	if err != nil || v.Progress != contracts.ProposalReplyV1ProposalProgressRECEIVED || v.DecisionID != "" {
		t.Fatalf("%+v %v", v, err)
	}
	<-w.pr.started
	if w.st.calls != 1 || !w.st.hadDL || w.st.req.InvestigationID != invA || w.st.req.CorrelationID != corrA || w.st.req.InputReceivedRef != "recev_01ARZ3NDEKTSV4RRFFQ69G5FAV" {
		t.Fatalf("started %+v (calls %d, deadline %v)", w.st.req, w.st.calls, w.st.hadDL)
	}
	want := orchestrator.Session{TenantID: tenA, PrincipalID: "usr_synth1", Role: string(session.RoleEndUser), AuthnRef: "ses_" + strings.Repeat("b", 32), PrincipalType: "end_user", AssertedBy: "noema-poc-idp"}
	if w.st.sess != want {
		t.Fatalf("the store's session %+v; want %+v", w.st.sess, want)
	}
	w.s.Shutdown()
	if len(w.pr.turns) != 1 || w.pr.sess[0] != want || !w.pr.hadDL {
		t.Fatalf("runs %+v %+v", w.pr.turns, w.pr.sess)
	}
	if got := w.pr.turns[0]; got != (orchestrator.ProposalTurn{InvestigationID: invA, CorrelationID: corrA, ProposalReceivedRef: "recev_01ARZ3NDEKTSV4RRFFQ69G5FAV", RequestID: reqUID, IntentRef: "int_SYNTH01@1"}) {
		t.Fatalf("turn %+v", got)
	}
}

func TestAProposalWhoseInvestigationMovedIsNotRunAgain(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.st.version = 3
	w.rows.rows = []chain.Row{decided("REJECT")}
	v, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA))
	w.s.Shutdown()
	if err != nil || v.Progress != contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION || len(w.pr.turns) != 0 || w.rows.cor != corrA || w.rows.tenant != tenA {
		t.Fatalf("%+v %v; runs %d", v, err, len(w.pr.turns))
	}
}

func TestAProposalInFlightIsNotQueuedTwice(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 2))
	w.pr.started, w.pr.block = make(chan struct{}, 2), make(chan struct{})
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err != nil {
		t.Fatal(err)
	}
	<-w.pr.started
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err != nil {
		t.Fatal(err)
	}
	close(w.pr.block)
	w.s.Shutdown()
	if len(w.pr.turns) != 1 {
		t.Fatalf("%d runs; want 1", len(w.pr.turns))
	}
}

func TestAProposalIsRefusedBeforeTheStoreUnlessItsSessionIsAnEndUsers(t *testing.T) {
	for name, c := range map[string]struct {
		mutate func(*understanding.AgentSession, *proposalgateway.RunRequest)
	}{
		"an operator":              {func(a *understanding.AgentSession, _ *proposalgateway.RunRequest) { a.PrincipalType = "operator" }},
		"no principal type":        {func(a *understanding.AgentSession, _ *proposalgateway.RunRequest) { a.PrincipalType = "" }},
		"no issuer":                {func(a *understanding.AgentSession, _ *proposalgateway.RunRequest) { a.AssertedBy = "" }},
		"an issuer off pattern":    {func(a *understanding.AgentSession, _ *proposalgateway.RunRequest) { a.AssertedBy = "Noema IdP" }},
		"no principal":             {func(a *understanding.AgentSession, _ *proposalgateway.RunRequest) { a.PrincipalID = "" }},
		"facts missing":            {func(a *understanding.AgentSession, _ *proposalgateway.RunRequest) { a.Facts = a.Facts[1:] }},
		"a correlation not minted": {func(_ *understanding.AgentSession, q *proposalgateway.RunRequest) { q.CorrelationID = "corr_SYNTH01" }},
		"no received event":        {func(_ *understanding.AgentSession, q *proposalgateway.RunRequest) { q.ProposalReceivedRef = "" }},
		"no request id":            {func(_ *understanding.AgentSession, q *proposalgateway.RunRequest) { q.RequestID = "" }},
		"no intent":                {func(_ *understanding.AgentSession, q *proposalgateway.RunRequest) { q.IntentRef = "" }},
		"a later intent version":   {func(_ *understanding.AgentSession, q *proposalgateway.RunRequest) { q.IntentRef = "int_SYNTH01@2" }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newProposalWorld(t, cfg(1, 1))
			a, q := agentOf(tenA), runOf(corrA)
			c.mutate(&a, &q)
			if _, err := w.runs.Run(t.Context(), a, q); !errors.Is(err, ErrStartTurn) {
				t.Fatalf("%v; want ErrStartTurn", err)
			}
			w.s.Shutdown()
			if w.st.calls != 0 || len(w.pr.turns) != 0 {
				t.Fatalf("store %d runs %d", w.st.calls, len(w.pr.turns))
			}
		})
	}
}

func TestAProposalOfATenantWithNoStoreOrAStoreErrorRunsNothing(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	if _, err := w.runs.Run(t.Context(), agentOf(tenB), runOf(corrA)); !errors.Is(err, ErrNoStoreForTenant) {
		t.Fatalf("another tenant: %v", err)
	}
	w.st.err = errors.New("SYNTHETIC: the store is down")
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err == nil {
		t.Fatal("a store error was accepted")
	}
	w.s.Shutdown()
	if len(w.pr.turns) != 0 {
		t.Fatalf("%d runs", len(w.pr.turns))
	}
}

func TestAProposalOnAFullOrClosedPoolIsRefused(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.pr.started, w.pr.block = make(chan struct{}, 3), make(chan struct{})
	release := sync.OnceFunc(func() { close(w.pr.block) })
	t.Cleanup(release) // registered after the pool's Shutdown, so it runs first: a failing assertion never leaves the worker blocked
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err != nil {
		t.Fatal(err)
	}
	<-w.pr.started // the worker holds the first
	second := runOf(corrB)
	second.ProposalReceivedRef = "recev_01ARZ3NDEKTSV4RRFFQ69G5FAW"
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), second); err != nil {
		t.Fatal(err) // the queue holds the second
	}
	q := runOf("corr_01ARZ3NDEKTSV4RRFFQ69G5FAX")
	q.ProposalReceivedRef = "recev_01ARZ3NDEKTSV4RRFFQ69G5FAX"
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), q); !errors.Is(err, ErrStartBusy) {
		t.Fatalf("a full queue: %v", err)
	}
	release()
	w.s.Shutdown()
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), q); !errors.Is(err, ErrStartClosed) {
		t.Fatalf("after the shutdown: %v", err)
	}
}

func TestAFailedProposalRunIsReported(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.pr.err = errors.New("SYNTHETIC: refused")
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err != nil {
		t.Fatal(err)
	}
	w.s.Shutdown()
	if len(w.f.invs) != 1 || w.f.invs[0] != invA {
		t.Fatalf("failures %v", w.f.invs)
	}
}

func TestAProposalsStateIsReadFromItsOwnCorrelation(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.rows.rows = []chain.Row{decided("ALLOW"), viewRow("GRANT_SPENT", ""), verdict("ACHIEVED")}
	v, err := w.runs.State(t.Context(), agentOf(tenA), corrB, "prp_SYNTH01")
	if err != nil || v.Progress != contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED || w.rows.tenant != tenA || w.rows.cor != corrB || !w.rows.hadDL {
		t.Fatalf("%+v %v (%s %s)", v, err, w.rows.tenant, w.rows.cor)
	}
	w.rows.err = errors.New("SYNTHETIC: the Record cannot be read")
	if _, err := w.runs.State(t.Context(), agentOf(tenA), corrB, "prp_SYNTH01"); err == nil {
		t.Fatal("an unreadable Record was read as progress")
	}
	w.rows.err, w.rows.rows = nil, []chain.Row{viewRow("DECISION_MADE", "{")}
	if _, err := w.runs.State(t.Context(), agentOf(tenA), corrB, "prp_SYNTH01"); err == nil {
		t.Fatal("a decision outside the contract was read as progress")
	}
	w.rows.rows = nil
	if _, err := w.runs.State(t.Context(), agentOf(tenB), corrA, "prp_SYNTH01"); err != nil || w.rows.tenant != tenB || w.rows.cor != corrA {
		t.Fatalf("another tenant's read: %v (%s %s)", err, w.rows.tenant, w.rows.cor)
	}
	if _, err := w.runs.State(t.Context(), agentOf(tenA), "corr_SYNTH01", "prp_SYNTH01"); !errors.Is(err, ErrStartTurn) {
		t.Fatalf("a correlation not minted: %v", err)
	}
}

func TestNewProposalRunsRefusesAnIncompleteComposition(t *testing.T) {
	s := newStarter(t, cfg(1, 1), &fakeStarter{}, &fakeRunner{}, &failures{})
	stores := fakeStores{by: map[string]*fakeStarter{}}
	for name, build := range map[string]func() (*proposalRuns, error){
		"no starter": func() (*proposalRuns, error) {
			return newProposalRuns(nil, stores, &fakeProposalRunner{}, &fakeRows{}, 1)
		},
		"no stores": func() (*proposalRuns, error) { return newProposalRuns(s, nil, &fakeProposalRunner{}, &fakeRows{}, 1) },
		"no runner": func() (*proposalRuns, error) { return newProposalRuns(s, stores, nil, &fakeRows{}, 1) },
		"no rows":   func() (*proposalRuns, error) { return newProposalRuns(s, stores, &fakeProposalRunner{}, nil, 1) },
		"no deadline": func() (*proposalRuns, error) {
			return newProposalRuns(s, stores, &fakeProposalRunner{}, &fakeRows{}, 0)
		},
	} {
		if r, err := build(); err == nil || r != nil {
			t.Errorf("%s: built", name)
		}
	}
}
