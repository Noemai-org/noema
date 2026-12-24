package main

// OUT-04: the world of wait_continuation_test.go and compose_notices_test.go: an investigation that waits, in real PostgreSQL with the real Record chain, whose latest intent names a subject. Doubles: the
// relay, and the runner in the tests that say so. All data is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/notices"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

const (
	wtSubject = "syn.thing:thing_a"
	wtSource  = "syn.src.one"
	wtOther   = "syn.src.two" // bound to the other tenant
)

// wtRunner stands in the runner's place and then does what the test says with the investigation.
type wtRunner struct {
	mu    sync.Mutex
	calls []wtCall
	then  func(wtCall) error
}

type wtCall struct {
	s    orchestrator.Session
	t    orchestrator.Turn
	inv  orchestrator.Investigation
	ref  string
	turn string
}

func (r *wtRunner) ContinueAfterAnswer(ctx context.Context, s orchestrator.Session, t orchestrator.Turn, inv orchestrator.Investigation, ref string) (orchestrator.Result, error) {
	c := wtCall{s, t, inv, ref, orchestrator.TurnIDFrom(ctx)}
	r.mu.Lock()
	r.calls = append(r.calls, c)
	then := r.then
	r.mu.Unlock()
	if then == nil {
		return orchestrator.Result{}, nil
	}
	return orchestrator.Result{}, then(c)
}

func (r *wtRunner) made() []wtCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.calls)
}

// wtRelay is the relay: it keeps deliveries in order and gives them again to whoever asks.
type wtRelay struct {
	held  []notices.Delivery
	err   error
	most  int // a page over this many is too large, when set
	asked []int
}

func (r *wtRelay) Pull(_ context.Context, after int64, limit int) ([]notices.Delivery, error) {
	r.asked = append(r.asked, limit)
	if r.err != nil {
		return nil, r.err
	}
	var out []notices.Delivery
	for _, d := range r.held {
		if d.Seq > after && len(out) < limit {
			out = append(out, d)
		}
	}
	if r.most > 0 && len(out) > r.most {
		return nil, notices.ErrTooLarge
	}
	return out, nil
}

func (r *wtRelay) send(body string) {
	n := int64(len(r.held) + 1)
	r.held = append(r.held, notices.Delivery{Seq: n, ID: fmt.Sprintf("msg_%d", n), Body: []byte(body), Hash: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(body)))})
}

func wtNotice(source, event, thing string) string {
	return `{"schema_version":"1.0","source":"` + source + `","event_id":"` + event + `","event_type":"thing.changed","occurred_at":"2026-12-09T08:00:00Z","payload":{"thing_ref":"` + thing + `","state":"DONE"}}`
}

type wtWorld struct {
	*resWorld
	cont   *waitContinuation
	relay  *wtRelay
	runner *wtRunner
	failed *fupFailures
	puller *noticePuller
}

func newWtWorld(t *testing.T) *wtWorld {
	t.Helper()
	w := &wtWorld{resWorld: newResWorld(t), relay: &wtRelay{}, runner: &wtRunner{}, failed: &fupFailures{}}
	w.names(wtSubject)
	w.cont = w.process()
	w.puller = w.pull(w.cont)
	return w
}

// names admits the next version of the intent, whose subject is resolved.
func (w *wtWorld) names(subject string) {
	w.t.Helper()
	if _, err := w.admin.Exec(clzCtx(w.t), `INSERT INTO admitted_intent (tenant_id, intent_id, version, supersedes, intent_node, intent_hash, correlation_id, json, subject_ref)
		SELECT tenant_id, intent_id, version + 1, intent_id || '@' || version, intent_node, intent_hash, correlation_id, json || jsonb_build_object('version', version + 1, 'supersedes', intent_id || '@' || version), $3
		FROM admitted_intent WHERE tenant_id = $1 AND intent_id = $2 ORDER BY version DESC LIMIT 1`, clzTenant, ansIntent, subject); err != nil {
		w.t.Fatal(err)
	}
}

// process is what a start of the core makes: a second one stands for the process after a crash.
func (w *wtWorld) process() *waitContinuation {
	w.t.Helper()
	c, gaps, err := buildWaitContinuation(context.Background(), w.in.env, w.clk, w.c, w.in.rec, w.resWorld.runner, w.failed.add)
	if err != nil || c == nil || len(gaps) != 0 {
		w.t.Fatalf("the continuation: %v, gaps %v, %v", c, gaps, err)
	}
	c.runner = w.runner
	w.t.Cleanup(c.Shutdown)
	return c
}

