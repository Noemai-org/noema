package main

// CAP-01 part 5b (REQ-CAP-003; EC-E08; INV-11, INV-12, INV-30, AGENT-16; rulings A1548, A1580): the composition builds the circuits from the served packs' own descriptor limits and
// execution-limits file, gates every Execution Controller at E6 with them, guards the three evidence roles' reads with the read capabilities the pack names, and records each change of
// a circuit's state on the tenant's Record as CIRCUIT_STATE_CHANGED at record-event 4.8, over the tenant's own login, before the change lets a call through. All data is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/injection"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/execution/breaker"
	"github.com/Noemai-org/noema/services/core/execution/limits"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const capTenant = "ten_aa"

// capPack is the real pack, loaded through its manifest with its pinned limits files, as the composition serves it.
func capPack(t *testing.T) *trustpack.Pack {
	t.Helper()
	v := tiVerified(t)
	p, err := trustpack.LoadVerifiedWithLimits(v.Pack, v.ActionGraphs, v.Limits)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// capPolicy is the breaker policy of the pack's execution-limits file, read through its own loader: the test names no number.
func capPolicy(t *testing.T, p *trustpack.Pack) breaker.Policy {
	t.Helper()
	var out []breaker.Policy
	for _, raw := range p.LimitsFiles() {
		if l, err := limits.Load(bytes.NewReader(raw)); err == nil {
			out = append(out, l.Breaker)
		}
	}
	if len(out) != 1 {
		t.Fatalf("the pack has %d execution-limits files; want 1", len(out))
	}
	return out[0]
}

func capLimits(t *testing.T) *circuitLimits {
	t.Helper()
	l, err := circuitLimitsOf([]*trustpack.Pack{capPack(t)})
	if err != nil || l == nil {
		t.Fatalf("limits %v, err %v; want the pack's circuit limits", l, err)
	}
	return l
}

// The limits of every circuit are the descriptor's own (ParamsOfV3) and the policy is the execution-limits file's. With no pack, or a pack served without its limits files, no circuit
// limits exist (no default); two execution-limits files that disagree are refused, and neither is chosen (AGENT-16).
func TestCAP01TheCircuitLimitsAreThePacksDescriptorLimitsAndItsBreakerPolicy(t *testing.T) {
	t.Parallel()
	p := capPack(t)
	l, err := circuitLimitsOf([]*trustpack.Pack{p})
	if err != nil || l == nil {
		t.Fatalf("limits %v, err %v", l, err)
	}
	ds, ok := p.DescriptorsV3()
	if !ok || len(ds) == 0 {
		t.Fatal("the pack has no descriptors at v3")
	}
	if len(l.params) != len(ds) {
		t.Errorf("%d capabilities have limits; want all %d", len(l.params), len(ds))
	}
	for i := range ds {
		want, err := breaker.ParamsOfV3(*ds[i].Limits)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := l.params[string(ds[i].CapabilityId)]; !ok || got.Timeout != want.Timeout || got.Window != want.Window || got.RatePerPrincipalPerHour != want.RatePerPrincipalPerHour {
			t.Errorf("%s: params %+v; want the descriptor's %+v", ds[i].CapabilityId, got, want)
		}
	}
	if l.policy != capPolicy(t, p) {
		t.Errorf("policy %+v; want the execution-limits file's", l.policy)
	}
	if l, err := circuitLimitsOf(nil); l != nil || err != nil {
		t.Errorf("no pack: %v, %v; want nothing", l, err)
	}
	v := tiVerified(t)
	bare, err := trustpack.LoadVerified(v.Pack, v.ActionGraphs)
	if err != nil {
		t.Fatal(err)
	}
	if l, err := circuitLimitsOf([]*trustpack.Pack{bare}); l != nil || err != nil {
		t.Errorf("no limits files: %v, %v; want nothing (no default policy)", l, err)
	}
	other := map[string][]byte{}
	for path, raw := range v.Limits {
		if _, err := limits.Load(bytes.NewReader(raw)); err == nil {
			var doc map[string]any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			cb := doc["circuit_breaker"].(map[string]any)
			cb["cooldown_s"] = cb["cooldown_s"].(float64) + 1
			raw, _ = json.Marshal(doc)
		}
		other[path] = raw
	}
	q, err := trustpack.LoadVerifiedWithLimits(v.Pack, v.ActionGraphs, other)
	if err != nil {
		t.Fatal(err)
	}
	if l, err := circuitLimitsOf([]*trustpack.Pack{p, q}); l != nil || !errors.Is(err, errCircuitLimits) {
		t.Errorf("two policies: %v, %v; want the refusal", l, err)
	}
}

// REQ-CAP-003, AGENT-16: an execution-limits file that is there and does not load is refused, never read as a pack with none; another kind of limits file, broken or not, is its own reader's.
func TestCAP01ABrokenExecutionLimitsFileIsRefusedAndAnotherKindIsNot(t *testing.T) {
	t.Parallel()
	v := tiVerified(t)
	var doc map[string]any
	for _, raw := range v.Limits {
		if _, err := limits.Load(bytes.NewReader(raw)); err == nil {
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
		}
	}
	without := func(member string) []byte {
		c := map[string]any{}
		for k, x := range doc {
			if k != member {
				c[k] = x
			}
		}
		raw, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	const own, renamed = "synthetic/limits/execution_limits.json", "synthetic/limits/other.json"
	for name, c := range map[string]struct {
		path    string
		raw     []byte
		refused bool
	}{
		"no breaker policy":             {own, without("circuit_breaker"), true},
		"no dispatch budget":            {own, without("dispatch_budget"), true},
		"neither, under its own name":   {own, []byte(`{}`), true},
		"not JSON, under its own name":  {own, []byte(`{"circuit_breaker":`), true},
		"a broken one of another name":  {renamed, without("pack_id"), true},
		"another kind":                  {renamed, []byte(`{}`), false},
		"another kind that is not JSON": {renamed, []byte(``), false},
	} {
		p, err := trustpack.LoadVerifiedWithLimits(v.Pack, v.ActionGraphs, map[string][]byte{c.path: c.raw})
		if err != nil {
			t.Fatal(err)
		}
		if l, err := circuitLimitsOf([]*trustpack.Pack{p}); l != nil || errors.Is(err, errCircuitLimits) != c.refused || (err != nil) != c.refused {
			t.Errorf("%s: %v, %v; want refused %v", name, l, err, c.refused)
		}
	}
}

// Every Controller of the side is gated by the circuits when the served packs give their limits, and by none when they do not (as before).
func TestCAP01EveryControllerIsGatedByTheCircuitsOfTheServedPacks(t *testing.T) {
	t.Parallel()
	d, parts := sideParts(t, "ten_aa", "ten_bb")
	seams := sideSeams()
	seams.Circuits = capLimits(t)
	side, err := buildExecutionSide(sideEnv(d, nil), parts, seams)
	if err != nil || len(side.Gaps) != 0 {
		t.Fatalf("side %v, err %v", side, err)
	}
	for tenant, ctl := range side.Controllers {
		if ctl.Circuits == nil {
			t.Errorf("%s: the Controller has no circuit gate", tenant)
		}
	}
	none, err := buildExecutionSide(sideEnv(d, nil), parts, sideSeams())
	if err != nil {
		t.Fatal(err)
	}
	for tenant, ctl := range none.Controllers {
		if ctl.Circuits != nil {
			t.Errorf("%s: a gate with no circuit limits", tenant)
		}
	}
}

// capRecordWorld is a migrated database with one tenant, its execution and evidence logins, and every Record identity's key registered.
type capRecordWorld struct {
	admin   *pgxpool.Pool
	logins  map[string]*pgxpool.Pool
	signers map[string]chain.Signer
	clk     clock.Clock
}

func newCapRecordWorld(t *testing.T) capRecordWorld {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	admin, dsn := migratedDatabase(t)
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant CAP-01')`, capTenant); err != nil {
		t.Fatal(err)
	}
	logins := map[string]*pgxpool.Pool{}
	for _, role := range []string{"execution_rw", "evidence_rw"} {
		logins[role] = testpg.TenantLogin(t, admin, dsn, role, capTenant)
	}
	return capRecordWorld{admin: admin, logins: logins, signers: recordsig.All(t, admin, "cap01", nil), clk: clock.NewManual(time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC))}
}

