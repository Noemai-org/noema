package main

// US-13 (REQ-RES-005, REQ-API-008; AGENT-12): the world of us13_pending_wait_test.go. Real: a migrated PostgreSQL with one login per role and the Record chain; the stand-in's own binary as the source, whose state
// the test changes through its control listener; the case target's own binary behind the case read; the Evidence adapter, its classifier, Trust's reconciler, evidence and recorder as the composition builds them;
// the write runner, the wait's continuation, the notice puller and the explainer over the pack's texts. Doubles: the Interpreter (an admitted intent), the gates US-13 does not exercise, the policy (it permits an
// answer) and the relay. The Executor and the Verifier fail the test when they are called. The two mapping rows and the marker's seconds are SYNTHETIC values in a copy of the pack's files. All data is SYNTHETIC.

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	"github.com/Noemai-org/noema/services/core/evidence/notices"
	evidencereconciler "github.com/Noemai-org/noema/services/core/evidence/reconciler"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	explainerport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/explainer"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/handoffbind"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

// us13Words is testdata/us13_scenario.json.
type us13Words struct {
	Transaction   string           `json:"transaction"`
	Statuses      string           `json:"status_collection"`
	StatusField   string           `json:"status_field"`
	StatusBefore  string           `json:"status_before"`
	StatusAfter   string           `json:"status_after"`
	Entries       string           `json:"entries_collection"`
	OriginalAfter string           `json:"original_status_after"`
	UndoType      string           `json:"undo_entry_type"`
	UndoStatus    string           `json:"undo_entry_status"`
	Pending       string           `json:"pending_entity"`
	WaitSeconds   int64            `json:"wait_seconds"`
	Class         string           `json:"classification"`
	Reason        string           `json:"reason_code"`
	NoticeSource  string           `json:"notice_source"`
	NoticeType    string           `json:"notice_type"`
	NoticeMember  string           `json:"notice_member"`
	Cites         string           `json:"cites"`
	Minor         int64            `json:"minor"`
	Unit          string           `json:"unit"`
	MappingRows   []map[string]any `json:"mapping_rows"`
	AmountField   string           `json:"amount_field"`
	RuleAfter     string           `json:"unconfirmed_after"`
	Rule          map[string]any   `json:"unconfirmed_rule"`
}

func us13Load(t *testing.T) (w us13Words) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "us13_scenario.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &w); err != nil || len(w.MappingRows) == 0 {
		t.Fatalf("the scenario: %v", err)
	}
	return w
}

// us13Trust is us18Trust for an intent that asks for an answer and no write: the policy permits it.
type us13Trust struct{ *us18Trust }

func (us13Trust) NeedsWrite(context.Context, intake.AdmittedIntent) (bool, error) { return false, nil }
func (us13Trust) Requested(context.Context, intake.AdmittedIntent) (intake.Capability, bool, error) {
	return intake.Capability{}, false, nil
}
func (us13Trust) LatestVersion(context.Context, string, string) (int, error) { return 2, nil }
func (us13Trust) Evaluate(context.Context, intake.PolicyQuery) (intake.PolicyEvaluation, error) {
	return intake.PolicyEvaluation{Effect: policy.Permit, PermitMatched: true, Rules: []decide.PolicyRuleVersion{{RuleID: us18Pack.Policy + ".synthetic_answer", PolicyID: us18Pack.Policy, Version: "3.1"}},
		Versions: []decide.PolicyVersionRef{{PolicyID: us18Pack.Policy, Version: "3.1"}}}, nil
}
func (us13Trust) Status(context.Context, intake.AdmittedIntent, intake.FreshBinding) (intake.Confirmation, error) {
	return intake.Confirmation{Status: intake.ConfirmationNotRequired}, nil
}
func (us13Trust) Plan(context.Context, intake.PlanRequest) (intake.Plan, error) {
	return intake.Plan{Hash: us18Hash("plan")}, nil // of a read: no step
}
func (us13Trust) Runnable(context.Context, intake.RunnableQuery) ([]string, error) { return nil, nil }

// us13Interpreter gives the admitted intent, whose subject is resolved.
type us13Interpreter struct{}

func (us13Interpreter) Interpret(context.Context, orchestrator.Session, orchestrator.Turn) (orchestrator.Interpretation, error) {
	return orchestrator.Interpretation{Kind: orchestrator.Admitted, IntentRef: ansIntent + "@2"}, nil
}

type us13World struct {
	*wtWorld
	words   us13Words
	source  *us13Source
	subject string
}

