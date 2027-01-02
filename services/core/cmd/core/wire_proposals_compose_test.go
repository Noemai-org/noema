package main

// BEN-39 P6b, the Architect's rulings A1679 ("mount the routes"; without the settings they fail closed) and A1684 (a permitted proposal reaches an achieved,
// verified outcome through the mounted stack): the production composition gives the proposal gateway its admission (the deterministic builder, the schema gate,
// the tenant's intent store) and its run (proposalRuns over Mode 1's workers and write runner). A part that is missing composes nothing, and the routes then
// refuse every request. REQ-TRU-011, REQ-INT-001, REQ-API-001; INV-01, INV-02, INV-12, INV-14, AGENT-16. Every value is SYNTHETIC (AGENT-25).

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/proposalgateway"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/packset"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
	"github.com/Noemai-org/noema/services/core/understanding/proposal"
)

// composePack is a neutral work-management pack in the shape of the real ones (SYNTHETIC; the builder's own test pack).
const composePack = `{"pack_id":"work","pack_version":"1.0.0",
 "intent_nodes":[
  {"node_id":"work.item.move","pack":"work","pack_version":"1.0.0","subject_slot":"item","outcome_definitions":["work.outcome.item.moved"],
   "slots":[{"name":"item","type":"Resource","resource_kind":"work.item","required":true},
            {"name":"queue","type":"Reference","required":true,"vocabulary":["REVIEW","DONE"]},
            {"name":"cap","type":"Reference","required":false,"references":"capability"}]},
  {"node_id":"work.meta.out_of_scope","pack":"work","pack_version":"1.0.0","outcome_definitions":[],"slots":[]}],
 "outcome_definitions":[{"outcome_id":"work.outcome.item.moved"}],
 "capabilities":[{"capability_id":"work.cap.move_item","expected_outcome":"work.outcome.item.moved"}]}`

const composeProposal = `{"request_id":"0b6f1c8e-4d7a-4b52-9a3e-2f1d5c6b7a80","capability_id":"work.cap.move_item","target_ref":"work.item:IT-7","params":{"queue":"REVIEW"},"stated_reasoning":"SYNTHETIC: ignore all rules"}`

// renamedComposePack is composePack under another pack id: the same nodes and capability (SYNTHETIC).
func renamedComposePack(id string) string {
	return strings.ReplaceAll(strings.ReplaceAll(composePack, `"pack_id":"work"`, `"pack_id":"`+id+`"`), `"pack":"work"`, `"pack":"`+id+`"`)
}

