package slotsettle_test

// EXE-14 slice 4 (A1113; REQ-EXE-009, REQ-VER-006; INV-37, INV-38, INV-11; A985, A944). The world of the tests: a real PostgreSQL, a real signed chain, the tenant's three logins, and slots in
// DISPATCHED made by the spend path's own functions. Outcome's output is never mocked: its verdicts and findings are events appended through chain.Appender as core-outcome on the tenant's Outcome
// login, and its slot findings are written by effect_slot_record_effect_finding on that same login, as Outcome's finding store does. The package cannot import outcome (arch-lint, test files
// included), so the fixtures are the events, which is the hand-off the Record is. All data is SYNTHETIC.

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/slotsettle"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

const (
	capability = "ex.cap.write_record"
	target     = "ex.record:rec_synth1"
	idemKey    = "idk_v1_abababababababababababababababababababababababababababababababab"
)

// world is one database with its signers.
type world struct {
	admin   *pgxpool.Pool
	dsn     string
	signers map[string]chain.Signer
	gen     *ids.Generator
}

// tenantWorld is one tenant's logins.
type tenantWorld struct {
	w      *world
	id     string
	exec   *pgxpool.Pool
	out    *pgxpool.Pool
	reader *pgxpool.Pool
	n      int
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	return &world{admin: admin, dsn: dsn, signers: recordsig.For(t, admin, "slotsettle", nil, "core-execution", "core-outcome"), gen: ids.New(clock.System{}, nil)}
}

func (w *world) tenant(t *testing.T, id string) *tenantWorld {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
		t.Fatal(err)
	}
	return &tenantWorld{w: w, id: id, exec: testpg.TenantLogin(t, w.admin, w.dsn, "execution_rw", id), out: testpg.TenantLogin(t, w.admin, w.dsn, "outcome_rw", id),
		reader: testpg.TenantLogin(t, w.admin, w.dsn, "record_read", id)}
}

func (w *world) appender(signers map[string]chain.Signer) *chain.Appender {
	return &chain.Appender{Clock: clock.System{}, IDs: w.gen, Signers: signers}
}

// settler is the Settler of the tenant, over its own execution login and its own record_read login.
func (tn *tenantWorld) settler() *slotsettle.Settler {
	return &slotsettle.Settler{TenantID: tn.id, Pool: tn.exec, Reader: tn.reader, Rec: tn.w.appender(tn.w.signers), RollbackTimeout: 5 * time.Second}
}

// slot is one effect slot in DISPATCHED, its correlation, its holding grant and the receipt Execution wrote for it.
type slot struct {
	Key, Corr, Grant, Decision, Receipt string
}

// newSlot makes a slot the way the spend path does: the grant is spent and the slot reserved in one transaction, then advanced to DISPATCHED by the holding grant. It appends nothing to the Record.
func (tn *tenantWorld) newSlot(t *testing.T) slot {
	t.Helper()
	tn.n++
	suffix := fmt.Sprintf("%s%d", tn.id[len(tn.id)-4:], tn.n)
	shared := fmt.Sprintf("ss%d", tn.n) // the same in every tenant: the tenants of a test share correlation, receipt and slot key, and the database and the Record keep them apart
	s := slot{Key: "ex.record|rec_" + shared, Corr: "corr_" + shared, Grant: "grt_" + suffix, Decision: "dec_" + suffix, Receipt: "rcp_" + shared}
	c := ctx(t)
	if _, err := tn.w.admin.Exec(c, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1, $2, jsonb_build_object('decision_id', $1::text, 'tenant_id', $2::text, 'outcome', 'ALLOW', 'sig', jsonb_build_object('key_id', 'k', 'value', 's')) || `+testpg.BoundFieldsSQL+`, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k', 's')`, s.Decision, tn.id); err != nil {
		t.Fatalf("decision: %v", err)
	}
	if _, err := tn.w.admin.Exec(c, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1, $2, $3, 'n_' || $1, jsonb_build_object('decision_id', $3::text, 'tenant_id', $2::text, 'capability_id', $4::text, 'target_ref', $5::text, 'correlation_id', $6::text, 'slot_key', $7::text, 'slot_epoch', 1) || `+testpg.GrantBoundSQL+`,
		'pol_1', '1', now() + interval '1 hour', 'k1', 'aa')`, s.Grant, tn.id, s.Decision, capability, target, s.Corr, s.Key); err != nil {
		t.Fatalf("grant: %v", err)
	}
	tx, err := tn.exec.Begin(c)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(c) }()
	if _, err := tx.Exec(c, `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_' || grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, s.Grant); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(c, `SELECT * FROM effect_slot_reserve($1, $2, $3, $4, $5)`, s.Key, capability, "lk_"+suffix, s.Grant, s.Decision); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(c); err != nil {
		t.Fatal(err)
	}
	if _, err := tn.exec.Exec(c, `SELECT effect_slot_advance($1, 1, 'DISPATCHED', $2)`, s.Key, s.Grant); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	time.Sleep(30 * time.Millisecond) // a finding is read strictly after the slot's last transition (A945)
	return s
}