func newUS13World(t *testing.T, waits bool) *us13World {
	t.Helper()
	w := &us13World{wtWorld: &wtWorld{resWorld: newResWorld(t), relay: &wtRelay{}, failed: &fupFailures{}}, words: us13Load(t)}
	w.subject = w.kind + ":" + w.words.Transaction
	w.names(w.subject)
	w.resolve()
	w.source = us13StartSource(t, w.clk.Now(), w.words)

	in := w.packed(waits)
	signers := recordsig.Local("amb05", recordsig.Local("amb02", nil, "core-trust"), "core-evidence") // the keys the worlds below registered
	gen := ids.New(w.clk, rand.New(rand.NewSource(13)))
	w.c.Ports.Evidence = w.evidenceAdapter(in, signers, gen)
	svc := w.service(in, &chain.Appender{Clock: w.clk, IDs: gen, Signers: signers}, gen)
	w.c.Ports.Trust = trustport.Port{Evaluator: svc, Intents: svc.Ports.Intents, Records: us18NoRecords{}, Stopped: func(outcome, at string, reasons []string, cause error) {
		w.t.Logf("Trust recorded no decision: %s at %s %v: %v", outcome, at, reasons, cause)
	}}
	w.c.Ports.Interpreter, w.c.Ports.Explainer = us13Interpreter{}, w.explains()
	never := resNever{t}
	run, err := buildSurfaceRunner(w.c, orchestrator.WritePorts{Executor: never, Verifier: never, Journal: never, Bindings: never})
	if err != nil || run == nil {
		t.Fatalf("runner %v, %v", run, err)
	}
	w.resWorld.runner = run
	w.wtWorld.runner = &wtRunner{}
	w.start()
	return w
}

// start is a start of the process: the continuation of the waits over the real runner, and its puller.
func (w *us13World) start() {
	w.t.Helper()
	w.cont = w.process()
	w.cont.runner = w.resWorld.runner
	w.puller = w.pull(w.cont)
	w.puller.sources = notices.Sources{w.words.NoticeSource: {Source: w.words.NoticeSource, TenantID: clzTenant, SubjectMember: w.words.NoticeMember, SubjectKind: w.kind}}
}

// resolve puts the subject into the stored intent, where the Evidence adapter reads it, and gives the version a hash of its own, as every admitted version has.
func (w *us13World) resolve() {
	w.t.Helper()
	for _, q := range []string{`ALTER TABLE admitted_intent DISABLE TRIGGER USER`,
		`UPDATE admitted_intent SET json = jsonb_set(json, '{slots,subject_resource}', jsonb_build_object('type', 'Resource', 'status', 'RESOLVED', 'resolved_ref', subject_ref)), created_at = '2026-12-09T08:59:30Z', intent_hash = '` + us18Hash("us13 version 2") + `' WHERE version = 2`,
		`ALTER TABLE admitted_intent ENABLE TRIGGER USER`} {
		if _, err := w.admin.Exec(clzCtx(w.t), q); err != nil {
			w.t.Fatal(err)
		}
	}
}

// packed is the pack's own files with the SYNTHETIC rows and seconds in a copy of them.
func (w *us13World) packed(waits bool) trustInputsIn {
	w.t.Helper()
	in := tiIn(w.t)
	edit := func(raw []byte, change func(doc map[string]any)) []byte {
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			w.t.Fatal(err)
		}
		change(doc)
		out, err := json.Marshal(doc)
		if err != nil {
			w.t.Fatal(err)
		}
		return out
	}
	in.Verified.EvidenceMapping = edit(in.Verified.EvidenceMapping, func(doc map[string]any) {
		for _, row := range w.words.MappingRows {
			doc["rows"] = lacking(doc["rows"].([]any), row, "entity", "source")
		}
	})
	in.Verified.ReconRules = edit(in.Verified.ReconRules, func(doc map[string]any) {
		doc["rules"] = lackingAfter(w.t, doc["rules"].([]any), w.words.RuleAfter, w.words.Rule)
		for _, m := range doc["pending_markers"].([]any) {
			if e := m.(map[string]any); e["entity"] == w.words.Pending {
				if e["wait_seconds"] = w.words.WaitSeconds; !waits {
					delete(e, "wait_seconds")
				}
			}
		}
	})
	named := false
	for name, raw := range in.Verified.Limits {
		in.Verified.Limits[name] = edit(raw, func(doc map[string]any) {
			if reasons, ok := doc["escalation_reasons"].([]any); ok {
				doc["escalation_reasons"], named = lacking(reasons, map[string]any{"classification": w.words.Class, "reason_code": w.words.Reason}, "classification"), true
			}
		})
	}
	if !named {
		w.t.Fatal("the pack's limits name no escalation reasons")
	}
	in.RuleSet, in.Mapping = tiParts(w.t, in.Verified)
	in.Tenants, in.Pools, in.Clock, in.Timeout, in.ReconcileTimeout = []string{clzTenant}, map[string]*pgxpool.Pool{clzTenant: w.trust[clzTenant]}, w.clk, 10*time.Second, 10*time.Second
	most, err := strconv.ParseInt(benchCoreSettings(w.t)[EnvPayloadMaxBytes], 10, 64)
	if err != nil {
		w.t.Fatal(err)
	}
	in.Payloads = &trustPayloads{pools: in.Pools, maxBytes: most}
	return in
}

