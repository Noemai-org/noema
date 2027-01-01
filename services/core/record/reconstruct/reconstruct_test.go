package reconstruct_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// -update rewrites the golden reconstructions in testdata/. tools/contracts/test_reconstruction_golden.py validates
// the committed files against contracts/schemas/reconstruction.v3.json.
var update = flag.Bool("update", false, "rewrite testdata/*.golden.json")

func TestMain(m *testing.M) { testpg.Main(m) }

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return c
}

// zeros is entropy for test IDs: with a clock that moves one second per event, every ID is unique and the same on
// every run, so a reconstruction can be compared byte for byte with a committed golden file.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

type world struct {
	admin   *pgxpool.Pool
	writers map[string]*pgxpool.Pool // per tenant: appends as that tenant's execution_rw login, through record_lock_head_t and record_insert_t only
	readers map[string]*pgxpool.Pool // per tenant: reads as that tenant's record_read login, through record_read_chain_t only (migration 0004)
	dsn     string
	clk     *clock.Manual
	app     *chain.Appender
}

const (
	tenant = "ten_synth01"
	other  = "ten_synth02"
)

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{tenant, other} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	writers, readers := map[string]*pgxpool.Pool{}, map[string]*pgxpool.Pool{}
	for _, id := range []string{tenant, other} {
		writers[id] = testpg.TenantLogin(t, admin, dsn, "execution_rw", id)
		readers[id] = testpg.TenantLogin(t, admin, dsn, "record_read", id)
	}
	clk := clock.NewManual(time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC))
	return &world{admin: admin, writers: writers, readers: readers, dsn: dsn, clk: clk, app: &chain.Appender{Clock: clk, IDs: ids.New(clk, zeros{}), Signers: recordsig.All(t, admin, "reconstruct", nil)}}
}

// dbs is the TenantDBs of the world's per-tenant read logins.
type dbs struct{ pools map[string]*pgxpool.Pool }

func (d dbs) For(tenantID string) (reconstruct.TxBeginner, error) {
	p, ok := d.pools[tenantID]
	if !ok {
		return nil, errors.New("no pool for tenant " + tenantID)
	}
	return p, nil
}

func (w *world) dbs() reconstruct.TenantDBs { return dbs{w.readers} }

// ev is one Record event of a story, before it is appended.
type ev struct {
	writtenBy, actor, eventType, objectRef, kind, reason string
	payload                                              map[string]any
	// unguarded appends the event without the payload digit-run guard of A184 (recordsig.AppendUnguarded): only a test that must put a long digit run into the Record to prove
	// that the reader masks it sets it, and it calls testpg.AllowUnguardedRecord for the same reason.
	unguarded bool
}

// groupOfEmitter is the group role whose login writes as a power's own emitter (migration 0004, DEBT-07). Any other emitter is
// written through a login that the mapping binds to it, with the execution group's privileges.
var groupOfEmitter = map[string]string{"core-trust": "trust_rw", "core-execution": "execution_rw", "core-outcome": "outcome_rw", "core-evidence": "evidence_rw", "core-workflows": "orchestrator_rw"}

// writer is the pool of the login bound to the emitter for the tenant. Logins are created on first use.
func (w *world) writer(t *testing.T, tenant, emitter string) *pgxpool.Pool {
	t.Helper()
	if emitter == "core-execution" {
		return w.writers[tenant]
	}
	key := tenant + "/" + emitter
	if p, ok := w.writers[key]; ok {
		return p
	}
	if group, ok := groupOfEmitter[emitter]; ok {
		w.writers[key] = testpg.TenantLogin(t, w.admin, w.dsn, group, tenant)
	} else {
		w.writers[key] = testpg.EmitterLogin(t, w.admin, w.dsn, tenant, emitter)
	}
	return w.writers[key]
}

func (w *world) append(t *testing.T, tenantID, corr string, events ...ev) []chain.Stored {
	t.Helper()
	var out []chain.Stored
	for _, e := range events {
		w.clk.Advance(time.Second)
		tx, err := w.writer(t, tenantID, e.writtenBy).Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		actor := e.actor
		if actor == "" {
			actor = e.writtenBy
		}
		ce := chain.Event{TenantID: tenantID, CorrelationID: corr, WrittenBy: e.writtenBy, Actor: actor,
			EventType: e.eventType, Kind: e.kind, Reason: e.reason, ObjectRef: e.objectRef, Payload: e.payload}
		var st chain.Stored
		if e.unguarded {
			st = recordsig.AppendUnguarded(t, w.app, tx, ce)
			err = nil
		} else {
			st, err = w.app.Append(ctx(t), tx, ce)
		}
		if err != nil {
			_ = tx.Rollback(ctx(t))
			t.Fatalf("append %s: %v", e.eventType, err)
		}
		if err := tx.Commit(ctx(t)); err != nil {
			t.Fatal(err)
		}
		out = append(out, st)
	}
	return out
}

// Synthetic stories (AGENT-25): no real person, account or institution. The pack IDs use the neutral "test" vertical.
const (
	customer   = "customer:usr_synth_014"
	target     = "test.transaction:TX0001"
	capability = "test.cap.create_case"
	grantID    = "grt_synth0001"
)

// us01 is US-01 "Unique transaction" (PERD v1.19 story table): decision ALLOW, zero grants issued, the explanation
// cites a KNOWN state, the Record holds CANDIDATES_RESOLVED with one candidate and a margin of at least 3500 basis points. The
// payload holds integers only (PERD 32.1): scores and the margin are whole basis points (A725). The event is written by core-trust (A725): the ranking is Trust's.
func us01() []ev {
	return []ev{
		{writtenBy: "core-edge", actor: customer, eventType: "SESSION_VALIDATED", objectRef: "ses_synth0001", payload: map[string]any{"channel": "TEXT", "locale": "en"}},
		{writtenBy: "core-edge", actor: customer, eventType: "INPUT_RECEIVED", objectRef: "req_synth0001", payload: map[string]any{"channel": "TEXT", "request_id": "req_synth0001"}},
		{writtenBy: "core-edge", eventType: "INTENT_PROPOSED", objectRef: "int_synth0001", payload: map[string]any{"intent_node": "test.intent.locate_transfer", "note": "model text is never a fact"}},
		{writtenBy: "core-edge", actor: customer, eventType: "INTENT_ADMITTED", objectRef: "int_synth0001", payload: map[string]any{"intent_node": "test.intent.locate_transfer", "intent_id": "int_synth0001"}},
		{writtenBy: "core-trust", eventType: "CANDIDATES_RESOLVED", objectRef: "cns_synth0001", payload: map[string]any{"state": "AUTO_RESOLVED", "resolved_target": target, "candidate_count": 1, "above_floor": 1, "top_bp": 9100, "second_bp": 0, "margin_bp": 4100}},
		{writtenBy: "core-evidence", eventType: "EVIDENCE_READ", objectRef: "evr_synth0001", payload: map[string]any{"fact_status": "KNOWN", "source": "mock-ledger"}},
		{writtenBy: "core-trust", eventType: "STATE_RECONCILED", objectRef: "rec_synth0001", payload: map[string]any{"classification": "SUCCESS_CONFIRMED", "fact_status": "KNOWN"}},
		{writtenBy: "core-trust", eventType: "POLICY_EVALUATED", objectRef: "dec_synth0001", payload: map[string]any{"policy_id": "test.policy.read_only", "policy_version": "3"}},
		{writtenBy: "core-trust", eventType: "DECISION_MADE", objectRef: "dec_synth0001", payload: map[string]any{"decision_outcome": "ALLOW", "reason_codes": []any{"STATE_KNOWN"}, "decision_id": "dec_synth0001"}},
		{writtenBy: "core-edge", eventType: "EXPLANATION_RENDERED", objectRef: "exp_synth0001", payload: map[string]any{"claims": []any{
			map[string]any{"fact_id": "f1", "text": "Your transfer ending 0001 has settled.", "bound_fact_status": "KNOWN", "disclosed_refs": []any{target}},
		}}},
	}
}

