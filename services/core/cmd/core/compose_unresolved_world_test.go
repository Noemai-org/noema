package main

// AMB-02: the world of compose_unresolved_test.go. Real: PostgreSQL, the Record chain, the transition table, the write runner, the Interpreter with its gate and its store, the Evidence port's own
// refusal (readseal), the candidate read, Trust up to the question. Doubles: the model service's proposal, the gates before T7, what a read of a named subject says and the lookup of the recorded
// input. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/evidence/entityread"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

const (
	unrIntent = "int_synth02" // the message has an investigation and an intent of its own, beside the seeded ones of ansWorld
	unrInv    = "inv_synth02"
	unrCorr   = "corr_synth02"
	unrInput  = "recev_synth02"
	unrPack   = "synthetic@1.0.0"
)

// unrModel is the model service: it answers a turn with the proposal of the test.
type unrModel struct {
	proposal []byte
	texts    []string
}

func (m *unrModel) Compile(_ context.Context, r understanding.CompileRequest) (understanding.Compiled, error) {
	var in struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(r.CanonicalInput, &in)
	m.texts = append(m.texts, in.Text)
	return understanding.Compiled{IntentObject: m.proposal, CanonicalInput: r.CanonicalInput}, nil
}

// unrInputs is the Record's answer about the message.
type unrInputs struct{ spoken bool }

func (i unrInputs) Lookup(_ context.Context, s orchestrator.Session, ref string) (orchestrator.Admission, error) {
	if s.TenantID != clzTenant || ref != unrInput {
		return orchestrator.Admission{}, errors.New("synthetic: no such input")
	}
	return orchestrator.Admission{EventType: "INPUT_RECEIVED", TenantID: clzTenant, PrincipalID: clzUser, CorrelationID: unrCorr, RequestID: resRequest, ObjectRef: "req_01J9X3A1B2C3D4E5F6G7H8J9K0", Spoken: i.spoken}, nil
}

// unrEvidence is the Evidence port: the real adapter decides whether the intent names a subject to read. Only when it does, so that it goes on to its reader (which has no source here and
// fails), are the SYNTHETIC rows of resEvidence read instead.
type unrEvidence struct {
	adapter *readseal.Adapter
	rows    *resEvidence
	refused int
}

var errUnrNamed = errors.New("synthetic: never reached, the reader fails first")

type unrNamed struct{}

func (unrNamed) Classify(context.Context, string, []layer.Item) (readseal.Classified, error) {
	return readseal.Classified{}, errUnrNamed
}
func (unrNamed) Seal(context.Context, pgx.Tx, snapshot.Input) (snapshot.Sealed, error) {
	return snapshot.Sealed{}, errUnrNamed
}

func (e *unrEvidence) Read(ctx context.Context, s orchestrator.Session, intentRef string) (orchestrator.EvidenceRef, error) {
	ref, err := e.adapter.Read(ctx, s, intentRef)
	if errors.Is(err, readseal.ErrNoTransaction) {
		e.refused++
		return ref, err
	}
	return e.rows.Read(ctx, s, intentRef)
}

type unrWorld struct {
	*resWorld
	model *unrModel
	read  *unrEvidence
}

// newUnrWorld is a message that was received and not yet run.
func newUnrWorld(t *testing.T, change func(doc map[string]any)) *unrWorld {
	t.Helper()
	return newUnrWorldHeard(t, change, false)
}