// lacking adds the row when no row has the same keys: once the pack holds a row of its own, that one is what is tested.
func lacking(rows []any, row map[string]any, keys ...string) []any {
	for _, r := range rows {
		same := true
		for _, k := range keys {
			same = same && r.(map[string]any)[k] == row[k]
		}
		if same {
			return rows
		}
	}
	return append(rows, row)
}

// lackingAfter is lacking for a rule, whose place counts: it goes right after the rule named.
func lackingAfter(t *testing.T, rules []any, after string, rule map[string]any) []any {
	t.Helper()
	if len(lacking(rules, rule, "id")) == len(rules) {
		return rules
	}
	i := slices.IndexFunc(rules, func(r any) bool { return r.(map[string]any)["id"] == after })
	if i < 0 {
		t.Fatalf("no rule %s", after)
	}
	return slices.Insert(slices.Clone(rules), i+1, any(rule))
}

func (w *us13World) evidenceAdapter(in trustInputsIn, signers map[string]chain.Signer, gen *ids.Generator) orchestrator.Evidence {
	t := w.t
	t.Helper()
	bench, set := benchCoreSettings(t), envMap{}
	for k, v := range bench {
		if strings.HasPrefix(k, "NOEMA_EVIDENCE_") || k == EnvReadTimeoutMS || k == EnvTrustDBTimeout {
			set[k] = v
		}
	}
	cases := g2pStartTarget(t)
	set[caseread.EnvURL], set[caseread.EnvReadTokenFile] = cases.URL, cases.TokenFile
	for k, v := range w.source.settings {
		set[k] = v
	}
	payloads, err := buildScreenedPayloads(in.Payloads, in.Screen)
	if err != nil {
		t.Fatal(err)
	}
	classifier, err := evidencereconciler.New(evidencereconciler.Config{RuleSet: in.RuleSet, Mapping: in.Mapping, Payloads: payloads, Clock: w.clk})
	if err != nil {
		t.Fatal(err)
	}
	c := &Components{Understanding: UnderstandingParts{SealTimeout: 5 * time.Second}}
	if c.EvidenceSettings, c.EvidenceUnbuilt, err = buildEvidenceAdapterSettings(set.get); err != nil {
		t.Fatal(err)
	}
	circuits, err := circuitLimitsOf([]*trustpack.Pack{capPack(t)}) // CAP-01: the pack names the circuit of each source's read
	if err != nil {
		t.Fatal(err)
	}
	logins := map[string]*pgxpool.Pool{clzTenant: w.ev.build.Pool}
	rec := perTenant(logins, &chain.Appender{Clock: w.clk, IDs: gen, Signers: signers}, 5*time.Second)
	if err := composeEvidenceAdapters(Env{Getenv: set.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}, w.clk, gen, rec,
		evidenceFromTrust{Signer: signers[trustRecordIdentity], Classifier: classifier, Logins: in.Pools, Pack: in.Pack.PackBytes(), Circuits: circuits}, c); err != nil {
		t.Fatal(err)
	}
	if len(c.EvidenceUnbuilt) > 0 || c.Ports.Evidence == nil {
		t.Fatalf("the composition left the Evidence adapter out: %v", c.EvidenceUnbuilt)
	}
	return c.Ports.Evidence
}

