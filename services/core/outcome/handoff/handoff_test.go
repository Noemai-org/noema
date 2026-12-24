package handoff_test

// EXE-18 (REQ-TRU-010, REQ-SEC-004, REQ-AUD-001; INV-04, INV-12, INV-30; A1869, A1879, A1891; EC-E16): a handoff arrived only when Outcome can prove it, on a real PostgreSQL with every migration.
// All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/sigfixture"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/outcome/handoff"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA  = "ten_aa"
	tenantB  = "ten_bb"
	corr     = "corr_handoff0001"
	operator = "operator:op_synthetic_1"
	delivers = "zz.cap.hand_over"
	logs     = "zz.cap.log"
)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

// failingIDs refuses Record event ids while fail is set, so that an append fails (EC-E16).
type failingIDs struct {
	mu    sync.Mutex
	inner chain.IDSource
	fail  bool
}

func (f *failingIDs) ID(prefix string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return "", errors.New("synthetic: the Record refused the event")
	}
	return f.inner.ID(prefix)
}

type world struct {
	t                *testing.T
	admin            *pgxpool.Pool
	key              sigfixture.Key
	clk              *clock.Manual
	ids              *failingIDs
	rec              *chain.Appender
	adm, trust, outc map[string]*pgxpool.Pool
	n                int
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	w := &world{t: t, admin: admin, clk: clk, key: sigfixture.NewKey("outcome-handoff", 1), ids: &failingIDs{inner: ids.New(clk, nil)}, adm: map[string]*pgxpool.Pool{}, trust: map[string]*pgxpool.Pool{}, outc: map[string]*pgxpool.Pool{}}
	sigfixture.Register(t, admin, w.key)
	w.rec = &chain.Appender{Clock: clk, IDs: w.ids, Signers: recordsig.For(t, admin, "outcome-handoff-record", nil, "admin", "core-trust", "core-outcome")}
	for _, id := range []string{tenantA, tenantB} {
		w.exec(`INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id)
		w.adm[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
		w.trust[id] = testpg.EmitterLogin(t, admin, dsn, id, "core-trust")
		w.outc[id] = testpg.TenantLogin(t, admin, dsn, "outcome_rw", id)
	}
	return w
}

func (w *world) exec(q string, args ...any) {
	w.t.Helper()
	if _, err := w.admin.Exec(ctx(w.t), q, args...); err != nil {
		w.t.Fatalf("%v\n%s", err, q)
	}
}

func (w *world) tx(p *pgxpool.Pool, f func(pgx.Tx) error) {
	w.t.Helper()
	c := ctx(w.t)
	tx, err := p.Begin(c)
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback(c) //nolint:errcheck // a commit makes it a no-op
	if err := f(tx); err != nil {
		w.t.Fatal(err)
	}
	if err := tx.Commit(c); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) append(p *pgxpool.Pool, tenant, emitter, eventType, objectRef string, payload any) (id string) {
	w.t.Helper()
	version, ok := contracts.EventMinor(eventType)
	if !ok {
		w.t.Fatalf("the contract's table lists no version for %s", eventType)
	}
	w.tx(p, func(tx pgx.Tx) error {
		st, err := w.rec.Append(ctx(w.t), tx, chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: emitter, Actor: emitter, EventType: eventType, ObjectRef: objectRef, SchemaVersion: version, Payload: payload})
		id = st.EventID
		return err
	})
	return id
}

const (
	console  = `"destination":"CONSOLE_ONLY","label":"Operator console"`
	noChoice = 0 // the version of a handoff decided when its tenant had no setting
)

// setting makes one version of the tenant's default setting and returns its version.
func (w *world) setting(tenant, choice string, expected int64) int64 {
	w.t.Helper()
	r, err := settings.Parse([]byte(fmt.Sprintf(`{"schema_version":"1.0","capability_id":"","expected_version":%d,%s}`, expected, choice)))
	if err != nil {
		w.t.Fatal(err)
	}
	w.tx(w.adm[tenant], func(tx pgx.Tx) error {
		_, err := (&settings.Store{Appender: w.rec}).Set(ctx(w.t), tx, tenant, operator, corr, r)
		return err
	})
	return expected + 1
}

// escalated is Trust's ESCALATE disposition bound to a version of the default setting (0 for none), and returns the handoff's reference.
func (w *world) escalated(tenant, suffix string, version int64, mode string) string {
	w.t.Helper()
	more := map[string]any{}
	if mode != "" {
		more["mode"] = mode
	}
	return w.escalatedAs(tenant, suffix, version, more)
}

// escalatedAs is escalated with what more its decision says.
func (w *world) escalatedAs(tenant, suffix string, version int64, more map[string]any) string {
	w.t.Helper()
	p := map[string]any{"decision_id": "dec_" + suffix, "decision_outcome": "ESCALATE"}
	if version > 0 {
		p["handoff_setting"] = map[string]any{"capability_id": "", "config_version": version}
	}
	for k, v := range more {
		p[k] = v
	}
	w.append(w.trust[tenant], tenant, "core-trust", "DECISION_MADE", "dec_"+suffix, p)
	w.exec(`INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1, $2, jsonb_build_object('decision_id', $1::text, 'tenant_id', $2::text, 'outcome', 'ESCALATE', 'sig', jsonb_build_object('key_id', 'k', 'value', 's')) || `+testpg.BoundFieldsSQL+`, 'ESCALATE', 'sha256:' || repeat('0', 64), '[]', 'k', 's')`,
		"dec_"+suffix, tenant)
	return "hof_" + suffix
}

func (w *world) opened(tenant, ref string) {
	w.t.Helper()
	w.tx(w.adm[tenant], func(tx pgx.Tx) error {
		_, _, err := (&openstore.Store{Appender: w.rec}).Open(ctx(w.t), tx, tenant, operator, ref)
		return err
	})
}

// delivered plants one step of the handoff as the write path leaves it: the step's own ALLOW decision, its spent grant for the capability, its receipt and Outcome's verdict with its event.
func (w *world) delivered(tenant, ref, capability, verdict string) (verdictEvent string) {
	w.t.Helper()
	return w.deliveredSaying(tenant, ref, capability, verdict, verdict)
}

// deliveredSaying is delivered with an event that may say another verdict than the stored one.
func (w *world) deliveredSaying(tenant, ref, capability, verdict, said string) (verdictEvent string) {
	w.t.Helper()
	w.n++
	id := fmt.Sprintf("%s%d", tenant[4:], w.n)
	w.exec(`INSERT INTO decision_record (decision_id, tenant_id, json, outcome, disposition_decision_id, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1, $2, jsonb_build_object('decision_id', $1::text, 'tenant_id', $2::text, 'outcome', 'ALLOW', 'disposition_decision_id', $3::text, 'sig', jsonb_build_object('key_id', 'k', 'value', 's')) || `+testpg.BoundFieldsSQL+`, 'ALLOW', $3, 'sha256:' || repeat('0', 64), '[]', 'k', 's')`,
		"dec_"+id, tenant, "dec_"+ref[4:])
	w.exec(`INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1, $2, $3, 'n_' || $1, jsonb_build_object('correlation_id', $4::text, 'principal_id', 'usr_100', 'decision_id', $3::text, 'tenant_id', $2::text, 'capability_id', $5::text) || `+testpg.GrantBoundSQL+`, 'p', '1', now() + interval '1 hour', 'k', 's')`,
		"grt_"+id, tenant, "dec_"+id, corr, capability)
	w.exec(`INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) VALUES ($1, $2, 'n_' || $1, 'idk_v1_' || $1, 1, now())`, "grt_"+id, tenant)
	sigfixture.InsertReceipt(w.t, w.admin, w.key, sigfixture.Receipt{ID: "rcp_" + id, Tenant: tenant, Grant: "grt_" + id, IdempotencyKey: "idk_v1_grt_" + id, LogicalAction: "CREATE_CASE", State: "DISPATCHED",
		Raw: "OK", Correlation: corr, Attempt: 1, Dispatched: w.clk.Now()})
	predicate := map[string]any{"ACHIEVED": true, "NOT_ACHIEVED": false}[verdict]
	c := ctx(w.t)
	tx, err := w.admin.Begin(c)
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback(c) //nolint:errcheck // a commit makes it a no-op
	for _, q := range []string{`SET LOCAL session_replication_role = replica`,
		fmt.Sprintf(`INSERT INTO outcome_verdict (verdict_id, tenant_id, correlation_id, receipt_id, verification_id, outcome_definition, verdict, reason, predicate_result, evidence_reads, verified_at, json, sig_key_id, sig_value)
		VALUES ('ver_%[1]s', '%[2]s', '%[3]s', 'rcp_%[1]s', 'vfy_%[1]s', 'zz.outcome.x', '%[4]s', 'synthetic', %[5]s, ARRAY['evr_x1'], '2026-12-24T09:00:00Z', '{}', 'k', 's')`, id, tenant, corr, verdict, sqlBool(predicate))} {
		if _, err := tx.Exec(c, q); err != nil {
			w.t.Fatalf("%v\n%s", err, q)
		}
	}
	if err := tx.Commit(c); err != nil {
		w.t.Fatal(err)
	}
	return w.append(w.outc[tenant], tenant, "core-outcome", "VERDICT", "ver_"+id, map[string]any{"verdict": map[string]any{"verdict_id": "ver_" + id, "receipt_id": "rcp_" + id, "verdict": said,
		"evidence_reads": []string{"evr_x1"}, "predicate_result": predicate, "verified_at": "2026-12-24T09:00:00Z"}, "reason": "PREDICATE_TRUE", "verification_id": "vfy_" + id})
}

func sqlBool(v any) string {
	if v == nil {
		return "NULL"
	}
	return fmt.Sprint(v)
}

func (w *world) verifier(tenant string) *handoff.Verifier {
	return &handoff.Verifier{Pool: w.outc[tenant], Rec: w.rec, Delivers: []string{delivers}, RollbackTimeout: 5 * time.Second}
}

func (w *world) sweep(tenant string, limit int) handoff.Report {
	w.t.Helper()
	rep, err := w.verifier(tenant).SweepDue(ctx(w.t), tenant, limit)
	if err != nil {
		w.t.Fatalf("sweep: %v", err)
	}
	return rep
}

type row struct{ basis, event string }

func (w *world) verified() map[string]row {
	w.t.Helper()
	rows, err := w.admin.Query(ctx(w.t), `SELECT handoff_ref, basis, verdict_event_id FROM handoff_verified`)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]row{}
	for rows.Next() {
		var ref string
		var r row
		if err := rows.Scan(&ref, &r.basis, &r.event); err != nil {
			w.t.Fatal(err)
		}
		out[ref] = r
	}
	return out
}

func (w *world) count(q string, args ...any) (n int) {
	w.t.Helper()
	if err := w.admin.QueryRow(ctx(w.t), q, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

const aboutHandoffs = `SELECT count(*) FROM record_event WHERE event_type = 'VERDICT' AND object_ref LIKE 'hof\_%'`

// A1879, A1891: for the console, an operator opening the item is the delivery. Outcome reads the opening back and says so on the Record, once, however often it looks.
func TestAnOpenedConsoleHandoffIsVerifiedOnce(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, console, 0)
	ref := w.escalated(tenantA, "one1", v, "ASSISTED")
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{}) || len(w.verified()) != 0 {
		t.Fatalf("a handoff nobody opened: %+v, %v; want nothing verified", rep, w.verified())
	}
	w.opened(tenantA, ref)
	w.clk.Advance(time.Minute)
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{Opened: 1}) {
		t.Fatalf("after the opening: %+v, want one opened", rep)
	}
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{}) {
		t.Fatalf("a second sweep verified again: %+v", rep)
	}
	got := w.verified()
	if len(got) != 1 || got[ref].basis != "OPENED" || w.count(aboutHandoffs) != 1 {
		t.Fatalf("verified %v with %d verdict events, want one of each for %s", got, w.count(aboutHandoffs), ref)
	}
	var payload, opening, writer, eventCorr, version string
	if err := w.admin.QueryRow(ctx(t), `SELECT v.payload::text, o.event_id, v.written_by, v.correlation_id, v.schema_version FROM record_event v, handoff_opened o WHERE v.event_id = $1 AND o.handoff_ref = $2`, got[ref].event, ref).
		Scan(&payload, &opening, &writer, &eventCorr, &version); err != nil {
		t.Fatal(err)
	}
	var p contracts.HandoffVerdictPayloadV1
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		t.Fatalf("the payload is not the contract's: %v\n%s", err, payload)
	}
	if p.HandoffRef != ref || p.Basis != "OPENED" || p.Verdict.Verdict != "ACHIEVED" || len(p.Verdict.EvidenceReads) != 1 || string(p.Verdict.EvidenceReads[0]) != opening || p.Verdict.VerifiedAt != "2026-12-24T09:01:00.000Z" {
		t.Fatalf("the verdict says %s; want the opening %s at 09:01", payload, opening)
	}
	if want, _ := contracts.EventMinor("VERDICT"); writer != "core-outcome" || eventCorr != corr || version != want {
		t.Fatalf("the event is by %s, of %s, version %s", writer, eventCorr, version)
	}
}

// A1869, A2048: a step that hands the matter over, once Outcome's verdict of that very step is ACHIEVED, proves the handoff with nobody opening it. No second verdict is written: the one of the receipt is the proof.
func TestAHandoffIsVerifiedByItsOwnStep(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, console, 0)
	ref := w.escalated(tenantA, "two2", v, "ASSISTED")
	for _, not := range []string{"UNKNOWN", "NOT_ACHIEVED", "PENDING_EXTERNAL"} {
		w.delivered(tenantA, ref, delivers, not)
	}
	w.delivered(tenantA, ref, logs, "ACHIEVED") // another step of the handoff proves nothing of it
	other := w.escalated(tenantA, "two3", v, "ASSISTED")
	proof := w.delivered(tenantA, other, delivers, "ACHIEVED")
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{StepVerified: 1}) {
		t.Fatalf("%+v, want the one whose step was verified", rep)
	}
	if got := w.verified(); len(got) != 1 || got[other] != (row{"STEP_VERIFIED", proof}) || w.count(aboutHandoffs) != 0 {
		t.Fatalf("verified %v with %d events about handoffs; want %s alone by %s", got, w.count(aboutHandoffs), other, proof)
	}
	first := w.delivered(tenantA, ref, delivers, "ACHIEVED")
	w.clk.Advance(time.Minute)
	w.delivered(tenantA, ref, delivers, "ACHIEVED") // a second achieved verdict of the same handoff changes nothing
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{StepVerified: 1}) || w.verified()[ref] != (row{"STEP_VERIFIED", first}) {
		t.Fatalf("%+v, %v; want %s by the first verdict %s", rep, w.verified(), ref, first)
	}
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{}) {
		t.Fatalf("a second sweep verified again: %+v", rep)
	}
}

// The two proofs. A verified step counts whatever the tenant's setting is, and with none (A2048). An opening counts only when the handoff itself is bound to the console. In SHADOW nothing is proof. A handoff that has
// both proofs is verified once.
func TestWhichProofCounts(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, console, 0)
	want := map[string]string{}
	for name, c := range map[string]struct {
		version       int64
		mode          string
		opened, moved bool
		basis         string
	}{
		"con1": {v, "ASSISTED", false, false, ""},
		"con2": {v, "GOVERNED", true, false, "OPENED"},
		"con3": {v, "ASSISTED", false, true, "STEP_VERIFIED"},
		"con4": {v, "ASSISTED", true, true, "OPENED"},
		"non1": {noChoice, "ASSISTED", false, false, ""},
		"non2": {noChoice, "ASSISTED", true, false, ""}, // stays ESCALATING, visible in the console's list
		"non3": {noChoice, "ASSISTED", false, true, "STEP_VERIFIED"},
		"non4": {noChoice, "ASSISTED", true, true, "STEP_VERIFIED"},
		"sha1": {v, "SHADOW", false, true, ""},
	} {
		ref := w.escalated(tenantA, name, c.version, c.mode)
		if c.opened {
			w.opened(tenantA, ref)
		}
		if c.moved {
			w.delivered(tenantA, ref, delivers, "ACHIEVED")
		}
		if c.basis != "" {
			want[ref] = c.basis
		}
	}
	if rep := w.sweep(tenantA, 20); rep != (handoff.Report{Opened: 2, StepVerified: 3}) {
		t.Errorf("%+v, want two opened and three by their step", rep)
	}
	got := map[string]string{}
	for ref, r := range w.verified() {
		got[ref] = r.basis
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("verified %v, want %v", got, want)
	}
	if rep := w.sweep(tenantA, 20); rep != (handoff.Report{}) {
		t.Errorf("a second sweep verified again: %+v", rep)
	}
}

// A clock that jumps, either way, between the opening and its verification loses nothing and doubles nothing: the opening is an event on the Record, not an age.
func TestAClockJumpVerifiesOnce(t *testing.T) {
	for name, jump := range map[string]time.Duration{"back": -26 * time.Hour, "forward": 26 * time.Hour} {
		w := newWorld(t)
		ref := w.escalated(tenantA, "clk1", w.setting(tenantA, console, 0), "ASSISTED")
		w.opened(tenantA, ref)
		w.rec.Clock = clock.NewManual(w.clk.Now().Add(jump))
		if rep := w.sweep(tenantA, 10); rep != (handoff.Report{Opened: 1}) || w.verified()[ref].basis != "OPENED" {
			t.Errorf("%s: %+v, %v", name, rep, w.verified())
		}
		if rep := w.sweep(tenantA, 10); rep != (handoff.Report{}) || w.count(aboutHandoffs) != 1 {
			t.Errorf("%s: a second sweep: %+v, %d events", name, rep, w.count(aboutHandoffs))
		}
	}
}

// What can never be verified does not fill the page and starve what can.
func TestWhatCannotBeVerifiedDoesNotStarveTheRest(t *testing.T) {
	w := newWorld(t)
	for i := range 3 {
		w.opened(tenantA, w.escalated(tenantA, fmt.Sprintf("old%d", i), noChoice, "ASSISTED"))
	}
	v2 := w.setting(tenantA, console, 0)
	a, b := w.escalated(tenantA, "new1", v2, "ASSISTED"), w.escalated(tenantA, "new2", v2, "ASSISTED")
	w.clk.Advance(time.Second)
	w.opened(tenantA, a)
	w.clk.Advance(time.Second)
	w.opened(tenantA, b)
	if rep := w.sweep(tenantA, 1); rep != (handoff.Report{Opened: 1}) || w.verified()[a].basis != "OPENED" {
		t.Fatalf("a page of one: %+v, %v; want %s, opened first", rep, w.verified(), a)
	}
	if rep := w.sweep(tenantA, 1); rep != (handoff.Report{Opened: 1}) || len(w.verified()) != 2 {
		t.Fatalf("the next page: %+v, %v; want both", rep, w.verified())
	}
	for i := range 2 {
		w.delivered(tenantA, fmt.Sprintf("hof_old%d", i), delivers, "ACHIEVED")
	}
	for i := range 2 { // a page of one, twice: the first step, once verified, does not fill the second page
		if rep := w.sweep(tenantA, 1); rep != (handoff.Report{StepVerified: 1}) {
			t.Fatalf("step page %d: %+v, %v", i, rep, w.verified())
		}
	}
}

// EC-E16: when the Record refuses the verdict, the handoff is not verified; the next sweep verifies it.
func TestNoRecordMeansNotVerified(t *testing.T) {
	w := newWorld(t)
	ref := w.escalated(tenantA, "ece1", w.setting(tenantA, console, 0), "ASSISTED")
	w.opened(tenantA, ref)
	w.ids.mu.Lock()
	w.ids.fail = true
	w.ids.mu.Unlock()
	if rep, err := w.verifier(tenantA).SweepDue(ctx(t), tenantA, 10); err == nil || rep != (handoff.Report{}) || len(w.verified()) != 0 {
		t.Fatalf("%+v, %v, %v; want an error and nothing verified", rep, err, w.verified())
	}
	w.ids.mu.Lock()
	w.ids.fail = false
	w.ids.mu.Unlock()
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{Opened: 1}) {
		t.Fatalf("the next sweep: %+v", rep)
	}
}

// Two sweeps at once verify once, and neither fails: the one that comes second leaves nothing on the Record.
func TestConcurrentSweepsVerifyOnce(t *testing.T) {
	w := newWorld(t)
	ref := w.escalated(tenantA, "con1", w.setting(tenantA, console, 0), "ASSISTED")
	w.opened(tenantA, ref)
	var wg sync.WaitGroup
	errs, reps := make([]error, 6), make([]handoff.Report, 6)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reps[i], errs[i] = w.verifier(tenantA).SweepDue(ctx(t), tenantA, 10)
		}()
	}
	wg.Wait()
	total := 0
	for i := range errs {
		if errs[i] != nil {
			t.Errorf("sweep %d: %v", i, errs[i])
		}
		total += reps[i].Opened
	}
	if total != 1 || len(w.verified()) != 1 || w.count(aboutHandoffs) != 1 {
		t.Fatalf("%d reported, %v, %d events; want one", total, w.verified(), w.count(aboutHandoffs))
	}
}

// REQ-SEC-004, INV-12: a sweep on one tenant's login verifies that tenant's handoffs alone, and refuses to sweep in another's name.
func TestASweepNeverReachesAnotherTenant(t *testing.T) {
	w := newWorld(t)
	a := w.escalated(tenantA, "tna1", w.setting(tenantA, console, 0), "ASSISTED")
	b := w.escalated(tenantB, "tnb1", w.setting(tenantB, console, 0), "ASSISTED")
	w.opened(tenantA, a)
	w.delivered(tenantB, b, delivers, "ACHIEVED")
	if rep, err := w.verifier(tenantB).SweepDue(ctx(t), tenantA, 10); err == nil && rep != (handoff.Report{}) || len(w.verified()) != 0 {
		t.Fatalf("tenant B's login in tenant A's name: %+v, %v, %v", rep, err, w.verified())
	}
	w.sweep(tenantB, 10)
	if got := w.verified(); len(got) != 1 || got[b].basis != "STEP_VERIFIED" {
		t.Fatalf("tenant B's sweep verified %v, want its own alone", got)
	}
	w.sweep(tenantA, 10)
	if got := w.verified(); len(got) != 2 || got[a].basis != "OPENED" {
		t.Fatalf("tenant A's sweep: %v", got)
	}
}

// The database holds the row to the Record for every writer: Outcome's own login cannot call a handoff verified that is not, no other power can write one, and no row changes or goes.
func TestTheDatabaseRefusesAFalseVerification(t *testing.T) {
	w := newWorld(t)
	v1 := w.setting(tenantA, console, 0)
	failing := w.escalated(tenantA, "dbc1", v1, "ASSISTED")
	failed := w.delivered(tenantA, failing, delivers, "UNKNOWN")
	elsewhere := w.escalated(tenantA, "dbe1", v1, "ASSISTED")
	achieved := w.delivered(tenantA, elsewhere, delivers, "ACHIEVED")
	unopened := w.escalated(tenantA, "dbu1", v1, "ASSISTED")
	said := w.append(w.outc[tenantA], tenantA, "core-outcome", "VERDICT", unopened, map[string]any{"schema_version": "1.0", "handoff_ref": unopened, "basis": "OPENED",
		"verdict": map[string]any{"verdict": "ACHIEVED", "evidence_reads": []string{"recev_nosuch01"}, "verified_at": "2026-12-24T09:00:00.000Z"}})
	verdictOn := func(ref, evidence string) string {
		return w.append(w.outc[tenantA], tenantA, "core-outcome", "VERDICT", ref, map[string]any{"schema_version": "1.0", "handoff_ref": ref, "basis": "OPENED",
			"verdict": map[string]any{"verdict": "ACHIEVED", "evidence_reads": []string{evidence}, "verified_at": "2026-12-24T09:00:00.000Z"}})
	}
	openingOf := func(ref string) (id string) {
		w.opened(tenantA, ref)
		if err := w.admin.QueryRow(ctx(t), `SELECT event_id FROM handoff_opened WHERE handoff_ref = $1`, ref).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	unbound := w.escalated(tenantA, "dbs1", noChoice, "ASSISTED")
	seenUnbound := verdictOn(unbound, openingOf(unbound))
	seen := w.escalated(tenantA, "dbs2", v1, "ASSISTED")
	opening := openingOf(seen)
	restsOnAnother := verdictOn(seen, "recev_nosuch03")
	shadow := w.escalated(tenantA, "dbs3", v1, "SHADOW")
	inShadow := w.delivered(tenantA, shadow, delivers, "ACHIEVED")
	disagree := w.escalated(tenantA, "dbs4", v1, "ASSISTED")
	eventAlone := w.deliveredSaying(tenantA, disagree, delivers, "UNKNOWN", "ACHIEVED")
	disagree2 := w.escalated(tenantA, "dbs5", v1, "ASSISTED")
	rowAlone := w.deliveredSaying(tenantA, disagree2, delivers, "ACHIEVED", "UNKNOWN")
	insert := func(p *pgxpool.Pool, tenant, ref, c, basis, event string) error {
		_, err := p.Exec(ctx(t), `INSERT INTO handoff_verified (tenant_id, handoff_ref, correlation_id, basis, verdict_event_id, verified_at) VALUES ($1, $2, $3, $4, $5, '2026-12-24T09:00:00Z')`, tenant, ref, c, basis, event)
		return err
	}
	out := w.outc[tenantA]
	for name, err := range map[string]error{
		"a verdict that is not achieved":              insert(out, tenantA, failing, corr, "STEP_VERIFIED", failed),
		"a true opening of a handoff with no setting": insert(out, tenantA, unbound, corr, "OPENED", seenUnbound),
		"a verdict that rests on another event":       insert(out, tenantA, seen, corr, "OPENED", restsOnAnother),
		"a step of a SHADOW decision":                 insert(out, tenantA, shadow, corr, "STEP_VERIFIED", inShadow),
		"an event Outcome's own row does not back":    insert(out, tenantA, disagree, corr, "STEP_VERIFIED", eventAlone),
		"a row its own event does not back":           insert(out, tenantA, disagree2, corr, "STEP_VERIFIED", rowAlone),
		"another handoff's verdict":                   insert(out, tenantA, failing, corr, "STEP_VERIFIED", achieved),
		"an opening that never was":                   insert(out, tenantA, unopened, corr, "OPENED", said),
		"a step's verdict as an opening":              insert(out, tenantA, elsewhere, corr, "OPENED", achieved),
		"a step of another correlation":               insert(out, tenantA, elsewhere, "corr_other00001", "STEP_VERIFIED", achieved),
		"an event that is not on the Record":          insert(out, tenantA, elsewhere, corr, "STEP_VERIFIED", "recev_nosuch02"),
		"a reference of no handoff":                   insert(out, tenantA, "hof_nosuch", corr, "STEP_VERIFIED", achieved),
		"another tenant's row":                        insert(w.outc[tenantB], tenantA, elsewhere, corr, "STEP_VERIFIED", achieved),
		"another tenant's proof":                      insert(w.outc[tenantB], tenantB, elsewhere, corr, "STEP_VERIFIED", achieved),
		"a basis that is not one of the two":          insert(out, tenantA, elsewhere, corr, "DELIVERED", achieved),
		"a login that is not Outcome's":               insert(w.adm[tenantA], tenantA, elsewhere, corr, "STEP_VERIFIED", achieved),
	} {
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || (pg.Code != "23000" && pg.Code != "42501") {
			t.Errorf("%s: %v, want a refusal by the database", name, err)
		}
	}
	if got := w.verified(); len(got) != 0 {
		t.Fatalf("stored %v", got)
	}
	if err := insert(out, tenantA, elsewhere, corr, "STEP_VERIFIED", achieved); err != nil {
		t.Fatalf("the true row: %v", err)
	}
	if err := insert(out, tenantA, seen, corr, "OPENED", verdictOn(seen, opening)); err != nil {
		t.Fatalf("the true opening: %v", err)
	}
	for _, q := range []string{`UPDATE handoff_verified SET basis = 'OPENED'`, `DELETE FROM handoff_verified`, `TRUNCATE handoff_verified`} {
		if _, err := w.admin.Exec(ctx(t), q); err == nil {
			t.Errorf("%s was allowed", q)
		}
	}
}

func TestAnUnwiredVerifierDoesNothing(t *testing.T) {
	w := newWorld(t)
	w.opened(tenantA, w.escalated(tenantA, "cfg1", w.setting(tenantA, console, 0), "ASSISTED"))
	for name, mod := range map[string]func(*handoff.Verifier){
		"no pool": func(v *handoff.Verifier) { v.Pool = nil }, "no appender": func(v *handoff.Verifier) { v.Rec = nil }, "no rollback timeout": func(v *handoff.Verifier) { v.RollbackTimeout = 0 },
		"an empty capability": func(v *handoff.Verifier) { v.Delivers = []string{""} },
	} {
		v := w.verifier(tenantA)
		mod(v)
		if _, err := v.SweepDue(ctx(t), tenantA, 10); !errors.Is(err, handoff.ErrConfig) {
			t.Errorf("%s: %v, want ErrConfig", name, err)
		}
	}
	for name, f := range map[string]func() error{
		"no tenant":   func() error { _, err := w.verifier(tenantA).SweepDue(ctx(t), "", 10); return err },
		"no limit":    func() error { _, err := w.verifier(tenantA).SweepDue(ctx(t), tenantA, 0); return err },
		"no deadline": func() error { _, err := w.verifier(tenantA).SweepDue(t.Context(), tenantA, 10); return err },
	} {
		if err := f(); !errors.Is(err, handoff.ErrConfig) {
			t.Errorf("%s: %v, want ErrConfig", name, err)
		}
	}
	if len(w.verified()) != 0 {
		t.Fatal("an unwired verifier verified a handoff")
	}
}