// append writes one event on the pool's login: the emitter is the login's power, as the database requires.
func (tn *tenantWorld) append(t *testing.T, pool *pgxpool.Pool, ev chain.Event) chain.Stored {
	t.Helper()
	tx, err := pool.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	st, err := tn.w.appender(tn.w.signers).Append(ctx(t), tx, ev)
	if err != nil {
		_ = tx.Rollback(ctx(t))
		t.Fatalf("append %s: %v", ev.EventType, err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return st
}

// receipt writes the RECEIPT event Execution wrote for the slot's write: what a verdict names the write by (receipt_id), and what ties the receipt to the grant. It is not an outcome.
func (tn *tenantWorld) receipt(t *testing.T, s slot) {
	t.Helper()
	tn.append(t, tn.exec, chain.Event{TenantID: tn.id, CorrelationID: s.Corr, WrittenBy: "core-execution", Actor: "core-execution", EventType: "RECEIPT", ObjectRef: s.Grant,
		Payload: map[string]any{"receipt_id": s.Receipt, "grant_id": s.Grant, "attempt": 1, "idempotency_key": idemKey, "execution_state": "DISPATCHED", "raw_status": "200"}})
}

// verdict writes Outcome's VERDICT of a receipt, as its store does (outcome/store: the object_ref is the verdict id and the payload holds the verdict document, the reason and the verification id).
func (tn *tenantWorld) verdict(t *testing.T, corr, receipt string, verdict contracts.EnumsV3Verdict) string {
	t.Helper()
	tn.n++
	id := fmt.Sprintf("ver_%s%d", tn.id[len(tn.id)-4:], tn.n)
	tn.append(t, tn.out, chain.Event{TenantID: tn.id, CorrelationID: corr, WrittenBy: "core-outcome", Actor: "core-outcome", EventType: "VERDICT", ObjectRef: id,
		Payload: map[string]any{"verdict": map[string]any{"schema_version": "1.0", "verdict_id": id, "receipt_id": receipt, "verdict": string(verdict), "evidence_reads": []string{},
			"predicate_result": nil, "verified_at": clock.System{}.Now().Format("2006-01-02T15:04:05.000Z"), "sig": map[string]any{"key_id": "k", "value": "v"}},
			"reason": "PREDICATE_TRUE", "receipt_signature": "aa", "verification_id": "vfy_" + id[4:]}})
	return id
}

// finding writes Outcome's finding of a find_effect read: the VERIFICATION_READ event (minor 4.2) and, for FOUND and ABSENT_AUTHORITATIVE, the slot finding naming that event, in one transaction on
// the tenant's Outcome login (outcome/store.FindingStore does exactly this). It returns the finding id (the read's id).
func (tn *tenantWorld) finding(t *testing.T, s slot, corr string, answer contracts.RecordEventV4EffectFindingPayloadFindingAnswer) string {
	t.Helper()
	tn.n++
	readID := fmt.Sprintf("evr_%s%d", tn.id[len(tn.id)-4:], tn.n)
	tx, err := tn.out.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	st, err := tn.w.appender(tn.w.signers).Append(ctx(t), tx, chain.Event{TenantID: tn.id, CorrelationID: corr, WrittenBy: "core-outcome", Actor: "core-outcome", EventType: "VERIFICATION_READ", ObjectRef: readID,
		SchemaVersion: "4.2", Payload: contracts.RecordEventV4EffectFindingPayload{FindingAnswer: answer, Capability: capability, TargetRef: target,
			AsOf: contracts.CommonV1Timestamp(clock.System{}.Now().Format("2006-01-02T15:04:05.000Z")), InFlightHorizonSeconds: 60}})
	if err != nil {
		_ = tx.Rollback(ctx(t))
		t.Fatalf("append finding: %v", err)
	}
	state := map[contracts.RecordEventV4EffectFindingPayloadFindingAnswer]string{
		contracts.RecordEventV4EffectFindingPayloadFindingAnswerFOUND:               "EFFECT_CONFIRMED",
		contracts.RecordEventV4EffectFindingPayloadFindingAnswerABSENTAUTHORITATIVE: "EFFECT_ABSENT_CONFIRMED"}[answer]
	if state != "" {
		if _, err := tx.Exec(ctx(t), `SELECT effect_slot_record_effect_finding($1, $2, 1, $3, now(), $4)`, readID, s.Key, state, st.EventID); err != nil {
			_ = tx.Rollback(ctx(t))
			t.Fatalf("slot finding: %v", err)
		}
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return readID
}

// state is the slot's state, read as the administrator.
func (tn *tenantWorld) state(t *testing.T, s slot) string {
	t.Helper()
	var st string
	if err := tn.w.admin.QueryRow(ctx(t), `SELECT state FROM effect_slot WHERE tenant_id = $1 AND slot_key = $2 AND slot_epoch = 1`, tn.id, s.Key).Scan(&st); err != nil {
		t.Fatal(err)
	}
	return st
}

// events counts the tenant's events of a type under a correlation.
func (tn *tenantWorld) events(t *testing.T, typ, corr string) int {
	t.Helper()
	var n int
	if err := tn.w.admin.QueryRow(ctx(t), `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = $2 AND correlation_id = $3`, tn.id, typ, corr).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// slotEvents counts the two events of the package under a correlation.
func (tn *tenantWorld) slotEvents(t *testing.T, corr string) int {
	t.Helper()
	return tn.events(t, slotsettle.EventApplied, corr) + tn.events(t, slotsettle.EventUnknown, corr)
}

// rows reads the tenant's chain as its record_read login and checks that it verifies.
func (tn *tenantWorld) rows(t *testing.T) []chain.Row {
	t.Helper()
	rows, err := chain.ReadChain(ctx(t), tn.reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := chain.VerifyRows(tn.id, rows); err != nil {
		t.Fatalf("the chain does not verify: %v", err)
	}
	return rows
}

func (tn *tenantWorld) eventRow(t *testing.T, typ, corr string) chain.Row {
	t.Helper()
	for _, r := range tn.rows(t) {
		if r.EventType == typ && r.CorrelationID == corr {
			return r
		}
	}
	t.Fatalf("no %s event under %s", typ, corr)
	return chain.Row{}
}
