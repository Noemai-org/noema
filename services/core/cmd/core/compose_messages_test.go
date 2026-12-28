package main

// AMB-03 (REQ-AMB-005, REQ-AMB-006, US-02, PUS-01, PUS-02, EC-A14, EC-A15; INV-02, INV-06, INV-12, EC-E16): the answer to a question about candidates, through the mounted route. Real: PostgreSQL, the
// Record chain, the gate and the stored intents, the shipped pack with its limits, the candidate read, Trust's intake up to the question, the edge and its session. Doubles: the gates before T7, the
// epoch source, the Evidence port and the enterprise read, whose rows are SYNTHETIC.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

const (
	ansIntent = "int_synth01"
	ansCorr   = "corr_synth01"
)

// ansEvidence is an Evidence port that answers with a snapshot id, and counts.
type ansEvidence struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (e *ansEvidence) Read(context.Context, orchestrator.Session, string) (orchestrator.EvidenceRef, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls++
	return orchestrator.EvidenceRef{SnapshotID: "evs_synth01"}, e.err
}

// ansEpochs is the case list's answer: the epoch of a subject, by the subject.
type ansEpochs struct {
	mu    sync.Mutex
	asked []string
}

func (e *ansEpochs) EpochOf(_ context.Context, tenant, principal, subject string) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked = append(e.asked, tenant+" "+principal+" "+subject)
	return 4, nil
}

// ansGoesOn is what an answer that settles the reference leaves on the Record in this world, where the step after T7 refuses.
const ansGoesOn = "CLARIFICATION_ANSWERED INTENT_ADMITTED CANDIDATES_RESOLVED DECISION_MADE"

// ansOwns is T8 of this world: it says no, so an evaluation that passes T7 ends there with a recorded refusal.
type ansOwns struct {
	mu    sync.Mutex
	asked []string
}

func (o *ansOwns) OwnsTarget(_ context.Context, tenantID, principalID string, a intake.AdmittedIntent) (bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.asked = append(o.asked, tenantID+" "+principalID+" "+a.TargetRef)
	return false, nil
}

type ansNoRecords struct{ trustport.Records }

type ansWorld struct {
	*clzWorld
	kind     string
	evidence *ansEvidence
	epochs   *ansEpochs
	owns     *ansOwns
	api      http.Handler
	iss      *edgetest.Issuer
	c        Components
	route    *messagesRouteConfig
	in       ansParts
	turn     int
}

// ansParts is what buildMessagesRoute was given.
type ansParts struct {
	env   Env
	clar  clarificationsIn
	parts TrustParts
	rec   *orchestratorRecorder
}