// us06 is US-06 "Silent success": the receipt is OUTCOME_UNKNOWN, the verdict is ACHIEVED from a read by idempotency
// key, and there is exactly one dispatch.
func us06() []ev {
	return []ev{
		{writtenBy: "core-trust", eventType: "DECISION_MADE", objectRef: "dec_synth0006", payload: map[string]any{"decision_outcome": "ALLOW", "decision_id": "dec_synth0006"}},
		{writtenBy: "core-trust", eventType: "PLAN_CREATED", objectRef: "pln_synth0006", payload: map[string]any{"plan_id": "pln_synth0006", "capability_id": capability}},
		{writtenBy: "core-trust", eventType: "GRANT_ISSUED", objectRef: grantID, payload: map[string]any{"grant_id": grantID, "capability_id": capability, "expires_at": "2026-11-02T10:00:00Z"}},
		{writtenBy: "core-execution", eventType: "REVALIDATION_PASSED", objectRef: grantID, payload: map[string]any{"grant_id": grantID}},
		{writtenBy: "core-execution", eventType: "GRANT_SPENT", objectRef: grantID, payload: map[string]any{"grant_id": grantID, "attempt": 1, "idempotency_key": "idk_v1_synth"}},
		{writtenBy: "core-execution", eventType: "DISPATCH_ATTEMPTED", objectRef: grantID, payload: map[string]any{"attempt": 1, "logical_action": capability}},
		{writtenBy: "core-execution", eventType: "RECEIPT", objectRef: grantID, payload: map[string]any{"receipt_id": "rcp_synth0006", "grant_id": grantID, "attempt": 1,
			"logical_action": capability, "execution_state": "OUTCOME_UNKNOWN", "transport_result": "TIMEOUT"}},
		{writtenBy: "core-outcome", eventType: "VERIFICATION_READ", objectRef: "ver_synth0006", payload: map[string]any{"capability_id": capability, "fact_status": "KNOWN", "source": "mock-case"}},
		{writtenBy: "core-outcome", eventType: "VERDICT", objectRef: "ver_synth0006", payload: map[string]any{"capability_id": capability, "verdict": "ACHIEVED", "verdict_id": "ver_synth0006"}},
		{writtenBy: "core-edge", eventType: "EXPLANATION_RENDERED", objectRef: "exp_synth0006", payload: map[string]any{"claims": []any{
			map[string]any{"fact_id": "f1", "text": "Your case was opened once.", "bound_fact_status": "KNOWN", "disclosed_refs": []any{}},
		}}},
	}
}

func build(t *testing.T, w *world, tenantID, corr string) ([]byte, error) {
	t.Helper()
	return reconstruct.Build(ctx(t), w.readers[tenantID], tenantID, corr)
}

type body struct {
	Chain struct {
		Verified    bool   `json:"verified"`
		HeadEventID string `json:"head_event_id"`
	} `json:"chain"`
	Events []struct {
		EventID   string `json:"event_id"`
		EventType string `json:"event_type"`
	} `json:"events"`
	Sections []struct {
		Kind  string `json:"kind"`
		Items []struct {
			RecordEventID string         `json:"record_event_id"`
			Basis         string         `json:"basis"`
			Facts         map[string]any `json:"facts"`
		} `json:"items"`
	} `json:"sections"`
	Timeline []struct {
		RecordEventID string `json:"record_event_id"`
		EventType     string `json:"event_type"`
		Text          string `json:"text"`
	} `json:"timeline"`
}

func parse(t *testing.T, raw []byte) body {
	t.Helper()
	var b body
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&b); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	return b
}

func (b body) section(kind string) []struct {
	RecordEventID string         `json:"record_event_id"`
	Basis         string         `json:"basis"`
	Facts         map[string]any `json:"facts"`
} {
	for _, s := range b.Sections {
		if s.Kind == kind {
			return s.Items
		}
	}
	return nil
}

// checkCitations: every item and timeline line cites an event of the body, and every event is in the timeline, in
// chain order (REQ-AUD-003: each element cites its record_event_id; built only from Record events), except POLICY_EVALUATED: its payload holds core
// reason codes, so the reader leaves it out of the timeline (EXP-01, A2382; reconstruction.v5 and v6 refuse such an entry).
func checkCitations(t *testing.T, b body, want []chain.Stored) {
	t.Helper()
	var onTimeline []chain.Stored
	for i, w := range want {
		if i < len(b.Events) && b.Events[i].EventType != "POLICY_EVALUATED" {
			onTimeline = append(onTimeline, w)
		}
	}
	if len(b.Events) != len(want) || len(b.Timeline) != len(onTimeline) {
		t.Fatalf("%d events and %d timeline lines, want %d events and %d timeline lines", len(b.Events), len(b.Timeline), len(want), len(onTimeline))
	}
	in := map[string]bool{}
	for i, e := range b.Events {
		if e.EventID != want[i].EventID {
			t.Fatalf("event %d is %s, want %s in chain order", i, e.EventID, want[i].EventID)
		}
		in[e.EventID] = true
	}
	for i, l := range b.Timeline {
		if l.RecordEventID != onTimeline[i].EventID {
			t.Fatalf("timeline line %d is %s, want %s in chain order", i, l.RecordEventID, onTimeline[i].EventID)
		}
	}
	kinds := []string{"WHO", "REQUEST", "AMBIGUITY", "RESOLUTION", "OBSERVED_STATE", "POLICY", "AUTHORITY", "DECISION", "ACTION",
		"DOWNSTREAM_RESULT", "VERIFICATION", "EXPLANATION"}
	if len(b.Sections) != len(kinds) {
		t.Fatalf("%d sections, want 12", len(b.Sections))
	}
	for i, s := range b.Sections {
		if s.Kind != kinds[i] {
			t.Fatalf("section %d is %s, want %s", i, s.Kind, kinds[i])
		}
		for _, it := range s.Items {
			if !in[it.RecordEventID] {
				t.Fatalf("%s item cites %s, which is not an event of this reconstruction", s.Kind, it.RecordEventID)
			}
		}
	}
	if !b.Chain.Verified || b.Chain.HeadEventID != want[len(want)-1].EventID {
		t.Fatalf("chain %+v, want verified with head %s", b.Chain, want[len(want)-1].EventID)
	}
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden.json")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(got, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden (run with -update to create it): %v", err)
	}
	if !bytes.Equal(append(got, '\n'), want) {
		t.Fatalf("%s differs from %s", name, path)
	}
}

