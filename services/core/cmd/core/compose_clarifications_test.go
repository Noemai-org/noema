package main

// AMB-02 (A803, A814, A1290; REQ-AMB-004, REQ-AMB-006, US-02, EC-A01 to EC-A04; INV-12, INV-14, INV-16, INV-21, EC-E16): the composed Trust records the CLARIFY it returns. Real: a migrated
// PostgreSQL, the Record chain, the Writer and its adapter, the shipped pack with its limits, the candidate read, the ranker and the labeller. Doubles: the stored intent, the gates before T7
// and the enterprise read, whose rows are SYNTHETIC. Every step after T7 is a double that must not be reached.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

const (
	clzTenant = "ten_aa"
	clzUser   = "usr_alice"
	clzTurn   = "0b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b5"
)

var clzNow = time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)

// clzGates are the ports T1 to T6 ask, all of them passing, over one unresolved intent.
type clzGates struct{ intent intake.AdmittedIntent }

func (g *clzGates) Get(context.Context, string, string, int) (intake.AdmittedIntent, error) {
	return g.intent, nil
}
func (g *clzGates) LatestVersion(context.Context, string, string) (int, error) {
	return g.intent.Version, nil
}
func (g *clzGates) Verify(context.Context, intake.AdmittedIntent) error { return nil }
func (g *clzGates) NeedsWrite(context.Context, intake.AdmittedIntent) (bool, error) {
	return false, nil
}
func (g *clzGates) Enabled(context.Context, string) (bool, error) { return true, nil }
func (g *clzGates) Requested(context.Context, intake.AdmittedIntent) (intake.Capability, bool, error) {
	return intake.Capability{}, false, nil
}
func (g *clzGates) Check(context.Context, string, string, string) (intake.Capability, error) {
	return intake.Capability{}, nil
}
func (g *clzGates) Authorized(context.Context, intake.AdmittedIntent) ([]string, error) {
	return []string{"synthetic.read"}, nil
}
func (g *clzGates) InScope(context.Context, string, string) (bool, error) { return true, nil }
func (g *clzGates) RoleAllowed(context.Context, string, string, string) (bool, error) {
	return true, nil
}

// clzIntents is the stored document of whichever intent and version the gates hold: its words are the same in each.
type clzIntents struct {
	doc   intentstore.Admitted
	gates *clzGates
}

func (i clzIntents) Get(_ context.Context, intentID string, version int) (intentstore.Admitted, error) {
	d := i.doc
	d.IntentID, d.Version, d.CorrelationID = intentID, version, i.gates.intent.CorrelationID
	return d, nil
}

type clzWorld struct {
	t       *testing.T
	admin   *pgxpool.Pool
	records clzRecords
	gates   *clzGates
	svc     *intake.Service
	clk     *clock.Manual
	pack    packload.Pack
	log     *bytes.Buffer
	dsn     string
	trust   map[string]*pgxpool.Pool // each tenant's Trust login
	source  *ccStandIn               // the SYNTHETIC enterprise rows the candidates are read from
	theirs  intake.Ownership         // the real Ownership over the same rows, for a test that puts it in place
}

func clzCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// newClzWorld builds the service with the real Recorder and the real candidates, before composeClarifications has run on it.
func newClzWorld(t *testing.T) *clzWorld {
	t.Helper()
	return newClzWorldOver(t, nil)
}

