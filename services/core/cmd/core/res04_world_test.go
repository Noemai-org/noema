package main

// RES-04 (REQ-RES-004; US-13; INV-03, INV-17, INV-19): the stack of the compensation tests. Real: a migrated PostgreSQL with one login per power role; the stand-in's own binary as the source
// of evidence and the case target's own binary as the target of the writes; the Evidence adapter as buildEvidenceAdapters composes it, with the pack's rule set; the Execution side as
// buildExecutionSide composes it. A compensation is an entry of the target's own type for one, loaded into the stand-in through its control listener: the target's own state, never a mocked answer (AGENT-12). A stand-in plays
// Trust (g2pTrust), which is not under test. The pack ships no mapping row that reads a compensation, so the tests add one to a copy of the mapping in memory. The raw words are data, in testdata/res04_compensation.json. All data is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/injection"
	evidencereconciler "github.com/Noemai-org/noema/services/core/evidence/reconciler"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
)

const (
	r4Bench       = "synthetic-res04-bench-token-not-a-secret-01"
	r4Principal   = "usr_100"
	r4TokenAtSeal = "1" // the target's version that the grant's evidence was sealed at
)

var (
	r4BuildOnce sync.Once
	r4Bin       string
	r4BuildErr  error
)

// r4Source is one running stand-in: its data URL, the two credential files the core reads, and the control URL the bench loads it through.
type r4Source struct {
	URL, TokenFile, KeyFile, control string
	doc                              map[string]any
}

