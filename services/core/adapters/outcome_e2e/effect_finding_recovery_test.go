package outcomee2e_test

// OUT-06 slice 2 (A1091; REQ-VER-008, REQ-RCV-001; INV-07, INV-37, AGENT-07, AGENT-08, A888, A945): what Outcome's effect-finding writer puts on a real Record chain is what Execution's recovery reads.
// Real PostgreSQL, real signed chain, no hand-built event: Execution's own emitter writes the dispatch, Outcome's writer and store write the finding, and recovery.RecordFindings reads both back as the
// tenant's record_read login. Recovery stops escalating only for a proven absence; no finding, NOT_YET_KNOWN, FOUND, an early absence and a finding about another write all still escalate. SYNTHETIC.
//
// The test is here and not in outcome/ or execution/ because the architecture lint forbids either area to reach the other, in test files too (see doc.go).

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/recovery"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	efCorr       = "corr_efind1"
	efCapability = "ex.cap.write_record"
	efTarget     = "ex.record:rec_synth1"
	efOtherCap   = "ex.cap.write_other"
	efOtherRef   = "ex.record:rec_synth2"
	efCommand    = "ex.cmd.write_record"
	efSlot       = "ex.record|rec_synth1"
	efGrant      = "grt_efind1"
	efDecision   = "dec_efind1"
	efKey        = "idk_v1_abababababababababababababababababababababababababababababababab"
)

// efRows is the Findings port's view of the Record: the verified rows of the tenant's chain, read as its record_read login.
type efRows struct{ reader *pgxpool.Pool }