func newAnsWorld(t *testing.T) *ansWorld {
	t.Helper()
	w := newClzWorldOver(t, func(pools map[string]*pgxpool.Pool) trustport.CandidateIntents {
		return &intentstore.Reader{Pool: pools[clzTenant], Timeout: 5 * time.Second}
	})
	w.compose(nil)
	node, kind := tiOwnedNode(t)
	raw := w.pack.Pack
	stored, err := trustport.NewStoredIntents(trustport.PoolsOf(w.trust), raw, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	w.svc.Ports.Intents = stored
	view, err := understanding.NewPackView(raw)
	if err != nil {
		t.Fatal(err)
	}
	gate, err := understanding.NewGate(64<<10, view)
	if err != nil {
		t.Fatal(err)
	}
	required, err := interpreterport.RequiredFromPack(raw)
	if err != nil {
		t.Fatal(err)
	}
	a := &ansWorld{clzWorld: w, kind: kind, evidence: &ansEvidence{}, epochs: &ansEpochs{}, owns: &ansOwns{}}
	w.svc.Ports.Ownership = a.owns
	gen := ids.New(w.clk, nil)
	app := &chain.Appender{Clock: w.clk, IDs: gen, Signers: recordsig.For(t, w.admin, "amb03", nil, "core-workflows")}
	rec := &orchestratorRecorder{stores: map[string]*investigations.Store{}}
	for tenant := range w.trust {
		rec.stores[tenant] = &investigations.Store{Pool: testpg.TenantLogin(t, w.admin, w.dsn, "orchestrator_rw", tenant), Appender: app}
	}
	w.seed(node, gate, rec.stores[clzTenant])
	a.c = Components{TrustLogins: w.trust}
	a.c.Ports.Trust, a.c.Ports.Evidence = trustport.Port{Evaluator: w.svc, Intents: stored, Records: ansNoRecords{}}, a.evidence
	a.c.Understanding.Packs = newPackRegistry(packParts{Ref: "synthetic", Pack: raw, View: view, Gate: gate, Required: required, Subject: understanding.SubjectOf(view), Epochs: a.epochs})
	env := envMap{EnvInvestigationWorkers: "1", EnvInvestigationQueue: "1", EnvInvestigationRunTimeoutMS: "30000", EnvInvestigationStartTimeoutMS: "1000", EnvStoreTimeoutMS: "5000"}
	clar := clarificationsIn{Records: w.records, Verified: w.pack, IDs: gen}
	a.in = ansParts{Env{Getenv: env.get}, clar, TrustParts{Service: w.svc}, rec}
	if a.route, err = buildMessagesRoute(a.in.env, w.clk, clar, a.in.parts, rec, a.c); err != nil {
		t.Fatal(err)
	}
	if a.route == nil {
		t.Fatal("the messages route is not built")
	}
	a.mount()
	return a
}

// mount serves the route behind the real edge, for the sessions of both tenants.
func (a *ansWorld) mount() {
	a.t.Helper()
	a.iss = edgetest.NewIssuer(a.t)
	e := sessionEnv(a.t, a.iss)
	e[edge.EnvTenants] = clzTenant + ",ten_bb"
	clk := clock.NewManual(apiEpoch)
	h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{messagesRoute(*a.route)})
	if err != nil || h == nil {
		a.t.Fatalf("edge: %v, %v", h, err)
	}
	a.api = h
}

// seed stores version 1 of the intent as the Interpreter does: admitted by the real gate, its reference ambiguous.
func (w *clzWorld) seed(node string, gate *understanding.Gate, store *investigations.Store) {
	w.t.Helper()
	var head struct {
		ID      string `json:"pack_id"`
		Version string `json:"pack_version"`
		Nodes   []struct {
			ID       string   `json:"node_id"`
			Outcomes []string `json:"outcome_definitions"`
		} `json:"intent_nodes"`
		Understanding struct {
			StateFlags map[string]string `json:"state_flags"`
		} `json:"understanding"`
	}
	if err := json.Unmarshal(w.pack.Pack, &head); err != nil {
		w.t.Fatal(err)
	}
	outcome := ""
	for _, n := range head.Nodes {
		if n.ID == node {
			outcome = n.Outcomes[0]
		}
	}
	doc, _ := json.Marshal(map[string]any{
		"schema_version": "3.0", "intent_id": ansIntent, "version": 1, "supersedes": nil, "tenant_id": clzTenant, "correlation_id": ansCorr, "created_at": "2026-12-09T08:59:00Z",
		"principal": map[string]any{"principal_id": clzUser, "principal_type": "unset", "authn_ref": "ses_7a1b", "asserted_by": "unset"},
		"source":    map[string]any{"mode": "MODE_1", "channel": "text", "locale_detected": []any{"en-NG"}, "asr_confidence": nil, "raw_ref": "raw_01J9X3"},
		"pack":      map[string]any{"pack_id": head.ID, "pack_version": head.Version}, "intent_node": node,
		"slots": map[string]any{
			"subject_resource": map[string]any{"type": "Resource", "status": "AMBIGUOUS", "surface_form": "the transfer", "confidence": 4000},
			"question_type":    map[string]any{"type": "Reference", "value": "STATUS"},
			"when":             map[string]any{"type": "TimeRef", "surface_form": "this morning", "window": []any{"2026-11-18T06:00:00Z", "2026-11-18T11:00:00Z"}},
			"amount":           map[string]any{"type": "Quantity", "value": 2000000, "unit": packUnit, "surface_form": "20k"},
			"counterparty":     map[string]any{"type": "Party", "surface_form": "Synthetic Person"}},
		"ambiguity_flags":      []any{head.Understanding.StateFlags["AMBIGUOUS"]}, // as the model service raises it for two like transactions
		"desired_outcome_refs": []any{outcome}, "status": "VALIDATED", "sig": map[string]any{"key_id": "unsigned", "value": "unsigned"},
	})
	adm, err := gate.Admit(doc, understanding.Session{PrincipalID: clzUser, TenantID: clzTenant, AuthnRef: "ses_7a1b", PrincipalType: "end_user", AssertedBy: "synthetic_idp"}, ansCorr)
	if err != nil {
		w.t.Fatal(err)
	}
	s := &intentstore.Store{Pool: store.Pool.(*pgxpool.Pool), Appender: store.Appender, Timeout: 5 * time.Second}
	if _, err := s.Save(clzCtx(w.t), chain.StoredKind("end_user")+":"+clzUser, intentstore.Admitted{TenantID: clzTenant, IntentID: ansIntent, Version: 1, IntentNode: node, IntentHash: adm.Intent.Hash(), CorrelationID: ansCorr, JSON: adm.Intent.JSON()}); err != nil {
		w.t.Fatal(err)
	}
}