// newUnrWorldHeard is newUnrWorld for a message that was typed or spoken. The threshold is read from the pack's trust limits, to which the adopted 8500 (A1970) is added when the shipped file does not state it.
func newUnrWorldHeard(t *testing.T, change func(doc map[string]any), spoken bool, edits ...func(pack string) string) *unrWorld {
	t.Helper()
	w := &unrWorld{resWorld: newResWorld(t, edits...), model: &unrModel{}}
	w.model.proposal = w.proposal(change)
	w.asks(nil)
	parts, ok := w.c.Understanding.Packs.PartsOf(clzTenant, w.node())
	if !ok {
		t.Fatal("the pack does not describe the node")
	}
	store := w.in.rec.stores[clzTenant]
	pool := store.Pool.(*pgxpool.Pool)
	limits := map[string][]byte{}
	for path, raw := range w.pack.Limits {
		if strings.Contains(string(raw), `"speech_confidence_threshold_bp"`) {
			limits[path] = raw
			continue
		}
		limits[path] = []byte(strings.Replace(string(raw), `"ambiguity_absolute_floor_bp"`, `"speech_confidence_threshold_bp": 8500, "ambiguity_absolute_floor_bp"`, 1))
	}
	speech, err := speechThresholdOf(w.pack.Pack, limits)
	if err != nil || speech != 8500 {
		t.Fatalf("threshold %d, %v", speech, err)
	}
	cfg, err := withNamed(interpreter.Config{KeySlotThresholdBP: speech, Compiler: w.model, Gate: parts.Gate, Recorder: &interpreter.RecordRecorder{Pool: pool, Appender: store.Appender, Timeout: 5 * time.Second},
		Saver: &intentstore.Store{Pool: pool, Appender: store.Appender, Timeout: 5 * time.Second}}, w.pack.Pack, w.owner())
	if err != nil {
		t.Fatal(err)
	}
	in, err := interpreter.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	port, err := interpreterport.New(interpreterport.Config{Sessions: edgeSessions{}, Interpreter: in, Clock: w.clk, PackRef: unrPack, Required: parts.Required, Admissions: unrInputs{spoken: spoken}})
	if err != nil {
		t.Fatal(err)
	}
	w.read = &unrEvidence{rows: w.ev, adapter: &readseal.Adapter{TenantID: clzTenant, TransactionSlot: "subject_resource", ResourceKind: w.kind,
		Intents: &intentstore.Reader{Pool: w.trust[clzTenant], Timeout: 5 * time.Second}, Transactions: readseal.EntityReads{Reader: &entityread.Reader{}}, Reconciler: unrNamed{}, Sealer: unrNamed{}, Tx: w.trust[clzTenant], Timeout: 5 * time.Second}}
	w.c.Ports.Interpreter, w.c.Ports.Admissions, w.c.Ports.Evidence = port, unrInputs{spoken: spoken}, w.read
	if w.c.Messages, err = buildMessagesRoute(w.in.env, w.clk, w.in.clar, w.in.parts, w.in.rec, w.c); err != nil {
		t.Fatal(err)
	}
	never := resNever{t}
	if w.runner, err = buildSurfaceRunner(w.c, orchestrator.WritePorts{Executor: never, Verifier: never, Journal: never, Bindings: never}); err != nil || w.runner == nil {
		t.Fatalf("runner %v, %v", w.runner, err)
	}
	c, gaps, err := buildAnswerContinuation(w.c, w.in.rec, w.runner)
	if err != nil || len(gaps) != 0 {
		t.Fatalf("gaps %v, %v", gaps, err)
	}
	w.c, w.route = c, c.Messages
	w.mount()
	if _, err := w.admin.Exec(clzCtx(t), `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref, asserted_by)
		VALUES ($1, $2, $3, $4, 'RECEIVED', 0, $5, $6, $7, 'synthetic_idp')`, clzTenant, unrInv, unrInput, unrCorr, clzUser, unrSession.Role, unrSession.AuthnRef); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(clzCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(clzCtx(t)) }()
	if _, err := store.Appender.Append(clzCtx(t), tx, chain.Event{TenantID: clzTenant, CorrelationID: unrCorr, WrittenBy: "core-workflows", Actor: "core-workflows", EventType: "INPUT_RECEIVED", ObjectRef: "obj_input"}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(clzCtx(t)); err != nil {
		t.Fatal(err)
	}
	return w
}

// asks gives Trust the shipped pack's own questions with SYNTHETIC texts for the ones about candidates, which the pack does not word yet, and for the keys a test adds; edit changes the pack.
func (w *clzWorld) asks(edit func(pack string) string, more ...string) {
	w.t.Helper()
	members := membersOf(w.pack)
	raw := string(members["pack"])
	if edit != nil {
		raw = edit(raw)
		members["pack"] = []byte(raw)
	}
	for name, b := range members {
		if !strings.HasPrefix(name, "explanation:") || !strings.HasSuffix(name, "/en-NG.json") {
			continue
		}
		var texts map[string]any
		if err := json.Unmarshal(b, &texts); err != nil {
			w.t.Fatal(err)
		}
		for _, key := range append(more, questionKeysOf(w.t, raw)...) {
			texts[key] = "Which one do you mean?"
		}
		out, err := json.Marshal(texts)
		if err != nil {
			w.t.Fatal(err)
		}
		members[name] = out
	}
	words, err := questionWordsOf(clzTenant, evqSet(w.t, members, "en-NG"), templatesFromSets)
	if err != nil {
		w.t.Fatal(err)
	}
	w.svc.Questions = packQuestions{clzTenant: words}
}

// questionKeysOf are the keys of the questions a pack asks about candidates.
func questionKeysOf(t *testing.T, pack string) []string {
	t.Helper()
	var doc struct {
		Nodes []struct {
			D struct {
				Options string `json:"options_key"`
				Order   []struct {
					Key string `json:"question_key"`
				} `json:"attribute_order"`
			} `json:"disambiguation"`
		} `json:"intent_nodes"`
	}
	if err := json.Unmarshal([]byte(pack), &doc); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, n := range doc.Nodes {
		if n.D.Options != "" {
			out = append(out, n.D.Options)
		}
		for _, o := range n.D.Order {
			out = append(out, o.Key)
		}
	}
	return out
}

func (w *unrWorld) state() string {
	w.t.Helper()
	var s string
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT state FROM investigation WHERE investigation_id = $1`, unrInv).Scan(&s); err != nil {
		w.t.Fatal(err)
	}
	return s
}

func (w *unrWorld) node() string {
	w.t.Helper()
	node, _ := tiOwnedNode(w.t)
	return node
}

// proposal is what the model says of the message: the document of the seeded intent, as a model sends it, under its own id and with the test's change.
func (w *unrWorld) proposal(change func(map[string]any)) []byte {
	w.t.Helper()
	var raw []byte
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT json FROM admitted_intent WHERE tenant_id = $1 AND intent_id = $2 AND version = 1`, clzTenant, ansIntent).Scan(&raw); err != nil {
		w.t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		w.t.Fatal(err)
	}
	doc["intent_id"], doc["correlation_id"] = unrIntent, unrCorr
	p := doc["principal"].(map[string]any)
	p["principal_type"], p["asserted_by"], p["authn_ref"] = "unset", "unset", unrSession.AuthnRef
	if change != nil {
		change(doc)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		w.t.Fatal(err)
	}
	return out
}