func (r efRows) Rows(ctx context.Context, tenantID string) ([]chain.Row, error) {
	rows, err := chain.ReadChain(ctx, r.reader)
	if err != nil {
		return nil, err
	}
	if _, err := chain.VerifyRows(tenantID, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

type efTrust struct{}

func (efTrust) Evaluate(context.Context, recovery.Request) (recovery.Decision, error) {
	return recovery.Decision{DecisionID: "dec_efind2", Outcome: "ALLOW"}, nil
}

type efAlerts struct{ got []recovery.Alert }

func (a *efAlerts) OpsAlert(_ context.Context, al recovery.Alert) error {
	a.got = append(a.got, al)
	return nil
}

type efReader struct{ answer effectfinding.Answer }

func (r efReader) FindEffect(context.Context, effectfinding.Query) (effectfinding.Answer, error) {
	return r.answer, nil
}

type efWorld struct {
	admin  *pgxpool.Pool
	reader *pgxpool.Pool
	writer func(effectfinding.Answer) *effectfinding.Writer
}

func efSeedSlot(t *testing.T, admin, exec *pgxpool.Pool, tenantID string) {
	t.Helper()
	c := bg(t)
	if _, err := admin.Exec(c, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1, $2, jsonb_build_object('decision_id', $1::text, 'tenant_id', $2::text, 'outcome', 'ALLOW', 'sig', jsonb_build_object('key_id', 'k', 'value', 's')) || `+testpg.BoundFieldsSQL+`, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k', 's')`, efDecision, tenantID); err != nil {
		t.Fatalf("decision: %v", err)
	}
	if _, err := admin.Exec(c, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1, $2, $3, 'n_' || $1, jsonb_build_object('decision_id', $3::text, 'tenant_id', $2::text, 'capability_id', $4::text, 'target_ref', $5::text, 'correlation_id', $6::text, 'slot_key', $7::text) || `+testpg.GrantBoundSQL+`,
		'pol_1', '1', now() + interval '1 hour', 'k1', 'aa')`, efGrant, tenantID, efDecision, efCapability, efTarget, efCorr, efSlot); err != nil {
		t.Fatalf("grant: %v", err)
	}
	tx, err := exec.Begin(c)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(c) }()
	if _, err := tx.Exec(c, `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_' || grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, efGrant); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(c, `SELECT * FROM effect_slot_reserve($1, $2, $3, $4, $5)`, efSlot, efCapability, "lk_synth1", efGrant, efDecision); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(c); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"DISPATCHED", "UNKNOWN"} {
		if _, err := exec.Exec(c, `SELECT effect_slot_advance($1, 1, $2, $3)`, efSlot, to, efGrant); err != nil {
			t.Fatalf("advance to %s: %v", to, err)
		}
	}
	time.Sleep(20 * time.Millisecond) // a finding is read strictly after the slot's last transition (A945)
}

// efNew makes the database, the tenant's three logins, an UNKNOWN slot, and Execution's DISPATCH_ATTEMPTED of that write on the chain, ten minutes before now, written by core-execution on its own login.
func efNew(t *testing.T) (*efWorld, string) {
	t.Helper()
	const tenantID = "ten_ef01"
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(bg(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(bg(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, tenantID); err != nil {
		t.Fatal(err)
	}
	exec := testpg.TenantLogin(t, admin, dsn, "execution_rw", tenantID)
	out := testpg.TenantLogin(t, admin, dsn, "outcome_rw", tenantID)
	reader := testpg.TenantLogin(t, admin, dsn, "record_read", tenantID)
	efSeedSlot(t, admin, exec, tenantID)

	signers := recordsig.For(t, admin, "effect-finding-e2e", nil, "core-execution", "core-outcome")
	gen := ids.New(clock.System{}, nil)
	dispatchedAt := clock.System{}.Now().UTC().Add(-10 * time.Minute)
	execRec := &chain.Appender{Clock: clock.NewManual(dispatchedAt), IDs: gen, Signers: signers}
	tx, err := exec.Begin(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := execRec.Append(bg(t), tx, chain.Event{TenantID: tenantID, CorrelationID: efCorr, WrittenBy: "core-execution", Actor: "core-execution", EventType: "DISPATCH_ATTEMPTED", ObjectRef: efGrant,
		Payload: map[string]any{"idempotency_key": efKey, "attempt": 1, "params_hash": "sha256:cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd", "logical_action": "WRITE_RECORD",
			"capability": efCapability, "target_ref": efTarget}}); err != nil {
		_ = tx.Rollback(bg(t))
		t.Fatalf("dispatch: %v", err)
	}
	if err := tx.Commit(bg(t)); err != nil {
		t.Fatal(err)
	}
	fs := &store.FindingStore{Pool: out, Reader: reader, Rec: &chain.Appender{Clock: clock.System{}, IDs: gen, Signers: signers}, RollbackTimeout: 5 * time.Second}
	w := &efWorld{admin: admin, reader: reader}
	w.writer = func(a effectfinding.Answer) *effectfinding.Writer {
		wr, err := effectfinding.New(effectfinding.Config{Clock: clock.System{}, Reader: efReader{answer: a}, Store: fs})
		if err != nil {
			t.Fatal(err)
		}
		return wr
	}
	return w, tenantID
}

func (w *efWorld) request(tenantID, readID string, cap, target string) effectfinding.Request {
	h, s := int64(60), int64(30)
	return effectfinding.Request{TenantID: tenantID, CorrelationID: efCorr, ReadID: readID, Capability: cap, TargetRef: target, SubjectRef: target, IdempotencyKey: efKey, ExpectedCommand: efCommand,
		SlotKey: efSlot, SlotEpoch: 1, DispatchedAt: clock.System{}.Now().UTC().Add(-10 * time.Minute), SettleWindowSeconds: &s, InFlightHorizonSeconds: &h, WatchDeadline: clock.System{}.Now().UTC().Add(time.Hour)}
}

// handle runs recovery over the Record as it stands now and returns its action and its alerts.
// efSafety declares the e2e capability retry-safe by key: these tests are about the finding on the Record, not about the declaration (INV-24 has its own tests).
type efSafety struct{}

func (efSafety) RetrySafety(_ context.Context, _, capability string) (string, error) {
	if capability != efCapability {
		return "", errors.New("synthetic: not the e2e capability")
	}
	return "QUERYABLE_BY_KEY", nil
}

func (w *efWorld) handle(t *testing.T, tenantID string) (recovery.Result, []recovery.Alert) {
	t.Helper()
	al := &efAlerts{}
	h := recovery.Handler{Trust: efTrust{}, Alerts: al, Findings: recovery.RecordFindings{Rows: efRows{reader: w.reader}}, RetrySafety: efSafety{}}
	res, err := h.Handle(bg(t), recovery.Request{TenantID: tenantID, CorrelationID: efCorr, RecoveryRequestID: "rcv_efind1", Reason: "POSTCONDITION_UNVERIFIED", VerdictID: "ver_efind1", AttemptCount: 1})
	if err != nil {
		t.Fatalf("recovery: %v", err)
	}
	return res, al.got
}

func efAbsent() effectfinding.Answer {
	return effectfinding.Answer{Kind: effectverify.AbsentAuthoritative, AsOf: clock.System{}.Now().UTC()}
}

// With no finding on the Record recovery escalates with the ops alert and never retries (INV-37, AGENT-07).
func TestRecoveryEscalatesWhenNoFindingIsOnTheRecord(t *testing.T) {
	w, tenantID := efNew(t)
	res, alerts := w.handle(t, tenantID)
	if res.Action != recovery.Escalate || len(alerts) != 1 || alerts[0].Cause != "ABSENCE_NOT_PROVEN" {
		t.Fatalf("result %+v alerts %+v, want ESCALATE with ABSENCE_NOT_PROVEN", res, alerts)
	}
	if _, err := w.writer(efAbsent()).Record(bg(t), w.request(tenantID, "evr_efind00", efCapability, efTarget)); err != nil {
		t.Fatalf("control: the writer did not record an absence: %v", err)
	}
}

// A proven absence on a real chain is what recovery reads back, field for field, and recovery then authorises a retry (never a dispatch: the caller still needs a new grant, AGENT-08).
func TestRecoveryReadsWhatTheWriterWroteAndStopsEscalatingOnAProvenAbsence(t *testing.T) {
	w, tenantID := efNew(t)
	asOf := clock.System{}.Now().UTC()
	res, err := w.writer(effectfinding.Answer{Kind: effectverify.AbsentAuthoritative, AsOf: asOf}).Record(bg(t), w.request(tenantID, "evr_efind01", efCapability, efTarget))
	if err != nil || !res.AbsenceProven || res.EventID == "" {
		t.Fatalf("writer: %+v err %v, want a proven absence", res, err)
	}
	f, err := recovery.RecordFindings{Rows: efRows{reader: w.reader}}.Latest(bg(t), recovery.Request{TenantID: tenantID, CorrelationID: efCorr})
	if err != nil {
		t.Fatal(err)
	}
	if f.Ref != res.EventID || f.Answer != recovery.AbsentAuthoritative || !f.AsOf.Equal(asOf) {
		t.Errorf("finding %+v, want ref %s, ABSENT_AUTHORITATIVE, as of %v", f, res.EventID, asOf)
	}
	if f.Capability != efCapability {
		t.Errorf("finding names capability %q, want %q (INV-24 reads its retry_safety)", f.Capability, efCapability)
	}
	if f.InFlightHorizonSeconds == nil || *f.InFlightHorizonSeconds != 60 || f.LastDispatchAt.IsZero() {
		t.Errorf("finding %+v, want the horizon 60 and the dispatch instant", f)
	}
	act, alerts := w.handle(t, tenantID)
	if act.Action != recovery.RetryAuthorised || act.DecisionID != "dec_efind2" || len(alerts) != 0 {
		t.Fatalf("result %+v alerts %+v, want RETRY_AUTHORISED and no alert once the absence is proven", act, alerts)
	}
	if _, err := chain.Verify(bg(t), w.admin, tenantID); err != nil {
		t.Fatalf("the chain does not verify: %v", err)
	}
}

// NOT_YET_KNOWN, FOUND and an absence read inside the in-flight horizon are no proof of absence: recovery still escalates (INV-07, INV-28, A945).
func TestRecoveryStillEscalatesForAnythingButAProvenAbsence(t *testing.T) {
	notYet := effectfinding.Answer{Kind: effectverify.NotYetKnown, AsOf: clock.System{}.Now().UTC()}
	found := effectfinding.Answer{Kind: effectverify.Found, Effect: &effectfinding.Effect{Command: efCommand, EffectRef: "eff_synth1", AppliedAt: clock.System{}.Now().UTC()}}
	for name, a := range map[string]effectfinding.Answer{"NOT_YET_KNOWN": notYet, "FOUND": found} {
		w, tenantID := efNew(t)
		res, err := w.writer(a).Record(bg(t), w.request(tenantID, "evr_efind02", efCapability, efTarget))
		if err != nil || res.EventID == "" {
			t.Fatalf("%s: writer %+v err %v", name, res, err)
		}
		act, alerts := w.handle(t, tenantID)
		if act.Action != recovery.Escalate || len(alerts) != 1 || alerts[0].Cause != "ABSENCE_NOT_PROVEN" {
			t.Errorf("%s: result %+v alerts %+v, want ESCALATE with ABSENCE_NOT_PROVEN", name, act, alerts)
		}
	}
	// An absence read at the moment of the dispatch is inside the horizon: the writer records NOT_YET_KNOWN, never ABSENT_AUTHORITATIVE.
	w, tenantID := efNew(t)
	req := w.request(tenantID, "evr_efind03", efCapability, efTarget)
	zero, horizon := int64(0), int64(60)
	req.DispatchedAt, req.SettleWindowSeconds, req.InFlightHorizonSeconds = clock.System{}.Now().UTC().Add(-time.Second), &zero, &horizon
	if _, err := w.writer(efAbsent()).Record(bg(t), req); err != nil {
		t.Fatal(err)
	}
	if act, alerts := w.handle(t, tenantID); act.Action != recovery.Escalate || len(alerts) != 1 {
		t.Errorf("early absence: result %+v alerts %+v, want ESCALATE", act, alerts)
	}
}

// A finding about another capability or another target is no finding for this write (INV-37): recovery ignores it and escalates.
func TestRecoveryIgnoresAFindingForAnotherWrite(t *testing.T) {
	for name, c := range map[string][2]string{"another capability": {efOtherCap, efTarget}, "another target": {efCapability, efOtherRef}} {
		w, tenantID := efNew(t)
		req := w.request(tenantID, "evr_efind04", c[0], c[1])
		req.SlotKey = efSlot
		if _, err := w.writer(efAbsent()).Record(bg(t), req); err != nil {
			t.Fatalf("%s: writer: %v", name, err)
		}
		f, err := recovery.RecordFindings{Rows: efRows{reader: w.reader}}.Latest(bg(t), recovery.Request{TenantID: tenantID, CorrelationID: efCorr})
		if err != nil || f.Ref != "" || f.Answer != "" {
			t.Errorf("%s: finding %+v err %v, want none for this write", name, f, err)
		}
		if act, alerts := w.handle(t, tenantID); act.Action != recovery.Escalate || len(alerts) != 1 {
			t.Errorf("%s: result %+v alerts %+v, want ESCALATE", name, act, alerts)
		}
	}
}
