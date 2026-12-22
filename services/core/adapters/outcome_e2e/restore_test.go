package outcomee2e_test

// PLT-12 slice 1 (REQ-OPS-002, REQ-TST-007, REQ-AUD-001, REQ-AUD-006, REQ-DATA-001; INV-10, INV-11, INV-13): a backup of the real migrated database, restored into a
// new database, gives the Record back whole. The source is not hand-built: the real Execution controller dispatches a create to the real mock-case under a committed
// FaultPlan (the target commits and the reply is lost), Outcome verifies it, and a second tenant writes its own chain. The backup is pg_dump, the restore is pg_restore,
// into a database bootstrapped the way init.sh bootstraps one. The restore is judged by what an operator and an auditor would rely on:
//   - the Record chain of every tenant verifies (record/verify: hashes, signatures against the restored signing_key, head row) and holds as many events as before;
//   - the reconstruction of the write is byte for byte the reconstruction before the backup;
//   - owners, privileges, row security (enabled AND forced), policies, functions with their search paths, triggers and constraints are the source's, and so is every row;
//   - a tenant's own login, connecting by the role name it had, sees its tenant only, and the restored Record accepts a new signed event and still verifies.
// A restore that is damaged in the ways the hand mutants of the slice damage it (a table's rows missing, an event changed afterwards, FORCE ROW LEVEL SECURITY dropped, a
// privilege or a trigger lost) is reported by the same judge: the negative tests below. The times it measures are the sandbox's own, for a few dozen rows; they are
// the measured recovery time of this drill and say nothing about a production dataset. No RTO is set (D-19). SYNTHETIC.

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

const secondTenant = "ten_bb"

// finding is one thing the judge found wrong with a restore.
type finding struct{ kind, detail string }

// auditSink collects what the chain verifier raises; a clean restore raises nothing.
type auditSink struct{ findings []verify.Finding }

func (a *auditSink) ChainBreak(_ context.Context, f verify.Finding) error {
	a.findings = append(a.findings, f)
	return nil
}
func (a *auditSink) kinds() []string {
	var out []string
	for _, f := range a.findings {
		out = append(out, string(f.Kind))
	}
	return out
}

type nopMetrics struct{}

func (nopMetrics) ChainBreak(string) {}

// restoreWorld is the source of a restore: a database with a real write, its verification and a second tenant's chain.
type restoreWorld struct {
	s        *stack
	app      *chain.Appender
	bbExec   *pgxpool.Pool // the second tenant's execution login
	srcDB    string
	srcFP    []string
	srcRead  *pgxpool.Pool // ten_aa's record_read login
	srcRecon []byte
	events   map[string]int64         // events verified per tenant before the backup
	verifier map[string]*pgxpool.Pool // the verification login of each database, made once (the role is named after the database)
}

