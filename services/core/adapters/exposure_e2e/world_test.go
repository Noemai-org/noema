package exposuree2e_test

// TRU-17, A1138 (REQ-TRU-014, REQ-VER-007, REQ-AUD-001; INV-37, INV-11, INV-32, INV-38): the world of the end-to-end test of Outcome's post-remedy events and Trust's release driver. A real, migrated
// PostgreSQL, a real signed Record chain, and the tenant's own login for each power, each with its own appender that holds its own signing key only:
//
//   - Outcome: outcome_rw (the post-remedy writer, the finding store) and a record_read login (the writer's reader of the verified Record);
//   - Trust: trust_rw (the Meter) and a separate record_read login (the Driver's reader of the verified Record);
//   - Execution: execution_rw, which only moves the effect slot and spends grants, as it does in the product;
//   - the administrator, which provisions the world (the tenant, the envelope, the ALLOW decisions and grants that Trust's recorder writes in the product) and reads nothing the owners do not.
//
// Nothing passes from Outcome to Trust but the Record: Trust's Driver reads the verified rows of the tenant's chain with its own login. Every fault is a real refusal of the database or a real race. All data
// is SYNTHETIC (AGENT-25); the unit is a neutral pack unit id and the clock moves forward from the real instant, so the database's own clock and the injected one agree.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA = "ten_aa"
	tenantB = "ten_bb"
	// unit is a SYNTHETIC pack unit (money.v2 PackUnit): the meter is keyed by (tenant, unit) and the core never assumes a unit is money.
	unit       = "ex.unit.items"
	capability = "ex.cap.undo_record"
	command    = "ex.cmd.undo_record"
	origCap    = "ex.cap.write_record"
	targetRef  = "ex.record:rec_synth1"
	corr       = "corr_remedy1"   // the remedy's correlation
	corrOrig   = "corr_original1" // the original write's correlation: the reads of the original are under it
	windowSecs = int64(3600)      // the watch window: pack data in the product, a test value here
	envelope   = int64(1000)      // the SYNTHETIC limit of the tenant's envelope: Founder data in the product
	emitterOut = "core-outcome"
	emitterTru = "core-trust"
	emitterExe = "core-execution"
)

// driftClock is the real instant plus an offset that the test moves forward: the database's own now() and the writers' clock agree to the millisecond, a window ends when the test says so, and time
// never goes back.
type driftClock struct {
	mu     sync.Mutex
	offset time.Duration
}

func (c *driftClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return clock.System{}.Now().Add(c.offset)
}

func (c *driftClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.offset += d
}

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	return c
}

func i64(n int64) *int64 { return &n }