// opened drives one circuit of the set from CLOSED to OPEN: the policy's MinSamples calls, each a failure of the target.
func opened(t *testing.T, allow func(tenant, capability string) (interface{ Done(bool) error }, error), tenant, capability string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		p, err := allow(tenant, capability)
		if err != nil {
			t.Fatalf("call %d refused before the circuit opened: %v", i+1, err)
		}
		_ = p.Done(false)
	}
}

type capEvent struct {
	writtenBy, minor string
	ownCorrelation   bool
	payload          string
}

// circuitEvents returns the tenant's CIRCUIT_STATE_CHANGED rows, in order.
func (w capRecordWorld) circuitEvents(t *testing.T) []capEvent {
	t.Helper()
	rows, err := w.admin.Query(t.Context(), `SELECT written_by, schema_version, object_ref = correlation_id, payload::text FROM record_event WHERE tenant_id = $1 AND event_type = 'CIRCUIT_STATE_CHANGED' ORDER BY seq`, capTenant)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []capEvent
	for rows.Next() {
		var r capEvent
		if err := rows.Scan(&r.writtenBy, &r.minor, &r.ownCorrelation, &r.payload); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// checkOpenedEvent checks the one event of a circuit that opened: the writer, the minor of the contract's table, the payload that the generated type accepts strictly, its change and counts.
func checkOpenedEvent(t *testing.T, w capRecordWorld, writer, capability string, pol breaker.Policy) {
	t.Helper()
	evs := w.circuitEvents(t)
	if len(evs) != 1 {
		t.Fatalf("%d CIRCUIT_STATE_CHANGED; want exactly 1", len(evs))
	}
	minor, _ := contracts.EventMinor("CIRCUIT_STATE_CHANGED")
	e := evs[0]
	if e.writtenBy != writer || e.minor != minor || !e.ownCorrelation {
		t.Errorf("event written by %q at %q (object is its correlation: %v); want %s at %s, its object its own correlation", e.writtenBy, e.minor, e.ownCorrelation, writer, minor)
	}
	var p contracts.RecordEventV4CircuitStateChangedPayload
	if err := json.Unmarshal([]byte(e.payload), &p); err != nil {
		t.Fatalf("the payload is not a CircuitStateChangedPayload: %v", err)
	}
	if string(p.CapabilityId) != capability || p.FromState != "CLOSED" || p.ToState != "OPEN" || p.Reason != contracts.RecordEventV4CircuitChangeReasonERRORRATEREACHED ||
		p.WindowCalls != int64(pol.MinSamples) || p.WindowFailures != int64(pol.MinSamples) {
		t.Errorf("payload %+v; want CLOSED to OPEN for the error rate over %d calls, all failed", p, pol.MinSamples)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if _, err := chain.Verify(ctx, w.admin, capTenant); err != nil {
		t.Errorf("the tenant's chain does not verify: %v", err)
	}
}

// The write side: a circuit of a Controller that opens appends one CIRCUIT_STATE_CHANGED as core-execution over the tenant's execution login, and the next call is refused.
func TestCAP01AnOpenedWriteCircuitIsRecordedOnceAsCoreExecution(t *testing.T) {
	t.Parallel()
	w := newCapRecordWorld(t)
	l := capLimits(t)
	capability := firstPackID("cap.create_escalation_case")
	app := &chain.Appender{Clock: w.clk, IDs: ids.New(w.clk, nil), Signers: map[string]chain.Signer{executionWriter: w.signers[executionWriter]}}
	set, err := newCircuitSet(w.clk, l, circuitRecorder{login: func(t string) (*pgxpool.Pool, bool) { return w.logins["execution_rw"], t == capTenant }, app: app, writer: executionWriter, timeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	gate := writeCircuits{set: set}
	opened(t, func(tn, c string) (interface{ Done(bool) error }, error) { return gate.Allow(tn, c) }, capTenant, capability, l.policy.MinSamples)
	if p, err := gate.Allow(capTenant, capability); err == nil || p != nil {
		t.Errorf("permit %v, err %v; want the open circuit's refusal", p, err)
	}
	checkOpenedEvent(t, w, executionWriter, capability, l.policy)
}

// The read side: the read capabilities the pack's evidence sources name (A1949) guard the three roles' reads; a circuit that opens appends one CIRCUIT_STATE_CHANGED as core-evidence over the tenant's evidence
// login, and the next read is refused.
func TestCAP01AnOpenedReadCircuitIsRecordedOnceAsCoreEvidence(t *testing.T) {
	t.Parallel()
	w := newCapRecordWorld(t)
	l := capLimits(t)
	capability := firstPackID("cap.lookup_transaction")
	in := eaIn(t)
	in.Clock = w.clk
	in.Circuits = l
	in.Pack = packReading(t, in.Pack, map[string]string{"acme.src.primary": capability, "acme.src.switch": firstPackID("cap.query_switch_status"), "acme.src.destination": firstPackID("cap.lookup_beneficiary")})
	in.Evidence = tenantInjectionRecorder{capTenant: &injection.RecordRecorder{Pool: w.logins["evidence_rw"], Appender: &chain.Appender{Clock: w.clk, IDs: ids.New(w.clk, nil),
		Signers: map[string]chain.Signer{evidenceIdentity: w.signers[evidenceIdentity]}}, Timeout: 30 * time.Second}}
	in.RecordTimeout = 30 * time.Second
	gate, _, gaps := in.readCircuits()
	if gate == nil || len(gaps) != 0 {
		t.Fatalf("gate %v, gaps %v; want the read circuits", gate, gaps)
	}
	opened(t, func(tn, c string) (interface{ Done(bool) error }, error) { return gate.Allow(tn, c) }, capTenant, capability, l.policy.MinSamples)
	if p, err := gate.Allow(capTenant, capability); err == nil || p != nil {
		t.Errorf("permit %v, err %v; want the open circuit's refusal", p, err)
	}
	checkOpenedEvent(t, w, evidenceIdentity, capability, l.policy)
}

// The adapter's reader carries the read circuits and each role's read capability; with no read capability named the reads consult no circuit, as before. A named capability the pack gives no
// limits for, or no circuit limits at all, names the pack's member and builds nothing (never a default circuit).
func TestCAP01TheStandInReaderIsGuardedByTheNamedReadCapabilities(t *testing.T) {
	t.Parallel()
	in := eaIn(t)
	in.Circuits = &circuitLimits{params: map[string]breaker.Params{}, policy: breaker.Policy{MinSamples: 1, Cooldown: time.Second}}
	for _, c := range []string{"acme.cap.read_a", "acme.cap.read_b", "acme.cap.read_c"} {
		p, err := breaker.ParamsOfV3(contracts.CapabilityDescriptorV3Limits{RatePerPrincipalPerHour: 1, TimeoutMs: 1000, CircuitBreaker: contracts.CapabilityDescriptorV3LimitsCircuitBreaker{ErrorRate: json.Number("0.5"), WindowS: 60}})
		if err != nil {
			t.Fatal(err)
		}
		in.Circuits.params[c] = p
	}
	bare := in.Pack
	in.Pack = packReading(t, bare, map[string]string{"acme.src.primary": "acme.cap.read_a", "acme.src.switch": "acme.cap.read_b", "acme.src.destination": "acme.cap.read_c"})
	var buf bytes.Buffer
	in.Log = slog.New(slog.NewTextHandler(&buf, nil))
	router, gaps := buildEvidenceAdapters(in)
	if got := circuitLines(t, &buf); len(got) != 0 {
		t.Errorf("start-up lines %q; want none: every read has its circuit", got)
	}
	if len(gaps) != 0 || router["ten_aa"] == nil {
		t.Fatalf("router %v, gaps %v", router, gaps)
	}
	r, ok := capReader(t, router)
	if !ok || r.Circuits == nil {
		t.Fatal("the stand-in reader has no circuits")
	}
	if r.Sources.Primary.ReadCapability != "acme.cap.read_a" || r.Sources.Switch.ReadCapability != "acme.cap.read_b" || r.Sources.Destination.ReadCapability != "acme.cap.read_c" {
		t.Errorf("sources %+v; want each role's read capability", r.Sources)
	}

	none := eaIn(t)
	none.Log = in.Log
	router, _ = buildEvidenceAdapters(none)
	if got := circuitLines(t, &buf); len(got) != 1 || !strings.Contains(got[0], "side=reads") || !strings.Contains(got[0], "part=evidence_sources_read_capability") { // SR2, noema#1548 condition 7
		t.Errorf("start-up lines %q; want one that says the reads have no circuit because the pack names no read capability", got)
	}
	if r, ok := capReader(t, router); !ok || r.Circuits != nil {
		t.Errorf("no read capability named, yet the reader has circuits")
	}

	for name, change := range map[string]func(*evidenceAdapterIn){
		"a capability with no limits": func(in *evidenceAdapterIn) {
			in.Pack = packReading(t, bare, map[string]string{"acme.src.primary": "acme.cap.read_a", "acme.src.switch": "acme.cap.unknown", "acme.src.destination": "acme.cap.read_c"})
		},
		"one source that names none": func(in *evidenceAdapterIn) {
			in.Pack = packReading(t, bare, map[string]string{"acme.src.primary": "acme.cap.read_a", "acme.src.destination": "acme.cap.read_c"})
		},
		"a name that is not a string": func(in *evidenceAdapterIn) {
			in.Pack = []byte(strings.Replace(string(in.Pack), `"acme.cap.read_b"`, `7`, 1))
		},
		"one source listed twice": func(in *evidenceAdapterIn) {
			in.Pack = []byte(strings.Replace(string(in.Pack), `"evidence_sources":[`, `"evidence_sources":[{"source_id":"acme.src.switch","read_capability":"acme.cap.read_a"},`, 1))
		},
		"no circuit limits": func(in *evidenceAdapterIn) { in.Circuits = nil },
	} {
		broken := in
		change(&broken)
		if router, gaps := buildEvidenceAdapters(broken); router != nil || !slices.Equal(gaps, []string{gapReadCapability}) {
			t.Errorf("%s: router %v, gaps %v; want the pack's member named", name, router, gaps)
		}
	}
}

// packReading is the pack with a read capability named for each given evidence source; a source it does not list yet is added.
func packReading(t *testing.T, pack []byte, reads map[string]string) []byte {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(pack, &doc); err != nil {
		t.Fatal(err)
	}
	var sources []map[string]json.RawMessage
	if err := json.Unmarshal(doc["evidence_sources"], &sources); err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, src := range sources {
		var id string
		if err := json.Unmarshal(src["source_id"], &id); err != nil {
			t.Fatal(err)
		}
		if c, ok := reads[id]; ok {
			src["read_capability"] = json.RawMessage(strconv.Quote(c))
			found++
		}
	}
	if found != len(reads) {
		t.Fatalf("%d of %d sources are in the pack", found, len(reads))
	}
	raw, err := json.Marshal(sources)
	if err != nil {
		t.Fatal(err)
	}
	doc["evidence_sources"] = raw
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// capReader is the stand-in tenant's reader inside its adapter.
func capReader(t *testing.T, router tenantEvidence) (*portread.TransactionReader, bool) {
	t.Helper()
	a, ok := router["ten_aa"].(*readseal.Adapter)
	if !ok {
		return nil, false
	}
	r, ok := a.Transactions.(*portread.TransactionReader) // the generic transaction reader (EVD-07 slice 2)
	return r, ok
}

// A1949: no evidence setting of the deployment names a capability; which read capability guards a source is the pack's to say. The verifier's and the explainer's settings go with noema#1764.
func TestCAP01NoEvidenceSettingNamesACapability(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("compose_evidence_settings.go")
	if err != nil {
		t.Fatal(err)
	}
	if m := regexp.MustCompile(`"NOEMA_[A-Z_]*CAPABILITY`).Find(raw); m != nil {
		t.Errorf("the settings read %s", m)
	}
}
