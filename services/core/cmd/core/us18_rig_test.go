package main

// TRU-07 (US-18; REQ-TRU-009, INV-03, INV-17, INV-25, EC-E16; ruling A897): the rig of the stale-confirmation story over the composed path.
// Real, over a migrated PostgreSQL: the T9 Evidence adapter as the composition builds it (the pack's profiles, rule set and mapping over sealed snapshots), the T1 to T15 intake, the
// confirmation path and its store, the Recorder with the grant issuer, the confirmation route, its continuation, the write runner, the investigation store and the composed explainer over the pack's templates.
// Doubles, because they are not under test: the Interpreter; the intake's stored-intent, capability, scope, role, candidate, ownership, reconciliation, policy and clock reads; the Planner (one
// fixed step); the facts of a write step; the confirmation terms (us18Terms, unless a test names the pack's); the Executor and Verifier, which count their calls. All data is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	evidencereconciler "github.com/Noemai-org/noema/services/core/evidence/reconciler"
	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	explainerport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/explainer"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/handoffbind"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const (
	us18User   = "usr_US18AA"
	us18Corr   = "corr_US18AA"
	us18Input  = "recev_US18AA"
	us18Inv    = "inv_US18AA"
	us18Intent = "int_US18AA"
	us18TTL    = 5 * time.Minute
)

// us18Item is one evidence item of the scenario: the source that gives it and what it says.
type us18Item struct {
	Source  string         `json:"source"`
	Payload map[string]any `json:"payload"`
}

// us18State is what the sources say at one moment and the classification the sealed snapshot of it carries.
type us18State struct {
	Classification string     `json:"classification"`
	Items          []us18Item `json:"items"`
}

