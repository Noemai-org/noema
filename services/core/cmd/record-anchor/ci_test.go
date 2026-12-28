package main

// REC-07 / REQ-AUD-007 (INV-11, OD-06, REQ-AUD-001): the anchoring run over a real Record. A SYNTHETIC Record is built with the real appender and signers in a throwaway database; the command runs
// in-process with the real database opener (as the verification login) and the in-memory double of the write-once store. The done-when of REC-07: an offline rewrite in a test database is
// detected against the anchors. Without the pgsodium extension no event can be appended, so these tests run in CI; locally they need the sandbox shim.

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/anchorstatus"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestMain(m *testing.M) { testpg.Main(m) }

func tctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

type ciWorld struct {
	admin *pgxpool.Pool
	dsn   string
	rdsn  string // the result writer's connection string (record_verify_result)
	pools map[string]*pgxpool.Pool
	app   *chain.Appender
	clk   *clock.Manual
	store *memStore
}

func newCIWorld(t *testing.T, tenants ...string) *ciWorld {
	t.Helper()
	admin, adminDSN := testpg.NewDatabase(t)
	if _, err := db.Migrate(tctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	pools := map[string]*pgxpool.Pool{}
	for _, id := range tenants {
		if _, err := admin.Exec(tctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
		pools[id] = testpg.TenantLogin(t, admin, adminDSN, "execution_rw", id)
	}
	clk := clock.NewManual(time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC))
	return &ciWorld{admin: admin, pools: pools, clk: clk, store: &memStore{},
		dsn:  testpg.VerifierLogin(t, admin, adminDSN).Config().ConnString(),
		rdsn: testpg.ResultWriterLogin(t, admin, adminDSN).Config().ConnString(),
		app:  &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, admin, "rec07", nil)}}
}

func (w *ciWorld) appendN(t *testing.T, tenant string, n int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		tx, err := w.pools[tenant].Begin(tctx(t))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.app.Append(tctx(t), tx, chain.Event{TenantID: tenant, CorrelationID: "corr_abc123", WrittenBy: "core-execution", Actor: "core-execution",
			EventType: "GRANT_SPENT", ObjectRef: fmt.Sprintf("grt_%04d", i), Payload: map[string]any{"n": i}}); err != nil {
			_ = tx.Rollback(tctx(t))
			t.Fatalf("append: %v", err)
		}
		if err := tx.Commit(tctx(t)); err != nil {
			t.Fatal(err)
		}
	}
}

