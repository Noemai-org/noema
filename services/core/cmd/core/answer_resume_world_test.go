package main

// The world of answer_resume_test.go: an investigation that asked its first question, behind the composed route, with real evidence rows and the timer in the Temporal test environment. All data is
// SYNTHETIC.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/log"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const (
	resInv     = "inv_01ARZ3NDEKTSV4RRFFQ69G5FAV"
	resInput   = "recev_synth01"
	resRequest = "0b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b00"
)

// resEvidence stores one real evidence item for each read, a second after the read was asked for.
type resEvidence struct {
	w     *resWorld
	build *layer.Builder
	mu    sync.Mutex
	reads []string // the evidence id of each read
	err   error
}

func (e *resEvidence) Read(ctx context.Context, s orchestrator.Session, _ string) (orchestrator.EvidenceRef, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.err != nil {
		return orchestrator.EvidenceRef{}, e.err
	}
	e.w.clk.Advance(time.Second)
	now := e.w.clk.Now()
	it, err := e.build.Record(ctx, layer.Observation{TenantID: s.TenantID, CorrelationID: ansCorr, Source: "synthetic.source", SourceRecordID: "rec-1", ReadBy: "TRUST", EffectiveAt: now, AuthorityClass: "AUTHORITATIVE_FOR:synthetic_fact",
		ResourceScope: "res_synthetic", PrincipalScope: "prn_synthetic", Sensitivity: "S2_operational", Read: layer.Read{Class: layer.ReadOK, Determinate: true, ReadAt: now},
		Src: layer.Source{Authority: layer.AuthAuthoritative, SourceLimit: time.Minute}, Payload: map[string]any{"synthetic": true}, RawHash: "sha256:" + strings.Repeat("ab", 32)})
	if err != nil {
		e.w.t.Errorf("synthetic evidence: %v", err)
		return orchestrator.EvidenceRef{}, err
	}
	e.reads = append(e.reads, it.EvidenceID)
	return orchestrator.EvidenceRef{SnapshotID: "evs_synth01"}, nil
}

// resNever is every port an answer must not reach: the first interpretation, the explanation and the write path.
type resNever struct{ t *testing.T }

func (n resNever) fail() error {
	n.t.Error("a port that an answer must not reach was called")
	return errors.New("synthetic")
}
func (n resNever) Interpret(context.Context, orchestrator.Session, orchestrator.Turn) (orchestrator.Interpretation, error) {
	return orchestrator.Interpretation{}, n.fail()
}
func (n resNever) Compile(context.Context, understanding.CompileRequest) (understanding.Compiled, error) {
	return understanding.Compiled{}, n.fail()
}
func (n resNever) Explain(context.Context, orchestrator.Session, string) (orchestrator.Explanation, error) {
	return orchestrator.Explanation{}, n.fail()
}
func (n resNever) Execute(context.Context, orchestrator.Session, string) (orchestrator.Receipt, error) {
	return orchestrator.Receipt{}, n.fail()
}
func (n resNever) Verify(context.Context, orchestrator.Session, string, string) (contracts.EnumsV1Verdict, error) {
	return "", n.fail()
}
func (n resNever) Progress(context.Context, orchestrator.Session, string, string) (orchestrator.Progress, error) {
	return orchestrator.Progress{}, n.fail()
}
func (n resNever) Bound(context.Context, orchestrator.Session, orchestrator.Binding) error {
	return n.fail()
}

// Lookup is the Record's answer about the first input.
func (n resNever) Lookup(_ context.Context, s orchestrator.Session, ref string) (orchestrator.Admission, error) {
	if s.TenantID != clzTenant || ref != resInput {
		return orchestrator.Admission{}, errors.New("synthetic: no such input")
	}
	return orchestrator.Admission{EventType: "INPUT_RECEIVED", TenantID: clzTenant, PrincipalID: clzUser, CorrelationID: ansCorr, RequestID: resRequest}, nil
}

type resWorld struct {
	*ansWorld
	ev     *resEvidence
	runner *orchestrator.WriteRunner
	lapses *clarificationLapses
	warned *bytes.Buffer
}