func (a *ansWorld) nextTurn() string { a.turn++; return fmt.Sprintf("%s%d", clzTurn, a.turn) }

// question has Trust ask about the latest version, and gives the stored question.
func (a *ansWorld) question(version int) contracts.ClarificationV1 {
	a.t.Helper()
	d, err := a.c.Ports.Trust.Decide(orchestrator.WithTurnID(clzCtx(a.t), a.nextTurn()), orchestrator.Session{TenantID: clzTenant, PrincipalID: clzUser, Role: string(session.RoleEndUser)}, fmt.Sprintf("%s@%d", ansIntent, version), orchestrator.EvidenceRef{SnapshotID: "evs_synth01"})
	if err != nil || d.Outcome != contracts.EnumsV1DecisionOutcomeCLARIFY || d.ID == "" {
		a.t.Fatalf("the question: %+v, %v; events %v", d, err, a.events())
	}
	return a.stored(d.ID)
}

func (a *ansWorld) token(tenant, user string) string {
	c := edgetest.Good(apiEpoch, session.RoleEndUser)
	c.Aud, c.Tenant, c.Sub = apiAud, tenant, user
	return "Bearer " + a.iss.Token(apiKid, c)
}

func (a *ansWorld) postAs(tenant, user, request, clarification, option string) *httptest.ResponseRecorder {
	a.t.Helper()
	return confPost(a.api, a.token(tenant, user), msgPath, `{"request_id":"`+request+`","clarification_id":"`+clarification+`","option_id":"`+option+`"}`)
}

func (a *ansWorld) post(clarification contracts.CommonV1ClarificationId, option string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.postAs(clzTenant, clzUser, a.nextTurn(), string(clarification), option)
}

type ansRow struct {
	Version    int
	Supersedes string
	Subject    string
	Epoch      int
	Slot       struct {
		Status, Ref, Set, Words string
		Confidence              *int
	}
}

func (a *ansWorld) latest() ansRow {
	a.t.Helper()
	var r ansRow
	var slot []byte
	if err := a.admin.QueryRow(clzCtx(a.t), `SELECT version, COALESCE(supersedes, ''), COALESCE(subject_ref, ''), logical_resolution_epoch, json -> 'slots' -> 'subject_resource' FROM admitted_intent
		WHERE tenant_id = $1 AND intent_id = $2 ORDER BY version DESC LIMIT 1`, clzTenant, ansIntent).Scan(&r.Version, &r.Supersedes, &r.Subject, &r.Epoch, &slot); err != nil {
		a.t.Fatal(err)
	}
	var s struct {
		Status     string `json:"status"`
		Ref        string `json:"resolved_ref"`
		Set        string `json:"candidates_ref"`
		Words      string `json:"surface_form"`
		Confidence *int   `json:"confidence"`
	}
	if err := json.Unmarshal(slot, &s); err != nil {
		a.t.Fatal(err)
	}
	r.Slot.Status, r.Slot.Ref, r.Slot.Set, r.Slot.Words, r.Slot.Confidence = s.Status, s.Ref, s.Set, s.Words, s.Confidence
	return r
}

// since are the events after the first n, joined.
func (a *ansWorld) since(n int) string { return strings.Join(a.events()[n:], " ") }

