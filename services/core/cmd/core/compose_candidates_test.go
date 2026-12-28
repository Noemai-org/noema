package main

// STM-01 (A935; REQ-CTX-006, REQ-AMB-002, REQ-AMB-003, REQ-AMB-004; INV-11, INV-12, INV-14, INV-19; AGENT-16): the composition builds trust.Candidates and trust.Ownership over ONE
// principal-scoped read port. The tests run the real candidates read, ranker, labeller and recipient matcher over the real pack, so what one part writes the next must accept.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

// ccStandIn is a fake of the stand-in's candidate route over SYNTHETIC rows. It reads the principal and the tenant from the assertion the real client sends (it does not check the
// MAC: the real stand-in does), answers only that principal's rows inside the window, and marks the page complete.
type ccStandIn struct {
	rows  map[string][]map[string]any // principal -> rows
	calls atomic.Int64                // two turns may read at once
}

func ccRow(ref, at string) map[string]any {
	return map[string]any{"transaction_ref": ref, "account_ref": "acct_00004321", "direction": "OUTGOING", "amount_minor": 2_000_000, "currency": packUnit, "counterparty": "Synthetic Person", "occurred_at": at}
}

func ccWorld() *ccStandIn {
	return &ccStandIn{rows: map[string][]map[string]any{
		"usr_alice": {ccRow("TX0001", "2026-11-18T09:30:00Z"), ccRow("TX0002", "2026-11-18T08:10:00Z")},
		"usr_bob":   {ccRow("TX0003", "2026-11-18T09:31:00Z")},
	}}
}