// service is Trust's intake over the composed Evidence input, Reconciler and Recorder.
func (w *us13World) service(in trustInputsIn, app *chain.Appender, gen *ids.Generator) *intake.Service {
	t := w.t
	t.Helper()
	ev, err := buildEvidenceInput(in)
	if err != nil || ev == nil {
		t.Fatalf("evidence %v, %v", ev, err)
	}
	reconciler, err := buildReconcilerInput(in)
	if err != nil || reconciler == nil {
		t.Fatalf("reconciler %v, %v", reconciler, err)
	}
	d := us13Trust{&us18Trust{intent: intake.AdmittedIntent{TenantID: clzTenant, IntentID: ansIntent, Version: 2, IntentNode: us18Pack.IntentNode, IntentHash: w.intentHash(), CorrelationID: ansCorr, PrincipalID: clzUser,
		TargetRef: w.subject, View: decide.IntentView{Version: 2}}}}
	logins, err := trustpg.NewPools(in.Pools)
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
	plan, err := trustpack.EscalationSetFromPack(in.Pack, benchCoreSettings(t)[EnvTrustEscalationGraph])
	if err != nil {
		t.Fatal(err)
	}
	gate, err := modeGateOf(decPack(t), w.clk)
	if err != nil {
		t.Fatal(err)
	}
	freezes := trustport.NewFreezeRow(trustport.FreezeRowConfig{Begin: trustBegin(in.Pools), Reads: recordReadsOf(w.c.Records), Appender: app})
	rec, err := trustport.NewRecorderAdapter(trustport.RecorderConfig{RateLimits: &rateLimitsStub{}, Freezes: freezes, HandoffModes: gate, Handoffs: handoffbind.Binder{}, Begin: trustBegin(in.Pools), Facts: facts, Signer: twKeys(t), Appender: app, Clock: w.clk, IDs: gen, Entropy: rand.New(rand.NewSource(7)), Escalation: plan,
		GrantLifetime: 10 * time.Minute, RecordLifetime: 15 * time.Minute, ConfirmationTTLCeiling: 10 * time.Minute, TxTimeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return &intake.Service{PackVersion: us18Pack.PackVersion, Clock: w.clk, Runnable: d, Ports: intake.Ports{Intents: d, Writes: d, Capabilities: d, Scope: d, Authority: d, Candidates: d, Ownership: d, Evidence: ev,
		Reconciler: reconciler, Policies: d, Clocks: d, Confirmations: d, Planner: d, Recorder: rec, Dispatches: d}}
}

func (w *us13World) intentHash() (h string) {
	w.t.Helper()
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT intent_hash FROM admitted_intent WHERE tenant_id = $1 AND intent_id = $2 AND version = 2`, clzTenant, ansIntent).Scan(&h); err != nil {
		w.t.Fatal(err)
	}
	return h
}

// advance moves the simulated time of the core and of the source together.
func (w *us13World) advance(d time.Duration) {
	w.t.Helper()
	w.clk.Advance(d)
	w.source.put(w.t, http.MethodPost, "/control/v1/clock/advance", map[string]any{"by": "PT" + strings.ToUpper(d.String())})
}

// explains is the composed explainer over the pack's texts and the tenant's own rows; the movement it names is one SYNTHETIC candidate.
func (w *us13World) explains() orchestrator.Explainer {
	t := w.t
	t.Helper()
	e := explainerSettingsFor(t)
	e[EnvExplainerNoWriteOutcome] = us18Pack.NoWriteOutcome
	seed, err := hex.DecodeString(aSeed)
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	if _, err := w.admin.Exec(clzCtx(t), `SELECT key_register($1, 1, $2)`, explainerIdentity, []byte(pub)); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(e[EnvExplainerDSNDir], clzTenant)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(testpg.EmitterLogin(t, w.admin, w.dsn, clzTenant, explainerIdentity).Config().ConnString()+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	in := explainerInput(t, e)
	in.Clock, in.IDs, in.TrustLogins = w.clk, ids.New(w.clk, rand.New(rand.NewSource(19))), map[string]*pgxpool.Pool{clzTenant: w.trust[clzTenant]}
	verified := func(Env) (packload.Pack, error) { return tiVerified(t), nil }
	in.Seams.Facts, in.Seams.Templates = factsFromVerified(verified), templatesFromVerified(verified)
	in.Seams.Candidates = us13Candidate{words: w.words, at: w.clk.Now()}
	ex, gaps, closer, err := buildExplainer(context.Background(), in)
	if err != nil || ex == nil || len(gaps) > 0 {
		t.Fatalf("explainer %v, gaps %v, %v", ex, gaps, err)
	}
	t.Cleanup(closer)
	return explainerport.Port{Explainer: ex}
}

// us13Candidate is the movement the explanation names, as the candidates read gives it.
type us13Candidate struct {
	words us13Words
	at    time.Time
}

func (c us13Candidate) Resolved(_ context.Context, tenant string, ref contracts.CommonV1ResourceRef) (factsource.CandidateItem, bool, error) {
	return factsource.CandidateItem{TenantID: tenant, Status: contracts.EnumsV1FactStatusKNOWN, ReadAt: c.at, SourceLabel: "synthetic",
		Candidate: fieldstest.V3(contracts.CandidatesResponseV2Candidate{CandidateId: "cand_synth0001", ResourceRef: ref, AmountMinor: contracts.MoneyV1MinorAmount(c.words.Minor), Currency: contracts.MoneyV1CurrencyCode(c.words.Unit),
			OccurredAt: "2026-12-09T08:42:00Z", CounterpartyRef: "cp_1", RecipientMatch: contracts.CandidatesResponseV2CandidateRecipientMatch{Numerator: 0, Denominator: 1}, AccountLast4: "4321",
			Direction: contracts.CandidatesResponseV2CandidateDirectionOUTGOING})}, true, nil
}