// refOf is the reference whose label the option carries, read from the SYNTHETIC rows themselves: the one that happened at the hour the label names.
func (a *ansWorld) refOf(label string) string {
	a.t.Helper()
	for id, hour := range map[string]string{"TX0001": "18 Nov, 10:30", "TX0002": "18 Nov, 09:10"} {
		if strings.Contains(label, hour) {
			return a.kind + ":" + id
		}
	}
	a.t.Fatalf("label %q names neither row", label)
	return ""
}

// US-02, REQ-AMB-005: each option, chosen through the route, becomes the next version that names exactly the transaction the option's label described, with the question it answers on the Record and the
// subject and epoch a new subject has; Trust then runs again over that version under the answer's own turn.
func TestAMB03AChosenOptionBecomesTheNextVersionThatNamesItsOwnTransaction(t *testing.T) {
	for i := range 2 {
		a := newAnsWorld(t)
		q := a.question(1)
		n := len(a.events())
		o := (*q.Options)[i]
		want := a.refOf(o.Label)
		rec := a.post(q.ClarificationId, o.OptionId)
		if rec.Code != http.StatusAccepted || strings.TrimSpace(rec.Body.String()) != `{"schema_version":"1.0","state":"received"}` {
			t.Fatalf("option %d: status %d body %s; events %v", i+1, rec.Code, rec.Body.String(), a.events())
		}
		got := a.latest()
		if got.Version != 2 || got.Supersedes != ansIntent+"@1" || got.Slot.Status != "RESOLVED" || got.Slot.Ref != want || got.Slot.Set != string(*q.CandidateSetId) || got.Slot.Words != "the transfer" || got.Slot.Confidence != nil {
			t.Errorf("option %d (%q): stored %+v; want version 2 over 1 that names %s", i+1, o.Label, got, want)
		}
		if got.Subject != want || got.Epoch != 4 || len(a.epochs.asked) != 1 || a.epochs.asked[0] != clzTenant+" "+clzUser+" "+want {
			t.Errorf("option %d: subject %q epoch %d asked %v; want the chosen subject and its own epoch", i+1, got.Subject, got.Epoch, a.epochs.asked)
		}
		// A1969: the person's own choice settles the reference, though the two candidates still score the same. They are not asked again: Trust goes on to whether it is theirs, over the chosen one.
		if ev := a.since(n); ev != ansGoesOn || a.evidence.calls != 1 || a.lastOutcome() != string(decide.Reject) || len(a.owns.asked) != 1 || a.owns.asked[0] != clzTenant+" "+clzUser+" "+want {
			t.Errorf("option %d: events %s, outcome %s, evidence read %d times, ownership asked %v", i+1, ev, a.lastOutcome(), a.evidence.calls, a.owns.asked)
		}
	}
}

// PUS-01, EC-A14: "none of these" names no transaction in any version; it uses the question up, and after the second round Trust hands off. An option is never picked.
func TestAMB03NoneOfTheseResolvesNothingAndHandsOffAfterTheRoundLimit(t *testing.T) {
	a := newAnsWorld(t)
	q := a.question(1)
	if rec := a.post(q.ClarificationId, *q.NoneOptionId); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if got := a.latest(); got.Version != 2 || got.Slot.Status != "AMBIGUOUS" || got.Slot.Ref != "" || got.Subject != "" || got.Epoch != 1 || len(a.epochs.asked) != 0 {
		t.Fatalf("stored %+v; want version 2 that names nothing", got)
	}
	second := a.lastQuestion()
	if second.Round != 2 || second.ClarificationId == q.ClarificationId {
		t.Fatalf("second question %+v", second)
	}
	n := len(a.events())
	if rec := a.post(second.ClarificationId, *second.NoneOptionId); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if got := a.latest(); got.Version != 3 || got.Slot.Ref != "" {
		t.Errorf("stored %+v", got)
	}
	if ev := a.since(n); strings.Contains(ev, "CLARIFICATION_REQUESTED") || a.lastOutcome() != string(decide.Escalate) {
		t.Errorf("events %s, outcome %s; want the handoff and no third question", ev, a.lastOutcome())
	}
}

func (a *ansWorld) lastOutcome() string {
	a.t.Helper()
	var s string
	if err := a.admin.QueryRow(clzCtx(a.t), `SELECT payload ->> 'decision_outcome' FROM record_event WHERE event_type = 'DECISION_MADE' ORDER BY seq DESC LIMIT 1`).Scan(&s); err != nil {
		a.t.Fatal(err)
	}
	return s
}