var unrSession = orchestrator.Session{TenantID: clzTenant, PrincipalID: clzUser, Role: string(session.RoleEndUser), AuthnRef: resSession(clzUser, apiEpoch.Unix()), PrincipalType: "end_user", AssertedBy: "synthetic_idp"}

// say runs the message, as the gateway's worker does.
func (w *unrWorld) say(s orchestrator.Session) (orchestrator.Result, error) {
	w.t.Helper()
	return w.runner.RunWrite(clzCtx(w.t), s, orchestrator.Turn{InvestigationID: unrInv, CorrelationID: unrCorr, Text: "what happened to the one this morning", InputReceivedRef: unrInput, RequestID: resRequest})
}

func (w *unrWorld) versions() int {
	w.t.Helper()
	var n int
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT count(*) FROM admitted_intent WHERE tenant_id = $1 AND intent_id = $2`, clzTenant, unrIntent).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// ungranted checks that nothing of the run was given leave to write, and that no evidence was read for an open subject.
func (w *unrWorld) ungranted() {
	w.t.Helper()
	var grants int
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT count(*) FROM decision_grant`).Scan(&grants); err != nil {
		w.t.Fatal(err)
	}
	all := strings.Join(w.events(), " ")
	if grants != 0 || strings.Contains(all, "GRANT_") || strings.Contains(all, "DISPATCH_") {
		w.t.Errorf("%d grants, events %s", grants, all)
	}
}

func docSlots(doc map[string]any) map[string]any { return doc["slots"].(map[string]any) }

// withSlotKey gives one slot of every node a question key.
func withSlotKey(t *testing.T, pack, slot, key string) string {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(pack), &doc); err != nil {
		t.Fatal(err)
	}
	for _, n := range doc["intent_nodes"].([]any) {
		slots, _ := n.(map[string]any)["slots"].([]any)
		for _, s := range slots {
			if m := s.(map[string]any); m["name"] == slot {
				m["question_key"] = key
			}
		}
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// packWithoutTexts is the pack's members without the texts of the keys: a pack that has no words for them.
func packWithoutTexts(t *testing.T, members map[string][]byte, keys ...string) map[string][]byte {
	t.Helper()
	for name, raw := range members {
		if !strings.HasPrefix(name, "explanation:") || !strings.HasSuffix(name, "/en-NG.json") {
			continue
		}
		var texts map[string]any
		if err := json.Unmarshal(raw, &texts); err != nil {
			t.Fatal(err)
		}
		for _, key := range keys {
			delete(texts, key)
		}
		out, err := json.Marshal(texts)
		if err != nil {
			t.Fatal(err)
		}
		members[name] = out
	}
	return members
}

// firstAskable is the first slot of the node, in the pack's own order, that the pack has a question for: the one Trust asks about first.
func firstAskable(t *testing.T, pack []byte, node string) string {
	t.Helper()
	var doc struct {
		Nodes []struct {
			ID    string `json:"node_id"`
			Slots []struct {
				Name string `json:"name"`
				Key  string `json:"question_key"`
			} `json:"slots"`
		} `json:"intent_nodes"`
	}
	if err := json.Unmarshal(pack, &doc); err != nil {
		t.Fatal(err)
	}
	for _, n := range doc.Nodes {
		for _, s := range n.Slots {
			if n.ID == node && s.Key != "" {
				return s.Name
			}
		}
	}
	t.Fatalf("the pack asks about no slot of %s", node)
	return ""
}