type world struct {
	admin *pgxpool.Pool
	dsn   string

	trust, trustRead *pgxpool.Pool // Trust's tenant logins: the Meter's (trust_rw) and the Driver's reader of the Record (record_read)
	out, outRead     *pgxpool.Pool // Outcome's: the writers' (outcome_rw) and the reader of the Record (record_read)
	exec             *pgxpool.Pool // Execution's (execution_rw): the slot and the spend
	audit            *pgxpool.Pool // a record_read login of the test itself, which reads the Record to assert it
	other            *pgxpool.Pool // tenant B's Outcome login

	clk        *driftClock
	gen        *ids.Generator
	signers    map[string]chain.Signer
	trustRec   *chain.Appender // holds core-trust's signing key only
	outRec     *chain.Appender // holds core-outcome's signing key only
	exeRec     *chain.Appender // holds core-execution's signing key only
	dispatched int             // the DISPATCH_ATTEMPTED events the remedies built so far put at the head of the chain
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'A'), ($2, 'B')`, tenantA, tenantB); err != nil {
		t.Fatal(err)
	}
	clk := &driftClock{}
	gen := ids.New(clk, nil)
	signers := recordsig.For(t, admin, "exposure_e2e", nil, emitterTru, emitterOut, emitterExe)
	read := testpg.TenantLogin(t, admin, dsn, "record_read", tenantA) // testpg makes one login per power and tenant: the tenant's Record read login serves every reader below
	w := &world{admin: admin, dsn: dsn, clk: clk, gen: gen, signers: signers,
		trust:     testpg.TenantLogin(t, admin, dsn, "trust_rw", tenantA),
		trustRead: read,
		out:       testpg.TenantLogin(t, admin, dsn, "outcome_rw", tenantA),
		outRead:   read,
		exec:      testpg.TenantLogin(t, admin, dsn, "execution_rw", tenantA),
		audit:     read,
		other:     testpg.TenantLogin(t, admin, dsn, "outcome_rw", tenantB),
		trustRec:  &chain.Appender{Clock: clk, IDs: gen, Signers: map[string]chain.Signer{emitterTru: signers[emitterTru]}},
		outRec:    &chain.Appender{Clock: clk, IDs: gen, Signers: map[string]chain.Signer{emitterOut: signers[emitterOut]}},
		exeRec:    &chain.Appender{Clock: clk, IDs: gen, Signers: map[string]chain.Signer{emitterExe: signers[emitterExe]}},
	}
	if _, err := admin.Exec(ctx(t), `SELECT provision_exposure_envelope($1, $2, $3)`, tenantA, unit, envelope); err != nil {
		t.Fatal(err)
	}
	return w
}

// ---- Trust's side ----

// meter is Trust's Meter on its own login.
func (w *world) meter() *exposure.Meter {
	return &exposure.Meter{Pool: w.trust, Rec: w.trustRec, RollbackTimeout: 5 * time.Second}
}

// driver is Trust's Driver: its own Meter and the tenant's verified Record rows, read with its own record_read login. It holds nothing of Outcome's.
func (w *world) driver() exposure.Driver {
	return exposure.Driver{Rows: exposure.PoolRows{Pool: w.trustRead}, Meter: w.meter()}
}

// allow plants an ALLOW decision of the tenant, which a reservation rests on (0061, 23X07): Trust's recorder writes it in the product.
func (w *world) allow(t testing.TB, decision string) {
	t.Helper()
	q := fmt.Sprintf(`INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ('%s', '%s', jsonb_build_object('decision_id', '%s', 'tenant_id', '%s', 'outcome', 'ALLOW', 'sig', jsonb_build_object('key_id', 'k1', 'value', 'aa')) || `+testpg.BoundFieldsSQL+`, 'ALLOW', 'sha256:%064d', '[]', 'k1', 'aa')
		ON CONFLICT DO NOTHING`, decision, tenantA, decision, tenantA, 1)
	if _, err := w.admin.Exec(ctx(t), q); err != nil {
		t.Fatal(err)
	}
}

// reserve reserves `magnitude` of the unit for the decision through Trust's Meter: EXPOSURE_RESERVED as core-trust, in one transaction with the meter's row.
func (w *world) reserve(t testing.TB, decision string, magnitude int64) (exposure.Result, error) {
	t.Helper()
	return w.meter().Reserve(ctx(t), exposure.ReserveRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: decision, Unit: unit, Magnitude: magnitude})
}

// mustReserve is reserve for a reservation that has to be admitted.
func (w *world) mustReserve(t testing.TB, decision string, magnitude int64) exposure.Result {
	t.Helper()
	res, err := w.reserve(t, decision, magnitude)
	if err != nil {
		t.Fatalf("reserve %d for %s: %v", magnitude, decision, err)
	}
	return res
}

// meterRead is the meter as Trust's own login reads it.
func (w *world) meterRead(t testing.TB) (used, limit int64) {
	t.Helper()
	if err := w.trust.QueryRow(ctx(t), `SELECT used_magnitude, limit_magnitude FROM exposure_read($1)`, unit).Scan(&used, &limit); err != nil {
		t.Fatal(err)
	}
	return used, limit
}

// trustRows are Trust's own tables as its own login reads them: the reservations, the releases (with their reason), the late-held markers and the excess rows.
type trustRows struct {
	Entries  map[string]int64  // decision -> reserved magnitude
	Releases map[string]string // decision -> reason
	LateHeld map[string]bool   // decision -> held late
	Excess   map[string]int64  // incident -> excess magnitude
}

func (w *world) trustRows(t testing.TB) trustRows {
	t.Helper()
	r := trustRows{Entries: map[string]int64{}, Releases: map[string]string{}, LateHeld: map[string]bool{}, Excess: map[string]int64{}}
	collect := func(q string, scan func(rows pgx.Rows) error) {
		rows, err := w.trust.Query(ctx(t), q)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		defer rows.Close()
		for rows.Next() {
			if err := scan(rows); err != nil {
				t.Fatal(err)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	collect(`SELECT decision_id, magnitude FROM exposure_entry`, func(rows pgx.Rows) error {
		var d string
		var m int64
		err := rows.Scan(&d, &m)
		r.Entries[d] = m
		return err
	})
	collect(`SELECT decision_id, reason FROM exposure_release`, func(rows pgx.Rows) error {
		var d, reason string
		err := rows.Scan(&d, &reason)
		r.Releases[d] = reason
		return err
	})
	collect(`SELECT decision_id FROM exposure_late_success`, func(rows pgx.Rows) error {
		var d string
		err := rows.Scan(&d)
		r.LateHeld[d] = true
		return err
	})
	collect(`SELECT incident_id, magnitude FROM exposure_excess`, func(rows pgx.Rows) error {
		var i string
		var m int64
		err := rows.Scan(&i, &m)
		r.Excess[i] = m
		return err
	})
	return r
}

// grantStatus is the status of a grant as Trust's login reads it.
func (w *world) grantStatus(t testing.TB, grantID string) string {
	t.Helper()
	var s string
	if err := w.trust.QueryRow(ctx(t), `SELECT status FROM decision_grant WHERE grant_id = $1`, grantID).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// plainGrant stands in for Trust's issue of a grant of a decision that is already an ALLOW: the row, with the expiry in its column and in the signed document. It names no slot.
func (w *world) plainGrant(t testing.TB, decision, grantID string, expires time.Time) {
	t.Helper()
	at := expires.UTC().Format("2006-01-02T15:04:05.000Z")
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		SELECT $1, $2, d.decision_id, 'n_' || $1, jsonb_build_object('decision_id', d.decision_id, 'tenant_id', $2::text, 'correlation_id', $5::text, 'capability_id', 'cap.synth.write', 'target_ref', 'tgt_synth_1')
		   || jsonb_build_object('intent_hash', '`+testpg.FixtureIntentHash+`', 'policy_version', '`+testpg.FixturePolicyVersion+`', 'expires_at', $4::text), 'pol_1', '1', $6, 'k1', 'aa'
		FROM decision_record d WHERE d.tenant_id = $2 AND d.decision_id = $3`, grantID, tenantA, decision, at, corr, expires); err != nil {
		t.Fatalf("grant %s: %v", grantID, err)
	}
}