func (a *ansWorld) lastQuestion() contracts.ClarificationV1 {
	a.t.Helper()
	var id string
	if err := a.admin.QueryRow(clzCtx(a.t), `SELECT payload ->> 'decision_id' FROM record_event WHERE event_type = 'CLARIFICATION_REQUESTED' ORDER BY seq DESC LIMIT 1`).Scan(&id); err != nil {
		a.t.Fatal(err)
	}
	return a.stored(id)
}

// refused checks one refusal: the status, the code, and that no version was saved.
func (a *ansWorld) refused(name string, rec *httptest.ResponseRecorder, status int, code string, version int) {
	a.t.Helper()
	if rec.Code != status || !strings.Contains(rec.Body.String(), `"`+code+`"`) {
		a.t.Errorf("%s: status %d body %s; want %d %s", name, rec.Code, rec.Body.String(), status, code)
	}
	if got := a.latest(); got.Version != version {
		a.t.Errorf("%s: version %d stored; want %d", name, got.Version, version)
	}
}

// PUS-02, EC-A15, REQ-AMB-006: options chosen at the pack's ten minutes or later are STALE_CANDIDATE_SET and select nothing; resolution runs again, so a new question over a new set is on the Record. Just
// before, they stand.
func TestAMB03AnAnswerToExpiredOptionsIsStaleAndResolutionRunsAgain(t *testing.T) {
	for name, c := range map[string]struct {
		after time.Duration
		stale bool
	}{"a second before": {10*time.Minute - time.Second, false}, "at ten minutes": {10 * time.Minute, true}, "after the question itself": {73 * time.Hour, true}} {
		a := newAnsWorld(t)
		q := a.question(1)
		n := len(a.events())
		a.clk.Advance(c.after)
		rec := a.post(q.ClarificationId, "opt_1")
		if !c.stale {
			if rec.Code != http.StatusAccepted {
				t.Errorf("%s: status %d body %s", name, rec.Code, rec.Body.String())
			}
			continue
		}
		a.refused(name, rec, http.StatusConflict, "STALE_CANDIDATE_SET", 1)
		if ev := a.since(n); ev != "CANDIDATES_RESOLVED DECISION_MADE CLARIFICATION_REQUESTED" {
			t.Errorf("%s: events %s; want resolution to run again", name, ev)
		}
		if next := a.lastQuestion(); next.ClarificationId == q.ClarificationId || int(*next.CandidateSetVersion) != 2 {
			t.Errorf("%s: next question %+v", name, next)
		}
	}
}

// REQ-AMB-005: an answer to a set that is no longer the current one is refused, and nothing more is asked for it.
func TestAMB03AnAnswerToAnOlderSetIsStaleAndRunsNothing(t *testing.T) {
	a := newAnsWorld(t)
	first := a.question(1)
	a.question(1)
	n := len(a.events())
	a.refused("older set", a.post(first.ClarificationId, "opt_1"), http.StatusConflict, "STALE_CANDIDATE_SET", 1)
	if len(a.events()) != n || a.evidence.calls != 0 {
		t.Errorf("events %s, evidence read %d times; want nothing", a.since(n), a.evidence.calls)
	}
}

// INV-06, INV-12: what the option described is read again. When the transaction is gone, or another now carries what the person saw, the answer selects nothing.
func TestAMB03AnOptionWhoseTransactionChangedIsStale(t *testing.T) {
	for name, change := range map[string]func(rows []map[string]any){
		"moved to another time": func(rows []map[string]any) {
			rows[0]["occurred_at"], rows[1]["occurred_at"] = "2026-11-18T09:45:00Z", "2026-11-18T08:40:00Z"
		},
		"gone": func(rows []map[string]any) {
			clear(rows)
			rows[0], rows[1] = ccRow("TX0008", "2026-11-18T09:30:00Z"), ccRow("TX0009", "2026-11-18T08:10:00Z")
		},
	} {
		a := newAnsWorld(t)
		q := a.question(1)
		change(a.source.rows[clzUser])
		a.refused(name, a.post(q.ClarificationId, "opt_1"), http.StatusConflict, "STALE_CANDIDATE_SET", 1)
	}
}

