package main

// INP-01: the world of followups_test.go: resWorld behind the composed messages route with the Input Gateway in front. Real: PostgreSQL, the Record chain, the gateway and its workers, the edge, the
// follow-up resolver, the Interpreter with its gate and its store, the transition table, the write runner, the candidate read and Trust's T7. Doubles: the model service's proposal, the gates before T7,
// what the evidence reads say, ownership (which says no) and the lookup of the seeded first input. All data is SYNTHETIC.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/inputgateway"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	admissionsport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/admissions"
	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/resumestate"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/admission"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
	"github.com/Noemai-org/noema/services/core/understanding/resume"
)

// fupModel answers a turn with the seeded document for the chain of the turn, changed by the test.
type fupModel struct {
	mu     sync.Mutex
	base   []byte
	change func(doc map[string]any)
	hold   chan struct{} // when set, a turn waits for it: the run is under way
	asked  int
	authn  string // the reference of the session that writes, as the model service echoes it
}

// fupPort tells the model double which session writes, then is the real port.
type fupPort struct {
	orchestrator.Interpreter
	model *fupModel
}

func (p fupPort) Interpret(ctx context.Context, s orchestrator.Session, t orchestrator.Turn) (orchestrator.Interpretation, error) {
	p.model.mu.Lock()
	p.model.authn = s.AuthnRef
	p.model.mu.Unlock()
	return p.Interpreter.Interpret(ctx, s, t)
}

func (m *fupModel) Compile(ctx context.Context, r understanding.CompileRequest) (understanding.Compiled, error) {
	m.mu.Lock()
	m.asked++
	hold, change, authn := m.hold, m.change, m.authn
	m.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return understanding.Compiled{}, ctx.Err()
		}
	}
	var in struct {
		CorrelationID string `json:"correlation_id"`
	}
	_ = json.Unmarshal(r.CanonicalInput, &in)
	var doc map[string]any
	if err := json.Unmarshal(m.base, &doc); err != nil {
		return understanding.Compiled{}, err
	}
	if in.CorrelationID != "" {
		doc["correlation_id"] = in.CorrelationID
	}
	doc["intent_id"] = "int_" + strings.TrimPrefix(doc["correlation_id"].(string), "corr_")
	doc["principal"].(map[string]any)["authn_ref"] = authn
	if change != nil {
		change(doc)
	}
	out, err := json.Marshal(doc)
	return understanding.Compiled{IntentObject: out, CanonicalInput: r.CanonicalInput}, err
}

// fupInputs is the Record's own answer about an input; the seeded first input has the double's.
type fupInputs struct {
	real  orchestrator.Admissions
	first resNever
}

func (i fupInputs) Lookup(ctx context.Context, s orchestrator.Session, ref string) (orchestrator.Admission, error) {
	if ref == resInput {
		return i.first.Lookup(ctx, s, ref)
	}
	return i.real.Lookup(ctx, s, ref)
}

type fupWorld struct {
	*resWorld
	model   *fupModel
	starter *turnStarter
	failed  *fupFailures
}

type fupFailures struct {
	mu   sync.Mutex
	errs []string
}

func (f *fupFailures) add(inv string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.errs = append(f.errs, inv+": "+err.Error())
}

func (f *fupFailures) all() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.errs, "; ")
}

func newFupWorld(t *testing.T, edits ...func(pack string) string) *fupWorld {
	t.Helper()
	w := &fupWorld{resWorld: newResWorld(t, edits...), model: &fupModel{}, failed: &fupFailures{}}
	if err := w.admin.QueryRow(clzCtx(t), `SELECT json FROM admitted_intent WHERE tenant_id = $1 AND intent_id = $2 AND version = 1`, clzTenant, ansIntent).Scan(&w.model.base); err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	_ = json.Unmarshal(w.model.base, &doc)
	p := doc["principal"].(map[string]any)
	p["principal_type"], p["asserted_by"], p["authn_ref"] = "unset", "unset", "unset"
	w.model.base, _ = json.Marshal(doc)

	w.asks(func(pack string) string { return asksOnlyAbout(t, pack, "when") })
	w.understand()
	never := resNever{t}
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
	if w.starter, err = newTurnStarter(context.Background(), startConfig{Workers: 2, Queue: 4, Run: 25 * time.Second, Start: 5 * time.Second}, recorderStarts{w.in.rec}, w.runner, w.failed.add); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.starter.Shutdown)
	c, gaps = buildFollowUps(c, &gatewayService{Gateway: w.gateway(), starter: w.starter}, w.runner)
	if len(gaps) != 0 {
		t.Fatalf("gaps %v", gaps)
	}
	w.c, w.route, w.lapses = c, c.Messages, c.Messages.lapses
	w.mount()
	return w
}