// spend is what Execution's spend does to a grant, on Execution's own login and in the SERIALIZABLE transaction it runs in: the spend row, then the status.
func (w *world) spend(t testing.TB, grantID string) {
	t.Helper()
	c := ctx(t)
	tx, err := w.exec.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(c, `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_' || grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, grantID); err != nil {
		_ = tx.Rollback(c)
		t.Fatalf("spend %s: %v", grantID, err)
	}
	if _, err := tx.Exec(c, `UPDATE decision_grant SET status = 'SPENT' WHERE grant_id = $1`, grantID); err != nil {
		_ = tx.Rollback(c)
		t.Fatalf("mark %s spent: %v", grantID, err)
	}
	if err := tx.Commit(c); err != nil {
		t.Fatal(err)
	}
}

// ---- Outcome's side ----

// writer is Outcome's post-remedy writer on its own logins.
func (w *world) writer() *postremedy.Writer {
	return &postremedy.Writer{Pool: w.out, Reader: w.outRead, Rec: w.outRec, Clock: w.clk, IDs: w.gen, RollbackTimeout: 5 * time.Second}
}

// remedy is a remedy as the slot leaves it: the original's slot (epoch 1) was UNKNOWN, an Outcome finding of absence released it, a new decision and a new grant reserved epoch 2 and dispatched it.
type remedy struct {
	n                  int
	slot               string
	origDec, origGrant string
	dec, grant, grant2 string // the remedy's decision, the grant that released epoch 1, the grant that holds epoch 2
	absent             string
}

func (w *world) exe(t testing.TB, pool *pgxpool.Pool, q string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx(t), q, args...); err != nil {
		t.Fatalf("%v\n%s", err, q)
	}
}

// decisionAndGrant records an ALLOW decision (citing an Outcome finding when `finding` is not empty) and a grant of it that names the slot (A890, A921, A944), as Trust does; the administrator stands in
// for Trust.
func (w *world) decisionAndGrant(t testing.TB, decision, grant, slot string, epoch int, finding string) {
	t.Helper()
	w.exe(t, w.admin, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1::text, $3::text, jsonb_build_object('decision_id', $1::text, 'tenant_id', $3::text, 'outcome', 'ALLOW', 'sig', jsonb_build_object('key_id', 'k1', 'value', 'aa')) || jsonb_strip_nulls(jsonb_build_object('evidence_finding_ref', NULLIF($2::text, ''))) || `+testpg.BoundFieldsSQL+`, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k1', 'aa')
		ON CONFLICT DO NOTHING`, decision, finding, tenantA)
	w.newGrant(t, decision, grant, slot, epoch)
}