func (w *ciWorld) tamper(t *testing.T, sql string) {
	t.Helper()
	conn, err := w.admin.Acquire(tctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(tctx(t), `SET session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(tctx(t), sql); err != nil {
		t.Fatalf("tamper: %v", err)
	}
}

func (w *ciWorld) killed(t *testing.T, tenant string) bool {
	t.Helper()
	var k bool
	if err := w.admin.QueryRow(tctx(t), `SELECT kill_switch FROM tenant WHERE tenant_id = $1`, tenant).Scan(&k); err != nil {
		t.Fatal(err)
	}
	return k
}

// command runs the real command over the world: the real database opener, the double store, the world's clock.
func (w *ciWorld) command(t *testing.T, extraEnv map[string]string, args ...string) (int, string, string) {
	t.Helper()
	files := map[string]string{dsnPath: w.dsn, resultDSNPath: w.rdsn, writerPath: storeDoc("W" + keyMarker), verifierPath: storeDoc("V" + keyMarker), limitsPath: limitsDoc}
	env := map[string]string{envDSNFile: dsnPath, envResultDSNFile: resultDSNPath, envWriterFile: writerPath, envVerifierFile: verifierPath, envLimitsFile: limitsPath, envPackID: packID, envRunTimeout: "120"}
	for k, v := range extraEnv {
		env[k] = v
	}
	d := deps{
		open:        openDatabase,
		openResults: openResultWriter,
		writer:      func(anchor.StoreSettings, clock.Clock) (anchor.Putter, error) { return w.store, nil },
		reader:      func(anchor.StoreSettings, clock.Clock) (anchor.Reader, error) { return w.store, nil },
		wait:        func(context.Context, time.Duration) error { return context.Canceled },
		base:        func() (context.Context, context.CancelFunc) { return context.WithCancel(context.Background()) },
	}
	var out, errw bytes.Buffer
	code := run(args, func(k string) string { return env[k] }, func(p string) ([]byte, error) {
		s, ok := files[p]
		if !ok {
			return nil, os.ErrNotExist
		}
		return []byte(s), nil
	}, &out, &errw, d, w.clk)
	if strings.Contains(out.String()+errw.String(), w.dsn) || strings.Contains(out.String()+errw.String(), w.rdsn) {
		t.Fatalf("the command printed the connection string")
	}
	return code, out.String(), errw.String()
}

// REC-07 done-when: the whole run on a real Record. Publish, verify, read the status as CURRENT; then an offline rewrite is detected against the anchors, the tenant is stopped, and the status
// is never CURRENT again.
func TestAnchoringRunsEndToEndAndAnOfflineRewriteIsDetectedAgainstTheAnchors(t *testing.T) {
	w := newCIWorld(t, "ten_aa", "ten_bb")
	w.appendN(t, "ten_aa", 4)
	w.appendN(t, "ten_bb", 3)
	tol := map[string]string{anchorstatus.EnvTolerance: "10800"}

	// Before anything runs there is no result: UNKNOWN, never CURRENT.
	if code, stdout, _ := w.command(t, tol, "status"); code != 2 || strings.Contains(stdout, "CURRENT") {
		t.Fatalf("status before any run: exit %d, %q", code, stdout)
	}
	if code, stdout, stderr := w.command(t, nil, "publish-once"); code != 0 || len(w.store.objects) != 2 {
		t.Fatalf("publish-once: exit %d, %d anchors, stdout %q, stderr %q", code, len(w.store.objects), stdout, stderr)
	}
	w.clk.Advance(time.Hour)
	if code, stdout, stderr := w.command(t, nil, "verify"); code != 0 || !strings.Contains(stdout, `"result":"clean"`) {
		t.Fatalf("verify: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, _ := w.command(t, tol, "status")
	if code != 0 || strings.Count(stdout, `"state":"CURRENT"`) != 2 {
		t.Fatalf("status after a clean verify: exit %d, %q", code, stdout)
	}
	// Past the tolerance with no new anchor: STALE, not CURRENT.
	w.clk.Advance(4 * time.Hour)
	if code, stdout, _ := w.command(t, tol, "status"); code != 1 || strings.Contains(stdout, "CURRENT") || !strings.Contains(stdout, `"state":"STALE"`) {
		t.Fatalf("status past the tolerance: exit %d, %q", code, stdout)
	}

	// The offline rewrite: the newest events dropped and the head moved back with them. The chain alone still verifies.
	w.tamper(t, `DELETE FROM record_event WHERE tenant_id = 'ten_aa' AND seq > 2;
		UPDATE record_chain_head SET seq = 2, hash = (SELECT hash FROM record_event WHERE tenant_id = 'ten_aa' AND seq = 2) WHERE tenant_id = 'ten_aa'`)
	code, stdout, _ = w.command(t, nil, "verify")
	if code != 1 || !strings.Contains(stdout, `"msg":"RECORD_CHAIN_BREAK"`) || !strings.Contains(stdout, `"tenant_id":"ten_aa"`) || !strings.Contains(stdout, `"kind":"ANCHOR_TRUNCATED"`) {
		t.Fatalf("verify after the rewrite: exit %d, %q", code, stdout)
	}
	if !w.killed(t, "ten_aa") || w.killed(t, "ten_bb") {
		t.Fatal("the rewritten tenant must be stopped and the other not")
	}
	w.clk.Advance(time.Minute)
	if code, stdout, _ := w.command(t, tol, "status"); code == 0 || strings.Contains(stdout, `"tenant_id":"ten_aa","state":"CURRENT"`) || !strings.Contains(stdout, `"reason":"ANCHOR_FINDINGS"`) {
		t.Fatalf("status after the rewrite: exit %d, %q", code, stdout)
	}
}

// A store that cannot be read makes verify exit 2 and the status UNKNOWN: an unreadable store is never a pass, and the last good result does not stand in for it.
func TestAnUnreadableStoreAtVerifyTimeLeavesTheStatusUnknown(t *testing.T) {
	w := newCIWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 2)
	tol := map[string]string{anchorstatus.EnvTolerance: "10800"}
	w.command(t, nil, "publish-once")
	if code, _, _ := w.command(t, nil, "verify"); code != 0 {
		t.Fatalf("the first verify: exit %d", code)
	}
	w.store.listErr = fmt.Errorf("store down")
	w.clk.Advance(time.Minute)
	if code, _, _ := w.command(t, nil, "verify"); code != 2 {
		t.Fatalf("verify with the store down: exit %d, want 2", code)
	}
	code, stdout, _ := w.command(t, tol, "status")
	if code != 2 || !strings.Contains(stdout, `"state":"UNKNOWN"`) || !strings.Contains(stdout, `"reason":"ANCHOR_ERROR"`) {
		t.Fatalf("status with the latest verify unreadable: exit %d, %q", code, stdout)
	}
}

// The login must be the restricted verification login: a login that may write the Record is refused, and nothing is anchored or stored.
func TestALoginThatMayWriteTheRecordIsRefused(t *testing.T) {
	w := newCIWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 1)
	w.dsn = w.admin.Config().ConnString()
	for _, verb := range []string{"publish-once", "verify", "status"} {
		if code, _, _ := w.command(t, map[string]string{anchorstatus.EnvTolerance: "10800"}, verb); code != 2 {
			t.Errorf("%s as the administrator: exit %d, want 2", verb, code)
		}
	}
	if len(w.store.objects) != 0 {
		t.Fatal("an anchor was published by a login that is not the verification login")
	}
}

func (w *ciWorld) storedRows(t *testing.T) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(tctx(t), `SELECT count(*) FROM record_verification_result`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A2240: verify stores its result through the writer's login. Handing it the verification login's own string as the writer is refused before anything runs, and a login that is neither refuses
// too: nothing is stored.
func TestVerifyStoresThroughTheWritersLoginAndRefusesAnyOtherLoginAsTheWriter(t *testing.T) {
	w := newCIWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 2)
	w.command(t, nil, "publish-once")
	w.clk.Advance(time.Minute)
	if code, stdout, stderr := w.command(t, nil, "verify"); code != 0 || w.storedRows(t) != 1 {
		t.Fatalf("verify with the writer's login: exit %d, %d rows, stdout %q, stderr %q", code, w.storedRows(t), stdout, stderr)
	}
	for name, bad := range map[string]string{"the verification login": w.dsn, "the administrator": w.admin.Config().ConnString()} {
		w.rdsn = bad
		if code, _, _ := w.command(t, nil, "verify"); code != 2 || w.storedRows(t) != 1 {
			t.Errorf("verify with %s as the writer: exit %d, %d rows, want exit 2 and nothing stored", name, code, w.storedRows(t))
		}
	}
}

// A2240: the verification login is refused when it can write a result (a login that is a member of both roles), whatever the verb: a reader that can forge a result is not the restricted login.
func TestAVerificationLoginThatCanAlsoWriteResultsIsRefused(t *testing.T) {
	w := newCIWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 1)
	if _, err := w.admin.Exec(tctx(t), `CREATE ROLE both_roles LOGIN IN ROLE record_verify, record_verify_result`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = w.admin.Exec(context.Background(), `DROP ROLE IF EXISTS both_roles`) })
	u, err := url.Parse(w.admin.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.User("both_roles")
	w.dsn = u.String()
	for _, verb := range []string{"publish-once", "verify", "status"} {
		if code, _, _ := w.command(t, map[string]string{anchorstatus.EnvTolerance: "10800"}, verb); code != 2 {
			t.Errorf("%s with a login that can write results: exit %d, want 2", verb, code)
		}
	}
	if w.storedRows(t) != 0 || len(w.store.objects) != 0 {
		t.Fatal("something was stored or anchored by a login that is not the restricted one")
	}
}

// A2240 (design A2090): a malformed object in the store is alerted, stops no tenant, is stored as malformed, and the status reads it as an ERROR (UNKNOWN, ANCHOR_MALFORMED): never CURRENT.
// Truncation still stops the tenant (the test above).
func TestAMalformedObjectInTheStoreIsAnErrorForTheStatusAndStopsNoTenant(t *testing.T) {
	w := newCIWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 2)
	tol := map[string]string{anchorstatus.EnvTolerance: "10800"}
	w.command(t, nil, "publish-once")
	if _, err := w.store.Put(tctx(t), anchor.TenantPrefix("ten_aa")+"00000000000000000009-SCHEDULED.json", []byte("not an anchor")); err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(time.Minute)
	code, stdout, _ := w.command(t, nil, "verify")
	if code != 1 || !strings.Contains(stdout, `"kind":"ANCHOR_MALFORMED"`) {
		t.Fatalf("verify: exit %d, %q, want the operator alert for ANCHOR_MALFORMED", code, stdout)
	}
	if w.killed(t, "ten_aa") {
		t.Fatal("a malformed object stopped the tenant")
	}
	code, stdout, _ = w.command(t, tol, "status")
	if code != 2 || strings.Contains(stdout, `"state":"CURRENT"`) || !strings.Contains(stdout, `"state":"UNKNOWN"`) || !strings.Contains(stdout, `"reason":"ANCHOR_MALFORMED"`) || !strings.Contains(stdout, `"last_result":"ANCHOR_MALFORMED"`) {
		t.Fatalf("status: exit %d, %q, want UNKNOWN ANCHOR_MALFORMED", code, stdout)
	}
}

// A2240: the writer is the member of record_verify_result and nobody else: a login that was handed INSERT on the result table directly, with no membership, is refused too (the row-security policy
// would refuse its rows in any case; the command does not wait for that).
func TestALoginWithAnInsertGrantButNoMembershipIsNotTheResultWriter(t *testing.T) {
	w := newCIWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 2)
	w.command(t, nil, "publish-once")
	if _, err := w.admin.Exec(tctx(t), `CREATE ROLE direct_writer LOGIN; GRANT INSERT ON record_verification_result TO direct_writer`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = w.admin.Exec(context.Background(), `REVOKE INSERT ON record_verification_result FROM direct_writer; DROP ROLE IF EXISTS direct_writer`)
	})
	u, err := url.Parse(w.admin.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.User("direct_writer")
	w.rdsn = u.String()
	if code, _, stderr := w.command(t, nil, "verify"); code != 2 || w.storedRows(t) != 0 || !strings.Contains(stderr, "must be a member of record_verify_result") {
		t.Fatalf("verify with a login that only holds INSERT: exit %d, %d rows, stderr %q, want exit 2, nothing stored and the preflight's refusal", code, w.storedRows(t), stderr)
	}
}

// SR2 on #1881 (REC-07; REQ-SEC-004, INV-11): a privilege can be held on a COLUMN alone, which has_table_privilege does not see. A verification login with a column-level INSERT on the result table is a reader
// that can forge a result, so it is refused like one with the table-level grant. SYNTHETIC roles.
func TestAVerificationLoginWithOnlyAColumnGrantToWriteResultsIsRefused(t *testing.T) {
	w := newCIWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 1)
	if _, err := w.admin.Exec(tctx(t), `CREATE ROLE col_verifier LOGIN IN ROLE record_verify; GRANT INSERT (tenant_id) ON record_verification_result TO col_verifier`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = w.admin.Exec(context.Background(), `REVOKE INSERT (tenant_id) ON record_verification_result FROM col_verifier; DROP ROLE IF EXISTS col_verifier`)
	})
	u, err := url.Parse(w.admin.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.User("col_verifier")
	w.dsn = u.String()
	for _, verb := range []string{"publish-once", "verify", "status"} {
		if code, _, _ := w.command(t, map[string]string{anchorstatus.EnvTolerance: "10800"}, verb); code != 2 {
			t.Errorf("%s with a login that holds a column-level INSERT on the result table: exit %d, want 2", verb, code)
		}
	}
	if w.storedRows(t) != 0 || len(w.store.objects) != 0 {
		t.Fatal("something was stored or anchored by a login that is not the restricted one")
	}
}

// SR2 on #1881: the result writer's preflight refuses a column-level privilege beyond its INSERT as it refuses a table-level one: here an UPDATE of one column of the chain head, which the table-level
// check does not see. SYNTHETIC role.
func TestAResultWriterWithAColumnGrantOnTheRecordIsRefused(t *testing.T) {
	w := newCIWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 2)
	w.command(t, nil, "publish-once")
	if _, err := w.admin.Exec(tctx(t), `CREATE ROLE col_writer LOGIN IN ROLE record_verify_result; GRANT UPDATE (seq) ON record_chain_head TO col_writer`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = w.admin.Exec(context.Background(), `REVOKE UPDATE (seq) ON record_chain_head FROM col_writer; DROP ROLE IF EXISTS col_writer`)
	})
	u, err := url.Parse(w.admin.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.User("col_writer")
	w.rdsn = u.String()
	if code, _, stderr := w.command(t, nil, "verify"); code != 2 || w.storedRows(t) != 0 {
		t.Fatalf("verify with a result writer that holds a column-level UPDATE on the chain head: exit %d, %d rows stored (stderr %q), want exit 2 and nothing stored", code, w.storedRows(t), stderr)
	}
}