// newClzWorldOver is newClzWorld whose candidates are read for the intents stored gives, when it is set.
func newClzWorldOver(t *testing.T, stored func(map[string]*pgxpool.Pool) trustport.CandidateIntents, edits ...func(pack string) string) *clzWorld {
	t.Helper()
	admin, dsn := migratedDatabase(t)
	pools := map[string]*pgxpool.Pool{}
	records := clzRecords{}
	for _, tenant := range []string{clzTenant, "ten_bb"} {
		if _, err := admin.Exec(clzCtx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant')`, tenant); err != nil {
			t.Fatal(err)
		}
		pools[tenant], records[tenant] = testpg.TenantLogin(t, admin, dsn, "trust_rw", tenant), testpg.TenantLogin(t, admin, dsn, "record_read", tenant)
	}
	node, _ := tiOwnedNode(t)
	source := ccWorld()
	in := ccIn(t, source, nil)
	for _, edit := range edits {
		in.Verified.Pack = []byte(edit(string(in.Verified.Pack)))
		var err error
		if in.Pack, err = trustpack.LoadVerified(in.Verified.Pack, in.Verified.ActionGraphs); err != nil {
			t.Fatal(err)
		}
	}
	in.Clock = clock.NewManual(clzNow)
	g := &clzGates{}
	in.CandidateIntents = clzIntents{gates: g, doc: intentstore.Admitted{TenantID: clzTenant, IntentID: "int_synth01", Version: 1, IntentNode: node, CorrelationID: "corr_synth01", JSON: []byte(
		`{"principal":{"principal_id":"` + clzUser + `"},"slots":{"subject_resource":{"type":"Resource","surface_form":"the transfer"},` +
			`"when":{"type":"TimeRef","surface_form":"this morning","window":["2026-11-18T06:00:00Z","2026-11-18T11:00:00Z"]},` +
			`"amount":{"type":"Quantity","value":2000000,"unit":"` + packUnit + `","surface_form":"20k"},"counterparty":{"type":"Party","surface_form":"Synthetic Person"}}}`)}}
	if stored != nil {
		in.CandidateIntents = stored(pools)
	}
	_, a := ccWired(t, in)
	if a.Candidates == nil {
		t.Fatal("Candidates is not built")
	}
	clk := clock.NewManual(clzNow)
	gen := ids.New(clk, nil)
	rec, err := trustport.NewRecorderAdapter(trustport.RecorderConfig{RateLimits: &rateLimitsStub{}, Begin: trustBegin(pools), Facts: clzNoFacts{t}, Signer: twKeys(t), Escalation: trustrecorder.NewEscalationSet("synthetic.escalate"),
		Appender: &chain.Appender{Clock: clk, IDs: gen, Signers: recordsig.For(t, admin, "amb02", nil, "core-trust")},
		Clock:    clk, IDs: gen, Entropy: zeroReader{}, GrantLifetime: time.Minute, RecordLifetime: time.Minute, TxTimeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	intent := tiIntent(clzTenant, clzUser, node, "")
	intent.IntentHash, intent.SlotOrder = "sha256:"+strings.Repeat("1", 64), []string{"subject_resource", "question_type"}
	intent.View = decide.IntentView{Version: 1, RequiredSlots: map[string]decide.SlotStatus{"subject_resource": decide.SlotAmbiguous, "question_type": decide.SlotResolved}}
	g.intent = intent
	return &clzWorld{t: t, admin: admin, records: records, gates: g, clk: clk, pack: in.Verified, log: &bytes.Buffer{}, dsn: dsn, trust: pools, source: source, theirs: a.Ownership,
		svc: &intake.Service{Clock: clk, PackVersion: "synthetic.pack@1.0.0", Ports: intake.Ports{Intents: g, Writes: g, Capabilities: g, Scope: g, Authority: g, Candidates: a.Candidates, Ownership: fakeOwnership{},
			Evidence: fakeEvidence{}, Reconciler: fakeReconciler{}, Policies: fakePolicies{}, Clocks: fakeClocks{}, Confirmations: fakeConfirmations{}, Planner: fakePlanner{}, Recorder: rec, Dispatches: clzDispatches{}}}}
}

// clzNoFacts refuses to be asked: an early decision has no snapshot and no policy to take facts from.
type clzNoFacts struct{ t *testing.T }

func (f clzNoFacts) Facts(context.Context, intake.RecordRequest) (trustport.RecordFacts, error) {
	f.t.Error("the record facts were asked for an early decision")
	return trustport.RecordFacts{}, io.ErrUnexpectedEOF
}

// clzRecords is each tenant's Record login; a tenant without one is refused.
type clzRecords map[string]*pgxpool.Pool

func (r clzRecords) For(tenantID string) (reconstruct.TxBeginner, error) {
	if p, ok := r[tenantID]; ok {
		return p, nil
	}
	return nil, errors.New("no record login")
}

type clzDispatches struct{ intake.Dispatches }

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func (w *clzWorld) compose(router *packRouter) {
	w.t.Helper()
	err := composeClarifications(clarificationsIn{Records: w.records, Verified: w.pack, Router: router, IDs: ids.New(w.clk, nil), Logger: slog.New(slog.NewTextHandler(w.log, nil))}, w.svc)
	if err != nil {
		w.t.Fatal(err)
	}
}

// version is the next version of the intent, as an answer that did not settle the slot leaves it.
func (w *clzWorld) version(n int) {
	w.gates.intent.Version, w.gates.intent.View.Version = n, n
	w.gates.intent.IntentHash = "sha256:" + strings.Repeat(string(rune('0'+n)), 64)
}

func (w *clzWorld) ask(turn string) intake.Result {
	w.t.Helper()
	res, err := w.tryAsk(turn)
	if err != nil {
		w.t.Fatal(err)
	}
	return res
}

func (w *clzWorld) tryAsk(turn string) (intake.Result, error) {
	a := w.gates.intent
	return w.svc.Evaluate(clzCtx(w.t), intake.Request{Session: intake.Session{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Role: string(session.RoleEndUser)}, CorrelationID: a.CorrelationID,
		IntentRef: a.IntentID + "@" + string(rune('0'+a.Version)), TurnID: turn})
}

func (w *clzWorld) events() []string {
	w.t.Helper()
	rows, err := w.admin.Query(clzCtx(w.t), `SELECT event_type FROM record_event WHERE tenant_id = $1 ORDER BY seq`, clzTenant)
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

func (w *clzWorld) stored(decisionID string) contracts.ClarificationV1 {
	w.t.Helper()
	var raw []byte
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT json -> 'clarification' FROM decision_record WHERE tenant_id = $1 AND decision_id = $2`, clzTenant, decisionID).Scan(&raw); err != nil {
		w.t.Fatal(err)
	}
	var c contracts.ClarificationV1
	if err := json.Unmarshal(raw, &c); err != nil {
		w.t.Fatalf("the stored question is not a clarification.v1: %v (%s)", err, raw)
	}
	return c
}

// US-02, REQ-AMB-004, A803, A814: two candidates of the person are asked about, the question is on the Record with its clr_ ID, its set and the pack's lifetime; the second question is round 2
// over version 2 of the set; the third is not asked: ESCALATE ROUNDS_EXHAUSTED, recorded. No label carries a name or more than four digits in a row (EC-A01 to EC-A04).
func TestAMB02AComposedClarifyIsRecordedItsRoundsAreCountedAndTheThirdEscalates(t *testing.T) {
	w := newClzWorld(t)
	w.compose(nil)
	want := []string{"CANDIDATES_RESOLVED", "DECISION_MADE", "CLARIFICATION_REQUESTED"}
	sets := map[string]bool{}
	for round := 1; round <= 2; round++ {
		w.version(round)
		res := w.ask(clzTurn + string(rune('0'+round)))
		if res.Decision.Outcome() != decide.Clarify || res.DecisionID == "" {
			t.Fatalf("round %d: %s, decision %q, stopped by %s (%v); want a recorded CLARIFY", round, res.Decision.Outcome(), res.DecisionID, res.FailedBecause, res.FailedError)
		}
		c := w.stored(res.DecisionID)
		if !regexp.MustCompile(`^clr_[0-9A-Z]{26}$`).MatchString(string(c.ClarificationId)) || c.CandidateSetId == nil || c.CandidateSetVersion == nil || int(*c.CandidateSetVersion) != round || int(c.Round) != round || c.Slot != "subject_resource" {
			t.Errorf("round %d: stored question %+v", round, c)
		}
		if at, err := time.Parse(time.RFC3339, string(c.ExpiresAt)); err != nil || at.Sub(clzNow) != 72*time.Hour {
			t.Errorf("round %d: the question stays open until %v, want the pack's 72 hours (%v)", round, at, err)
		}
		if c.CandidateSetId != nil {
			var n int
			if err := w.admin.QueryRow(clzCtx(t), `SELECT count(*) FROM record_event WHERE event_type = 'CANDIDATES_RESOLVED' AND object_ref = $1`, string(*c.CandidateSetId)).Scan(&n); err != nil || n != 1 || sets[string(*c.CandidateSetId)] {
				t.Errorf("round %d: the question's set is on the Record %d times (%v), seen before %v; want its own one event", round, n, err, sets[string(*c.CandidateSetId)])
			}
			sets[string(*c.CandidateSetId)] = true
		}
		if c.Options == nil || len(*c.Options) != 2 {
			t.Fatalf("round %d: options %v, want the person's two", round, c.Options)
		}
		for _, o := range *c.Options {
			if regexp.MustCompile(`[0-9]{5,}`).MatchString(o.Label) || strings.Contains(o.Label, "Synthetic Person") {
				t.Errorf("round %d: label %q", round, o.Label)
			}
		}
		var offered []string // A2318: the event names the resource behind each option, with no run of more than four digits
		if err := w.admin.QueryRow(clzCtx(t), `SELECT array(SELECT jsonb_array_elements_text(payload -> 'offered_refs')) FROM record_event WHERE object_ref = $1`, string(c.ClarificationId)).Scan(&offered); err != nil || len(offered) != 2 {
			t.Errorf("round %d: offered_refs %v (%v), want the two shown", round, offered, err)
		}
		for _, ref := range offered {
			if payloadguard.Mask(ref) != ref || !strings.Contains(ref, ":") {
				t.Errorf("round %d: offered %q", round, ref)
			}
		}
		if got := w.events(); len(got) != 3*round || strings.Join(got[3*(round-1):], " ") != strings.Join(want, " ") {
			t.Fatalf("round %d: events %v; want %v more", round, got, want)
		}
	}
	w.version(3)
	res := w.ask(clzTurn + "3")
	if codes := res.Decision.Reasons(); res.Decision.Outcome() != decide.Escalate || res.DecisionID == "" || len(codes) != 1 || codes[0].String() != "ROUNDS_EXHAUSTED" {
		t.Fatalf("the third: %s %v, decision %q; want the recorded ESCALATE ROUNDS_EXHAUSTED", res.Decision.Outcome(), codes, res.DecisionID)
	}
	if got := w.events(); strings.Count(strings.Join(got, " "), "CLARIFICATION_REQUESTED") != 2 {
		t.Errorf("events %v; want no third question", got)
	}
}

// PUS-02, A186: a turn sent again gets the decision it already has; no second question is recorded.
func TestAMB02ATurnSentAgainReturnsTheStoredQuestionAndRecordsNoOther(t *testing.T) {
	w := newClzWorld(t)
	w.compose(nil)
	first := w.ask(clzTurn + "1")
	again := w.ask(clzTurn + "1")
	if first.DecisionID == "" || again.DecisionID != first.DecisionID || len(w.events()) != 3 {
		t.Errorf("decisions %q and %q, events %v; want the same decision and three events", first.DecisionID, again.DecisionID, w.events())
	}
}

// REQ-SEC-004, INV-16: a tenant with no Record login, or no pack limits, is refused; the CLARIFY is UNKNOWN and nothing is recorded, and another tenant's Record is never read for it.
func TestAMB02ACompositionThatCannotAnswerFailsClosedAndRecordsNothing(t *testing.T) {
	for name, tweak := range map[string]func(*clzWorld){
		"no Record login": func(w *clzWorld) { delete(w.records, clzTenant); w.compose(nil) },
		"no limits":       func(w *clzWorld) { w.pack.Limits = nil; w.compose(nil) },
		"a tenant with no pack set": func(w *clzWorld) {
			w.compose(&packRouter{tenants: map[string]tenantRoutes{"ten_bb": {packs: map[string]routedPack{"fin@1": {Pack: clzPack(t, w.pack, nil)}}}}})
		},
	} {
		w := newClzWorld(t)
		tweak(w)
		res := w.ask(clzTurn + "1")
		if res.Decision.Outcome() != decide.Unknown || res.DecisionID != "" || len(w.events()) != 0 || res.FailedBecause != "CLARIFY_FACTS" {
			t.Errorf("%s: %s, decision %q, events %v, because %q; want UNKNOWN, nothing recorded and CLARIFY_FACTS", name, res.Decision.Outcome(), res.DecisionID, w.events(), res.FailedBecause)
		}
	}
}

// clzPack is the verified pack as a routed pack keeps it; edit changes the limits file.
func clzPack(t *testing.T, v packload.Pack, edit func(string) string) *trustpack.Pack {
	t.Helper()
	limits := map[string][]byte{}
	for path, raw := range v.Limits {
		s := string(raw)
		if edit != nil {
			s = edit(s)
		}
		limits[path] = []byte(s)
	}
	p, err := trustpack.LoadVerifiedWithLimits(v.Pack, v.ActionGraphs, limits)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A1972 (over A803 item 1; AGENT-16, INV-14, INV-16): with pack sets, a question's lifetime is the one the pack that declares its intent states. When no pack is known for the intent it is the
// shortest any pack of the tenant states. A pack that states none gives none, a tenant is never given another's, and the start says which tenants have a pack without one, naming none.
func TestAMB02TheLifetimeOfAQuestionIsItsIntentsPacksAndTheShortestWhenTheIntentIsUnknown(t *testing.T) {
	v := tiVerified(t)
	long, short := clzPack(t, v, nil), clzPack(t, v, func(s string) string {
		return strings.Replace(s, `"clarification_expiry_ms": 259200000`, `"clarification_expiry_ms": 172800000`, 1)
	})
	none, err := trustpack.LoadVerified(v.Pack, v.ActionGraphs)
	if err != nil {
		t.Fatal(err)
	}
	routes := func(ps ...*trustpack.Pack) tenantRoutes {
		tr := tenantRoutes{packs: map[string]routedPack{}, nodes: map[string]string{}}
		for i, p := range ps {
			letter := string(rune('a' + i))
			tr.packs[letter+"@1"], tr.nodes["node."+letter] = routedPack{Pack: p}, letter+"@1"
		}
		return tr
	}
	router := &packRouter{tenants: map[string]tenantRoutes{"ten_differ": routes(long, short), "ten_turned": routes(short, long), "ten_none": routes(long, none), "ten_undecoded": routes(long, nil), "ten_empty": routes()}}
	var log bytes.Buffer
	svc := &intake.Service{Ports: intake.Ports{Candidates: fakeCandidates{}}}
	if err := composeClarifications(clarificationsIn{Records: clzRecords{}, Verified: v, Router: router, IDs: ids.New(clock.NewManual(clzNow), nil), Logger: slog.New(slog.NewTextHandler(&log, nil))}, svc); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		tenant, node string
		want         time.Duration
	}{
		{"ten_differ", "node.a", 72 * time.Hour}, {"ten_differ", "node.b", 48 * time.Hour}, {"ten_differ", "", 48 * time.Hour}, {"ten_differ", "node.other", 48 * time.Hour},
		{"ten_turned", "node.a", 48 * time.Hour}, {"ten_turned", "node.b", 72 * time.Hour}, {"ten_turned", "", 48 * time.Hour},
		{"ten_none", "node.a", 72 * time.Hour}, {"ten_none", "node.b", 0}, {"ten_none", "", 0},
		{"ten_undecoded", "node.a", 72 * time.Hour}, {"ten_undecoded", "node.b", 0}, {"ten_undecoded", "", 72 * time.Hour},
		{"ten_empty", "", 0}, {"ten_other", "node.a", 0}, {"ten_other", "", 0},
	} {
		got, err := svc.Clarifications.Expiry(t.Context(), c.tenant, c.node)
		if got != c.want || (err == nil) != (c.want > 0) {
			t.Errorf("%s, intent %q: %v, %v; want %v", c.tenant, c.node, got, err, c.want)
		}
	}
	if n := strings.Count(log.String(), "with no clarification lifetime"); n != 2 || strings.Contains(log.String(), "ten_") {
		t.Errorf("the start logged %d warnings, want one for each of the two tenants that lack a lifetime, naming no tenant: %s", n, log.String())
	}
}

// REQ-AMB-006 (two rounds for a slot), INV-21: two turns evaluated at once read the same history; only one of them records the round, and the other is refused with nothing written.
func TestAMB02TwoTurnsAtOnceRecordOneQuestionOfARound(t *testing.T) {
	w := newClzWorld(t)
	w.compose(nil)
	for round := 1; round <= 2; round++ {
		w.version(round)
		var wg sync.WaitGroup
		got := make([]intake.Result, 4)
		for i := range got {
			wg.Add(1)
			go func() {
				defer wg.Done()
				got[i], _ = w.tryAsk(clzTurn[:len(clzTurn)-1] + string(rune('0'+round)) + string(rune('0'+i)))
			}()
		}
		wg.Wait()
		asked := 0
		for _, r := range got {
			if r.Decision.Outcome() == decide.Clarify && r.DecisionID != "" {
				asked++
			}
		}
		if n := strings.Count(strings.Join(w.events(), " "), "CLARIFICATION_REQUESTED"); asked < 1 || n != round {
			t.Fatalf("round %d: %d turns were given a question and the Record holds %d; want each round once: %v", round, asked, n, w.events())
		}
	}
	var twice int
	if err := w.admin.QueryRow(clzCtx(t), `SELECT count(*) FROM (SELECT json #>> '{clarification,round}' FROM decision_record WHERE outcome = 'CLARIFY' GROUP BY 1 HAVING count(*) > 1) q`).Scan(&twice); err != nil || twice != 0 {
		t.Errorf("%d rounds are recorded more than once (%v)", twice, err)
	}
}

// The composition's own guard: a missing part is a start-up error and never a service that silently records no CLARIFY.
func TestAMB02AMissingPartStopsTheComposition(t *testing.T) {
	clk := clock.NewManual(clzNow)
	full := clarificationsIn{Records: clzRecords{}, Verified: tiVerified(t), IDs: ids.New(clk, nil)}
	for name, tweak := range map[string]func(*clarificationsIn){"records": func(i *clarificationsIn) { i.Records = nil }, "ids": func(i *clarificationsIn) { i.IDs = nil }} {
		in := full
		tweak(&in)
		if err := composeClarifications(in, &intake.Service{Ports: intake.Ports{Candidates: fakeCandidates{}}}); err == nil {
			t.Errorf("no %s: no error", name)
		}
	}
	if err := composeClarifications(full, &intake.Service{}); err == nil {
		t.Error("no Candidates: no error")
	}
	if err := composeClarifications(full, nil); err == nil {
		t.Error("no service: no error")
	}
}

// The process composition itself: a Trust built over the verified pack holds the clarification facts, so no CLARIFY of the composed core is returned unrecorded.
func TestAMB02TheProcessCompositionGivesTrustTheClarificationFacts(t *testing.T) {
	d := twDeps(&loaded{})
	d.TrustAdapters = func(Env, reconstruct.TenantDBs, clock.Clock) (TrustAdapters, error) {
		return fullAdapters(), &UnbuiltAdaptersError{Names: []string{"Candidates"}}
	}
	_, parts, closer, err := twBuild(t, twProductionEnv(t), d, &twCalls{})
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if parts.Service == nil {
		t.Fatal("Trust is not built")
	}
	if parts.Service.Clarifications == nil {
		t.Fatal("the composed Trust has no clarification facts: a CLARIFY would be returned and not recorded")
	}
	if d, err := parts.Service.Clarifications.Expiry(t.Context(), "ten_aa", ""); err != nil || d != 72*time.Hour {
		t.Errorf("a question stays open %v (%v), want the pack's 72 hours", d, err)
	}
}