func (w *world) newGrant(t testing.TB, decision, grant, slot string, epoch int) {
	t.Helper()
	w.exe(t, w.admin, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1::text, $5::text, $2::text, 'n_' || $1::text, jsonb_build_object('decision_id', $2::text, 'tenant_id', $5::text, 'capability_id', $6::text, 'target_ref', 'tgt_' || $1::text, 'correlation_id', 'cor_' || $1::text)
		  || jsonb_strip_nulls(jsonb_build_object('slot_key', NULLIF($3::text, ''), 'slot_epoch', NULLIF($4::int, 0))) || `+testpg.GrantBoundSQL+`, 'pol_1', '1', now() + interval '1 hour', 'k1', 'aa')`,
		grant, decision, slot, epoch, tenantA, capability)
}

// spendAndReserve spends the grant and reserves the slot in one transaction, as the spend transaction does (A888), on Execution's login; it returns the epoch reserved.
func (w *world) spendAndReserve(t testing.TB, slot, grant, decision, logical string) int {
	t.Helper()
	tx, err := w.exec.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_' || grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, grant); err != nil {
		t.Fatal(err)
	}
	var epoch int
	if err := tx.QueryRow(ctx(t), `SELECT slot_epoch FROM effect_slot_reserve($1, $2, $3, $4, $5)`, slot, capability, logical, grant, decision).Scan(&epoch); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return epoch
}

// remedy builds the remedy n through the slot's own functions, as the product does: no row of the slot is planted. The remedy's epoch 2 is DISPATCHED; unknown moves it to UNKNOWN too (the remedy's
// own write did not answer), which is where an A985 finding finds it.
func (w *world) remedy(t *testing.T, n int, unknown bool) remedy {
	t.Helper()
	r := remedy{n: n, slot: fmt.Sprintf("ex.record|rec_s%d", n), origDec: fmt.Sprintf("dec_o%d", n), origGrant: fmt.Sprintf("grt_o%d", n),
		dec: fmt.Sprintf("dec_r%d", n), grant: fmt.Sprintf("grt_r%d", n), grant2: fmt.Sprintf("grt_x%d", n), absent: fmt.Sprintf("fnd_a%d", n)}
	w.decisionAndGrant(t, r.origDec, r.origGrant, r.slot, 0, "")
	if e := w.spendAndReserve(t, r.slot, r.origGrant, r.origDec, fmt.Sprintf("lk_o%d", n)); e != 1 {
		t.Fatalf("epoch %d, want 1", e)
	}
	for _, to := range []string{"DISPATCHED", "UNKNOWN"} {
		w.exe(t, w.exec, `SELECT effect_slot_advance($1, 1, $2, $3)`, r.slot, to, r.origGrant)
	}
	time.Sleep(20 * time.Millisecond) // an absence is read strictly after the slot's last transition (A945)
	w.exe(t, w.out, `SELECT effect_slot_record_finding($1, $2, 1, now(), 'read_' || $1)`, r.absent, r.slot)
	w.decisionAndGrant(t, r.dec, r.grant, r.slot, 1, r.absent)
	tx, err := w.exec.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_' || grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, r.grant); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), `UPDATE decision_grant SET status = 'SPENT' WHERE grant_id = $1`, r.grant); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), `SELECT effect_slot_release($1, 1, $2, $3, $4)`, r.slot, r.grant, r.dec, r.absent); err != nil {
		t.Fatalf("release: %v", err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	w.newGrant(t, r.dec, r.grant2, r.slot, 0)
	if e := w.spendAndReserve(t, r.slot, r.grant2, r.dec, fmt.Sprintf("lk_r%d", n)); e != 2 {
		t.Fatalf("epoch %d, want 2", e)
	}
	states := []string{"DISPATCHED"}
	if unknown {
		states = append(states, "UNKNOWN")
	}
	for _, to := range states {
		w.exe(t, w.exec, `SELECT effect_slot_advance($1, 2, $2, $3)`, r.slot, to, r.grant2)
	}
	w.dispatchAttempted(t, r)
	time.Sleep(20 * time.Millisecond) // a finding is read strictly after the slot's last transition (A945)
	return r
}

// dispatchAttempted puts the remedy's DISPATCH_ATTEMPTED on the Record, as Execution writes it (object_ref is the grant it spent): a watch opens only at or after the dispatch of its own remedy
// (migration 0067, A1217).
func (w *world) dispatchAttempted(t testing.TB, r remedy) {
	t.Helper()
	c := ctx(t)
	tx, err := w.exec.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(c) }()
	version, _ := contracts.EventMinor("DISPATCH_ATTEMPTED")
	if _, err := w.exeRec.Append(c, tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: emitterExe, Actor: emitterExe, EventType: "DISPATCH_ATTEMPTED", ObjectRef: r.grant2, SchemaVersion: version}); err != nil {
		t.Fatalf("the remedy's dispatch: %v", err)
	}
	if err := tx.Commit(c); err != nil {
		t.Fatal(err)
	}
	w.dispatched++
}

// slotState is the state of the remedy's epoch as Execution's own login reads it.
func (w *world) slotState(t testing.TB, r remedy, epoch int) string {
	t.Helper()
	var s string
	if err := w.exec.QueryRow(ctx(t), `SELECT state FROM effect_slot WHERE slot_key = $1 AND slot_epoch = $2`, r.slot, epoch).Scan(&s); err != nil {
		t.Fatalf("slot %s epoch %d: %v", r.slot, epoch, err)
	}
	return s
}

// firstRead is a first read of the original: absent, or found with the exposure it realised.
func (w *world) firstRead(answer, u string, magnitude int64) *postremedy.FirstRead {
	f := &postremedy.FirstRead{CorrelationID: corrOrig, Answer: answer, Capability: origCap, TargetRef: targetRef, AsOf: w.clk.Now().Add(-time.Second), InFlightHorizonSeconds: i64(60)}
	if answer == postremedy.AnswerFound {
		f.Unit, f.Magnitude = u, magnitude
	}
	return f
}

// openRequest is the request to open the remedy's watch now, with a first read of the original that found it absent (A1147: the first read is required and has no default).
func (w *world) openRequest(r remedy) postremedy.OpenRequest {
	return postremedy.OpenRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: r.dec, SlotKey: r.slot, SlotEpoch: 2, GrantID: r.grant2, WindowMS: i64(windowSecs * 1000),
		FirstRead: w.firstRead(postremedy.AnswerAbsentAuthoritative, "", 0)}
}

// open opens the remedy's watch as Outcome's writer does.
func (w *world) open(t *testing.T, r remedy) postremedy.OpenResult {
	t.Helper()
	res, err := w.writer().OpenWatch(ctx(t), w.openRequest(r))
	if err != nil {
		t.Fatalf("open the watch of %s: %v", r.dec, err)
	}
	return res
}

// lateRead appends the finding that says the original exists, as Outcome's writer of findings leaves it on the Record: a FOUND VERIFICATION_READ (4.2) of core-outcome under the original's
// correlation, with the finding's id as object_ref. The original's epoch is released and the database refuses a slot finding on it (A1133), so the read is on the Record alone. It returns its event id.
func (w *world) lateRead(t *testing.T, findingID string) string {
	t.Helper()
	c := ctx(t)
	tx, err := w.out.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(c) }()
	version, _ := contracts.EventMinor("VERIFICATION_READ")
	st, err := w.outRec.Append(c, tx, chain.Event{TenantID: tenantA, CorrelationID: corrOrig, WrittenBy: emitterOut, Actor: emitterOut, EventType: "VERIFICATION_READ", ObjectRef: findingID, SchemaVersion: version,
		Payload: contracts.RecordEventV4EffectFindingPayload{FindingAnswer: contracts.RecordEventV4EffectFindingPayloadFindingAnswerFOUND, Capability: origCap, TargetRef: targetRef,
			AsOf: contracts.CommonV1Timestamp(w.clk.Now().Format("2006-01-02T15:04:05.000Z")), InFlightHorizonSeconds: 60}})
	if err != nil {
		t.Fatalf("the late read: %v", err)
	}
	if err := tx.Commit(c); err != nil {
		t.Fatal(err)
	}
	return st.EventID
}

// watchRow is a watch as Outcome's own login reads it (post_remedy_watch_read), and incidentRow an incident (incident_read): Outcome's tables are read by Outcome alone.
type watchRow struct {
	State, Result, Incident, Evidence, OpenedEvent, ClosedEvent string
	Slot                                                        string
	Epoch                                                       int
	Opens, Closes                                               time.Time
}

func (w *world) watch(t testing.TB, id string) watchRow {
	t.Helper()
	var r watchRow
	if err := w.out.QueryRow(ctx(t), `SELECT state, coalesce(result, ''), coalesce(incident_id, ''), coalesce(evidence_hash, ''), opened_event_id, coalesce(closed_event_id, ''), slot_key, slot_epoch, opens_at, closes_at
		FROM post_remedy_watch_read($1)`, id).Scan(&r.State, &r.Result, &r.Incident, &r.Evidence, &r.OpenedEvent, &r.ClosedEvent, &r.Slot, &r.Epoch, &r.Opens, &r.Closes); err != nil {
		t.Fatalf("read the watch %s: %v", id, err)
	}
	return r
}

type incidentRow struct {
	Decision, Unit, Kind, State, OpenedEvent string
	Magnitude                                int64
}

func (w *world) incident(t testing.TB, id string) incidentRow {
	t.Helper()
	var r incidentRow
	if err := w.out.QueryRow(ctx(t), `SELECT decision_id, unit, kind, state, opened_event_id, magnitude FROM incident_read($1)`, id).Scan(&r.Decision, &r.Unit, &r.Kind, &r.State, &r.OpenedEvent, &r.Magnitude); err != nil {
		t.Fatalf("read the incident %s: %v", id, err)
	}
	return r
}

// countIncidents counts the incidents of the tenant through the administrator (Outcome's own login reads one incident by id, never a list).
func (w *world) countIncidents(t testing.TB) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM incident WHERE tenant_id = $1`, tenantA).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ---- the Record ----