// US-01 reconstructs from the Record alone (REQ-AUD-003, INV-10): ALLOW, no grant, one candidate with a margin of 4100 basis points, a
// KNOWN state cited by the explanation. INTENT_PROPOSED (model output) is in the timeline and in no section.
func TestUS01ReconstructsFromTheRecordAlone(t *testing.T) {
	w := newWorld(t)
	st := w.append(t, tenant, "corr_us01", us01()...)
	raw, err := build(t, w, tenant, "corr_us01")
	if err != nil {
		t.Fatal(err)
	}
	b := parse(t, raw)
	checkCitations(t, b, st)
	res := b.section("RESOLUTION")
	if len(res) != 1 || res[0].Facts["candidate_count"] != json.Number("1") || res[0].Facts["margin_bp"] != json.Number("4100") || res[0].Facts["top_bp"] != json.Number("9100") || res[0].Facts["state"] != "AUTO_RESOLVED" || res[0].Facts["resolved_target"] != target {
		t.Fatalf("RESOLUTION %+v, want one candidate, margin 4100 bp, top 9100 bp, AUTO_RESOLVED, target %s", res, target)
	}
	if d := b.section("DECISION"); len(d) != 1 || d[0].Facts["decision_outcome"] != "ALLOW" || d[0].Basis != "RULE" {
		t.Fatalf("DECISION %+v, want one ALLOW on a rule", d)
	}
	if a := b.section("ACTION"); len(a) != 0 {
		t.Fatalf("ACTION %+v, want none: US-01 issues no grant", a)
	}
	for _, e := range b.Events {
		if e.EventType == "GRANT_ISSUED" {
			t.Fatal("US-01 has a GRANT_ISSUED event")
		}
	}
	if x := b.section("EXPLANATION"); len(x) != 1 || x[0].Facts["bound_fact_status"] != "KNOWN" {
		t.Fatalf("EXPLANATION %+v, want one claim bound to a KNOWN fact", x)
	}
	if who := b.section("WHO"); len(who) != 1 || who[0].Basis != "PRINCIPAL_ACTION" {
		t.Fatalf("WHO %+v, want the authenticated session", who)
	}
	for _, s := range b.Sections {
		for _, it := range s.Items {
			if it.RecordEventID == st[2].EventID {
				t.Fatalf("the model's INTENT_PROPOSED is cited as a fact in %s", s.Kind)
			}
		}
	}
	golden(t, "us01", raw)
}

// US-06 reconstructs from the Record alone: one dispatch, its receipt OUTCOME_UNKNOWN on a VALID grant, then a
// verdict ACHIEVED from a read (INV-07: the timeout stays unknown until Outcome says otherwise).
func TestUS06ReconstructsFromTheRecordAlone(t *testing.T) {
	w := newWorld(t)
	st := w.append(t, tenant, "corr_us06", us06()...)
	raw, err := build(t, w, tenant, "corr_us06")
	if err != nil {
		t.Fatal(err)
	}
	b := parse(t, raw)
	checkCitations(t, b, st)
	act := b.section("ACTION")
	if len(act) != 1 {
		t.Fatalf("ACTION has %d items, want exactly one dispatch", len(act))
	}
	f := act[0].Facts
	if f["execution_state"] != "OUTCOME_UNKNOWN" || f["grant_state"] != "VALID" || f["capability_id"] != capability || f["attempt"] != json.Number("1") {
		t.Fatalf("ACTION facts %v, want OUTCOME_UNKNOWN on a VALID grant, attempt 1", f)
	}
	if v := b.section("VERIFICATION"); len(v) != 1 || v[0].Facts["verdict"] != "ACHIEVED" || v[0].Basis != "EVIDENCE" {
		t.Fatalf("VERIFICATION %+v, want one ACHIEVED on evidence", v)
	}
	if d := b.section("DOWNSTREAM_RESULT"); len(d) != 1 || d[0].RecordEventID != st[7].EventID {
		t.Fatalf("DOWNSTREAM_RESULT %+v, want the verification read", d)
	}
	golden(t, "us06", raw)
}

// REQ-AUD-003 acceptance, "reproducible": the same Record gives the same bytes, and appends to other correlations or
// tenants afterwards do not change a finished correlation's body.
func TestReconstructionIsReproducible(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, "corr_us06", us06()...)
	first, err := build(t, w, tenant, "corr_us06")
	if err != nil {
		t.Fatal(err)
	}
	w.append(t, tenant, "corr_us01", us01()...)
	w.append(t, other, "corr_us06", us06()...)
	second, err := build(t, w, tenant, "corr_us06")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("the reconstruction changed after unrelated appends")
	}
}

// INV-11, REQ-AUD-003 failure behaviour: a broken chain is refused, never reconstructed. Each kind of tampering, in the
// requested correlation or in another one of the same tenant, makes Build return ErrIntegrity and serve nothing.
func TestABrokenChainIsRefusedNotReconstructed(t *testing.T) {
	cases := []struct{ name, sql string }{
		{"an edited hashed body", `UPDATE record_event SET body = jsonb_set(body, '{object_ref}', '"grt_forged01"') WHERE seq = 3`},
		{"an edited body and its column", `UPDATE record_event SET body = jsonb_set(body, '{object_ref}', '"grt_forged01"'), object_ref = 'grt_forged01' WHERE seq = 3`},
		{"a broken prior hash", `UPDATE record_event SET prev_hash = 'sha256:` + strings.Repeat("1", 64) + `' WHERE seq = 4`},
		{"a deleted event", `DELETE FROM record_event WHERE seq = 5`},
		{"an edited payload", `UPDATE record_event SET payload = '{"verdict": "ACHIEVED"}' WHERE seq = 7`},
		{"an edited event type column", `UPDATE record_event SET event_type = 'VERDICT' WHERE seq = 6`},
		{"a break in another correlation of the tenant", `UPDATE record_event SET payload = '{"decision_outcome": "REJECT"}' WHERE seq = 19`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.append(t, tenant, "corr_us06", us06()...)
			w.append(t, tenant, "corr_us01", us01()...)
			if _, err := build(t, w, tenant, "corr_us06"); err != nil {
				t.Fatalf("a clean chain does not reconstruct: %v", err)
			}
			tamper(t, w, c.sql)
			raw, err := build(t, w, tenant, "corr_us06")
			var be *chain.BreakError
			if !errors.Is(err, reconstruct.ErrIntegrity) || !errors.As(err, &be) || raw != nil {
				t.Fatalf("tampering (%s): got %v and %d bytes, want ErrIntegrity with the break and nothing served", c.name, err, len(raw))
			}
		})
	}
}