func r4StartSource(t *testing.T, start time.Time) *r4Source {
	t.Helper()
	module := filepath.Join(rcvRepoRoot(), "synthetic", "standin")
	r4BuildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "res04-source-")
		if err != nil {
			r4BuildErr = err
			return
		}
		r4Bin = filepath.Join(dir, "standin")
		build := exec.Command("go", "build", "-o", r4Bin, "./cmd/standin")
		build.Dir = module
		if out, err := build.CombinedOutput(); err != nil {
			r4BuildErr = err
			t.Logf("build: %s", out)
		}
	})
	if r4BuildErr != nil {
		t.Fatal(r4BuildErr)
	}
	dir := t.TempDir()
	write := func(name, v string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(v+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	s := &r4Source{TokenFile: write("runtime", "synthetic-res04-runtime-token-not-a-secret-02"), KeyFile: write("key", "synthetic-res04-principal-key-not-a-secret-03")}
	data, control := rcvFreeAddr(t), rcvFreeAddr(t)
	s.URL, s.control = "http://"+data, "http://"+control
	logs := &rcvLog{}
	cmd := exec.Command(r4Bin)
	cmd.Env = append(os.Environ(), "STANDIN_DATA_LISTEN="+data, "STANDIN_CONTROL_LISTEN="+control, "STANDIN_BENCH_TOKEN_FILE="+write("bench", r4Bench), "STANDIN_RUNTIME_TOKEN_FILE="+s.TokenFile,
		"STANDIN_PRINCIPAL_KEY_FILE="+s.KeyFile, "STANDIN_TENANT_ID="+g2pTenant, "STANDIN_CLOCK_START="+start.Format(time.RFC3339))
	cmd.Stdout, cmd.Stderr = logs, logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	raw, err := os.ReadFile(filepath.Join(module, "internal", "standin", "testdata", "derive-golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(strings.ReplaceAll(string(raw), "usr_aa", r4Principal)), &s.doc); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(time.Minute)
	for {
		if resp, err := http.Get(s.control + "/healthz"); err == nil {
			_ = resp.Body.Close()
			break
		}
		select {
		case <-deadline:
			t.Fatalf("the stand-in did not listen within a minute: %s", logs.String())
		case <-time.After(20 * time.Millisecond):
		}
	}
	s.load(t)
	return s
}

// load puts the source's present document into the stand-in.
func (s *r4Source) load(t *testing.T) {
	t.Helper()
	body, err := json.Marshal(s.doc)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, s.control+"/control/v1/standin", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+r4Bench)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out, _ := io.ReadAll(resp.Body); resp.StatusCode != http.StatusOK {
		t.Fatalf("load the stand-in: %d %s", resp.StatusCode, out)
	}
}

// r4Words is testdata/res04_compensation.json: the target's and the pack's own words for a compensation (SYNTHETIC).
type r4Words struct {
	Collection string         `json:"collection"`
	EntryType  string         `json:"compensation_entry_type"`
	Primary    string         `json:"primary_source"`
	Finality   string         `json:"finality_source"`
	MappingRow map[string]any `json:"mapping_row"`

	RouteCollection   string             `json:"route_collection"`
	RouteField        string             `json:"route_field"`
	ArrivalCollection string             `json:"arrival_collection"`
	ArrivalField      string             `json:"arrival_field"`
	Doubts            map[string]r4Doubt `json:"doubts"` // by the classification the rule set gives them
}

type r4Doubt struct {
	Route   string `json:"route"`
	Arrival string `json:"arrival"`
}

// r4Capability is the one capability the shipped pack binds to the archetype (A1949).
func r4Capability(t *testing.T, archetype string) string {
	t.Helper()
	var doc struct {
		Bindings []struct {
			CapabilityID string `json:"capability_id"`
			Archetype    string `json:"archetype"`
		} `json:"archetype_bindings"`
	}
	if err := json.Unmarshal(wpPackBytes(t), &doc); err != nil {
		t.Fatal(err)
	}
	found := []string{}
	for _, b := range doc.Bindings {
		if b.Archetype == archetype {
			found = append(found, b.CapabilityID)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d capabilities of %s; want one", len(found), archetype)
	}
	return found[0]
}

// r4Listed adds capabilities to the steps the pack allows on a frozen target, in a copy of its limits in memory: the list is the pack's own data, and the shipped one is empty, because its handoff has no step (A2119).
// r4Steps makes a listed capability the step of the handoff that it must be (A1965).
func r4Listed(t *testing.T, limits map[string][]byte, capabilities ...string) map[string][]byte {
	t.Helper()
	const member = "allowed_under_freeze"
	out := map[string][]byte{}
	for path, raw := range limits {
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if _, ok := doc["escalation_reasons"]; ok { // the limits file that carries the list; the shipped pack leaves the list out, which allows nothing (A2119)
			list, _ := doc[member].([]any)
			list = slices.DeleteFunc(list, func(c any) bool { return c == r4Capability(t, "LOG_REFERENCE") }) // each case states whether the reference is listed (A1965)
			for _, c := range capabilities {
				if !slices.Contains(list, any(c)) { // the shipped pack may list it itself
					list = append(list, c)
				}
			}
			if doc[member] = list; len(list) == 0 {
				delete(doc, member)
			}
			var err error
			if raw, err = json.Marshal(doc); err != nil {
				t.Fatal(err)
			}
		}
		out[path] = raw
	}
	return out
}

// r4Steps makes capabilities steps of the handoff in a copy of the pack in memory: a step is all that may be allowed on a frozen target (INV-20; A2119).
func r4Steps(t *testing.T, pack []byte, capabilities ...string) []byte {
	t.Helper()
	if len(capabilities) == 0 {
		return pack
	}
	return ckEdit(t, pack, func(d map[string]any) {
		steps := []any{}
		for _, c := range capabilities {
			steps = append(steps, map[string]any{"capability_id": c})
		}
		d["handoff"].(map[string]any)["steps"] = steps
	})
}

func r4Load(t *testing.T) r4Words {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "res04_compensation.json"))
	if err != nil {
		t.Fatal(err)
	}
	var w r4Words
	if err := json.Unmarshal(raw, &w); err != nil {
		t.Fatal(err)
	}
	return w
}

func (s *r4Source) entries(t *testing.T) map[string]any {
	t.Helper()
	return s.doc[r4Load(t).Collection].(map[string]any)[g2pKeySubject].(map[string]any)
}

// compensate adds one compensation entry of the given status to the subject's entries, at version 2, and loads it: the target's state moves after the grant was issued.
func (s *r4Source) compensate(t *testing.T, status string) {
	t.Helper()
	l := s.entries(t)
	entries := l["entries"].([]any)
	first := entries[0].(map[string]any)
	next := map[string]any{}
	for k, v := range first {
		next[k] = v
	}
	next["entry_id"], next["entry_type"], next["posting_status"], next["version"] = "le_res04_2", r4Load(t).EntryType, status, 2
	l["entries"] = append(entries, next)
	s.load(t)
}

// compensateInParts adds one posted compensation entry per amount: together or alone they are not the one entry of the whole amount.
func (s *r4Source) compensateInParts(t *testing.T, amounts func(whole int64) []int64) {
	t.Helper()
	const member = "amount_minor"
	l := s.entries(t)
	entries := l["entries"].([]any)
	first := entries[0].(map[string]any)
	whole, ok := first[member].(float64)
	if !ok || whole < 2 || int64(whole)%2 != 0 {
		t.Fatalf("the original's amount is %v; the test needs one with two halves", first[member])
	}
	for i, amount := range amounts(int64(whole)) {
		next := maps.Clone(first)
		next["entry_id"], next["entry_type"], next["posting_status"], next["version"], next[member] = fmt.Sprintf("le_res04_%d", i+2), r4Load(t).EntryType, "POSTED", i+2, amount
		entries = append(entries, next)
	}
	l["entries"] = entries
	s.load(t)
}

// disagree sets what the two other sources of the subject say, in the target's own words: the state of the subject is then a contradiction or an unknown outcome.
func (s *r4Source) disagree(t *testing.T, d r4Doubt) {
	t.Helper()
	words := r4Load(t)
	s.doc[words.RouteCollection].(map[string]any)[g2pKeySubject].(map[string]any)[words.RouteField] = d.Route
	s.doc[words.ArrivalCollection].(map[string]any)[g2pKeySubject].(map[string]any)[words.ArrivalField] = d.Arrival
	s.load(t)
}

// unavailable makes the subject's primary source answer that it cannot say.
func (s *r4Source) unavailable(t *testing.T) {
	t.Helper()
	l := s.entries(t)
	l["entries"], l["unavailable"] = []any{}, true
	s.load(t)
}

// r4World is the stack of one test.
type r4World struct {
	admin  *pgxpool.Pool
	trust  *g2pTrust
	ctl    *controller.Controller
	src    *r4Source
	tg     g2pTarget
	pack   *trustpack.Pack
	opened string // the target system's id of what openTarget opened
	parts  *executionParts
	clk    *g2pClock
	gen    *ids.Generator
	outDir string // the key directory Outcome signs its verdicts from
}

// r4Mapping is the pack's evidence mapping; with reads it also has the row the pack does not ship, which reads a posted compensation entry as the rule set's own entity for it (SYNTHETIC).
func r4Mapping(t *testing.T, raw []byte, reads bool) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	words := r4Load(t)
	words.MappingRow["source"] = firstPackID(words.Primary)
	// The shipped pack may read a posted compensation itself (A1965): each case states its own.
	rows := slices.DeleteFunc(doc["rows"].([]any), func(r any) bool { return r.(map[string]any)["entity"] == words.MappingRow["entity"] })
	if reads {
		rows = append(rows, words.MappingRow)
	}
	doc["rows"] = rows
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// newR4World builds the stack. listed are capabilities a copy of the pack also allows on a frozen target.
func newR4World(t *testing.T, readsCompensation bool, listed ...string) *r4World {
	t.Helper()
	ctx := g2pCtx(t)
	start := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	w := &r4World{tg: g2pStartTarget(t), src: r4StartSource(t, start)}
	admin, dsn := migratedDatabase(t)
	w.admin = admin
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant RES04')`, g2pTenant); err != nil {
		t.Fatal(err)
	}
	pools := map[string]*pgxpool.Pool{}
	for _, role := range []string{"execution_rw", "trust_rw", "evidence_rw", "outcome_rw"} {
		pools[role] = testpg.TenantLogin(t, admin, dsn, role, g2pTenant)
	}
	clk := &g2pClock{now: start}
	gen := ids.New(clk, nil)
	ring := signingtest.Ring(t, 1)
	signingtest.Register(t, admin, ring)
	w.clk, w.gen, w.outDir = clk, gen, outcomeKeyDir(t)
	verdicts, err := signing.LoadRing(outcomeIdentity, w.outDir, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	for id, pub := range verdicts.PublicKeys() {
		if _, err := admin.Exec(ctx, `SELECT key_register($1, 1, $2)`, outcomeIdentity, []byte(pub)); err != nil {
			t.Fatalf("register %s: %v", id, err)
		}
	}
	signers := recordsig.All(t, admin, "res04", map[string]chain.Signer{executionWriter: ring, outcomeIdentity: verdicts})
	polHash := "sha256:" + strings.Repeat("4", 64)
	if err := testpg.PublishPolicyAt(t, admin, g2pTenant, g2pPolicy, "1.0", &polHash, clock.System{}.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}

	// The Evidence adapter, over the stand-in and the pack's own rule set.
	v := tiVerified(t)
	v.EvidenceMapping = r4Mapping(t, v.EvidenceMapping, readsCompensation)
	v.Pack, v.Limits = r4Steps(t, v.Pack, listed...), r4Listed(t, v.Limits, listed...)
	pack, err := trustpack.LoadVerifiedWithLimits(v.Pack, v.ActionGraphs, v.Limits)
	if err != nil {
		t.Fatal(err)
	}
	w.pack = pack
	evidence := r4Evidence(t, r4EvidenceIn{src: w.src, clk: clk, gen: gen, signers: signers, pools: pools, pack: v.Pack}, func() (*reconcile.RuleSet, *mapping.Mapping) { return tiParts(t, v) })

	// The Execution side over the case target's own Site, with the revalidator as the write path wraps it.
	keys := sigtest.Synthetic("res04", g2pKeyID)
	_, qv := rcvQualKeys(t)
	governedModes(t, testpg.EmitterLogin(t, admin, dsn, g2pTenant, "admin"), packCapabilities(t)...)
	w.trust = &g2pTrust{admin: admin, pool: pools["trust_rw"], keys: keys, clk: clk, plans: map[string]controller.PlanStep{}}
	envm := envMap{casesource.EnvURL: w.tg.URL, EnvEvidenceSourceCase: packCaseSource(t), casesource.EnvExecutionTokenFile: w.tg.TokenFile, EnvExecutionRollbackTimeout: "5000", EnvExecutionExecuteTimeout: "30000", "NOEMA_DB_SERIALIZATION_ATTEMPTS": "3"}
	env := Env{Getenv: envm.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
	seams, gaps, err := completeCaseSeams(env, referenceBound(t), nil, clk, writePathSeams{}) // over the bindings of the served pack, as the composition builds them
	if err != nil || len(gaps) > 0 {
		t.Fatalf("case seams %v %v", gaps, err)
	}
	// The port is given as the composition gives it, behind the gate (UND-07): the check must find its readers there (SR2 on noema#1830).
	reval, err := writePathRevalidatorOf(seams.Revalidator, evidenceGate{base: evidence}, []*trustpack.Pack{pack})
	if err != nil {
		t.Fatal(err)
	}
	params, err := stepParamPolicyFromPack(v.Pack)
	if err != nil {
		t.Fatal(err)
	}
	parts := &executionParts{Receipts: ring, ExecutionPools: map[string]*pgxpool.Pool{g2pTenant: pools["execution_rw"]}, OutcomePools: map[string]*pgxpool.Pool{g2pTenant: pools["outcome_rw"]}}
	side, err := buildExecutionSide(env, parts, executionSeams{Clock: clk, IDs: gen, Keys: keys.Authoriser(), QualKeys: qv, Dispatcher: seams.Dispatcher, Revalidator: reval, Intents: w.trust, Plans: w.trust, StepParams: params})
	if err != nil || len(side.Gaps) > 0 {
		t.Fatalf("execution side: %v %v", err, side)
	}
	w.ctl, w.parts = side.Controllers[g2pTenant], parts
	return w
}

type r4EvidenceIn struct {
	src     *r4Source
	clk     *g2pClock
	gen     *ids.Generator
	signers map[string]chain.Signer
	pools   map[string]*pgxpool.Pool
	pack    []byte
}

func r4Evidence(t *testing.T, in r4EvidenceIn, parts func() (*reconcile.RuleSet, *mapping.Mapping)) tenantEvidence {
	t.Helper()
	rs, m := parts()
	payloads, err := buildScreenedPayloads(&trustPayloads{pools: map[string]*pgxpool.Pool{g2pTenant: in.pools["trust_rw"]}, maxBytes: 1 << 20}, spDeps(&spScreen{}))
	if err != nil {
		t.Fatal(err)
	}
	classifier, err := evidencereconciler.New(evidencereconciler.Config{RuleSet: rs, Mapping: m, Payloads: payloads, Clock: in.clk})
	if err != nil {
		t.Fatal(err)
	}
	set := map[string]string{standinsource.EnvURL: in.src.URL, standinsource.EnvTenantID: g2pTenant, standinsource.EnvRuntimeTokenFile: in.src.TokenFile, standinsource.EnvPrincipalKeyFile: in.src.KeyFile}
	src, gaps, err := standinsource.Build(func(n string) string { return set[n] }, in.clk.Now)
	if err != nil || src == nil || len(gaps) > 0 {
		t.Fatalf("source %v, gaps %v, err %v", src, gaps, err)
	}
	words, cases := r4Load(t), firstPackID("src.case_system")
	router, gaps := buildEvidenceAdapters(evidenceAdapterIn{
		Settings: &evidenceAdapterSettings{TransactionSlot: "subject_resource", ResourceKind: packResourceKind, PrimarySource: firstPackID(words.Primary), SwitchSource: firstPackID("src.switch"), DestinationSource: firstPackID("src.destination"),
			FinalitySource: firstPackID(words.Finality), CaseSource: cases, ComplaintSource: cases, CaseKind: "case.case", ComplaintKind: "case.complaint", MaxListBytes: 1 << 16},
		Cases: eaCases(t), Source: src, Pack: in.pack, Clock: in.clk, IDs: in.gen, Trust: map[string]*pgxpool.Pool{g2pTenant: in.pools["trust_rw"]},
		Evidence: tenantInjectionRecorder{g2pTenant: &injection.RecordRecorder{Pool: in.pools["evidence_rw"], Appender: &chain.Appender{Clock: in.clk, IDs: in.gen, Signers: in.signers}, Timeout: 5 * time.Second}},
		Signer:   in.signers[trustRecordIdentity], Classifier: classifier, Circuits: capLimits(t),
		DBTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, SealTimeout: 5 * time.Second, RecordTimeout: 5 * time.Second})
	if len(gaps) > 0 || router == nil {
		t.Fatalf("evidence adapters: gaps %v", gaps)
	}
	return router
}