// rec is one event of the tenant's verified chain, as the test's own record_read login serves it.
type rec struct {
	Seq                                               int64
	ID, Type, By, Actor, Object, Correlation, Version string
	Payload                                           string
}

// record reads the tenant's whole chain in one REPEATABLE READ read-only transaction and verifies it from genesis before anything is believed.
func (w *world) record(t testing.TB) []rec {
	t.Helper()
	c := ctx(t)
	tx, err := w.audit.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(c) }()
	rows, err := chain.ReadChain(c, tx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := chain.VerifyRows(tenantA, rows); err != nil {
		t.Fatalf("the chain does not verify: %v", err)
	}
	out := make([]rec, 0, len(rows))
	for _, r := range rows {
		p := ""
		if r.Payload != nil {
			p = *r.Payload
		}
		out = append(out, rec{Seq: r.Seq, ID: r.EventID, Type: r.EventType, By: r.WrittenBy, Actor: r.Actor, Object: r.ObjectRef, Correlation: r.CorrelationID, Version: r.SchemaVersion, Payload: p})
	}
	return out
}

// step is one expected event of the chain: its type and its emitter.
type step struct{ Type, By string }

func trustStep(typ string) step   { return step{typ, emitterTru} }
func outcomeStep(typ string) step { return step{typ, emitterOut} }