// tamper edits the Record as an administrator who bypasses the triggers, the attack the chain exists to detect.
func tamper(t *testing.T, w *world, sql string) {
	t.Helper()
	conn, err := w.admin.Acquire(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx(t), `SET session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	tag, err := conn.Exec(ctx(t), sql)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("tamper %q: %v (%d rows)", sql, err, tag.RowsAffected())
	}
}

// Tenant isolation (INV-12, REQ-SEC-004): the tenant is the caller's, and another tenant's correlation is not found.
func TestAnotherTenantsCorrelationIsNotFound(t *testing.T) {
	w := newWorld(t)
	w.append(t, other, "corr_us06", us06()...)
	if _, err := build(t, w, tenant, "corr_us06"); !errors.Is(err, reconstruct.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
	if _, err := build(t, w, tenant, "corr_none01"); !errors.Is(err, reconstruct.ErrNotFound) {
		t.Fatalf("an unknown correlation: got %v, want ErrNotFound", err)
	}
}

// Migration 0003 (approved escalation E1): only record_read can reconstruct. The same call as execution_rw is refused
// by the database, and the refusal is not mistaken for a broken chain.
func TestOnlyRecordReadCanReconstruct(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, "corr_us06", us06()...)
	_, err := reconstruct.Build(ctx(t), w.writers[tenant], tenant, "corr_us06")
	if err == nil || errors.Is(err, reconstruct.ErrIntegrity) || !strings.Contains(err.Error(), "42501") {
		t.Fatalf("execution_rw: got %v, want a permission refusal (42501)", err)
	}
}

// A receipt whose capability is not a pack ID cannot be served under the contract, so the reconstruction is refused
// rather than served partially. Regression case for the receipts the ledger writes today (logical_action
// "ESCALATE_CASE", not a pack ID; reported in REC-03's pull request).
func TestAReceiptWithoutAPackCapabilityIsRefused(t *testing.T) {
	w := newWorld(t)
	events := us06()
	events[6].payload["logical_action"] = "ESCALATE_CASE"
	w.append(t, tenant, "corr_us06", events...)
	if _, err := build(t, w, tenant, "corr_us06"); !errors.Is(err, reconstruct.ErrUnprojectable) {
		t.Fatalf("got %v, want ErrUnprojectable", err)
	}
}

func TestBuildNeedsAContextDeadline(t *testing.T) {
	w := newWorld(t)
	if _, err := reconstruct.Build(context.Background(), w.readers[tenant], tenant, "corr_us06"); err == nil {
		t.Fatal("Build without a deadline did not fail")
	}
}

// --- The handler (approved escalation E2: library, handler, default-refuse authoriser; not wired into cmd/core) ---

type fixedAuth struct{ c Caller }

type Caller = reconstruct.Caller

func (f fixedAuth) Authenticate(*http.Request) (reconstruct.Caller, error) { return f.c, nil }

func serve(t *testing.T, h *reconstruct.Handler, corr string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(reconstruct.Route, h)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/reconstructions/"+corr, nil))
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("response is not JSON: %q", rec.Body.String())
	}
	return rec, out
}

func errorCode(t *testing.T, out map[string]any) (string, bool) {
	t.Helper()
	e, ok := out["error"].(map[string]any)
	if !ok {
		t.Fatalf("no error envelope: %v", out)
	}
	if _, ok := out["events"]; ok {
		t.Fatal("an error answer carries events")
	}
	return e["code"].(string), e["retryable"].(bool)
}

// The default authoriser refuses everything, and the database is never touched: DB is nil here, so any read would
// panic.
func TestTheDefaultAuthoriserRefusesEveryRequest(t *testing.T) {
	var log bytes.Buffer
	h := &reconstruct.Handler{IDs: ids.New(clock.NewManual(time.Unix(0, 0)), zeros{}), Log: slog.New(slog.NewJSONHandler(&log, nil))}
	rec, out := serve(t, h, "corr_us06")
	if code, retry := errorCode(t, out); rec.Code != http.StatusUnauthorized || code != "UNAUTHENTICATED" || retry {
		t.Fatalf("got %d %s, want 401 UNAUTHENTICATED, not retryable", rec.Code, code)
	}
	if !strings.Contains(log.String(), `"msg":"RECORD_ACCESSED"`) || !strings.Contains(log.String(), `"outcome":"UNAUTHENTICATED"`) {
		t.Fatalf("no RECORD_ACCESSED line for the refusal: %s", log.String())
	}
}

func TestTheHandlerServesOnlyItsRolesAndAnswersWithContractCodes(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, "corr_us06", us06()...)
	gen := ids.New(clock.NewManual(time.Unix(0, 0)), zeros{})
	audit := Caller{TenantID: tenant, Principal: "auditor:usr_synth_900", Roles: []string{"audit"}}

	for _, c := range []struct {
		name   string
		caller Caller
		corr   string
		status int
		code   string
	}{
		{"an operator with neither the ops nor the audit role", Caller{TenantID: tenant, Principal: "operator:usr_synth_1", Roles: []string{"viewer"}}, "corr_us06", 404, "NOT_FOUND_OR_NOT_AUTHORIZED"},
		{"an auditor of another tenant", Caller{TenantID: other, Principal: "auditor:usr_synth_2", Roles: []string{"audit"}}, "corr_us06", 404, "NOT_FOUND_OR_NOT_AUTHORIZED"},
		{"a malformed correlation ID", audit, "not-a-correlation", 400, "INPUT_INVALID"},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec, out := serve(t, &reconstruct.Handler{DBs: w.dbs(), Auth: fixedAuth{c.caller}, IDs: gen}, c.corr)
			if code, _ := errorCode(t, out); rec.Code != c.status || code != c.code {
				t.Fatalf("got %d %s, want %d %s", rec.Code, code, c.status, c.code)
			}
		})
	}

	t.Run("an auditor of the tenant", func(t *testing.T) {
		rec, _ := serve(t, &reconstruct.Handler{DBs: w.dbs(), Auth: fixedAuth{audit}, IDs: gen}, "corr_us06")
		want, err := build(t, w, tenant, "corr_us06")
		if err != nil {
			t.Fatal(err)
		}
		if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), want) || rec.Header().Get("Noema-Correlation-Id") != "corr_us06" {
			t.Fatalf("got %d, header %q; want 200 with the built body", rec.Code, rec.Header().Get("Noema-Correlation-Id"))
		}
	})

	t.Run("a broken chain answers 409 and serves nothing", func(t *testing.T) {
		tamper(t, w, `UPDATE record_event SET payload = '{"verdict": "ACHIEVED"}' WHERE seq = 7`)
		rec, out := serve(t, &reconstruct.Handler{DBs: w.dbs(), Auth: fixedAuth{audit}, IDs: gen}, "corr_us06")
		if code, retry := errorCode(t, out); rec.Code != http.StatusConflict || code != "RECORD_INTEGRITY_FAILURE" || retry {
			t.Fatalf("got %d %s, want 409 RECORD_INTEGRITY_FAILURE, not retryable", rec.Code, code)
		}
	})

	t.Run("a database the reader cannot reach is DEPENDENCY_UNAVAILABLE", func(t *testing.T) {
		closed, err := db.OpenAsRole(ctx(t), w.dsn, "record_read")
		if err != nil {
			t.Fatal(err)
		}
		closed.Close()
		rec, out := serve(t, &reconstruct.Handler{DBs: dbs{map[string]*pgxpool.Pool{tenant: closed}}, Auth: fixedAuth{audit}, IDs: gen}, "corr_us06")
		if code, retry := errorCode(t, out); rec.Code != http.StatusServiceUnavailable || code != "DEPENDENCY_UNAVAILABLE" || !retry {
			t.Fatalf("got %d %s retryable=%v, want 503 DEPENDENCY_UNAVAILABLE, retryable", rec.Code, code, retry)
		}
	})
}

// REQ-AUD-003 (reads are logged in the access log, not the chain): against a real Record, a served call and each kind of refusal write exactly one RECORD_ACCESSED line
// with the tenant, the principal and the outcome code, and nothing of the Record's content.
func TestEveryCallThatReachesTheHandlerWritesOneRecordAccessedLineWithItsOutcome(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, "corr_us06", us06()...)
	gen := ids.New(clock.NewManual(time.Unix(0, 0)), zeros{})
	audit := Caller{TenantID: tenant, Principal: "auditor:usr_synth_900", Roles: []string{"audit"}}
	for _, c := range []struct {
		name    string
		caller  Caller
		corr    string
		outcome string
	}{
		{"a served reconstruction", audit, "corr_us06", "SERVED"},
		{"a correlation that does not exist", audit, "corr_nothing01", "NOT_FOUND_OR_NOT_AUTHORIZED"},
		{"a refused kind of caller", Caller{TenantID: tenant, Principal: "customer:usr_synth_3", Roles: []string{"audit"}}, "corr_us06", "NOT_FOUND_OR_NOT_AUTHORIZED"},
		{"another tenant's caller", Caller{TenantID: other, Principal: "auditor:usr_synth_2", Roles: []string{"audit"}}, "corr_us06", "NOT_FOUND_OR_NOT_AUTHORIZED"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var log bytes.Buffer
			serve(t, &reconstruct.Handler{DBs: w.dbs(), Auth: fixedAuth{c.caller}, IDs: gen, Log: slog.New(slog.NewJSONHandler(&log, nil))}, c.corr)
			line := log.String()
			if n := strings.Count(line, `"msg":"RECORD_ACCESSED"`); n != 1 {
				t.Fatalf("%d RECORD_ACCESSED lines, want 1: %s", n, line)
			}
			for _, want := range []string{`"outcome":"` + c.outcome + `"`, `"tenant_id":"` + c.caller.TenantID + `"`, `"principal":"` + c.caller.Principal + `"`, `"role":"audit"`} {
				if !strings.Contains(line, want) {
					t.Errorf("access log %s lacks %s", line, want)
				}
			}
			if strings.Contains(line, "locate_transfer") || strings.Contains(line, "synth0001") {
				t.Errorf("the access log carries Record content: %s", line)
			}
		})
	}
}

// REQ-AUD-003 expected behaviour: P95 < 1 s for a case with 200 events [REC]. Measured on a real Record of 200 events
// in the requested correlation, after 200 events of another correlation (the whole tenant chain is verified).
func TestP95ForATwoHundredEventCaseIsUnderOneSecond(t *testing.T) {
	w := newWorld(t)
	filler := make([]ev, 0, 200)
	for i := 0; i < 200; i++ {
		filler = append(filler, ev{writtenBy: "core-evidence", eventType: "EVIDENCE_READ", objectRef: fmt.Sprintf("evr_synth%04d", i),
			payload: map[string]any{"fact_status": "KNOWN", "source": "mock-ledger"}})
	}
	w.append(t, tenant, "corr_other01", filler...)
	w.append(t, tenant, "corr_big0001", filler...)
	const runs = 20
	wall := clock.System{} // the measured duration is real time; platform/clock is the only source of it
	took := make([]time.Duration, 0, runs)
	for i := 0; i < runs; i++ {
		start := wall.Now()
		if _, err := build(t, w, tenant, "corr_big0001"); err != nil {
			t.Fatal(err)
		}
		took = append(took, wall.Now().Sub(start))
	}
	sort.Slice(took, func(i, j int) bool { return took[i] < took[j] })
	p95 := took[runs*95/100-1]
	t.Logf("P95 over %d builds of a 200-event case in a 400-event chain: %v (budget 1s)", runs, p95)
	if p95 >= time.Second {
		t.Fatalf("P95 %v, budget 1s", p95)
	}
}

// REQ-AUD-003, A110 (DEC-2026-11-08, PERD 39.4), A370 as relayed: the audit role is served; ops, customers and approvers never are, even if a session wrongly carried an
// allowed role (INV-12: the principal kind is the session's). The default is to refuse ops: the handler's own authoriser does not rely on the edge's role gate for it.
func TestAuditIsServedAndOpsCustomersAndApproversNeverAre(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, "corr_us06", us06()...)
	gen := ids.New(clock.NewManual(time.Unix(0, 0)), zeros{})
	for _, c := range []struct {
		name   string
		caller Caller
		status int
	}{
		{"ops", Caller{TenantID: tenant, Principal: "operator:usr_synth_1", Roles: []string{"ops"}}, 404},
		{"ops with the operator kind and a second role it does not need", Caller{TenantID: tenant, Principal: "operator:usr_synth_1", Roles: []string{"ops", "viewer"}}, 404},
		{"audit", Caller{TenantID: tenant, Principal: "auditor:usr_synth_2", Roles: []string{"audit"}}, 200},
		{"a customer, even with the audit role", Caller{TenantID: tenant, Principal: "customer:usr_synth_3", Roles: []string{"audit"}}, 404},
		{"an approver, even with the ops role", Caller{TenantID: tenant, Principal: "approver:usr_synth_4", Roles: []string{"ops"}}, 404},
		{"a customer role", Caller{TenantID: tenant, Principal: "operator:usr_synth_5", Roles: []string{"customer"}}, 404},
		{"no principal", Caller{TenantID: tenant, Roles: []string{"audit"}}, 404},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec, out := serve(t, &reconstruct.Handler{DBs: w.dbs(), Auth: fixedAuth{c.caller}, IDs: gen}, "corr_us06")
			if rec.Code != c.status {
				t.Fatalf("got %d, want %d", rec.Code, c.status)
			}
			if c.status != 200 {
				if code, _ := errorCode(t, out); code != "NOT_FOUND_OR_NOT_AUTHORIZED" {
					t.Fatalf("code %s, want NOT_FOUND_OR_NOT_AUTHORIZED", code)
				}
			}
		})
	}
}

// A154 (relayed, to be committed): the maximum unmasked digit run is 4 on every outward surface, in whatever script the digits are written. Full-width,
// Arabic-Indic and Devanagari digits, and a run that mixes scripts, are digits (Unicode Nd) like ASCII ones; a four-digit run in any script is left alone.
func TestServedFactsAreMaskedWhateverTheScriptOfTheDigits(t *testing.T) {
	w := newWorld(t)
	events := us01()
	events[9].payload = map[string]any{"claims": []any{
		map[string]any{"fact_id": "f1", "text": "A \uff10\uff11\uff12\uff13\uff14\uff15\uff16\uff17 B \u0660\u0661\u0662\u0663\u0664\u0665\u0666 C \u0967\u0968\u0969\u096a\u096b\u096c D 12345\u0666\u0667\u0668\u0669 E \u0661\u0662\u0663\u0664 F 1234 G H 12345 I",
			"bound_fact_status": "KNOWN", "disclosed_refs": []any{target}},
	}}
	// The Record never holds such a run (A184, A154: the append guard refuses it). This test writes it on purpose, to prove that the reader would still mask it.
	testpg.AllowUnguardedRecord(t, w.dsn)
	events[9].unguarded = true
	w.append(t, tenant, "corr_us01", events...)
	raw, err := build(t, w, tenant, "corr_us01")
	if err != nil {
		t.Fatal(err)
	}
	want := "A ****\uff14\uff15\uff16\uff17 B ***\u0663\u0664\u0665\u0666 C **\u0969\u096a\u096b\u096c D *****\u0666\u0667\u0668\u0669 E \u0661\u0662\u0663\u0664 F 1234 G H *2345 I"
	if got := parse(t, raw).section("EXPLANATION")[0].Facts["text"]; got != want {
		t.Fatalf("claim text %q, want %q", got, want)
	}
}

// Codex P1 on noema#492 (A154): an `_id` fact was served as written whatever its value, so a payload that put an account-number-shaped value in `request_id` or
// `decision_id` was served whole. An ID is exempt from masking only when it is the contract shape of that key (its prefix and a 2 to 32 character body); any other
// value is masked like every scalar. A minted ID (26 Crockford characters) that holds a long digit run is still served as written, because other facts cite it (project_mask_test.go).
func TestAnIdFactIsServedAsWrittenOnlyWhenItHasTheShapeOfItsKey(t *testing.T) {
	w := newWorld(t)
	events := us01()
	events[1].payload["request_id"] = "see req_ab 0123456789"   // no prefix: a number, not a request ID
	events[8].payload["decision_id"] = "acct_0123456789"        // a prefix of another kind
	events[3].payload["intent_id"] = "int_AB123456CD"           // a shaped ID that is not a minted ID: masked
	events[7].payload["policy_id"] = "sim.pol.limit_0123456789" // a pack ID is masked like text
	// The Record never holds such values (A184, A154): this test writes them on purpose, to prove that the reader would still mask them.
	testpg.AllowUnguardedRecord(t, w.dsn)
	for _, i := range []int{1, 3, 7, 8} {
		events[i].unguarded = true
	}
	w.append(t, tenant, "corr_us01", events...)
	raw, err := build(t, w, tenant, "corr_us01")
	if err != nil {
		t.Fatal(err)
	}
	b := parse(t, raw)
	for _, c := range []struct{ section, key, want string }{
		{"REQUEST", "request_id", "see req_ab ******6789"},
		{"DECISION", "decision_id", "acct_******6789"},
		{"REQUEST", "intent_id", "int_AB**3456CD"},
		{"POLICY", "policy_id", "sim.pol.limit_******6789"},
	} {
		found := false
		for _, it := range b.section(c.section) {
			if got, ok := it.Facts[c.key]; ok {
				found = true
				if got != c.want {
					t.Errorf("%s.%s = %q, want %q", c.section, c.key, got, c.want)
				}
			}
		}
		if !found {
			t.Errorf("%s has no %s fact", c.section, c.key)
		}
	}
}

// REQ-AUD-003 Security ("Masked"), AGENTS.md section 7 (mask to the last four digits): a run of five or more digits in
// a served free-text or scalar fact keeps only its last four. References and IDs, which the contract patterns check
// and which the reader matches on, are not facts of this kind and are served as written.
func TestServedFactsAreMaskedToTheLastFourDigits(t *testing.T) {
	w := newWorld(t)
	events := us01()
	events[9].payload = map[string]any{"claims": []any{
		map[string]any{"fact_id": "f1", "text": "Sent from 0123456789 to 9876543210 on day 12.", "bound_fact_status": "KNOWN", "disclosed_refs": []any{target}},
	}}
	events[5].payload["source"] = "branch 4402211"
	// The Record never holds such a run (A184, A154: the append guard refuses it). This test writes it on purpose, to prove that the reader would still mask it.
	testpg.AllowUnguardedRecord(t, w.dsn)
	events[5].unguarded, events[9].unguarded = true, true
	w.append(t, tenant, "corr_us01", events...)
	raw, err := build(t, w, tenant, "corr_us01")
	if err != nil {
		t.Fatal(err)
	}
	b := parse(t, raw)
	if got := b.section("EXPLANATION")[0].Facts["text"]; got != "Sent from ******6789 to ******3210 on day 12." {
		t.Fatalf("claim text %q, want each long digit run masked to its last four", got)
	}
	if got := b.section("OBSERVED_STATE")[0].Facts["source"]; got != "branch ***2211" {
		t.Fatalf("source %q, want masked", got)
	}
	if got := b.section("RESOLUTION")[0].Facts["resolved_target"]; got != target {
		t.Fatalf("resolved_target %q, want the reference unchanged", got)
	}
	for _, digits := range []string{"0123456789", "9876543210", "4402211"} {
		if bytes.Contains(raw, []byte(digits)) {
			t.Fatalf("the body still contains %s", digits)
		}
	}
}

// REQ-SEC-004, INV-12 (REC-03, work order of 3 Nov 2026, DEBT-04): the handler takes the tenant from the authenticated caller and
// from nothing else. Two tenants hold the same correlation ID; each caller sees only its own tenant's events, whatever the request
// says about the tenant. This is the protection the handler gives. The database does not give it yet (DEBT-04, below).
func TestTheHandlerServesOnlyTheCallersTenantWhateverTheRequestSays(t *testing.T) {
	w := newWorld(t)
	mine := w.append(t, tenant, "corr_shared01", us06()...)
	theirs := w.append(t, other, "corr_shared01", us01()...)
	gen := ids.New(clock.NewManual(time.Unix(0, 0)), zeros{})
	ids := func(st []chain.Stored) map[string]bool {
		m := map[string]bool{}
		for _, s := range st {
			m[s.EventID] = true
		}
		return m
	}
	for _, c := range []struct {
		name           string
		caller         Caller
		want, mustMiss []chain.Stored
	}{
		{"the auditor of the first tenant", Caller{TenantID: tenant, Principal: "auditor:usr_synth_a", Roles: []string{"audit"}}, mine, theirs},
		{"the auditor of the second tenant", Caller{TenantID: other, Principal: "auditor:usr_synth_b", Roles: []string{"audit"}}, theirs, mine},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, ask := range []struct{ query, header string }{
				{"", ""},
				{"?tenant_id=" + other + "&tenant=" + other, ""},
				{"?tenant_id=" + tenant, "Noema-Tenant-Id"},
			} {
				mux := http.NewServeMux()
				mux.Handle(reconstruct.Route, &reconstruct.Handler{DBs: w.dbs(), Auth: fixedAuth{c.caller}, IDs: gen})
				req := httptest.NewRequest(http.MethodGet, "/v1/reconstructions/corr_shared01"+ask.query, nil)
				for _, h := range []string{"Noema-Tenant-Id", "X-Tenant-Id", "Tenant"} {
					req.Header.Set(h, map[bool]string{true: tenant, false: other}[c.caller.TenantID == other])
				}
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				if rec.Code != 200 {
					t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
				}
				body := parse(t, rec.Body.Bytes())
				got := map[string]bool{}
				for _, e := range body.Events {
					got[e.EventID] = true
				}
				if !reflect.DeepEqual(got, ids(c.want)) {
					t.Fatalf("the caller of %s got events %v, want exactly %v", c.caller.TenantID, got, ids(c.want))
				}
				for id := range ids(c.mustMiss) {
					if got[id] {
						t.Fatalf("the caller of %s was served %s, which belongs to the other tenant", c.caller.TenantID, id)
					}
				}
			}
		})
	}
}

// DEBT-04 option A (REQ-SEC-004, INV-12): at the database, a record_read login reads its own tenant's chain and no other. The
// function has no tenant argument and takes the tenant from the login, so naming another tenant is not possible. This replaces
// the test that was skipped while the staging exception of 3 Nov 2026 stood.
func TestRecordReadChainDeniesAnotherTenantAtTheDatabase(t *testing.T) {
	w := newWorld(t)
	mine := w.append(t, tenant, "corr_us06", us06()...)
	theirs := w.append(t, other, "corr_us06", us06()...)
	for name, c := range map[string]struct {
		login     string
		want, not []chain.Stored
	}{"the first tenant's login": {tenant, mine, theirs}, "the second tenant's login": {other, theirs, mine}} {
		rows, err := chain.ReadChain(ctx(t), w.readers[c.login])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := map[string]bool{}
		for _, r := range rows {
			got[r.EventID] = true
		}
		if len(got) != len(c.want) {
			t.Fatalf("%s read %d events, want exactly its own %d", name, len(got), len(c.want))
		}
		for _, s := range c.want {
			if !got[s.EventID] {
				t.Errorf("%s did not read its own event %s", name, s.EventID)
			}
		}
		for _, s := range c.not {
			if got[s.EventID] {
				t.Errorf("%s read %s, which belongs to the other tenant", name, s.EventID)
			}
		}
	}
	// The old function that took a tenant as an argument is gone, so there is no way to name another tenant.
	_, err := w.readers[tenant].Exec(ctx(t), `SELECT count(*) FROM record_read_chain($1)`, other)
	if err == nil {
		t.Fatal("record_read_chain(tenant) still exists")
	}
}

// A transaction whose reads fail and whose rollback is observed: the cleanup of a request must be bounded.
type observedTx struct {
	pgx.Tx
	called      bool
	errAtCall   error     // the context's state at the moment Rollback was called
	deadline    time.Time // and its deadline then
	hasDeadline bool
}

func (o *observedTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("the database is not answering")
}

func (o *observedTx) Rollback(ctx context.Context) error {
	o.called, o.errAtCall = true, ctx.Err()
	o.deadline, o.hasDeadline = ctx.Deadline()
	return nil
}

type observedDB struct{ tx *observedTx }

func (d observedDB) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) { return d.tx, nil }

// Review of noema#107 (major): the rollback of a request must neither depend on a deadline that has already passed nor run
// without a limit. A stalled database must not hold the request after the answer has been decided.
func TestTheRollbackAfterAFailedReadIsBoundedByItsOwnDeadline(t *testing.T) {
	tx := &observedTx{}
	parent, cancel := context.WithTimeout(context.Background(), time.Minute)
	cancel() // the request's own context is already over
	if _, err := reconstruct.Build(parent, observedDB{tx}, tenant, "corr_us06"); err == nil {
		t.Fatal("a read that fails was reported as success")
	}
	if !tx.called {
		t.Fatal("the transaction was not rolled back")
	}
	if tx.errAtCall != nil {
		t.Fatalf("the rollback was given a context that was already over (%v): it could never run", tx.errAtCall)
	}
	if !tx.hasDeadline {
		t.Fatal("the rollback has no deadline: a stalled database would hold the request for ever")
	}
	if left := tx.deadline.Sub(clock.System{}.Now()); left > 10*time.Second {
		t.Fatalf("the rollback may run for %v; it must be bounded to seconds", left)
	}
}

// S9 (REQ-AUD-003, INV-07): the process died after the dispatch was recorded and before the receipt. The write may have reached the target, so the
// ACTION section must show the attempt, as DISPATCHED with no receipt, and not leave the action empty. The capability is the one the dispatch
// recorded: logical_action is an action label (ESCALATE_CASE), not a pack capability.
func TestADispatchWithNoReceiptIsShownAsDispatchedWithItsCapability(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, "corr_s9", []ev{
		{writtenBy: "core-trust", eventType: "GRANT_ISSUED", objectRef: grantID, payload: map[string]any{"grant_id": grantID, "capability_id": capability, "expires_at": "2026-11-02T10:00:00Z"}},
		{writtenBy: "core-execution", eventType: "REVALIDATION_PASSED", objectRef: grantID, payload: map[string]any{"grant_id": grantID}},
		{writtenBy: "core-execution", eventType: "GRANT_SPENT", objectRef: grantID, payload: map[string]any{"grant_id": grantID, "attempt": 1}},
		{writtenBy: "core-execution", eventType: "DISPATCH_ATTEMPTED", objectRef: grantID, payload: map[string]any{"attempt": 1, "logical_action": "ESCALATE_CASE", "capability": capability}},
	}...)
	raw, err := build(t, w, tenant, "corr_s9")
	if err != nil {
		t.Fatal(err)
	}
	act := parse(t, raw).section("ACTION")
	if len(act) != 1 {
		t.Fatalf("ACTION has %d items, want the one dispatch", len(act))
	}
	f := act[0].Facts
	if f["execution_state"] != "DISPATCHED" || f["capability_id"] != capability || f["attempt"] != json.Number("1") || f["grant_state"] != "VALID" {
		t.Fatalf("ACTION facts %v, want DISPATCHED, %s, attempt 1, a VALID grant", f, capability)
	}
}

// A receipt takes the place of its dispatch: one attempt is one ACTION item, and the receipt's capability is the one the dispatch recorded.
func TestAReceiptReplacesItsDispatchAndTakesItsCapabilityFromTheDispatch(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, "corr_s9b", []ev{
		{writtenBy: "core-trust", eventType: "GRANT_ISSUED", objectRef: grantID, payload: map[string]any{"grant_id": grantID, "capability_id": capability, "expires_at": "2026-11-02T10:00:00Z"}},
		{writtenBy: "core-execution", eventType: "GRANT_SPENT", objectRef: grantID, payload: map[string]any{"grant_id": grantID, "attempt": 1}},
		{writtenBy: "core-execution", eventType: "DISPATCH_ATTEMPTED", objectRef: grantID, payload: map[string]any{"attempt": 1, "logical_action": "ESCALATE_CASE", "capability": capability}},
		{writtenBy: "core-execution", eventType: "RECEIPT", objectRef: grantID, payload: map[string]any{"receipt_id": "rcp_synth0009", "grant_id": grantID, "attempt": 1,
			"logical_action": "ESCALATE_CASE", "execution_state": "ACKNOWLEDGED", "transport_result": "ACK_2XX"}},
	}...)
	raw, err := build(t, w, tenant, "corr_s9b")
	if err != nil {
		t.Fatal(err)
	}
	act := parse(t, raw).section("ACTION")
	if len(act) != 1 || act[0].Facts["execution_state"] != "ACKNOWLEDGED" || act[0].Facts["capability_id"] != capability {
		t.Fatalf("ACTION %v, want one ACKNOWLEDGED item for %s", act, capability)
	}
}

// US-06 (A503; BO needs it): a decision that names its ESCALATE disposition shows the link in its DECISION facts, and the disposition decision comes first in the Record, so the
// reconstruction shows both, in order, from the Record alone. A decision with no disposition shows no such fact. REQ-AUD-003, REQ-TRU-010; INV-25.
func TestTheDecisionFactsNameTheDispositionTheDecisionLinks(t *testing.T) {
	w := newWorld(t)
	st := w.append(t, tenant, "corr_disp", []ev{
		{writtenBy: "core-trust", eventType: "DECISION_MADE", objectRef: "dec_synth0601", payload: map[string]any{"decision_outcome": "ESCALATE", "decision_id": "dec_synth0601"}},
		{writtenBy: "core-trust", eventType: "DECISION_MADE", objectRef: "dec_synth0602", payload: map[string]any{"decision_outcome": "ALLOW", "decision_id": "dec_synth0602", "disposition_decision_id": "dec_synth0601"}},
	}...)
	raw, err := build(t, w, tenant, "corr_disp")
	if err != nil {
		t.Fatal(err)
	}
	b := parse(t, raw)
	checkCitations(t, b, st)
	items := b.section("DECISION")
	if len(items) != 2 || items[0].RecordEventID != st[0].EventID || items[1].RecordEventID != st[1].EventID {
		t.Fatalf("DECISION items %+v, want the disposition first and the action decision second", items)
	}
	if _, ok := items[0].Facts["disposition_decision_id"]; ok {
		t.Errorf("the disposition's own item shows a disposition: %v", items[0].Facts)
	}
	if items[1].Facts["disposition_decision_id"] != "dec_synth0601" || items[1].Facts["decision_outcome"] != "ALLOW" {
		t.Errorf("the action decision's facts %v, want ALLOW linking dec_synth0601", items[1].Facts)
	}
}

// A1405 (GW1 case 5): a governed ESCALATE is a Record-only handoff, so its DECISION_MADE item must carry the handoff facts the reconstruction reads back: the outcome, the reason
// codes and the decision id. REQ-AUD-003, REQ-TRU-010; INV-25.
func TestAGovernedEscalateDecisionShowsItsReasonCodesInTheReconstruction(t *testing.T) {
	w := newWorld(t)
	st := w.append(t, tenant, "corr_gesc", []ev{
		{writtenBy: "core-trust", eventType: "DECISION_MADE", objectRef: "dec_synth0701", payload: map[string]any{"decision_outcome": "ESCALATE", "decision_id": "dec_synth0701", "reason_codes": []any{"synth_reason"}}},
	}...)
	raw, err := build(t, w, tenant, "corr_gesc")
	if err != nil {
		t.Fatal(err)
	}
	b := parse(t, raw)
	checkCitations(t, b, st)
	items := b.section("DECISION")
	if len(items) != 1 || items[0].Facts["decision_outcome"] != "ESCALATE" || items[0].Facts["decision_id"] != "dec_synth0701" {
		t.Fatalf("DECISION items %+v, want one ESCALATE with its decision id", items)
	}
	if rc, ok := items[0].Facts["reason_codes"]; !ok || !strings.Contains(fmt.Sprint(rc), "synth_reason") {
		t.Errorf("facts %v, want the reason codes", items[0].Facts)
	}
}