// INV-12, REQ-TRU-003: another principal, another tenant and an unknown question get the same not-found answer, and nothing is written or run for them.
func TestAMB03AnotherPersonsQuestionDoesNotExist(t *testing.T) {
	a := newAnsWorld(t)
	q := a.question(1)
	n := len(a.events())
	bodies := map[string]bool{}
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"another principal": a.postAs(clzTenant, "usr_bob", a.nextTurn(), string(q.ClarificationId), "opt_1"),
		"another tenant":    a.postAs("ten_bb", clzUser, a.nextTurn(), string(q.ClarificationId), "opt_1"),
		"an unknown one":    a.post("clr_NoSuchOne", "opt_1"),
	} {
		a.refused(name, rec, http.StatusNotFound, "NOT_FOUND_OR_NOT_AUTHORIZED", 1)
		var b struct {
			Error map[string]any `json:"error"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &b)
		delete(b.Error, "correlation_id")
		bodies[fmt.Sprint(b.Error)] = true
	}
	if len(bodies) != 1 || len(a.events()) != n || a.evidence.calls != 0 {
		t.Errorf("answers %v, events %s; want one answer and nothing run", bodies, a.since(n))
	}
}

// A591, A806, INV-12: an answer is used once. Sent again after Trust decided, with the same option or another, it is refused and changes nothing. A made-up option is refused.
func TestAMB03AReplayedOrMadeUpAnswerChangesNothing(t *testing.T) {
	a := newAnsWorld(t)
	q := a.question(1)
	for _, option := range []string{"opt_3", "opt_01", "none", "cand_x"} {
		a.refused("made up "+option, a.post(q.ClarificationId, option), http.StatusBadRequest, "INPUT_INVALID", 1)
	}
	if rec := a.post(q.ClarificationId, "opt_1"); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	n, want := len(a.events()), a.latest().Slot.Ref
	for _, option := range []string{"opt_1", "opt_2", *q.NoneOptionId} {
		a.refused("replayed "+option, a.post(q.ClarificationId, option), http.StatusConflict, "IDEMPOTENCY_CONFLICT", 2)
	}
	if len(a.events()) != n || a.latest().Slot.Ref != want {
		t.Errorf("events %s, ref %s; want nothing new", a.since(n), a.latest().Slot.Ref)
	}
}

// A806, EC-E16: the answer was saved and Evidence failed. The answer reads as "not available"; sent again it is not applied a second time and only the evaluation runs.
func TestAMB03AfterAFailureBetweenTheSaveAndTrustTheRetryOnlyRunsTrust(t *testing.T) {
	a := newAnsWorld(t)
	q := a.question(1)
	n := len(a.events())
	a.evidence.err = context.DeadlineExceeded
	if rec := a.post(q.ClarificationId, "opt_1"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	ref := a.latest().Slot.Ref
	a.evidence.err = nil
	a.clk.Advance(11 * time.Minute) // the expiry bounds a new answer, not the recovery of a saved one
	if rec := a.post(q.ClarificationId, "opt_1"); rec.Code != http.StatusAccepted {
		t.Fatalf("retry: status %d body %s", rec.Code, rec.Body.String())
	}
	if ev := a.since(n); ev != ansGoesOn || a.latest().Version != 2 || a.latest().Slot.Ref != ref {
		t.Errorf("events %s, stored %+v", ev, a.latest())
	}
}

// REQ-INP-003, INV-17's rule for answers: two different answers sent at once give one next version and one answer on the Record.
func TestAMB03TwoAnswersAtOnceGiveOneNextVersion(t *testing.T) {
	a := newAnsWorld(t)
	q := a.question(1)
	turns := []string{a.nextTurn(), a.nextTurn()}
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i, option := range []string{"opt_1", "opt_2"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = a.postAs(clzTenant, clzUser, turns[i], string(q.ClarificationId), option).Code
		}()
	}
	wg.Wait()
	if n := strings.Count(strings.Join(a.events(), " "), "CLARIFICATION_ANSWERED"); n != 1 || a.latest().Version != 2 {
		t.Errorf("%d answers recorded, version %d, statuses %v; want one", n, a.latest().Version, codes)
	}
}

// A SLOT answer needs the model service's typed value, which nothing gives yet: the route says it is not available and calls nothing.
func TestAMB03ATextAnswerIsNotAvailableWhileNoInterpreterIsBuilt(t *testing.T) {
	a := newAnsWorld(t)
	q := a.question(1)
	rec := confPost(a.api, a.token(clzTenant, clzUser), msgPath, `{"request_id":"`+a.nextTurn()+`","clarification_id":"`+string(q.ClarificationId)+`","text":"the first"}`)
	a.refused("text", rec, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", 1)
}

// INV-16: with any one part missing there is no route, never one over a part that is not there; a bad setting stops the start; a tenant with no store of its own is refused and never answered by another's.
func TestAMB03TheRouteIsBuiltOnlyWithEveryPart(t *testing.T) {
	a := newAnsWorld(t)
	for name, mut := range map[string]func(*ansParts, *Components){
		"no Record reader": func(p *ansParts, _ *Components) { p.clar.Records = nil }, "no Trust service": func(p *ansParts, _ *Components) { p.parts.Service = nil },
		"no store": func(p *ansParts, _ *Components) { p.rec = nil }, "no packs": func(_ *ansParts, c *Components) { c.Understanding.Packs = nil },
		"no Trust": func(_ *ansParts, c *Components) { c.Ports.Trust = nil }, "no Evidence": func(_ *ansParts, c *Components) { c.Ports.Evidence = nil },
		"no run settings": func(p *ansParts, _ *Components) { p.env = Env{Getenv: envMap{}.get} },
	} {
		p, c := a.in, a.c
		mut(&p, &c)
		if route, err := buildMessagesRoute(p.env, a.clk, p.clar, p.parts, p.rec, c); route != nil || err != nil {
			t.Errorf("%s: %v, %v; want no route", name, route, err)
		}
	}
	bad := Env{Getenv: envMap{EnvInvestigationWorkers: "1", EnvInvestigationQueue: "1", EnvInvestigationRunTimeoutMS: "30000", EnvInvestigationStartTimeoutMS: "1000", EnvStoreTimeoutMS: "x"}.get}
	if route, err := buildMessagesRoute(bad, a.clk, a.in.clar, a.in.parts, a.in.rec, a.c); route != nil || err == nil {
		t.Errorf("a bad store timeout: %v, %v; want an error", route, err)
	}
	q := a.question(1)
	delete(a.in.rec.stores, clzTenant)
	route, err := buildMessagesRoute(a.in.env, a.clk, a.in.clar, a.in.parts, a.in.rec, a.c)
	if err != nil {
		t.Fatal(err)
	}
	a.route = route
	a.mount()
	a.refused("a tenant with no store", a.post(q.ClarificationId, "opt_1"), http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", 1)
}

// INV-12, INV-21, A186 (EL, 25 Dec): a request id that already decided one question gives the answer to another question its own decision, never the first one's. The id of the first question's
// decision is sent again as the request id of the answer to the second; the answer is applied as a new version and Trust decides afresh, so the decision on the Record is a new one.
func TestAMB03TheRequestIDOfOneQuestionGivesAnotherQuestionItsOwnDecision(t *testing.T) {
	a := newAnsWorld(t)
	reused := fmt.Sprintf("%s%d", clzTurn, a.turn+1) // the request id that decides the first question
	first := a.question(1)
	second := a.question(1) // a second question over a new set; the first is now stale
	var firstDecision string
	if err := a.admin.QueryRow(clzCtx(t), `SELECT payload ->> 'decision_id' FROM record_event WHERE event_type = 'DECISION_MADE' ORDER BY seq ASC LIMIT 1`).Scan(&firstDecision); err != nil {
		t.Fatal(err)
	}
	n := len(a.events())
	rec := a.postAs(clzTenant, clzUser, reused, string(second.ClarificationId), "opt_1")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var now string
	if err := a.admin.QueryRow(clzCtx(t), `SELECT payload ->> 'decision_id' FROM record_event WHERE event_type = 'DECISION_MADE' ORDER BY seq DESC LIMIT 1`).Scan(&now); err != nil {
		t.Fatal(err)
	}
	if ev := a.since(n); !strings.Contains(ev, "DECISION_MADE") || now == firstDecision || a.latest().Version != 2 {
		t.Errorf("events %s, decision %s (the first question's was %s), version %d; want the answer applied and a decision of its own", ev, now, firstDecision, a.latest().Version)
	}
	_ = first
}