// chainIs asserts the tenant's whole chain, in chain order, is exactly these events (type and emitter; the emitter is also the actor), and that it verifies under the administrator's verifier too
// (every hash and every signature: INV-11). The chain begins with one DISPATCH_ATTEMPTED of core-execution for each remedy built (the precondition of a watch, migration 0067): the helper asserts
// them first and returns the events after them, so that the tests' indexes are those of the events under test.
func (w *world) chainIs(t testing.TB, want ...step) []rec {
	t.Helper()
	got := w.record(t)
	if len(got) < w.dispatched {
		t.Fatalf("the Record holds %d events, fewer than the %d dispatches of the remedies", len(got), w.dispatched)
	}
	for _, r := range got[:w.dispatched] {
		if r.Type != "DISPATCH_ATTEMPTED" || r.By != emitterExe {
			t.Fatalf("the Record begins with %s by %s, want the dispatch of a remedy by %s", r.Type, r.By, emitterExe)
		}
	}
	got = got[w.dispatched:]
	var have []step
	for _, r := range got {
		if r.By != r.Actor {
			t.Errorf("event %s %s: written by %s but actor %s", r.ID, r.Type, r.By, r.Actor)
		}
		have = append(have, step{r.Type, r.By})
	}
	if fmt.Sprint(have) != fmt.Sprint(want) {
		t.Fatalf("the Record holds\n  %v\nwant\n  %v", have, want)
	}
	w.verifies(t)
	return got
}