func (s *ccStandIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.calls.Add(1)
	parts := strings.Split(r.Header.Get("X-Principal-Assertion"), ".")
	if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/transactions") || len(parts) != 5 {
		http.Error(w, "synthetic: not a candidate read", http.StatusBadRequest)
		return
	}
	who, _ := base64.RawURLEncoding.DecodeString(parts[1])
	tenant, _ := base64.RawURLEncoding.DecodeString(parts[2])
	from, _ := time.Parse(time.RFC3339Nano, r.URL.Query().Get("from"))
	to, _ := time.Parse(time.RFC3339Nano, r.URL.Query().Get("to"))
	items := []map[string]any{}
	for _, row := range s.rows[string(who)] {
		if at, _ := time.Parse(time.RFC3339Nano, row["occurred_at"].(string)); !at.Before(from) && !at.After(to) {
			items = append(items, row)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data_source": "stand-in", "synthetic": true, "tenant_id": string(tenant), "complete": true, "items": items})
}

// ccSource is the stand-in source of tenant ten_aa over the fake, built the way the composition builds it.
func ccSource(t *testing.T, tenant string, fake *ccStandIn) *standinsource.Source {
	t.Helper()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	tok, key := filepath.Join(dir, "token"), filepath.Join(dir, "key")
	for _, f := range []string{tok, key} {
		if err := os.WriteFile(f, []byte("synthetic-"+filepath.Base(f)+"-value\n"), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	set := map[string]string{standinsource.EnvURL: srv.URL, standinsource.EnvTenantID: tenant, standinsource.EnvRuntimeTokenFile: tok, standinsource.EnvPrincipalKeyFile: key}
	src, missing, err := standinsource.Build(func(n string) string { return set[n] }, func() time.Time { return time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC) })
	if err != nil || src == nil || len(missing) > 0 {
		t.Fatalf("the stand-in source: %v %v", missing, err)
	}
	return src
}

type ccIntents struct{ doc intentstore.Admitted }

func (i ccIntents) Get(context.Context, string, int) (intentstore.Admitted, error) { return i.doc, nil }

func ccCurrencies() string {
	return filepath.Join("..", "..", "..", "..", "contracts", "currencies.json")
}

// ccIn is the wiring's input with a read source for ten_aa and every setting the two adapters need.
func ccIn(t *testing.T, fake *ccStandIn, set map[string]string) trustWiringIn {
	t.Helper()
	in := twProduction(t)
	in.Read = ccSource(t, "ten_aa", fake)
	e := envMap{EnvTrustDBTimeout: "750", EnvPayloadMaxBytes: "1048576", EnvReadTimeoutMS: "2000", EnvCurrenciesFile: ccCurrencies()}
	for k, v := range set {
		e[k] = v
	}
	in.Env = Env{Getenv: e.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
	return in
}

func ccWired(t *testing.T, in trustWiringIn) (trustWired, TrustAdapters) {
	t.Helper()
	w, err := wireTrustInputs(in)
	if err != nil {
		t.Fatal(err)
	}
	return w, w.fill(TrustAdapters{})
}

func TestCandidatesAndOwnershipAreBuiltOverTheOneReadPort(t *testing.T) {
	w, a := ccWired(t, ccIn(t, ccWorld(), nil))
	if a.Candidates == nil || a.Ownership == nil {
		t.Fatalf("Candidates %v, Ownership %v; reasons %v", a.Candidates, a.Ownership, w.Reasons)
	}
}

// INV-12, INV-19: the pack's ownership rule answered by the real read. Another principal's transaction is not owned; a tenant the source does not serve is an error, never "not owned".
func TestOwnershipIsAnsweredByTheRealRead(t *testing.T) {
	node, kind := tiOwnedNode(t)
	_, a := ccWired(t, ccIn(t, ccWorld(), nil))
	if a.Ownership == nil {
		t.Fatal("Ownership is not built")
	}
	for name, c := range map[string]struct {
		target string
		want   bool
	}{"their own": {kind + ":TX0001", true}, "another principal's": {kind + ":TX0003", false}, "one that does not exist": {kind + ":TX9999", false}} {
		owned, err := a.Ownership.OwnsTarget(tiDeadline(t), "ten_aa", "usr_alice", tiIntent("ten_aa", "usr_alice", node, c.target))
		if err != nil || owned != c.want {
			t.Errorf("%s: owned %v, err %v; want %v", name, owned, err, c.want)
		}
	}
	if owned, err := a.Ownership.OwnsTarget(tiDeadline(t), "ten_bb", "usr_alice", tiIntent("ten_bb", "usr_alice", node, kind+":TX0001")); err == nil || owned {
		t.Errorf("a tenant the source does not serve: owned %v, err %v; want an error", owned, err)
	}
}

// REQ-AMB-003, REQ-AMB-004: the principal's candidates, scored by the pack's weights and labelled by the pack's templates, with no name and no full account number.
func TestCandidatesAreReadScoredAndLabelledFromThePack(t *testing.T) {
	node, _ := tiOwnedNode(t)
	bank := ccWorld()
	in := ccIn(t, bank, nil)
	in.Clock = clock.NewManual(clzNow) // the year of the candidates, which a label then leaves out
	doc := []byte(`{"principal":{"principal_id":"usr_alice"},"slots":{` +
		`"subject_resource":{"type":"Resource","surface_form":"the transfer"},` +
		`"when":{"type":"TimeRef","surface_form":"this morning","window":["2026-11-18T06:00:00Z","2026-11-18T11:00:00Z"]},` +
		`"amount":{"type":"Quantity","value":2000000,"unit":"` + packUnit + `","surface_form":"20k"},` +
		`"counterparty":{"type":"Party","surface_form":"Synthetic Person"}}}`)
	in.CandidateIntents = ccIntents{intentstore.Admitted{TenantID: "ten_aa", IntentID: "int_synth01", Version: 1, IntentNode: node, CorrelationID: "corr_synth01", JSON: doc}}
	_, a := ccWired(t, in)
	if a.Candidates == nil {
		t.Fatal("Candidates is not built")
	}
	intent := tiIntent("ten_aa", "usr_alice", node, "")
	intent.View.RequiredSlots = map[string]decide.SlotStatus{"subject_resource": decide.SlotStatus("UNRESOLVED")}
	got, err := a.Candidates.ScopedCandidates(tiDeadline(t), "ten_aa", "usr_alice", intent)
	if err != nil {
		t.Fatalf("the read, rank and label of the principal's candidates failed: %v (%v)", err, errorsCause(err))
	}
	if len(got.Ranked) != 2 {
		t.Fatalf("%d candidates; want the principal's two", len(got.Ranked))
	}
	for _, r := range got.Ranked {
		// A1309: the adapter sends the Party slot's TEXT as the read's filter (the words stay in the reader's surface and never reach the target), so the recipient's weight is earned with the
		// amount and the time: 8000 against the pack's 7000 floor. This pin moved from 5500 under A1309.
		if r.Score != 8000 || got.Disambiguation.Floor != 7000 || !strings.HasPrefix(r.Display, "20,000 "+packUnit+" ") || !regexp.MustCompile(`, 18 Nov, (10:30|09:10), `).MatchString(r.Display) || !strings.Contains(r.Display, "account ending 4321") ||
			strings.Contains(r.Display, "Synthetic Person") || strings.Contains(r.Display, "00004321") {
			t.Errorf("score %d (floor %d), display %q", r.Score, got.Disambiguation.Floor, r.Display)
		}
	}
	var none intake.TargetCandidates
	none, err = a.Candidates.ScopedCandidates(tiDeadline(t), "ten_bb", "usr_alice", tiIntent("ten_bb", "usr_alice", node, ""))
	if err == nil || len(none.Ranked) != 0 {
		t.Errorf("a tenant the source does not serve: %d candidates, err %v; want an error", len(none.Ranked), err)
	}
}

func errorsCause(err error) error {
	if u, ok := err.(interface{ Unwrap() error }); ok {
		return u.Unwrap()
	}
	return nil
}

// AGENT-16: an absent part is named by the setting that would supply it, and no default fills it.
func TestEachAbsentPartOfTheReadIsNamed(t *testing.T) {
	for name, c := range map[string]struct {
		edit             func(*trustWiringIn)
		set              map[string]string
		missing, adapter string
		ownershipBuilt   bool
	}{
		"no source":           {edit: func(in *trustWiringIn) { in.Read = nil }, missing: standinsource.EnvURL, adapter: "Ownership"},
		"some of the source":  {edit: func(in *trustWiringIn) { in.Read, in.ReadMissing = nil, []string{standinsource.EnvTenantID} }, missing: standinsource.EnvTenantID, adapter: "Ownership"},
		"no read bound":       {set: map[string]string{EnvReadTimeoutMS: ""}, missing: EnvReadTimeoutMS, adapter: "Ownership"},
		"no currency table":   {set: map[string]string{EnvCurrenciesFile: ""}, missing: EnvCurrenciesFile, adapter: "Candidates", ownershipBuilt: true},
		"a tenant not served": {edit: func(in *trustWiringIn) { in.Read = ccSource(t, "ten_zz", ccWorld()) }, missing: standinsource.EnvTenantID, adapter: "Ownership"},
	} {
		in := ccIn(t, ccWorld(), c.set)
		if c.edit != nil {
			c.edit(&in)
		}
		w, a := ccWired(t, in)
		if a.Candidates != nil || (a.Ownership != nil) != c.ownershipBuilt || !slices.Contains(w.Reasons[c.adapter], c.missing) {
			t.Errorf("%s: Candidates %v, Ownership built %v, reasons %v; want %s named on %s", name, a.Candidates, a.Ownership != nil, w.Reasons, c.missing, c.adapter)
		}
	}
}

// A given setting that cannot be applied stops the process and repeats no value.
func TestAnUnusableCurrencyTableStopsTheStart(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "synthetic-bad-table.json")
	if err := os.WriteFile(bad, []byte(`{"currencies":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := wireTrustInputs(ccIn(t, ccWorld(), map[string]string{EnvCurrenciesFile: bad}))
	if err == nil || !strings.Contains(err.Error(), EnvCurrenciesFile) || strings.Contains(err.Error(), "synthetic-bad-table") {
		t.Fatalf("err %v; want a stop that names the setting and no value", err)
	}
}

// The composition hands the stand-in it is configured with to the wiring (A935: G1 runs on it).
func TestTheCompositionHandsTheStandInReadToTheWiring(t *testing.T) {
	e := twProductionEnv(t)
	dir := t.TempDir()
	tok, key := filepath.Join(dir, "token"), filepath.Join(dir, "key")
	for _, f := range []string{tok, key} {
		if err := os.WriteFile(f, []byte("synthetic-"+filepath.Base(f)+"-value\n"), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	e[standinsource.EnvURL], e[standinsource.EnvTenantID], e[standinsource.EnvRuntimeTokenFile], e[standinsource.EnvPrincipalKeyFile] = "http://127.0.0.1:1", "ten_aa", tok, key
	var calls twCalls
	_, _, closer, err := twBuild(t, e, twDeps(&loaded{}), &calls)
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if len(calls.wired) != 1 || calls.wired[0].Read == nil || calls.wired[0].Read.TenantID != "ten_aa" {
		t.Fatalf("the wiring did not get the stand-in read: %d calls", len(calls.wired))
	}
}

// A1402 (GW1; INV-11, INV-12, AGENT-16): with one stand-in per tenant the core builds one scoped candidate read per tenant. A request for tenant B reaches only B's stand-in, a tenant with no stand-in is
// refused without any call, and the model's Evidence link (the internal listener's reader) routes the same way.
func TestOneStandInPerTenantEachTenantReadsOnlyItsOwn(t *testing.T) {
	node, _ := tiOwnedNode(t)
	a, b := ccWorld(), ccWorld()
	b.rows = map[string][]map[string]any{"usr_alice": {ccRow("TX7777", "2026-11-18T09:30:00Z")}}
	in := ccIn(t, a, nil)
	in.MoreReads = []*standinsource.Source{ccSource(t, "ten_bb", b)}
	in.Tenants = []string{"ten_aa", "ten_bb"}
	doc := []byte(`{"principal":{"principal_id":"usr_alice"},"slots":{` +
		`"subject_resource":{"type":"Resource","surface_form":"the transfer"},` +
		`"when":{"type":"TimeRef","surface_form":"this morning","window":["2026-11-18T06:00:00Z","2026-11-18T11:00:00Z"]},` +
		`"amount":{"type":"Quantity","value":2000000,"unit":"` + packUnit + `","surface_form":"20k"},` +
		`"counterparty":{"type":"Party","surface_form":"Synthetic Person"}}}`)
	in.CandidateIntents = ccIntents{intentstore.Admitted{TenantID: "ten_aa", IntentID: "int_synth01", Version: 1, IntentNode: node, CorrelationID: "corr_synth01", JSON: doc}}
	read, err := composeCandidates(&in, 750*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if read.candidates == nil || read.reader == nil {
		t.Fatalf("not built: %v", read)
	}
	ranked := func(tenant string) []string {
		intent := tiIntent(tenant, "usr_alice", node, "")
		intent.View.RequiredSlots = map[string]decide.SlotStatus{"subject_resource": decide.SlotStatus("UNRESOLVED")}
		got, err := read.candidates.ScopedCandidates(tiDeadline(t), tenant, "usr_alice", intent)
		if err != nil {
			t.Fatalf("%s: %v (%v)", tenant, err, errorsCause(err))
		}
		var refs []string
		for _, r := range got.Ranked {
			refs = append(refs, r.Display)
		}
		return refs
	}
	if got := ranked("ten_aa"); len(got) != 2 || a.calls.Load() == 0 || b.calls.Load() != 0 {
		t.Errorf("tenant A: %d candidates, calls A %d B %d; want two, A's only", len(got), a.calls.Load(), b.calls.Load())
	}
	callsA := a.calls.Load()
	byTenant, ok := read.candidates.(candidatesByTenant)
	if !ok || len(byTenant) != 2 || !hasKeys(byTenant, "ten_aa", "ten_bb") {
		t.Fatalf("one Candidates per served tenant: %T %v", read.candidates, byTenant)
	}
	if _, err := read.candidates.ScopedCandidates(tiDeadline(t), "ten_cc", "usr_alice", tiIntent("ten_cc", "usr_alice", node, "")); err == nil || a.calls.Load() != callsA || b.calls.Load() != 0 {
		t.Errorf("a tenant with no stand-in: err %v, calls %d %d", err, a.calls.Load(), b.calls.Load())
	}
}

func TestTheEvidenceLinkReadRoutesByTheRequestsTenantAndRefusesAnyOther(t *testing.T) {
	a, b := ccWorld(), ccWorld()
	in := ccIn(t, a, nil)
	in.MoreReads = []*standinsource.Source{ccSource(t, "ten_bb", b)}
	in.Tenants = []string{"ten_aa", "ten_bb"}
	read, err := composeCandidates(&in, 750*time.Millisecond)
	if err != nil || read.reader == nil {
		t.Fatalf("%v %v", read, err)
	}
	req := func(tenant string) contracts.CandidatesRequestV2 {
		return contracts.CandidatesRequestV2{TenantId: contracts.CommonV1TenantId(tenant)}
	}
	if _, err := read.reader.Read(tiDeadline(t), req("ten_cc")); !errors.Is(err, errReadTenant) || a.calls.Load() != 0 || b.calls.Load() != 0 {
		t.Errorf("a tenant with no stand-in: err %v, calls %d %d", err, a.calls.Load(), b.calls.Load())
	}
	_, _ = read.reader.Read(tiDeadline(t), req("ten_bb"))
	if a.calls.Load() != 0 {
		t.Errorf("a request for B reached A's stand-in: %d calls", a.calls.Load())
	}
}

func hasKeys(m candidatesByTenant, keys ...string) bool {
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}

// A1401 (AGENT-13): a candidate read says what it asked and got by names and counts only, and the report changes no answer.
func TestACandidateReadReportsNamesAndCountsNeverValues(t *testing.T) {
	var kind, filters string
	var n int
	var gotErr error
	r := scopedRead{tenant: "ten_aa", reader: fixedReader{}, report: func(k string, f []string, c int, err error) {
		kind, filters, n, gotErr = k, strings.Join(f, ","), c, err
	}}
	req := contracts.CandidatesRequestV2{TenantId: "ten_aa", ResourceKind: "x.kind", Filters: map[string]contracts.CandidatesRequestV2Filter{"b_slot": {}, "a_slot": {}}}
	out, err := r.Read(context.Background(), req)
	if err != nil || len(out.Candidates) != 2 || kind != "x.kind" || filters != "a_slot:none,b_slot:none" || n != 2 || gotErr != nil {
		t.Fatalf("said %q %q %d %v; got %d candidates, err %v", kind, filters, n, gotErr, len(out.Candidates), err)
	}
	if _, err := r.Read(context.Background(), contracts.CandidatesRequestV2{TenantId: "ten_other"}); !errors.Is(err, errReadTenant) {
		t.Fatalf("another tenant: %v", err)
	}
}

type fixedReader struct{}

func (fixedReader) Read(context.Context, contracts.CandidatesRequestV2) (contracts.CandidatesResponseV3, error) {
	return contracts.CandidatesResponseV3{Candidates: make([]contracts.CandidatesResponseV3Candidate, 2)}, nil
}

// A1443 (AGENT-13): the report also says the shape of each filter, as names, counts and minutes only: an exact match, a range, the number of words of a text, the width of a window in minutes. It never says
// a value: no reference, no amount, no word and no time of the request appears in it.
func TestACandidateReadReportsTheShapeOfEachFilterAndNeverItsValue(t *testing.T) {
	var filters string
	r := scopedRead{tenant: "ten_aa", reader: fixedReader{}, report: func(_ string, f []string, _ int, _ error) { filters = strings.Join(f, ",") }}
	raw := func(s string) contracts.CandidatesRequestV2Filter { return contracts.CandidatesRequestV2Filter(s) }
	req := contracts.CandidatesRequestV2{TenantId: "ten_aa", ResourceKind: "x.kind", Filters: map[string]contracts.CandidatesRequestV2Filter{
		"owner":  raw(`{"kind":"EQUALS","value":"synth-owner-ref-77"}`),
		"amount": raw(`{"kind":"RANGE","min":123456,"max":654321}`),
		"who":    raw(`{"kind":"TEXT","text":"Ada  Okafor Stores"}`),
		"when":   raw(`{"kind":"WINDOW","from":"2026-12-10T08:00:00Z","to":"2026-12-10T10:30:00Z"}`),
		"odd":    raw(`{"kind":"WINDOW","from":"not a time","to":"2026-12-10T10:30:00Z"}`),
	}}
	if _, err := r.Read(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	want := "amount:range,odd:window,owner:equals,when:window:150m,who:text:3"
	if filters != want {
		t.Errorf("reported %q, want %q", filters, want)
	}
	for _, leaked := range []string{"synth-owner-ref-77", "123456", "654321", "Ada", "Okafor", "2026-12-10", "08:00"} {
		if strings.Contains(filters, leaked) {
			t.Errorf("the report holds a value (%q): %s", leaked, filters)
		}
	}
}

// A1450 (A1443): the kinds of a filter are the contract's upper-case words (candidates-request.v2: EQUALS, RANGE, TEXT, WINDOW), which the reader matches. A report that reads lower-case
// ones calls every real filter `none`, which is how the first live run said nothing about BEN-AUTH-0951 and BEN-STATE-0951.
func TestAFilterOfTheContractsKindsIsNeverReportedAsNone(t *testing.T) {
	for _, tc := range []struct{ filter, want string }{
		{`{"kind":"EQUALS","value":"X"}`, "equals"},
		{`{"kind":"RANGE","min":1,"max":2,"unit":"XXX"}`, "range"},
		{`{"kind":"TEXT","text":"a b"}`, "text:2"},
		{`{"kind":"WINDOW","from":"2026-12-10T08:00:00Z","to":"2026-12-10T09:00:00Z"}`, "window:60m"},
		{`{"kind":"NOT_A_KIND"}`, "none"},
		{`not json`, "none"},
	} {
		if got := filterShape(contracts.CandidatesRequestV2Filter(tc.filter)); got != tc.want {
			t.Errorf("%s: reported %q, want %q", tc.filter, got, tc.want)
		}
	}
}