func (w *wtWorld) pull(c *waitContinuation) *noticePuller {
	return &noticePuller{relay: w.relay, waits: c, ids: ids.New(w.clk, nil), clock: w.clk, page: 100, limit: 100, poll: time.Millisecond, sources: notices.Sources{
		wtSource: {Source: wtSource, TenantID: clzTenant, SubjectMember: "thing_ref", SubjectKind: "syn.thing"},
		wtOther:  {Source: wtOther, TenantID: "ten_bb", SubjectMember: "thing_ref", SubjectKind: "syn.thing"}}}
}

// waits brings the investigation to WAITING, at version 3.
func (w *wtWorld) waits() {
	w.t.Helper()
	w.move("RECEIVED", "INTERPRETING", 0)
	w.move("INTERPRETING", "EVALUATING", 1)
	w.move("EVALUATING", "WAITING", 2)
}

// again has the runner answer as Trust does when the source still says what it said: the investigation waits again.
func (w *wtWorld) again() {
	w.runner.then = func(c wtCall) error {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return w.in.rec.AppendChange(ctx, c.s, orchestrator.Change{ID: c.inv.ID, From: "EVALUATING", To: "WAITING", FromVersion: c.inv.Version, ToVersion: c.inv.Version + 1})
	}
}

// pass is one pass of the puller and the end of every evaluation it began.
func (w *wtWorld) pass() {
	w.t.Helper()
	w.puller.pass(clzCtx(w.t))
	w.puller.waits.wg.Wait()
	if f := w.failed.all(); f != "" {
		w.t.Fatalf("a fresh evaluation failed: %s", f)
	}
}

func (w *wtWorld) count(event string) int {
	n := 0
	for _, e := range w.events() {
		if e == event {
			n++
		}
	}
	return n
}

// put sets the state of the row past the table's guards, as a run that this test does not make would leave it.
func (w *wtWorld) put(state string) {
	w.t.Helper()
	for _, q := range []string{`ALTER TABLE investigation DISABLE TRIGGER USER`, `UPDATE investigation SET state = '` + state + `', state_version = state_version + 1`, `ALTER TABLE investigation ENABLE TRIGGER USER`} {
		if _, err := w.admin.Exec(clzCtx(w.t), q); err != nil {
			w.t.Fatal(err)
		}
	}
}

// inbox lists the inbox as "event_id disposition", in order of arrival.
func (w *wtWorld) inbox() string {
	w.t.Helper()
	var s string
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT coalesce(string_agg(event_id || ' ' || coalesce(disposition, 'open'), ', ' ORDER BY seq), '') FROM inbound_event`).Scan(&s); err != nil {
		w.t.Fatal(err)
	}
	return s
}

func (w *wtWorld) triggers() string {
	w.t.Helper()
	var s string
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT coalesce(string_agg(cause || ' ' || state_version, ', ' ORDER BY state_version), '') FROM wait_trigger`).Scan(&s); err != nil {
		w.t.Fatal(err)
	}
	return s
}

// until records a WAIT decision of the conversation, to be evaluated again at the time given.
func (w *wtWorld) until(id string, issued, at time.Time) {
	w.t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(testpg.DecisionDocJSON(id, clzTenant, testpg.FixtureIntentHash, "syn.pol@1.0", ansCorr)), &doc); err != nil {
		w.t.Fatal(err)
	}
	doc["outcome"], doc["reevaluate_at"], doc["issued_at"], doc["expires_at"] = "WAIT", at.UTC().Format(time.RFC3339), issued.UTC().Format(time.RFC3339), at.Add(time.Hour).UTC().Format(time.RFC3339)
	raw, _ := json.Marshal(doc)
	if _, err := w.admin.Exec(clzCtx(w.t), `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, $2, $3::jsonb, 'WAIT', $4, '[]', 'k1', 'aa')`,
		id, clzTenant, string(raw), testpg.FixtureIntentHash); err != nil {
		w.t.Fatal(err)
	}
}

func (w *wtWorld) about() investigations.About {
	w.t.Helper()
	a, err := w.in.rec.stores[clzTenant].AboutOf(clzCtx(w.t), clzTenant, resInv)
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

func wtEvent(w *wtWorld, n int) {
	w.relay.send(wtNotice(wtSource, fmt.Sprintf("evt-%d", n), "thing_a"))
}

func wtHas(events []string, want string) bool {
	return strings.Contains(strings.Join(events, " "), want)
}