// newResWorld is an investigation that asked its first question a moment ago, behind the composed route.
func newResWorld(t *testing.T, edits ...func(pack string) string) *resWorld {
	t.Helper()
	w := &resWorld{ansWorld: newAnsWorld(t, edits...), warned: &bytes.Buffer{}}
	gen := ids.New(w.clk, nil)
	w.ev = &resEvidence{w: w, build: &layer.Builder{Pool: testpg.TenantLogin(t, w.admin, w.dsn, "evidence_rw", clzTenant), Clock: w.clk, IDs: gen, RollbackTimeout: 5 * time.Second,
		Rec: &chain.Appender{Clock: w.clk, IDs: gen, Signers: recordsig.For(t, w.admin, "amb05", nil, "core-evidence")}}}
	never := resNever{t}
	for _, st := range w.in.rec.stores {
		st.Inputs = clzInputs{}
	}
	w.c.Records = w.records
	w.c.Understanding.compile = never
	w.c.Ports.Interpreter, w.c.Ports.Explainer, w.c.Ports.Admissions, w.c.Ports.Recorder, w.c.Ports.Evidence = never, never, never, w.in.rec, w.ev
	w.in.clar.Logger = slog.New(slog.NewTextHandler(w.warned, nil))
	var err error
	if w.c.Messages, err = buildMessagesRoute(w.in.env, w.clk, w.in.clar, w.in.parts, w.in.rec, w.c); err != nil {
		t.Fatal(err)
	}
	if w.runner, err = buildSurfaceRunner(w.c, orchestrator.WritePorts{Executor: never, Verifier: never, Journal: never, Bindings: never}); err != nil || w.runner == nil {
		t.Fatalf("runner %v, %v", w.runner, err)
	}
	c, gaps, err := buildAnswerContinuation(w.c, w.in.rec, w.runner)
	if err != nil || len(gaps) != 0 {
		t.Fatalf("gaps %v, %v", gaps, err)
	}
	w.c, w.route, w.lapses = c, c.Messages, c.Messages.lapses
	w.mount()

	if _, err := w.admin.Exec(clzCtx(t), `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref, asserted_by)
		VALUES ($1, $2, $3, $4, 'RECEIVED', 0, $5, $6, $7, 'synthetic_idp')`, clzTenant, resInv, resInput, ansCorr, clzUser, string(session.RoleEndUser), resSession(t, clzUser, apiEpoch.Unix())); err != nil {
		t.Fatal(err)
	}
	w.append("INPUT_RECEIVED", "obj_input", nil)
	return w
}

// resSession is the reference of a session as the edge makes it (session.authnRef): of the key, the person and the time of the token.
func resSession(t *testing.T, user string, issued int64) string {
	t.Helper()
	raw, err := json.Marshal([]any{apiKid, user, issued})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return "ses_" + hex.EncodeToString(sum[:])[:32]
}

type clzInputs struct{}

func (clzInputs) Confirm(context.Context, orchestrator.Session, string, string) error { return nil }

// ask is the first run up to its question: the investigation then waits.
func (w *resWorld) ask() contracts.ClarificationV1 {
	w.t.Helper()
	w.move("RECEIVED", "INTERPRETING", 0)
	w.move("INTERPRETING", "EVALUATING", 1)
	q := w.question(1)
	w.move("EVALUATING", "AWAITING_CLARIFICATION", 2)
	return q
}

func (w *resWorld) move(from, to orchestrator.State, version int64) {
	w.t.Helper()
	if err := w.in.rec.AppendChange(clzCtx(w.t), orchestrator.Session{TenantID: clzTenant, PrincipalID: clzUser}, orchestrator.Change{ID: resInv, From: from, To: to, FromVersion: version, ToVersion: version + 1}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *resWorld) append(typ, object string, payload map[string]any) {
	w.t.Helper()
	st := w.in.rec.stores[clzTenant]
	tx, err := st.Pool.BeginTx(clzCtx(w.t), pgx.TxOptions{})
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(clzCtx(w.t)) }()
	if _, err := st.Appender.Append(clzCtx(w.t), tx, chain.Event{TenantID: clzTenant, CorrelationID: ansCorr, WrittenBy: "core-workflows", Actor: "core-workflows", EventType: typ, ObjectRef: object, Payload: payload}); err != nil {
		w.t.Fatal(err)
	}
	if err := tx.Commit(clzCtx(w.t)); err != nil {
		w.t.Fatal(err)
	}
}

func (w *resWorld) state() string {
	w.t.Helper()
	var s string
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT state FROM investigation WHERE investigation_id = $1`, resInv).Scan(&s); err != nil {
		w.t.Fatal(err)
	}
	return s
}

// follow moves the core's clock with the simulated one of the timer, so both say the same time.
type follow struct {
	*clarificationLapses
	w   *resWorld
	now func() time.Time
}

func (f follow) sync() {
	if d := f.now().Sub(f.w.clk.Now()); d > 0 {
		f.w.clk.Advance(d)
	}
}
func (f follow) NextLapse(ctx context.Context, tenant, inv string) (workflows.LapseDue, error) {
	f.sync()
	return f.clarificationLapses.NextLapse(ctx, tenant, inv)
}
func (f follow) ApplyLapse(ctx context.Context, tenant, inv, action string) (workflows.LapseApplied, error) {
	f.sync()
	return f.clarificationLapses.ApplyLapse(ctx, tenant, inv, action)
}

// timer runs the timer of the investigation for so many rounds, from now.
func (w *resWorld) timer(rounds int) workflows.LapseResult {
	w.t.Helper()
	var suite testsuite.WorkflowTestSuite
	suite.SetLogger(log.NewStructuredLogger(slog.New(slog.DiscardHandler)))
	env := suite.NewTestWorkflowEnvironment()
	env.SetStartTime(w.clk.Now())
	f := follow{w.lapses, w, env.Now}
	env.RegisterWorkflowWithOptions(workflows.ClarificationLapse, workflow.RegisterOptions{Name: workflows.LapseWorkflowName})
	env.RegisterActivity(&workflows.LapseActivities{Reader: f, Applier: f})
	env.ExecuteWorkflow(workflows.LapseWorkflowName, workflows.LapseInput{TenantID: clzTenant, InvestigationID: resInv, ActivityTimeout: 30 * time.Second, MaxRounds: rounds})
	var res workflows.LapseResult
	if err := env.GetWorkflowError(); err != nil {
		w.t.Fatal(err)
	}
	if err := env.GetWorkflowResult(&res); err != nil {
		w.t.Fatal(err)
	}
	return res
}