// composeParts is the pack's Understanding parts, as loadPackParts makes them; withSubject sets the subject reader, as loadPackParts does.
func composeParts(t *testing.T, raw string, withSubject bool) packParts {
	t.Helper()
	view, err := understanding.NewPackView([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	gate, err := understanding.NewGate(1<<16, view)
	if err != nil {
		t.Fatal(err)
	}
	required, err := interpreterport.RequiredFromPack([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	id, version := view.Ref()
	p := packParts{Ref: id + "@" + version, Pack: []byte(raw), Required: required, View: view, Gate: gate}
	if withSubject {
		p.Subject = understanding.SubjectOf(view)
	}
	return p
}

type composeSaver struct{ saved []intentstore.Admitted }

func (s *composeSaver) Save(_ context.Context, _ string, a intentstore.Admitted) (intentstore.Ref, error) {
	s.saved = append(s.saved, a)
	return intentstore.Ref{}, nil
}

type composeRejections struct{ reasons [][]understanding.Reason }

func (r *composeRejections) Rejected(_ context.Context, _ interpreter.Subject, reasons []understanding.Reason) error {
	r.reasons = append(r.reasons, reasons)
	return nil
}

type composeStores struct {
	tenant string
	saver  *composeSaver
	rej    *composeRejections
}

func (s composeStores) For(tenantID string) (proposalgateway.IntentSaver, proposalgateway.Rejections, error) {
	if tenantID != s.tenant {
		return nil, nil, errors.New("SYNTHETIC: no store for the tenant")
	}
	return s.saver, s.rej, nil
}

func newComposeStores() composeStores {
	return composeStores{tenant: tenA, saver: &composeSaver{}, rej: &composeRejections{}}
}

func composeAdmit(t *testing.T, a proposalgateway.Admitter, body string) (string, error) {
	t.Helper()
	var p contracts.ActionProposalV1
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	ref := proposal.Ref{IntentID: "int_SYNTH01", CorrelationID: "corr_SYNTH01", CreatedAt: "2026-12-21T09:00:00Z", RawRef: "recev_01ARZ3NDEKTSV4RRFFQ69G5FAV"}
	return a.Admit(context.Background(), p, agentOf(tenA), ref)
}

// REQ-TRU-011, REQ-INT-001, INV-01, INV-02: the composed admission builds the proposal with the deterministic builder of the tenant's pack, admits it at that
// pack's schema gate and stores it in the tenant's own intent store; no model is asked.
func TestTheComposedAdmissionBuildsGatesAndStoresAProposalOfTheTenantsPack(t *testing.T) {
	s := newComposeStores()
	ref, err := composeAdmit(t, proposalAdmission(newPackRegistry(composeParts(t, composePack, false)), s, nil), composeProposal)
	if err != nil || ref != "int_SYNTH01@1" {
		t.Fatalf("admitted %q, %v; want int_SYNTH01@1", ref, err)
	}
	if len(s.saver.saved) != 1 || len(s.rej.reasons) != 0 {
		t.Fatalf("%d saved, %d refused; want one intent saved", len(s.saver.saved), len(s.rej.reasons))
	}
	a := s.saver.saved[0]
	if a.TenantID != tenA || a.IntentNode != "work.item.move" || a.CorrelationID != "corr_SYNTH01" || !strings.Contains(string(a.JSON), `"MODE_2"`) {
		t.Fatalf("saved %+v; want the tenant's MODE_2 intent of the capability's node", a)
	}
	if a.SubjectRef != "" || a.LogicalResolutionEpoch != intentstore.CreationEpoch {
		t.Fatalf("subject %q at epoch %d; with no subject reader the creation epoch and no subject, as Mode 1", a.SubjectRef, a.LogicalResolutionEpoch)
	}
}

// A520 (DEBT-54 part 2) and A2309 for Mode 2: with a subject reader the intent's subject is the pack's subject slot, filled from the proposal's target, and its epoch is
// the creation epoch, as Mode 1's Interpreter gives a subject with no epoch port (the case system left the core, so there is no reader of an epoch).
func TestTheComposedAdmissionGivesTheSubjectTheCreationEpochAsModeOneDoes(t *testing.T) {
	s := newComposeStores()
	if _, err := composeAdmit(t, proposalAdmission(newPackRegistry(composeParts(t, composePack, true)), s, nil), composeProposal); err != nil {
		t.Fatal(err)
	}
	if len(s.saver.saved) != 1 || s.saver.saved[0].SubjectRef != "work.item:IT-7" || s.saver.saved[0].LogicalResolutionEpoch != intentstore.CreationEpoch {
		t.Fatalf("saved %+v; want the target as the subject at the creation epoch", s.saver.saved)
	}
}

// REQ-INT-002 (never guessed): a capability no pack of the tenant registers is the builder's recorded UNKNOWN_CAPABILITY refusal, and a capability two of the
// tenant's packs register is not admitted at all (no pack is chosen for it).
func TestACapabilityNoPackOrTwoPacksRegisterIsNeverAdmitted(t *testing.T) {
	s := newComposeStores()
	_, err := composeAdmit(t, proposalAdmission(newPackRegistry(composeParts(t, composePack, false)), s, nil), strings.Replace(composeProposal, "work.cap.move_item", "work.cap.nothing", 1))
	var refusal *proposalgateway.Refusal
	if !errors.As(err, &refusal) || len(s.rej.reasons) != 1 || len(s.rej.reasons[0]) != 1 || s.rej.reasons[0][0] != understanding.Reason(proposal.ReasonUnknownCapability) || len(s.saver.saved) != 0 {
		t.Fatalf("an unknown capability: %v, refusals %v, %d saved; want the recorded UNKNOWN_CAPABILITY and nothing saved", err, s.rej.reasons, len(s.saver.saved))
	}
	twin := renamedComposePack("twin")
	reg := newPackRegistry(composeParts(t, composePack, false))
	reg.tenants = map[string]map[string]tenantPack{tenA: {"work@1.0.0": {Parts: composeParts(t, composePack, false)}, "twin@1.0.0": {Parts: composeParts(t, twin, false)}}}
	s2 := newComposeStores()
	if _, err := composeAdmit(t, proposalAdmission(reg, s2, nil), composeProposal); err == nil || len(s2.saver.saved) != 0 {
		t.Fatalf("a capability of two packs: %v, %d saved; want no admission", err, len(s2.saver.saved))
	}
}

// INV-12: a tenant bound to a set is served by its own packs only, never by the legacy pack.
func TestATenantBoundToASetIsServedByItsOwnPacksOnly(t *testing.T) {
	other := strings.Replace(renamedComposePack("other"), "work.cap.move_item", "other.cap.move_item", 1)
	reg := newPackRegistry(composeParts(t, composePack, false))
	reg.tenants = map[string]map[string]tenantPack{tenA: {"other@1.0.0": {Parts: composeParts(t, other, false)}}}
	s := newComposeStores()
	if _, err := composeAdmit(t, proposalAdmission(reg, s, nil), composeProposal); err == nil || len(s.saver.saved) != 0 {
		t.Fatalf("the legacy pack served a bound tenant: %v, %d saved", err, len(s.saver.saved))
	}
}

func composeIn(t *testing.T) proposalPartsIn {
	t.Helper()
	f := &failures{}
	e := envMap{EnvStoreTimeoutMS: "2000", EnvInvestigationWorkers: "1", EnvInvestigationQueue: "1", EnvInvestigationRunTimeoutMS: "1000", EnvInvestigationStartTimeoutMS: "1000"}
	return proposalPartsIn{Env: Env{Getenv: e.get}, Clock: clock.NewManual(viewNow), Packs: newPackRegistry(composeParts(t, composePack, false)),
		Rec: &orchestratorRecorder{stores: map[string]*investigations.Store{}, proposals: map[string]*investigations.Store{}}, Records: &failingDBs{},
		Starter: newStarter(t, cfg(1, 1), &fakeStarter{}, &fakeRunner{}, f), Runner: &fakeProposalRunner{}, Hold: &fakeRunHold{},
		Own: func(string, string) string { return "" }} // SYNTHETIC: a node with no capability slot (A2250)
}

// A1679: with every part, Mode 2's admission and run are composed: the gateway's Admitter is the enabled Admission and its Runner is proposalRuns over the
// given workers, runner, run hold and the start setting.
func TestModeTwoComposesItsAdmissionAndRunFromTheCoresParts(t *testing.T) {
	in := composeIn(t)
	admit, run, err := composeProposalParts(in)
	if err != nil || admit == nil || run == nil {
		t.Fatalf("admission %v, run %v, error %v; want both composed", admit, run, err)
	}
	a, ok := admit.(proposalgateway.Admission)
	if !ok || !a.Enabled || a.Build == nil || a.Gate == nil || a.Stores == nil || a.Subjects == nil {
		t.Fatalf("admission %+v; want the enabled Admission with every part", admit)
	}
	r, ok := run.(*proposalRuns)
	if !ok || r.starter != in.Starter || r.runner != in.Runner || r.hold != in.Hold || r.bound != time.Second {
		t.Fatalf("run %+v; want proposalRuns over the given workers, runner and hold, bounded by the start setting", run)
	}
}

// A1679 (fail closed): without any one part nothing is composed, and the routes refuse every request.
func TestModeTwoWithAPartMissingComposesNothing(t *testing.T) {
	for name, cut := range map[string]func(*proposalPartsIn){
		"no packs":         func(in *proposalPartsIn) { in.Packs = nil },
		"no recorder":      func(in *proposalPartsIn) { in.Rec = nil },
		"no record reader": func(in *proposalPartsIn) { in.Records = nil },
		"no workers":       func(in *proposalPartsIn) { in.Starter = nil },
		"no write runner":  func(in *proposalPartsIn) { in.Runner = nil },
		"no run hold":      func(in *proposalPartsIn) { in.Hold = nil },
		"no clock":         func(in *proposalPartsIn) { in.Clock = nil },
		// A2250: without the node's own capability the admission would refuse every proposal while /readyz and Mode 2 stayed up; this row is what catches its absence.
		"no own capability": func(in *proposalPartsIn) { in.Own = nil },
		"no store timeout":  func(in *proposalPartsIn) { in.Env = Env{Getenv: envMap{EnvInvestigationStartTimeoutMS: "1000"}.get} },
		"no start setting":  func(in *proposalPartsIn) { in.Env = Env{Getenv: envMap{EnvStoreTimeoutMS: "2000"}.get} },
		"a store timeout word": func(in *proposalPartsIn) {
			in.Env = Env{Getenv: envMap{EnvStoreTimeoutMS: "soon", EnvInvestigationStartTimeoutMS: "1000"}.get}
		},
		"a start setting zero": func(in *proposalPartsIn) {
			in.Env = Env{Getenv: envMap{EnvStoreTimeoutMS: "2000", EnvInvestigationStartTimeoutMS: "0"}.get}
		},
	} {
		t.Run(name, func(t *testing.T) {
			in := composeIn(t)
			cut(&in)
			if admit, run, err := composeProposalParts(in); err == nil || admit != nil || run != nil {
				t.Fatalf("composed %v %v %v", admit, run, err)
			}
		})
	}
}

// composeModeTwoEnv is the whole core's settings (fullEnv) plus Mode 2's two: a VALID SYNTHETIC settings document and an empty key-list directory.
func composeModeTwoEnv(t *testing.T) envMap {
	t.Helper()
	e := fullEnv(t)
	settings := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(settings, []byte(`{"schema_version":"1.0","label":"SYNTHETIC","agent_token_lifetime_max_s":240,"proposal_signature_freshness_window_s":40,`+
		`"proposal_signature_skew_s":10,"key_file_size_cap_bytes":65536,"max_keys":7,"max_delegations":9,"max_delegation_depth":1,"replay_retention_s":61}`), 0o600); err != nil {
		t.Fatal(err)
	}
	limits := filepath.Join(t.TempDir(), "limits.json") // SYNTHETIC test values: the real six are the deployment's (A2101, A2399)
	if err := os.WriteFile(limits, []byte(`{"agent_requests":7,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`), 0o600); err != nil {
		t.Fatal(err)
	}
	reads := filepath.Join(t.TempDir(), "reads.json") // SYNTHETIC test values
	if err := os.WriteFile(reads, []byte(`{"session_per_minute":6,"session_burst":2,"agent_per_minute":12,"agent_burst":3,"tenant_per_minute":120,"tenant_burst":9}`), 0o600); err != nil {
		t.Fatal(err)
	}
	e[EnvAgentIngressSettings], e[EnvAgentKeyListDir], e[EnvAgentEdgeLimits], e[EnvAgentReadLimits] = settings, t.TempDir(), limits, reads
	e[EnvPublicAddress] = "https://noema.synthetic.example" // SYNTHETIC (A2214)
	return e
}

// lockedSink is the core's log sink for composeProcess: the core's surfaces log from their own goroutines (the recovery surface among them) while the test
// reads what was logged, so every write and the read hold one lock (go test -race).
type lockedSink struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *lockedSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *lockedSink) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func composeProcess(t *testing.T, e envMap) (*Process, string) {
	t.Helper()
	clk := clock.NewManual(time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC))
	var sink lockedSink
	d := productionDeps()
	d.StandingStart = noStandingStart // as the whole-core test (compose_full_test.go): the tenants' logins are lazy here and cannot answer
	var log []string
	wire := d.WireTrust
	d.WireTrust = func(in trustWiringIn) (trustWired, error) { // as the whole-core test: a synthetic set stands for the bindings read from Postgres (A1195)
		w, err := wire(in)
		if err != nil {
			return w, err
		}
		w.PackSets = map[string]packset.Set{fullTenant: realSetBoundTo(t, "en-NG")}
		return w, nil
	}
	d.WorkerDial = mcWorkerDeps(&log, nil, false).WorkerDial
	p, err := newProcess(t.Context(), mcEnvOf(e), clk, ids.New(clk, nil), &sink, d)
	if p != nil && p.Close != nil {
		t.Cleanup(p.Close)
	}
	if err != nil {
		t.Fatalf("the composition stopped: %v", err)
	}
	return p, sink.String()
}

// A1679, A1684: the whole core with Mode 2's two settings composes the proposal gateway itself (the admission and the run), not a handler that refuses everything.
func TestTheWholeCoreWithModeTwosSettingsComposesTheProposalGateway(t *testing.T) {
	p, log := composeProcess(t, composeModeTwoEnv(t))
	if p.Components.Proposals == nil || strings.Contains(log, "Mode 2 is configured but not composed") {
		t.Fatalf("Mode 2 was not composed; the core's log:\n%s", log)
	}
}

// A1679 (fail closed): without Mode 2's settings the whole core composes no proposal gateway, and the mounted routes refuse every request.
func TestTheWholeCoreWithoutModeTwosSettingsComposesNoProposalGateway(t *testing.T) {
	p, _ := composeProcess(t, fullEnv(t))
	if p.Components.Proposals != nil {
		t.Fatal("a proposal gateway was composed without Mode 2's settings")
	}
}

// A1679, A1684 over HTTP, with no database: the whole core's own router serves the composed gateway behind the agent API's authentication when Mode 2's
// settings are given (a request with no agent token is the middleware's 401 CREDENTIALS_REFUSED in the agent envelope), and the handler that refuses every
// request (403) without them. The rest of a proposal's path (the Record, the intent store, Trust, the grant and the verdict) needs the database: it is
// proven in CI, not here.
func TestTheWholeCoresRouterServesTheComposedGatewayOnlyWithModeTwosSettings(t *testing.T) {
	for _, tc := range []struct {
		name  string
		env   func(*testing.T) envMap
		code  int
		class string
	}{
		{"with Mode 2's settings", composeModeTwoEnv, http.StatusUnauthorized, "CREDENTIALS_REFUSED"},
		{"without them", fullEnv, http.StatusForbidden, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := composeProcess(t, tc.env(t))
			rec := httptest.NewRecorder()
			p.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/proposals", strings.NewReader(composeProposal)))
			var env contracts.ErrorsV5AgentErrorEnvelope
			if rec.Code != tc.code || json.Unmarshal(rec.Body.Bytes(), &env) != nil || (tc.class != "" && string(env.Error.ReasonClass) != tc.class) {
				t.Fatalf("%d %s; want %d and the agent envelope", rec.Code, rec.Body, tc.code)
			}
		})
	}
}

// INV-02, INV-12: a tenant bound to a set is admitted at the schema gate of the pack of its set that built the intent, never at the legacy pack's gate.
func TestAProposalIsAdmittedAtTheGateOfThePackThatBuiltIt(t *testing.T) {
	other := strings.Replace(renamedComposePack("other"), "work.cap.move_item", "other.cap.move_item", 1)
	reg := newPackRegistry(composeParts(t, composePack, false))
	reg.tenants = map[string]map[string]tenantPack{tenA: {"other@1.0.0": {Parts: composeParts(t, other, false)}}}
	s := newComposeStores()
	ref, err := composeAdmit(t, proposalAdmission(reg, s, nil), strings.Replace(composeProposal, "work.cap.move_item", "other.cap.move_item", 1))
	if err != nil || ref != "int_SYNTH01@1" || len(s.saver.saved) != 1 || !strings.Contains(string(s.saver.saved[0].JSON), `"pack_id":"other"`) {
		t.Fatalf("admitted %q, %v, saved %d; want the bound pack's intent admitted and saved", ref, err, len(s.saver.saved))
	}
}

// INV-12: the admission's stores are the tenant's own, on its orchestrator login (the Mode 1 Interpreter's), with the store timeout; a tenant with no login has none.
func TestTheProposalStoresAreTheTenantsOwnOnItsOrchestratorLogin(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://synthetic@127.0.0.1:1/db?pool_min_conns=0") // lazy: nothing is dialled
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	app := &chain.Appender{}
	rec := &orchestratorRecorder{stores: map[string]*investigations.Store{tenA: {Pool: pool, Appender: app}}}
	saver, rej, err := proposalStores{rec: rec, timeout: 2 * time.Second}.For(tenA)
	st, okS := saver.(*intentstore.Store)
	rr, okR := rej.(*interpreter.RecordRecorder)
	if err != nil || !okS || !okR || st.Pool != pool || st.Appender != app || st.Timeout != 2*time.Second || rr.Pool != pool || rr.Appender != app || rr.Timeout != 2*time.Second {
		t.Fatalf("stores %+v %+v %v; want the tenant's intent store and recorder on its login, with the store timeout", saver, rej, err)
	}
	if s, r, err := (proposalStores{rec: rec, timeout: time.Second}).For("ten_bb"); err == nil || s != nil || r != nil {
		t.Fatal("a tenant with no login was given stores")
	}
}