func newRestoreWorld(t *testing.T) *restoreWorld {
	t.Helper()
	mc := startMockCase(t)
	s := newStack(t, mc)
	plan, err := os.ReadFile(faultFixture)
	if err != nil {
		t.Fatal(err)
	}
	s.bench.loadPlan(t, plan)
	rc := s.dispatch(t) // the real write: the target commits and the reply is lost (US-06)
	s.bench.advance(t, "after_receipt")
	if _, err := s.verify(t, rc.ReceiptID); err != nil {
		t.Fatal(err)
	}
	// A second tenant, so that the judge can see a restore keep tenants apart. Its events are signed with the same keys the stack registered.
	if _, err := s.admin.Exec(bg(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic bank B')`, secondTenant); err != nil {
		t.Fatal(err)
	}
	signers := recordsig.All(t, s.admin, "outcome-e2e", map[string]chain.Signer{"core-execution": signingtest.Ring(t, 1)})
	w := &restoreWorld{s: s, srcDB: dbNameOf(t, s.dsn), events: map[string]int64{}, verifier: map[string]*pgxpool.Pool{},
		app:    &chain.Appender{Clock: s.clk, IDs: ids.New(s.clk, nil), Signers: signers},
		bbExec: testpg.TenantLogin(t, s.admin, s.dsn, "execution_rw", secondTenant)}
	w.appendBB(t, w.bbExec, 1, 5)
	w.srcRead = testpg.TenantLogin(t, s.admin, s.dsn, "record_read", tenant)
	if w.srcRecon, err = reconstruct.Build(bg(t), w.srcRead, tenant, correlation); err != nil {
		t.Fatal(err)
	}
	rep := w.verifyAll(t, s.admin, s.dsn)
	for _, r := range rep.Results {
		if r.Status != verify.StatusOK || r.Checked == 0 {
			t.Fatalf("the source Record does not verify before the backup: %+v", r)
		}
		w.events[r.TenantID] = r.Checked
	}
	if len(w.events) != 2 {
		t.Fatalf("the source holds %d tenant chains, want 2", len(w.events))
	}
	w.srcFP = fingerprint(t, s.admin)
	return w
}

func dbNameOf(t testing.TB, dsn string) string {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(u.Path, "/")
}

// appendBB appends events from..to for the second tenant through its own execution login, as verify_test does.
func (w *restoreWorld) appendBB(t *testing.T, pool *pgxpool.Pool, from, to int) {
	t.Helper()
	for i := from; i <= to; i++ {
		tx, err := pool.Begin(bg(t))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.app.Append(bg(t), tx, chain.Event{TenantID: secondTenant, CorrelationID: "corr_abc123", WrittenBy: "core-execution", Actor: "core-execution",
			EventType: "GRANT_SPENT", ObjectRef: fmt.Sprintf("grt_%04d", i), Payload: map[string]any{"n": i}}); err != nil {
			_ = tx.Rollback(bg(t))
			t.Fatalf("append: %v", err)
		}
		if err := tx.Commit(bg(t)); err != nil {
			t.Fatal(err)
		}
	}
}

// verifyAll runs the chain verifier job as its own restricted login over every tenant of the database.
func (w *restoreWorld) verifyAll(t *testing.T, admin *pgxpool.Pool, dsn string) verify.Report {
	t.Helper()
	rep, _ := w.verifyWith(t, admin, dsn)
	return rep
}

func (w *restoreWorld) verifyWith(t *testing.T, admin *pgxpool.Pool, dsn string) (verify.Report, *auditSink) {
	t.Helper()
	sink := &auditSink{}
	login, ok := w.verifier[dsn]
	if !ok {
		login = testpg.VerifierLogin(t, admin, dsn)
		w.verifier[dsn] = login
	}
	v := &verify.Verifier{DB: login, Alerts: sink, Metrics: nopMetrics{}, Clock: w.s.clk}
	rep, err := v.Run(bg(t))
	if err != nil {
		t.Fatalf("the chain verifier could not run: %v", err)
	}
	return rep, sink
}

// sameLoginOn opens a pool that connects to another database as the very role src connects as. A restore carries tenant_login, the mapping from a login to its tenant and
// power, but never the login itself: the role is the cluster's, created by init.sh.
func sameLoginOn(t testing.TB, src *pgxpool.Pool, dsn string) *pgxpool.Pool {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.User(src.Config().ConnConfig.User)
	pool, err := pgxpool.New(bg(t), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// restored is a database that a restore filled.
type restored struct {
	admin *pgxpool.Pool
	dsn   string
}

// restoreRaw backs the source up and restores it into a new database, dropping from the restore list the entries that contain any of drop (for a mutant), and measures both.
// It is pg_dump and pg_restore and nothing else: the documented step after a restore (postRestore) is not part of it.
func (w *restoreWorld) restoreRaw(t *testing.T, tools pgTools, drop ...string) (restored, time.Duration, time.Duration) {
	t.Helper()
	dump, dumpTime := tools.backup(t, w.s.dsn)
	list := tools.restoreList(t, dump, drop...)
	dstAdmin, dstDSN := testpg.NewDatabase(t) // bootstrapped as init.sh bootstraps: pgsodium, its settings and the verifier grant, and the one prerequisite grant below
	restoreTime := tools.restoreInto(t, dump, list, dstDSN)
	return restored{admin: dstAdmin, dsn: dstDSN}, dumpTime, restoreTime
}

// postRestore is the one step a restore needs besides pg_restore, found by this test (the judge's fingerprint reported it). init.sh grants CREATE on the public schema to
// record_append because migration 0001 needs it, and migration 0010 (DEBT-05, EXE-08) revokes it for good. A dump records the schema's privileges relative to a fresh database
// and cannot say that a grant the bootstrap made is gone, so a restore into a bootstrapped database leaves record_append able to create objects in the schema. The step is a
// revoke, so it is safe to run twice. It runs as the migration role's owner (the superuser here, the database owner in operation).
func postRestore(t testing.TB, admin *pgxpool.Pool) {
	t.Helper()
	if _, err := admin.Exec(bg(t), `REVOKE CREATE ON SCHEMA public FROM record_append`); err != nil {
		t.Fatalf("post-restore step: %v", err)
	}
}

// restore is restoreRaw and the documented step after it.
func (w *restoreWorld) restore(t *testing.T, tools pgTools, drop ...string) (restored, time.Duration, time.Duration) {
	t.Helper()
	r, dumpTime, restoreTime := w.restoreRaw(t, tools, drop...)
	postRestore(t, r.admin)
	return r, dumpTime, restoreTime
}

// judge is everything the slice relies on, as findings. A clean restore has none.
func (w *restoreWorld) judge(t *testing.T, r restored) []finding {
	t.Helper()
	var out []finding
	add := func(kind, format string, args ...any) { out = append(out, finding{kind, fmt.Sprintf(format, args...)}) }

	// 1. Structure, privileges, row security and every row, as the superuser reads them on both sides.
	dstFP := fingerprint(t, r.admin)
	if onlySrc, onlyDst := diffLines(w.srcFP, dstFP); len(onlySrc)+len(onlyDst) > 0 {
		add("fingerprint", "%d lines only in the source, %d only in the restored database; first: %q / %q", len(onlySrc), len(onlyDst), first(onlySrc), first(onlyDst))
	}

	// 2. Row security: every table that forces it in the source forces it in the restored database, and the source had some (a judge that finds none proves nothing).
	count := func(a *pgxpool.Pool, q string) int {
		var n int
		if err := a.QueryRow(bg(t), q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	const forced = `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relkind = 'r' AND c.relforcerowsecurity`
	const enabled = `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relkind = 'r' AND c.relrowsecurity`
	if sf := count(w.s.admin, forced); sf == 0 {
		add("force_rls", "the source has no table with FORCE ROW LEVEL SECURITY: the check would prove nothing")
	} else if df := count(r.admin, forced); df != sf {
		add("force_rls", "FORCE ROW LEVEL SECURITY on %d tables in the source and %d after the restore", sf, df)
	}
	if se, de := count(w.s.admin, enabled), count(r.admin, enabled); se == 0 || se != de {
		add("rls", "ROW LEVEL SECURITY on %d tables in the source and %d after the restore", se, de)
	}

	// 3. The Record chain: the verifier job as its own login, over every tenant: hashes, signatures against the restored signing_key, the head row, and as many events as before.
	rep, sink := w.verifyWith(t, r.admin, r.dsn)
	if !rep.Clean() || len(sink.findings) != 0 {
		add("verify", "the chain verifier reports %+v with findings %v", rep.Results, sink.kinds())
	}
	for _, res := range rep.Results {
		if res.Checked != w.events[res.TenantID] {
			add("verify", "tenant %s: %d events verified after the restore, %d before", res.TenantID, res.Checked, w.events[res.TenantID])
		}
	}
	if len(rep.Results) != len(w.events) {
		add("verify", "%d tenant chains after the restore, %d before", len(rep.Results), len(w.events))
	}
	for tn := range w.events {
		if n, err := chain.Verify(bg(t), r.admin, tn); err != nil || n != w.events[tn] {
			add("chain", "chain.Verify of %s: %d events, %v; want %d and no error", tn, n, err, w.events[tn])
		}
	}

	// 4. The reconstruction of the write is the same bytes, read by the same login role the tenant uses.
	dstRead := sameLoginOn(t, w.srcRead, r.dsn)
	if got, err := reconstruct.Build(bg(t), dstRead, tenant, correlation); err != nil || !bytes.Equal(got, w.srcRecon) {
		add("reconstruction", "the reconstruction after the restore differs from the one before it (err %v, %d bytes against %d)", err, len(got), len(w.srcRecon))
	}

	// 5. Tenant isolation as the tenant's own logins, which are the cluster's roles reached through the restored tenant_login mapping: the tenant's Record read path returns its
	// own chain, whole and verifying, and the tenant table (row security forced) shows it its own row and no other.
	if rows, err := chain.ReadChain(bg(t), dstRead); err != nil {
		add("isolation", "the tenant's record_read login cannot read its chain after the restore: %v", err)
	} else if int64(len(rows)) != w.events[tenant] {
		add("isolation", "the record_read login of %s reads %d events after the restore, want %d", tenant, len(rows), w.events[tenant])
	} else if _, err := chain.VerifyRows(tenant, rows); err != nil {
		add("isolation", "the chain the record_read login of %s reads does not verify: %v", tenant, err)
	}
	aa := sameLoginOn(t, w.s.pools["execution_rw"], r.dsn)
	var visible, foreign int
	if err := aa.QueryRow(bg(t), `SELECT count(*), count(*) FILTER (WHERE tenant_id <> $1) FROM tenant`, tenant).Scan(&visible, &foreign); err != nil {
		add("isolation", "the tenant's execution login cannot read the tenant table after the restore: %v", err)
	} else if visible != 1 || foreign != 0 {
		add("isolation", "the execution login of %s sees %d tenant rows and %d of them another tenant's; want 1 and 0", tenant, visible, foreign)
	}
	return out
}

func countOf(t testing.TB, a *pgxpool.Pool, q string) int {
	t.Helper()
	var n int
	if err := a.QueryRow(bg(t), q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func kindsOf(fs []finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.kind)
	}
	return out
}

func firstLine(b []byte) string {
	s := strings.TrimSpace(string(b))
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

func hasKind(fs []finding, kind string) bool {
	for _, f := range fs {
		if f.kind == kind {
			return true
		}
	}
	return false
}

// REQ-OPS-002, REQ-AUD-001, REQ-AUD-006, REQ-DATA-001, INV-10, INV-11: the restored database is the source. This is the restore drill of OPS-03 in its short form.
func TestARestoredBackupGivesTheRecordBackWholeAndAcceptsNewSignedEvents(t *testing.T) {
	w := newRestoreWorld(t)
	tools := findPGTools(t, w.s.admin)
	r, dumpTime, restoreTime := w.restore(t, tools)

	verifyStart := time.Now()
	if fs := w.judge(t, r); len(fs) != 0 {
		t.Fatalf("the restored database is not the source: %+v", fs)
	}
	verifyTime := time.Since(verifyStart)

	// The command an operator runs after a restore (cmd/record-verify, as its own process, as the restricted verification login) passes on the restored database.
	commandOut := w.runRecordVerifyCommand(t, r)

	// Alive, not only equal: the restored Record takes a new event signed by the same keys (the database verifies the signature itself), the chain continues from the restored
	// head, and the verifier still passes. Nothing about the source changed.
	dstBB := sameLoginOn(t, w.bbExec, r.dsn)
	w.appendBB(t, dstBB, 6, 6)
	rep, sink := w.verifyWith(t, r.admin, r.dsn)
	if !rep.Clean() || len(sink.findings) != 0 {
		t.Fatalf("the restored Record does not verify after a new event: %+v %v", rep.Results, sink.kinds())
	}
	for _, res := range rep.Results {
		want := w.events[res.TenantID]
		if res.TenantID == secondTenant {
			want++
		}
		if res.Checked != want {
			t.Fatalf("tenant %s: %d events after the new one, want %d", res.TenantID, res.Checked, want)
		}
	}
	var types []string
	rows, err := r.admin.Query(bg(t), `SELECT event_type FROM record_event WHERE tenant_id = $1 ORDER BY seq`, tenant)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			t.Fatal(err)
		}
		types = append(types, e)
	}
	rows.Close()
	// The Record events of the real write are all there (GRANT_SPENT, DISPATCH_ATTEMPTED, RECEIPT, the verification and the verdict): a restore that kept the chain but not
	// its meaning would not give the reconstruction back.
	for _, want := range []string{"GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT", "VERDICT"} {
		if !containsString(types, want) {
			t.Errorf("the restored Record of %s lacks %s: %v", tenant, want, types)
		}
	}
	var size int64
	if err := w.s.admin.QueryRow(bg(t), `SELECT pg_database_size(current_database())`).Scan(&size); err != nil {
		t.Fatal(err)
	}
	t.Logf("record-verify on the restored database: %s", commandOut)
	t.Logf("DRILL_RESULT drill=restore dump_ms=%d restore_ms=%d verify_ms=%d recovery_ms=%d events=%d tenants=%d source_bytes=%d clock=wall dataset=SYNTHETIC-sandbox",
		dumpTime.Milliseconds(), restoreTime.Milliseconds(), verifyTime.Milliseconds(), (restoreTime + verifyTime).Milliseconds(), w.events[tenant]+w.events[secondTenant], len(w.events), size)
}

func containsString(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

// The hand mutants of the slice, as tests: each damages a restore in one way and the judge must report it, by the kind named. A judge that cannot see these is not a judge.
func TestTheRestoreJudgeCatchesADamagedRestore(t *testing.T) {
	w := newRestoreWorld(t)
	tools := findPGTools(t, w.s.admin)

	t.Run("a table's rows are skipped by the restore", func(t *testing.T) {
		// A table that others refer to cannot lose its rows quietly: the restore itself stops when the foreign key is added (pg_restore --exit-on-error), and that refusal counts.
		// A table that nothing refers to loses them silently, and then the judge is the only thing that can see it.
		refused, judged := 0, 0
		for _, table := range []string{"execution_receipt", "record_event", "decision_grant", "grant_spend", "outcome_verdict", "idempotency_record", "record_chain_head", "signing_key"} {
			dump, _ := tools.backup(t, w.s.dsn)
			list := tools.restoreList(t, dump, "TABLE DATA public "+table+" ")
			dstAdmin, dstDSN := testpg.NewDatabase(t)
			if _, out, err := tools.tryRestoreInto(dump, list, dstDSN); err != nil {
				refused++
				t.Logf("%s: the restore without its rows is refused by pg_restore: %s", table, firstLine(out))
				continue
			}
			postRestore(t, dstAdmin)
			fs := w.judge(t, restored{admin: dstAdmin, dsn: dstDSN})
			if !hasKind(fs, "fingerprint") {
				t.Errorf("skipping the rows of %s was not seen by the fingerprint: %+v", table, fs)
			}
			judged++
			t.Logf("%s: the restore without its rows is reported by the judge: %v", table, kindsOf(fs))
		}
		if judged == 0 {
			t.Error("no skipped table reached the judge: the judge was never shown a restore that lost rows silently")
		}
		t.Logf("skipped tables: %d refused by pg_restore, %d reported by the judge", refused, judged)
	})

	t.Run("one event is changed after the restore", func(t *testing.T) {
		r, _, _ := w.restore(t, tools)
		tamper(t, r.admin, `UPDATE record_event SET object_ref = 'grt_tampered' WHERE tenant_id = '`+secondTenant+`' AND seq = 2`)
		fs := w.judge(t, r)
		if !hasKind(fs, "verify") || !hasKind(fs, "chain") || !hasKind(fs, "fingerprint") {
			t.Fatalf("a changed event was not seen by the verifier, the chain check and the fingerprint: %+v", fs)
		}
	})

	t.Run("a signature is changed after the restore", func(t *testing.T) {
		r, _, _ := w.restore(t, tools)
		tamper(t, r.admin, `UPDATE record_event SET sig_value = repeat('0', 128) WHERE tenant_id = '`+tenant+`' AND seq = 2`)
		if fs := w.judge(t, r); !hasKind(fs, "verify") {
			t.Fatalf("a changed signature was not seen by the verifier: %+v", fs)
		}
	})

	t.Run("FORCE ROW LEVEL SECURITY is dropped", func(t *testing.T) {
		r, _, _ := w.restore(t, tools)
		if _, err := r.admin.Exec(bg(t), `ALTER TABLE record_event NO FORCE ROW LEVEL SECURITY`); err != nil {
			t.Fatal(err)
		}
		fs := w.judge(t, r)
		if !hasKind(fs, "force_rls") || !hasKind(fs, "fingerprint") {
			t.Fatalf("dropping FORCE ROW LEVEL SECURITY was not seen: %+v", fs)
		}
	})

	t.Run("row security is switched off", func(t *testing.T) {
		r, _, _ := w.restore(t, tools)
		if _, err := r.admin.Exec(bg(t), `ALTER TABLE tenant DISABLE ROW LEVEL SECURITY`); err != nil {
			t.Fatal(err)
		}
		fs := w.judge(t, r)
		if !hasKind(fs, "rls") || !hasKind(fs, "isolation") || !hasKind(fs, "fingerprint") {
			t.Fatalf("switching row security off was not seen by the count, by the tenant's own login and by the fingerprint: %+v", fs)
		}
	})

	t.Run("the step after the restore is forgotten", func(t *testing.T) {
		r, _, _ := w.restoreRaw(t, tools)
		fs := w.judge(t, r)
		if !hasKind(fs, "fingerprint") {
			t.Fatalf("a restore without the post-restore revoke leaves record_append able to CREATE in the schema and the judge did not see it: %+v", fs)
		}
		if n := countOf(t, r.admin, `SELECT count(*) FROM pg_namespace WHERE nspname = 'public' AND has_schema_privilege('record_append', oid, 'CREATE')`); n != 1 {
			t.Fatalf("the mutant is not what it claims: record_append CREATE on public = %d, want 1", n)
		}
	})

	t.Run("a privilege is lost", func(t *testing.T) {
		r, _, _ := w.restore(t, tools)
		if _, err := r.admin.Exec(bg(t), `REVOKE ALL ON TABLE grant_spend FROM execution_rw`); err != nil {
			t.Fatal(err)
		}
		if fs := w.judge(t, r); !hasKind(fs, "fingerprint") {
			t.Fatalf("a lost privilege was not seen: %+v", fs)
		}
	})

	t.Run("the immutability trigger of the Record is lost", func(t *testing.T) {
		r, _, _ := w.restore(t, tools)
		var trg string
		if err := r.admin.QueryRow(bg(t), `SELECT t.tgname FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid WHERE c.relname = 'record_event' AND NOT t.tgisinternal ORDER BY 1 LIMIT 1`).Scan(&trg); err != nil {
			t.Fatal(err)
		}
		if _, err := r.admin.Exec(bg(t), `ALTER TABLE record_event DISABLE TRIGGER `+trg); err != nil {
			t.Fatal(err)
		}
		if fs := w.judge(t, r); !hasKind(fs, "fingerprint") {
			t.Fatalf("a disabled trigger was not seen: %+v", fs)
		}
	})
}

// tamper changes rows past the immutability trigger, as an administrator with the trigger off would (the only way past the INSERT-only roles).
func tamper(t testing.TB, admin *pgxpool.Pool, sql string) {
	t.Helper()
	conn, err := admin.Acquire(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(bg(t), `SET session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(bg(t), sql); err != nil {
		t.Fatalf("tamper: %v", err)
	}
}

// runRecordVerifyCommand builds cmd/record-verify and runs it as a process against the restored database, with the settings an operator gives it: the one environment variable
// that names a verification login's connection. It must exit 0 (every tenant verified, at least one exists) and say how many tenants and events it checked.
func (w *restoreWorld) runRecordVerifyCommand(t *testing.T, r restored) string {
	t.Helper()
	login, ok := w.verifier[r.dsn]
	if !ok {
		t.Fatal("no verification login for the restored database")
	}
	bin := filepath.Join(t.TempDir(), "record-verify")
	build := exec.Command("go", "build", "-o", bin, "./cmd/record-verify")
	build.Dir = filepath.Join(repoRoot(t), "services", "core")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/record-verify: %v\n%s", err, out)
	}
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "NOEMA_RECORD_VERIFY_DATABASE_URL="+login.Config().ConnString())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("record-verify on the restored database: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}