// understand puts the real Interpreter and the follow-up resolver of the tenant in place, as buildUnderstanding does.
func (w *fupWorld) understand() {
	w.t.Helper()
	parts, ok := w.c.Understanding.Packs.PartsOf(clzTenant, w.seededNode())
	if !ok {
		w.t.Fatal("the pack does not describe the node")
	}
	flag, err := contradictionFlagOf(w.pack.Pack)
	if err != nil {
		w.t.Fatal(err)
	}
	store := w.in.rec.stores[clzTenant]
	pool := store.Pool.(*pgxpool.Pool)
	rec := &interpreter.RecordRecorder{Pool: pool, Appender: store.Appender, Timeout: 5 * time.Second}
	cfg, err := withNamed(interpreter.Config{Compiler: w.model, Gate: parts.Gate, Recorder: rec, Saver: &intentstore.Store{Pool: pool, Appender: store.Appender, Timeout: 5 * time.Second}, ContradictionFlag: flag}, w.pack.Pack, w.owner())
	if err != nil {
		w.t.Fatal(err)
	}
	in, err := interpreter.New(cfg)
	if err != nil {
		w.t.Fatal(err)
	}
	table, err := orchestrator.LoadTable()
	if err != nil {
		w.t.Fatal(err)
	}
	w.c.Understanding.resolvers = map[string]resume.Resolver{}
	for tenant, st := range w.in.rec.stores {
		states, err := resumestate.New(st, table, 5*time.Second)
		if err != nil {
			w.t.Fatal(err)
		}
		p := st.Pool.(*pgxpool.Pool)
		w.c.Understanding.resolvers[tenant] = resume.Resolver{Reader: &intentstore.Reader{Pool: p, Timeout: 5 * time.Second}, States: states, Denials: &interpreter.RecordRecorder{Pool: p, Appender: st.Appender, Timeout: 5 * time.Second}}
	}
	inputs := fupInputs{real: admissionsport.Port{Reader: &admission.Reader{DBs: w.records}}, first: resNever{w.t}}
	port, err := interpreterport.New(interpreterport.Config{Sessions: edgeSessions{}, Interpreter: in, Clock: w.clk, PackRef: unrPack, Required: parts.Required, Admissions: inputs,
		Priors: tenantPriors(w.c.Understanding.resolvers), Reresolved: contradictsPriorTurn})
	if err != nil {
		w.t.Fatal(err)
	}
	w.c.Understanding.compile = w.model
	w.c.Ports.Interpreter, w.c.Ports.Admissions = fupPort{port, w.model}, inputs
}

func (w *fupWorld) seededNode() string {
	node, _ := tiOwnedNode(w.t)
	return node
}

// gateway is the Input Gateway of the tenant, over the real Record.
func (w *fupWorld) gateway() *inputgateway.Gateway {
	w.t.Helper()
	gen := ids.New(w.clk, nil)
	g, err := inputgateway.New(inputgateway.Config{
		Recorder: &inputgateway.RecordRecorder{Pool: testpg.EmitterLogin(w.t, w.admin, w.dsn, clzTenant, "core-edge"), Timeout: 5 * time.Second,
			Appender: &chain.Appender{Clock: w.clk, IDs: gen, Signers: recordsig.For(w.t, w.admin, "inp01", nil, "core-edge")}},
		Index: &inputgateway.RecordIndex{Pool: w.records[clzTenant], Clock: w.clk, Window: 24 * time.Hour, Timeout: 5 * time.Second},
		Start: w.starter.Start, IDs: gen, MaxBody: 64 << 10, HashKey: bytes.Repeat([]byte{0x42}, 32), PackAdmission: w.c.Understanding.PackAdmission()})
	if err != nil {
		w.t.Fatal(err)
	}
	return g
}

// write sends a plain message on the seeded conversation.
func (w *fupWorld) write(tenant, user, request, text string) *httptest.ResponseRecorder {
	w.t.Helper()
	body, _ := json.Marshal(map[string]string{"request_id": request, "text": text})
	return confPost(w.api, w.token(tenant, user), msgPath, string(body))
}

func (w *fupWorld) says(change func(map[string]any)) {
	w.model.mu.Lock()
	w.model.change = change
	w.model.mu.Unlock()
}

// idle waits until no worker holds a turn.
func (w *fupWorld) idle() {
	w.t.Helper()
	for i := 0; i < 1500; i++ {
		w.starter.mu.Lock()
		n := len(w.starter.inflight)
		w.starter.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.t.Fatal("a turn is still running")
}

// conversationOf is the conversation an accepted message is answered with.
func (w *fupWorld) conversationOf(rec *httptest.ResponseRecorder) string {
	w.t.Helper()
	var a struct {
		Ref string `json:"conversation_ref"`
	}
	if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &a) != nil || a.Ref == "" {
		w.t.Fatalf("status %d body %s; want 202 with the conversation", rec.Code, rec.Body.String())
	}
	return a.Ref
}

// links are the ended conversations the recorded inputs name, in order.
func (w *fupWorld) links() []string {
	w.t.Helper()
	rows, err := w.admin.Query(clzCtx(w.t), `SELECT payload ->> 'linked_investigation_id' FROM record_event WHERE event_type = 'INPUT_RECEIVED' AND payload ? 'linked_investigation_id' ORDER BY seq`)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func (w *fupWorld) count(sql string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.admin.QueryRow(clzCtx(w.t), sql, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// asksOnlyAbout is the pack with a question for this slot alone, whatever other slots the shipped pack words.
func asksOnlyAbout(t *testing.T, pack, slot string) string {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(pack), &doc); err != nil {
		t.Fatal(err)
	}
	for _, n := range doc["intent_nodes"].([]any) {
		slots, _ := n.(map[string]any)["slots"].([]any)
		for _, s := range slots {
			if m := s.(map[string]any); m["name"] != slot {
				delete(m, "question_key")
			}
		}
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