// verifies runs the chain verifier over the tenant's whole chain under the administrator: every hash and every signature of what the tests wrote.
func (w *world) verifies(t testing.TB) {
	t.Helper()
	if _, err := chain.Verify(ctx(t), w.admin, tenantA); err != nil {
		t.Fatalf("the chain of %s does not verify: %v", tenantA, err)
	}
}

// of is the events of a type, in chain order.
func of(events []rec, typ string) []rec {
	var out []rec
	for _, e := range events {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

// decode decodes a stored payload into the generated type of the contract: the type refuses a member the contract does not define.
func decode[T any](t testing.TB, e rec) T {
	t.Helper()
	var v T
	dec := json.NewDecoder(strings.NewReader(e.Payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("the payload of %s %s is not the contract's: %v\n%s", e.Type, e.ID, err, e.Payload)
	}
	return v
}

// types is the list of the types of the events.
func types(events []rec) []string {
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}

// countWatches counts the watches of the tenant through the administrator (Outcome's own login reads one watch by id, never a list of the closed ones): it is used only to show that no row was added twice.
func (w *world) countWatches(t testing.TB) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM post_remedy_watch WHERE tenant_id = $1`, tenantA).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// After is not used by this test clock: a test that waits on it is wrong, so it says so.
func (c *driftClock) After(time.Duration) <-chan time.Time {
	panic("synthetic clock: After is not used here")
}