// us18Pack is the pack-bound half of the story, read from testdata so that no pack name is written in Go (INV-14, A1051): the names, the evidence before the change and the evidence after it, which
// marks the original entry as undone and adds the entry that undoes it.
var us18Pack = func() (s struct {
	PackVersion    string                        `json:"pack_version"`
	Capability     string                        `json:"capability"`
	Financial      string                        `json:"financial"` // a write with a financial consequence that is not a governed one
	Target         string                        `json:"target"`
	Unit           contracts.MoneyV1CurrencyCode `json:"unit"`
	IntentNode     string                        `json:"intent_node"`
	Policy         string                        `json:"policy"`
	NoWriteOutcome string                        `json:"no_write_outcome"`
	VersionSource  string                        `json:"version_source"`
	AuthorityClass string                        `json:"authority_class"`
	Before         us18State                     `json:"before"`
	After          us18State                     `json:"after"`
}) {
	raw, err := os.ReadFile("testdata/us18_scenario.json")
	if err != nil {
		panic(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // as the payload reader decodes: an amount is a whole number, never a float
	if err := dec.Decode(&s); err != nil || len(s.Before.Items) == 0 || len(s.After.Items) == 0 {
		panic("testdata/us18_scenario.json does not hold the scenario")
	}
	// The shipped pack has no case system (A2309): the story's write is the remedy of a failed entry, and no source answers for cases.
	s.Capability = firstPackID("cap.reverse_failed_debit")
	served := shippedSources()
	for _, at := range []*us18State{&s.Before, &s.After} {
		at.Items = slices.DeleteFunc(at.Items, func(i us18Item) bool { return !served[i.Source] })
	}
	return s
}()

// shippedSources is the evidence sources of the shipped pack.
func shippedSources() map[string]bool {
	raw, err := os.ReadFile(filepath.Join(psrcPacks(), "fintech_v1.json"))
	if err != nil {
		panic(err)
	}
	var doc struct {
		Sources []struct {
			ID string `json:"source_id"`
		} `json:"evidence_sources"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Sources) == 0 {
		panic("the pack file declares no evidence source")
	}
	out := map[string]bool{}
	for _, s := range doc.Sources {
		out[s.ID] = true
	}
	return out
}

var (
	us18Session = orchestrator.Session{TenantID: confTenant, PrincipalID: us18User, Role: string(session.RoleEndUser), AuthnRef: "ses_" + strings.Repeat("a", 32), PrincipalType: "end_user", AssertedBy: "verifier"}
	us18Turn    = orchestrator.Turn{InvestigationID: us18Inv, CorrelationID: us18Corr, Text: "Log my complaint", InputReceivedRef: us18Input, RequestID: "3f2b8c1e-5d4a-4b7e-9a10-2c6d8e0f1a23"}
)

func us18Hash(seed string) string {
	sum := sha256.Sum256([]byte("us18 synthetic " + seed))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// us18World is the rig. snap is the sealed snapshot the next evidence read answers with.
type us18World struct {
	keys            *sigtest.Ring // Trust's Ed25519 stand-in: it signs what the Writer writes and the store verifies it (A2276)
	t               *testing.T
	admin           *pgxpool.Pool
	trust, evidence *pgxpool.Pool
	orchestrator    *pgxpool.Pool
	reads           *pgxpool.Pool // the tenant's one login that reads the Record
	clk             *clock.Manual
	run             *orchestrator.WriteRunner
	cont            *confirmationContinuation
	svc             *intake.Service
	rec             *orchestratorRecorder
	h               http.Handler
	iss             *edgetest.Issuer
	stores          confirmationStores
	terms           trustport.ConfirmationPolicy
	explainerDSN    string      // the explainer's own login, with its key registered
	packTextsOnly   bool        // the explainer holds the shipped pack's templates and nothing else
	remedy          *us18Remedy // nil: the story of a write that no gate governs

	mu               sync.Mutex
	snap             string
	class            string // the classification the latest sealed snapshot carries
	executed, verify int
	results          []orchestrator.Result
	failures         []error
}

func newUS18World(t *testing.T, terms trustport.ConfirmationPolicy) *us18World {
	t.Helper()
	return newUS18WorldWith(t, terms, false)
}

func newUS18WorldWith(t *testing.T, terms trustport.ConfirmationPolicy, packTextsOnly bool) *us18World {
	t.Helper()
	return newUS18WorldBuilt(t, terms, clock.NewManual(apiEpoch), nil, packTextsOnly)
}

// us18Remedy makes the write a governed remedy of an amount: the gate that asks for a person, the approver's evidence and Trust's signer for the event that records it.
type us18Remedy struct {
	amount   intake.PlanMagnitude
	gate     intake.Governed
	approval *ApprovalEvidence
	signer   grants.Signer
}

func newUS18WorldOf(t *testing.T, terms trustport.ConfirmationPolicy, clk *clock.Manual, remedy *us18Remedy) *us18World {
	t.Helper()
	return newUS18WorldBuilt(t, terms, clk, remedy, false)
}

func newUS18WorldBuilt(t *testing.T, terms trustport.ConfirmationPolicy, clk *clock.Manual, remedy *us18Remedy, packTextsOnly bool) *us18World {
	t.Helper()
	ctx := deadline(t)
	admin, dsn := migratedDatabase(t)
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic bank')`, confTenant); err != nil {
		t.Fatal(err)
	}
	w := &us18World{t: t, admin: admin, explainerDSN: us18ExplainerDSN(t, admin, dsn), clk: clk, iss: edgetest.NewIssuer(t), terms: terms, remedy: remedy, packTextsOnly: packTextsOnly,
		trust: testpg.TenantLogin(t, admin, dsn, "trust_rw", confTenant), evidence: testpg.TenantLogin(t, admin, dsn, "evidence_rw", confTenant)}
	doc := `{"schema_version":"3.0","intent_id":"` + us18Intent + `","tenant_id":"` + confTenant + `","correlation_id":"` + us18Corr + `","version":1,"status":"VALIDATED","intent_node":"` + us18Pack.IntentNode +
		`","slots":{"subject_resource":{"type":"Resource","status":"RESOLVED","resolved_ref":"` + us18Pack.Target + `"}}}`
	if _, err := admin.Exec(ctx, `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, created_at) VALUES ($1, $2, 1, $3, $4, $5, $6::jsonb, $7)`,
		confTenant, us18Intent, us18Pack.IntentNode, us18Hash("intent"), us18Corr, doc, apiEpoch.Add(-5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	gen := ids.New(w.clk, rand.New(rand.NewSource(18)))
	app := &chain.Appender{Clock: w.clk, IDs: gen, Signers: recordsig.For(t, admin, "us18", nil, us18Signers()...)}
	keys := sigtest.Synthetic("us18", "trust.ed25519.1")
	w.keys = keys                                                 // Trust's Ed25519 stand-in (SEC-20; SYNTHETIC)
	requestVerifier, err := grants.NewVerifier(keys.Authoriser()) // A2276: the store verifies the request signature the Writer puts on it
	if err != nil {
		t.Fatal(err)
	}
	w.stores = confirmationStores{confTenant: trustpg2.Requests{Pool: w.trust, IDs: gen, Events: trustpg2.RecordEvents{Appender: app}, Verifier: requestVerifier}}
	if remedy != nil {
		w.stores.signApprovals(remedy.signer)
	}
	w.orchestrator = testpg.TenantLogin(t, admin, dsn, "orchestrator_rw", confTenant)
	st := &investigations.Store{Pool: w.orchestrator, Appender: app, Inputs: us18Inputs{}}
	if _, _, err := st.Start(ctx, us18Session, investigations.StartRequest{InvestigationID: us18Inv, CorrelationID: us18Corr, InputReceivedRef: us18Input}); err != nil {
		t.Fatal(err)
	}
	rec := &orchestratorRecorder{stores: map[string]*investigations.Store{confTenant: st}}
	w.rec, w.svc = rec, w.service(app, gen)
	w.wire(rec, w.svc)
	return w
}

// service is Trust's real intake over the real Evidence, Confirmations and Recorder.
func (w *us18World) service(app *chain.Appender, gen *ids.Generator) *intake.Service {
	t := w.t
	pools := map[string]*pgxpool.Pool{confTenant: w.trust}
	in := tiIn(t)
	in.Tenants, in.Pools, in.Clock, in.Timeout = []string{confTenant}, pools, w.clk, 10*time.Second
	in.Payloads = &trustPayloads{pools: pools, maxBytes: testPayloadMax}
	ev, err := buildEvidenceInput(in)
	if err != nil || ev == nil {
		t.Fatalf("evidence %v, %v", ev, err)
	}
	asked := us18Pack.Capability
	if own, ok := w.terms.(us18OwnTerms); ok {
		asked = own.write
	}
	d := &us18Trust{intent: intake.AdmittedIntent{TenantID: confTenant, IntentID: us18Intent, Version: 1, IntentNode: us18Pack.IntentNode, IntentHash: us18Hash("intent"), CorrelationID: us18Corr, PrincipalID: us18User,
		TargetRef: us18Pack.Target, RequestedCapability: asked, View: decide.IntentView{Version: 1}}, reversed: w.reversed}
	if w.remedy != nil {
		d.remedy = &w.remedy.amount
	}
	path, err := trustport.NewConfirmationPath(trustport.ConfirmationDeps{Standing: inForce{}, Policy: w.terms, Store: confirmationStore{byTenant: map[string]latestReader{confTenant: w.stores[confTenant]}}, Planner: d, Clock: w.clk})
	if err != nil {
		t.Fatal(err)
	}
	logins, err := trustpg.NewPools(pools)
	if err != nil {
		t.Fatal(err)
	}
	snaps, err := trustport.NewSealedSnapshots(txLogins{logins}, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := trustport.NewSealedFacts(trustport.SealedFactsConfig{Snapshots: snaps, PolicyID: us18Pack.Policy, Steps: us18Steps{}, Facts: us18ItemFacts(t, in)})
	if err != nil {
		t.Fatal(err)
	}
	gate, err := modeGateWith(decPack(t), w.clk, heldCustody(t, w.admin, confTenant)) // A2017: a real tenant's GOVERNED stands only on a held key custody
	if err != nil {
		t.Fatal(err)
	}
	if w.reads == nil { // a test that builds the service again keeps the one login
		w.reads = testpg.TenantLogin(t, w.admin, w.admin.Config().ConnString(), "record_read", confTenant)
	}
	freezes := trustport.NewFreezeRow(trustport.FreezeRowConfig{Begin: us18Begin{w.trust}, Reads: func(string) chain.Queryer { return w.reads }, Appender: app})
	rec, err := trustport.NewRecorderAdapter(trustport.RecorderConfig{RateLimits: &rateLimitsStub{}, Freezes: freezes, Begin: us18Begin{w.trust}, HandoffModes: gate, Handoffs: handoffbind.Binder{}, Facts: facts, Signer: w.keys, Appender: app, Clock: w.clk, IDs: gen, Entropy: rand.New(rand.NewSource(7)),
		GrantLifetime: 10 * time.Minute, RecordLifetime: 15 * time.Minute, ConfirmationTTLCeiling: 10 * time.Minute, TxTimeout: 20 * time.Second, Reserver: &exposure.Meter{Rec: app}})
	if err != nil {
		t.Fatal(err)
	}
	svc := &intake.Service{PackVersion: us18Pack.PackVersion, Clock: w.clk, Runnable: d, Ports: intake.Ports{Intents: d, Writes: d, Capabilities: d, Scope: d, Authority: d, Candidates: d, Ownership: d, Evidence: ev,
		Reconciler: d, Policies: d, Clocks: d, Confirmations: path, Planner: d, Recorder: rec, Dispatches: d}}
	if w.remedy != nil {
		svc.Governed = w.remedy.gate
	}
	return svc
}

// us18ItemFacts is the mapped facts of an evidence item, from the pack's rule set and mapping: what the Evidence adapter digests, so the Recorder recomputes the same digest.
func us18ItemFacts(t *testing.T, in trustInputsIn) trustport.ItemFacts {
	t.Helper()
	payloads, err := buildScreenedPayloads(in.Payloads, in.Screen)
	if err != nil {
		t.Fatal(err)
	}
	r, err := evidencereconciler.New(evidencereconciler.Config{RuleSet: in.RuleSet, Mapping: in.Mapping, Payloads: payloads, Clock: in.Clock})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// wire builds the runner, the continuation and the route over the service.
func (w *us18World) wire(rec *orchestratorRecorder, svc *intake.Service) {
	t := w.t
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	trust := trustport.Port{Evaluator: svc, Intents: svc.Ports.Intents, Records: us18NoRecords{}, Stopped: func(outcome, at string, reasons []string, cause error) {
		t.Logf("Trust recorded no decision: %s at %s %v: %v", outcome, at, reasons, cause)
	}}
	w.run, err = orchestrator.NewWriteRunner(&orchestrator.Machine{Table: tab},
		orchestrator.Ports{Interpreter: w, Evidence: w, Trust: trust, Explainer: w.explainer(), Recorder: rec, Admissions: us18Admissions{}},
		orchestrator.WritePorts{Executor: w, Verifier: w, Journal: us18Journal{}, Bindings: us18NoBindings{}}, orchestrator.WriteConfig{MaxDispatchesPerKey: orchestrator.PERDMaxDispatchesPerKey})
	if err != nil {
		t.Fatal(err)
	}
	w.cont, err = newConfirmationContinuation(context.Background(), w.stores, tenantWaiting{rec}, us18Admissions{}, w, time.Minute, func(_ string, err error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.failures = append(w.failures, err)
	})
	if err != nil {
		t.Fatal(err)
	}
	e := sessionEnv(t, w.iss)
	e[edge.EnvTenants] = confTenant
	cfg := confirmationRouteConfig{Standing: inForce{}, Requests: kindStores{confirmationStores: w.stores, Timeout: 10 * time.Second}, Answers: w.stores, // A1678: the route reads the requester's kind, as compose_confirmations.go wires it
		Clock: w.clk, Timeout: 10 * time.Second, Continue: w.cont.Continue}
	if w.remedy != nil {
		cfg.Evidence = w.remedy.approval
	}
	if w.h, err = edge.Load(e.get, os.ReadFile, w.clk, ids.New(w.clk, nil), []edge.Route{confirmationRoute(cfg)}); err != nil || w.h == nil {
		t.Fatalf("edge: %v, %v", w.h, err)
	}
}

// us18Texts are the texts the shipped pack does not hold yet (testdata/us18_texts.json): the packet texts of its confirmed write and the sentence of a refused late confirmation.
var us18Texts = func() (s struct {
	Confirmed json.RawMessage            `json:"confirmed"`
	Templates map[string]json.RawMessage `json:"templates"`
}) {
	raw, err := os.ReadFile("testdata/us18_texts.json")
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(raw, &s); err != nil || len(s.Confirmed) == 0 || len(s.Templates) == 0 {
		panic("testdata/us18_texts.json does not hold the texts")
	}
	return s
}()

// us18OwnTerms is the confirmation a pack's own rule asks for, and the write the rule names. No rule of the shipped pack asks for one (A2309), so the pack is the one with work items.
type us18OwnTerms struct {
	trustport.ConfirmationPolicy
	write string
}

// us18Labels is that pack's own packet labels file with the test texts of its confirmed write.
func us18Labels(t *testing.T) []byte {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(workItemsVerified(t).PacketLabels, &doc); err != nil {
		t.Fatal(err)
	}
	doc["confirmed"] = us18Texts.Confirmed
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// us18Templates is the pack's own templates with the test sentence of a refused late confirmation added.
func us18Templates(limits map[string][]byte) func(Env) (explanation.Templates, map[string][]string, error) {
	return func(env Env) (explanation.Templates, map[string][]string, error) {
		own, forbidden, err := packTemplates(env)
		if err != nil {
			return own, nil, err
		}
		limit, err := maskingLimitsOfFiles(limits)
		if err != nil {
			return own, nil, err
		}
		// The pack may word the refusal itself: then its own sentence is the one shown.
		add := maps.Clone(us18Texts.Templates)
		for _, key := range own.Keys("en-NG") {
			delete(add, key)
		}
		if len(add) == 0 {
			return own.WithMaskingLimits(limit), forbidden, nil
		}
		raw, err := json.Marshal(add)
		if err != nil {
			return own, nil, err
		}
		added, err := explanation.ParseTemplates(map[string][]byte{"en-NG": raw})
		if err != nil {
			return own, nil, err
		}
		all, err := own.WithMaskingLimits(limit).Merge(added)
		return all, forbidden, err
	}
}

// us18WithoutTexts is the pack's own templates without the sentence of a refused late confirmation: a pack that does not word it.
func us18WithoutTexts(limits map[string][]byte) func(Env) (explanation.Templates, map[string][]string, error) {
	return shippedTexts(limits, func(texts map[string]string) {
		maps.DeleteFunc(texts, func(key, _ string) bool {
			for k := range us18Texts.Templates {
				if key == k || strings.HasPrefix(key, k+"/") {
					return true
				}
			}
			return false
		})
	})
}

// shippedTexts is the pack's own templates after change, under the pack's masking limits.
func shippedTexts(limits map[string][]byte, change func(map[string]string)) func(Env) (explanation.Templates, map[string][]string, error) {
	return func(env Env) (explanation.Templates, map[string][]string, error) {
		own, forbidden, err := packTemplates(env)
		if err != nil {
			return own, nil, err
		}
		limit, err := maskingLimitsOfFiles(limits)
		if err != nil {
			return own, nil, err
		}
		raw, err := os.ReadFile("../../../../packs/fintech/templates/en-NG.json")
		if err != nil {
			return own, nil, err
		}
		if raw, err = textsChanged(raw, change); err != nil {
			return own, nil, err
		}
		left, err := explanation.ParseTemplates(map[string][]byte{"en-NG": raw})
		return left.WithMaskingLimits(limit), forbidden, err
	}
}

func textsChanged(raw []byte, change func(map[string]string)) ([]byte, error) {
	var texts map[string]string
	if err := json.Unmarshal(raw, &texts); err != nil {
		return nil, err
	}
	change(texts)
	return json.Marshal(texts)
}

// withoutTexts is the pack's members without the texts of the keys: a pack that has no words for them yet.
func withoutTexts(t *testing.T, p packload.Pack, keys ...string) map[string][]byte {
	t.Helper()
	out := membersOf(p)
	for name, raw := range out {
		if !strings.HasSuffix(name, "/en-NG.json") {
			continue
		}
		var err error
		if out[name], err = textsChanged(raw, func(texts map[string]string) {
			for _, k := range keys {
				delete(texts, k)
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// us18Signers are the identities the test aid makes keys for: all but the explainer's, whose key the composed explainer loads from its own file.
func us18Signers() []string {
	return slices.DeleteFunc(slices.Clone(recordsig.Identities), func(id string) bool { return id == explainerIdentity })
}

// us18ExplainerDSN registers the public half of the explainer's synthetic key file and gives the connection text of a login that may only write that identity's events.
func us18ExplainerDSN(t *testing.T, admin *pgxpool.Pool, dsn string) string {
	t.Helper()
	seed, err := hex.DecodeString(aSeed)
	if err != nil {
		t.Fatal(err)
	}
	pub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	if _, err := admin.Exec(deadline(t), `SELECT key_register($1, 1, $2)`, explainerIdentity, []byte(pub)); err != nil {
		t.Fatal(err)
	}
	return testpg.EmitterLogin(t, admin, dsn, confTenant, explainerIdentity).Config().ConnString()
}

// us18Subject answers the read of the story's target, so that a sentence of the pack that names it has its facts (A1641). SYNTHETIC values.
type us18Subject struct{}

func (us18Subject) Resolved(_ context.Context, tenant string, ref contracts.CommonV1ResourceRef) (factsource.CandidateItem, bool, error) {
	if string(ref) != us18Pack.Target {
		return factsource.CandidateItem{}, false, nil
	}
	c := fieldstest.V3(contracts.CandidatesResponseV2Candidate{CandidateId: "cand_us18", ResourceRef: ref, AmountMinor: 2000000, Currency: us18Pack.Unit, OccurredAt: "2026-12-01T09:42:00Z", CounterpartyRef: "cp_1", AccountLast4: "4321",
		Direction: contracts.CandidatesResponseV2CandidateDirectionOUTGOING})
	return factsource.CandidateItem{TenantID: tenant, Candidate: c, Status: contracts.EnumsV1FactStatusKNOWN, ReadAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), SourceLabel: "SYNTHETIC"}, true, nil
}

// explainer is the composed explainer over the pack's own templates and the tenant's real Trust rows.
func (w *us18World) explainer() orchestrator.Explainer {
	e := explainerSettingsFor(w.t)
	e[EnvExplainerNoWriteOutcome] = us18Pack.NoWriteOutcome
	if err := os.Remove(filepath.Join(e[EnvExplainerDSNDir], confTenant)); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e[EnvExplainerDSNDir], confTenant), []byte(w.explainerDSN+"\n"), 0o400); err != nil {
		w.t.Fatal(err)
	}
	in := explainerInput(w.t, e)
	in.IDs = ids.New(w.clk, rand.New(rand.NewSource(19)))
	in.TrustLogins = map[string]*pgxpool.Pool{confTenant: w.trust}
	in.Seams.Candidates, in.Seams.Facts = us18Subject{}, factsFromVerified(func(Env) (packload.Pack, error) { return tiVerified(w.t), nil }) // the pack's own facts
	in.Seams.Templates = us18Templates(tiVerified(w.t).Limits)
	if w.packTextsOnly {
		in.Seams.Templates = us18WithoutTexts(tiVerified(w.t).Limits)
	}
	ex, gaps, closer, err := buildExplainer(context.Background(), in)
	if err != nil || ex == nil || len(gaps) > 0 {
		w.t.Fatalf("explainer %v, gaps %v, %v", ex, gaps, err)
	}
	w.t.Cleanup(closer)
	return explainerport.Port{Explainer: ex}
}

// seal stores one snapshot of the sources the pack's trust profile requires, as the tenant's own logins, and makes it the one the next evidence read answers with.
func (w *us18World) seal(id string, state us18State) {
	t := w.t
	t.Helper()
	ctx := deadline(t)
	at := w.clk.Now().Add(-10 * time.Second)
	var evIDs []string
	var pairs []snapshot.Pair
	for i, s := range state.Items {
		canon, err := crypto.CanonicalJSON(s.Payload)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(canon)
		hash := "sha256:" + hex.EncodeToString(sum[:])
		raw, _ := json.Marshal(s.Payload)
		ev := "evr_" + id + string(rune('a'+i))
		if _, err := w.evidence.Exec(ctx, `INSERT INTO evidence_payload (payload_ref, tenant_id, json, raw_hash, sensitivity, created_at) VALUES ($1, $2, $3::jsonb, $4, 'S2_internal', $5)`, "pay_"+ev, confTenant, string(raw), hash, at); err != nil {
			t.Fatal(err)
		}
		if _, err := w.evidence.Exec(ctx, `INSERT INTO evidence_item (evidence_id, tenant_id, correlation_id, source, source_record_id, read_by, read_at, effective_at, freshness_sla_seconds, authority_class,
			resource_scope, principal_scope, sensitivity, fact_status, payload_hash, payload_ref, created_at)
			VALUES ($1, $2, $3, $4, 'rec-' || $4, 'TRUST', $5, $5, 600, $8, 'res_synthetic', 'prn_synthetic', 'S2_internal', 'KNOWN', $6, $7, $5)`,
			ev, confTenant, us18Corr, s.Source, at, hash, "pay_"+ev, us18Pack.AuthorityClass); err != nil {
			t.Fatal(err)
		}
		evIDs, pairs = append(evIDs, ev), append(pairs, snapshot.Pair{EvidenceID: ev, PayloadHash: hash})
	}
	sort.Strings(evIDs)
	set, err := snapshot.SetHash(pairs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.trust.Exec(ctx, `INSERT INTO context_snapshot (snapshot_id, tenant_id, correlation_id, evidence_ids, reconciliation_id, reconciliation_classification, evidence_set_hash, sealed_at)
		VALUES ($1, $2, $3, $4, 'rec_synthetic', $7, $5, $6)`, "evs_"+id, confTenant, us18Corr, evIDs, set, w.clk.Now(), state.Classification); err != nil {
		t.Fatal(err)
	}
	w.mu.Lock()
	w.snap, w.class = "evs_"+id, state.Classification
	w.mu.Unlock()
}

// reversed says whether the latest sealed snapshot shows that the original was undone.
func (w *us18World) reversed() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.class == us18Pack.After.Classification
}

func (w *us18World) count(q string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.admin.QueryRow(deadline(w.t), q, args...).Scan(&n); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
	return n
}

func (w *us18World) events(kind string) int {
	w.t.Helper()
	return w.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = $2`, confTenant, kind)
}

// The runner's ports the rig plays itself.

func (w *us18World) Interpret(context.Context, orchestrator.Session, orchestrator.Turn) (orchestrator.Interpretation, error) {
	return orchestrator.Interpretation{Kind: orchestrator.Admitted, IntentRef: us18Intent + "@1"}, nil
}

func (w *us18World) Read(context.Context, orchestrator.Session, string) (orchestrator.EvidenceRef, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return orchestrator.EvidenceRef{SnapshotID: w.snap}, nil
}

// errUS18Executed ends a run that reached the Executor: the rig has no target, and the call is counted.
var errUS18Executed = errors.New("the rig's Executor was called")

func (w *us18World) Execute(context.Context, orchestrator.Session, string) (orchestrator.Receipt, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.executed++
	return orchestrator.Receipt{}, errUS18Executed
}

func (w *us18World) Verify(context.Context, orchestrator.Session, string, string) (contracts.EnumsV1Verdict, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.verify++
	return "", errors.New("the rig has no target")
}

// ContinueAfterConfirmation is the real runner's, with its result kept: the continuation drops it.
func (w *us18World) ContinueAfterConfirmation(ctx context.Context, s orchestrator.Session, t orchestrator.Turn, inv orchestrator.Investigation, ref string) (orchestrator.Result, error) {
	res, err := w.run.ContinueAfterConfirmation(ctx, s, t, inv, ref)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.results = append(w.results, res)
	return res, err
}
