package pgstore_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/accounts/pgstore"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

func TestMain(m *testing.M) { testpg.Main(m) }

var at = time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)

// fixture: a migrated database, two tenants, a pool that logs in as accounts_rw and the admin pool. Synthetic data only.
func fixture(t *testing.T) (*pgstore.Store, *pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	admin, dsn := testpg.NewMigratedDatabase(t, "accounts-pgstore", func(c context.Context, p *pgxpool.Pool) error {
		_, err := db.Migrate(c, p, migrations.FS)
		return err
	})
	for _, id := range []string{"ten_aa", "ten_bb"} {
		if _, err := admin.Exec(context.Background(), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1) ON CONFLICT DO NOTHING`, id); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["role"] = "accounts_rw"
	rw, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rw.Close)
	s, err := pgstore.New(rw)
	if err != nil {
		t.Fatal(err)
	}
	return s, rw, admin
}

func account(id, tenant, email string) accounts.Account {
	return accounts.Account{ID: id, WorkspaceID: tenant, Email: email, PasswordHash: "test-hash-not-a-secret", Roles: []accounts.Role{accounts.RoleOps}, Verified: true}
}

// REQ-ACC-001: an address finds its one account, whatever the case of the address; an unknown address finds nothing.
func TestByEmailFindsOneAccountByDigest(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if err := s.Create(ctx, account("acc_aa1", "ten_aa", "Ada@Example.invalid")); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(ctx, account("acc_bb1", "ten_bb", "bob@example.invalid")); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.ByEmail(ctx, "ada@EXAMPLE.invalid")
	if err != nil || !ok || got.ID != "acc_aa1" || got.WorkspaceID != "ten_aa" || len(got.Roles) != 1 {
		t.Fatalf("by email: %+v %v %v", got, ok, err)
	}
	if _, ok, _ := s.ByEmail(ctx, "nobody@example.invalid"); ok {
		t.Fatal("an unknown address found an account")
	}
	if err := s.Create(ctx, account("acc_aa2", "ten_bb", "ADA@example.invalid")); err == nil {
		t.Fatal("an address is in use once, across every workspace")
	}
}

// E24, INV-03: a proof is spent once, even when two callers try at the same moment.
func TestAProofIsSpentOnceUnderConcurrency(t *testing.T) {
	s, _, _ := fixture(t)
	var first atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := s.Spend(context.Background(), "fsp_one", "ten_aa", at)
			if err != nil {
				t.Error(err)
			}
			if ok {
				first.Add(1)
			}
		}()
	}
	wg.Wait()
	if first.Load() != 1 {
		t.Fatalf("%d callers spent the same proof", first.Load())
	}
}

// REQ-ACC-001: a recovery link is used up as it is read; a decoy reads as an empty account and is also used up; an unknown link is not found.
func TestARecoveryLinkIsSingleUseAndADecoyNeverNamesAnAccount(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if err := s.Create(ctx, account("acc_aa1", "ten_aa", "ada@example.invalid")); err != nil {
		t.Fatal(err)
	}
	exp := at.Add(time.Hour)
	if err := s.PutReset(ctx, accounts.ResetRecord{TokenHash: "real", AccountID: "acc_aa1", ExpiresAt: exp}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutReset(ctx, accounts.ResetRecord{TokenHash: "decoy", ExpiresAt: exp}); err != nil {
		t.Fatal(err)
	}
	if r, ok, err := s.TakeReset(ctx, "real"); err != nil || !ok || r.AccountID != "acc_aa1" {
		t.Fatalf("first take: %+v %v %v", r, ok, err)
	}
	if _, ok, _ := s.TakeReset(ctx, "real"); ok {
		t.Fatal("a link was used twice")
	}
	if r, ok, _ := s.TakeReset(ctx, "decoy"); !ok || r.AccountID != "" {
		t.Fatalf("a decoy must read with no account: %+v %v", r, ok)
	}
	if _, ok, _ := s.TakeReset(ctx, "never-stored"); ok {
		t.Fatal("an unknown link was found")
	}
}

// REQ-ACC-001: the new password, the end of every session and the reset of the failures are one transaction.
func TestReplacePasswordEndsSessionsAndClearsFailuresTogether(t *testing.T) {
	s, _, admin := fixture(t)
	ctx := context.Background()
	if err := s.Create(ctx, account("acc_aa1", "ten_aa", "ada@example.invalid")); err != nil {
		t.Fatal(err)
	}
	rec := accounts.SessionRecord{ID: "ses_1", AccountID: "acc_aa1", Roles: []accounts.Role{accounts.RoleOps}, Origin: accounts.OriginConsole, AuthTime: at, ExpiresAt: at.Add(time.Hour), TokenHash: "th1"}
	if err := s.Put(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(ctx, "acc_aa1", "src1", at); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplacePassword(ctx, "acc_aa1", "new-test-hash"); err != nil {
		t.Fatal(err)
	}
	if r, ok, _ := s.ByTokenHash(ctx, "th1"); !ok || !r.Revoked {
		t.Fatalf("the session stayed live: %+v %v", r, ok)
	}
	if n, _ := s.CountSince(ctx, "acc_aa1", "src1", at.Add(-time.Hour)); n != 0 {
		t.Fatalf("%d failures remain", n)
	}
	if a, _, _ := s.ByID(ctx, "acc_aa1"); a.PasswordHash != "new-test-hash" {
		t.Fatal("the password did not change")
	}
	// A missing account changes nothing and is an error.
	if err := s.ReplacePassword(ctx, "acc_zz9", "x"); err == nil {
		t.Fatal("replacing the password of no account must fail")
	}
	var n int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM account_session WHERE NOT revoked`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("live sessions: %d %v", n, err)
	}
}

// REQ-SEC-004, INV-12, OD-P-402: accounts_rw holds no privilege on any table, so a statement that is not one of the functions is refused; no other runtime role may run a function.
func TestAccountsRWReachesTheFunctionsAndNothingElse(t *testing.T) {
	_, rw, admin := fixture(t)
	ctx := context.Background()
	for _, q := range []string{`SELECT * FROM account`, `SELECT * FROM account_session`, `SELECT * FROM account_reset`, `DELETE FROM account_failure`,
		`SELECT * FROM decision_record`, `SELECT * FROM execution_receipt`, `SELECT * FROM record_event`, `SELECT * FROM tenant_login`} {
		_, err := rw.Exec(ctx, q)
		var pe *pgconn.PgError
		if !errors.As(err, &pe) || pe.Code != "42501" {
			t.Errorf("accounts_rw ran %q: %v", q, err)
		}
	}
	for _, role := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "record_read", "record_verify", "record_emitter", "console_read", "evidence_verify"} {
		tx, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{role}.Sanitize()); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, `SELECT accounts_by_email('x@example.invalid')`)
		_ = tx.Rollback(ctx)
		var pe *pgconn.PgError
		if !errors.As(err, &pe) || pe.Code != "42501" {
			t.Errorf("%s ran an accounts function: %v", role, err)
		}
	}
}

// INV-12, REQ-SEC-004: a lookup by address returns one row for that address, never a list; the functions return no other account.
func TestNoFunctionListsAccounts(t *testing.T) {
	s, rw, _ := fixture(t)
	ctx := context.Background()
	for i, e := range []string{"a@example.invalid", "b@example.invalid", "c@example.invalid"} {
		if err := s.Create(ctx, account("acc_aa"+string(rune('1'+i)), "ten_aa", e)); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := rw.QueryRow(ctx, `SELECT count(*) FROM accounts_by_email('a@example.invalid')`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("a lookup returned %d rows (%v)", n, err)
	}
	if err := rw.QueryRow(ctx, `SELECT count(*) FROM accounts_by_email('')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("an empty address returned %d rows (%v)", n, err)
	}
}

// REQ-ACC-001: an invitation is used up as it is read, and sign-out ends one session only.
func TestAnInvitationIsSingleUseAndSignOutEndsOneSession(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if err := s.Create(ctx, account("acc_aa1", "ten_aa", "ada@example.invalid")); err != nil {
		t.Fatal(err)
	}
	inv := accounts.InviteRecord{TokenHash: "inv1", WorkspaceID: "ten_aa", Email: "new@example.invalid", Roles: []accounts.Role{accounts.RoleAudit}, ExpiresAt: at.Add(time.Hour)}
	if err := s.PutInvite(ctx, inv); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := s.TakeInvite(ctx, "inv1"); err != nil || !ok || got.WorkspaceID != "ten_aa" || got.Email != inv.Email || len(got.Roles) != 1 {
		t.Fatalf("take: %+v %v %v", got, ok, err)
	}
	if _, ok, _ := s.TakeInvite(ctx, "inv1"); ok {
		t.Fatal("an invitation was used twice")
	}
	for i, h := range []string{"t1", "t2"} {
		if err := s.Put(ctx, accounts.SessionRecord{ID: "ses_" + h, AccountID: "acc_aa1", Roles: []accounts.Role{accounts.RoleOps}, Origin: accounts.OriginConsole, AuthTime: at, ExpiresAt: at.Add(time.Hour), TokenHash: h}); err != nil {
			t.Fatal(i, err)
		}
	}
	if err := s.Revoke(ctx, "ses_t1"); err != nil {
		t.Fatal(err)
	}
	a, _, _ := s.ByTokenHash(ctx, "t1")
	b, _, _ := s.ByTokenHash(ctx, "t2")
	if !a.Revoked || b.Revoked {
		t.Fatalf("revoked: t1 %v, t2 %v", a.Revoked, b.Revoked)
	}
}

// REQ-SEC-004, REQ-ACC-001 (SR finding on noema#2093): deploy/compose/postgres/init.sh revokes schema public from PUBLIC, so the functions are reachable only by a login
// that the migration itself lets into the schema. This runs the store against a cluster that has that revoke.
func TestAccountsRWWorksWhereSchemaPublicIsRevokedFromPublic(t *testing.T) {
	s, _, admin := fixture(t)
	ctx := context.Background()
	if _, err := admin.Exec(ctx, `REVOKE ALL ON SCHEMA public FROM PUBLIC`); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(ctx, account("acc_aa1", "ten_aa", "ada@example.invalid")); err != nil {
		t.Fatalf("accounts_rw cannot reach its functions when schema public is revoked from PUBLIC: %v", err)
	}
	if _, ok, err := s.ByEmail(ctx, "ada@example.invalid"); err != nil || !ok {
		t.Fatalf("by email under the revoke: %v %v", ok, err)
	}
}

// REQ-ACC-001, INV-12 (SR finding): a session carries the account's own roles. The roles the caller passes are not stored, so a caller cannot widen a session.
func TestASessionStoresTheAccountsOwnRolesNotTheCallers(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if err := s.Create(ctx, account("acc_aa1", "ten_aa", "ada@example.invalid")); err != nil { // the account holds RoleOps only
		t.Fatal(err)
	}
	sess := accounts.SessionRecord{ID: "ses_1", AccountID: "acc_aa1", Roles: []accounts.Role{accounts.RoleOps, accounts.RoleAdministrator}, Origin: accounts.OriginConsole, AuthTime: at, ExpiresAt: at.Add(time.Hour), TokenHash: "tokenhash-1"}
	if err := s.Put(ctx, sess); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.ByTokenHash(ctx, "tokenhash-1")
	if err != nil || !ok {
		t.Fatalf("read back: %v %v", ok, err)
	}
	if len(got.Roles) != 1 || got.Roles[0] != accounts.RoleOps {
		t.Fatalf("the session stored %v, want the account's own [ops]", got.Roles)
	}
}

// Founder decision of 2 Jan 2027: failures are counted for one account from one source; another source's count is its own, and clearing one source leaves the other.
func TestFailuresAreCountedPerAccountAndSource(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if err := s.Create(ctx, account("acc_aa1", "ten_aa", "ada@example.invalid")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := s.Record(ctx, "acc_aa1", "src-a", at); err != nil {
			t.Fatal(err)
		}
	}
	_ = s.Record(ctx, "acc_aa1", "src-b", at)
	if n, _ := s.CountSince(ctx, "acc_aa1", "src-a", at.Add(-time.Hour)); n != 3 {
		t.Fatalf("source a: %d", n)
	}
	if n, _ := s.CountSince(ctx, "acc_aa1", "src-b", at.Add(-time.Hour)); n != 1 {
		t.Fatalf("source b: %d", n)
	}
	if err := s.Clear(ctx, "acc_aa1", "src-a"); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.CountSince(ctx, "acc_aa1", "src-b", at.Add(-time.Hour)); n != 1 {
		t.Fatalf("clearing one source cleared the other: %d", n)
	}
}

// Founder decision: a session carries a last-seen time that Touch moves forward only, and Live lists an account's own unrevoked, unexpired sessions.
func TestLastSeenTouchAndLiveSessions(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	for id, tenant := range map[string]string{"acc_aa1": "ten_aa", "acc_bb1": "ten_bb"} {
		if err := s.Create(ctx, account(id, tenant, id+"@example.invalid")); err != nil {
			t.Fatal(err)
		}
	}
	put := func(id, acc, th string, exp time.Duration) {
		if err := s.Put(ctx, accounts.SessionRecord{ID: id, AccountID: acc, Origin: accounts.OriginConsole, AuthTime: at, ExpiresAt: at.Add(exp), TokenHash: th}); err != nil {
			t.Fatal(err)
		}
	}
	put("ses_1", "acc_aa1", "h1", time.Hour)
	put("ses_2", "acc_aa1", "h2", time.Hour)
	put("ses_old", "acc_aa1", "h3", time.Minute)
	put("ses_other", "acc_bb1", "h4", time.Hour)
	if r, _, _ := s.ByTokenHash(ctx, "h1"); !r.LastSeen.Equal(at) {
		t.Fatalf("a new session's last seen is its sign-in: %v", r.LastSeen)
	}
	_ = s.Touch(ctx, "ses_1", at.Add(10*time.Minute))
	_ = s.Touch(ctx, "ses_1", at.Add(5*time.Minute)) // never backwards
	if r, _, _ := s.ByTokenHash(ctx, "h1"); !r.LastSeen.Equal(at.Add(10 * time.Minute)) {
		t.Fatalf("last seen: %v", r.LastSeen)
	}
	_ = s.Revoke(ctx, "ses_2")
	live, err := s.Live(ctx, "acc_aa1", at.Add(2*time.Minute))
	if err != nil || len(live) != 1 || live[0].ID != "ses_1" {
		t.Fatalf("live: %+v %v", live, err)
	}
}

// Founder decision: a hash of an older cost is replaced only if it is still the one read, and no session ends.
func TestUpgradeHashIsConditionalAndEndsNoSession(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if err := s.Create(ctx, account("acc_aa1", "ten_aa", "ada@example.invalid")); err != nil {
		t.Fatal(err)
	}
	_ = s.Put(ctx, accounts.SessionRecord{ID: "ses_1", AccountID: "acc_aa1", Origin: accounts.OriginConsole, AuthTime: at, ExpiresAt: at.Add(time.Hour), TokenHash: "h1"})
	if err := s.UpgradeHash(ctx, "acc_aa1", "someone-elses-hash", "new"); err != nil {
		t.Fatal(err)
	}
	if a, _, _ := s.ByID(ctx, "acc_aa1"); a.PasswordHash != "test-hash-not-a-secret" {
		t.Fatal("a hash that was not the one read was replaced")
	}
	if err := s.UpgradeHash(ctx, "acc_aa1", "test-hash-not-a-secret", "new"); err != nil {
		t.Fatal(err)
	}
	if a, _, _ := s.ByID(ctx, "acc_aa1"); a.PasswordHash != "new" {
		t.Fatal("the hash was not replaced")
	}
	if r, _, _ := s.ByTokenHash(ctx, "h1"); r.Revoked {
		t.Fatal("the upgrade ended a session")
	}
}

// R55: the database holds the sealed value the service gave it; a staged secret is replaced until confirmed, confirming marks the account enrolled, an enrolled account cannot be staged
// again, and a code's counter is spent once even under concurrency.
func TestTOTPRowsStageConfirmAndSpend(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if err := s.Create(ctx, account("acc_aa1", "ten_aa", "ada@example.invalid")); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.PutSealed(ctx, "acc_aa1", "k1.nonce.ct1", "k1", at); !ok || err != nil {
		t.Fatalf("stage: %v %v", ok, err)
	}
	if ok, _ := s.PutSealed(ctx, "acc_aa1", "k1.nonce.ct2", "k1", at); !ok {
		t.Fatal("a staged secret was not replaced")
	}
	if got, confirmed, found, _ := s.GetSealed(ctx, "acc_aa1"); got != "k1.nonce.ct2" || confirmed || !found {
		t.Fatalf("get: %q %v %v", got, confirmed, found)
	}
	if a, _, _ := s.ByID(ctx, "acc_aa1"); a.SecondFactorEnrolled {
		t.Fatal("staging enrolled the account")
	}
	if err := s.ConfirmSealed(ctx, "acc_aa1"); err != nil {
		t.Fatal(err)
	}
	if a, _, _ := s.ByID(ctx, "acc_aa1"); !a.SecondFactorEnrolled {
		t.Fatal("confirming did not enrol the account")
	}
	if ok, _ := s.PutSealed(ctx, "acc_aa1", "k1.nonce.ct3", "k1", at); ok {
		t.Fatal("an enrolled account was staged again")
	}
	if err := s.ConfirmSealed(ctx, "acc_aa1"); err == nil {
		t.Fatal("confirming with nothing staged succeeded")
	}
	var wins int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, err := s.SpendCounter(ctx, "acc_aa1", 57000000); err == nil && ok {
				atomic.AddInt32(&wins, 1)
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("%d winners for one counter", wins)
	}
	if _, _, found, _ := s.GetSealed(ctx, "acc_bb9"); found {
		t.Fatal("an unknown account has a secret")
	}
}

// Founder values: a code allows 5 tries and is burned; it is single use; a newer code replaces the older; it expires. The progressive delay reads the newest failure.
func TestRecoveryCodeRowsBurnUseUpAndExpire(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if err := s.Create(ctx, account("acc_cc1", "ten_aa", "cc@example.invalid")); err != nil {
		t.Fatal(err)
	}
	exp := at.Add(15 * time.Minute)
	_ = s.PutCode(ctx, "acc_cc1", "h1", exp)
	for i := 0; i < 5; i++ {
		if ok, _ := s.VerifyCode(ctx, "acc_cc1", "bad", at, 5); ok {
			t.Fatal("a wrong code verified")
		}
	}
	if ok, _ := s.VerifyCode(ctx, "acc_cc1", "h1", at, 5); ok {
		t.Fatal("the right code worked after five wrong tries")
	}
	_ = s.PutCode(ctx, "acc_cc1", "h2", exp)
	for i := 0; i < 4; i++ {
		_, _ = s.VerifyCode(ctx, "acc_cc1", "bad", at, 5)
	}
	if ok, _ := s.VerifyCode(ctx, "acc_cc1", "h2", at, 5); !ok {
		t.Fatal("the right code was refused on the fifth try")
	}
	if ok, _ := s.VerifyCode(ctx, "acc_cc1", "h2", at, 5); ok {
		t.Fatal("a code worked twice")
	}
	_ = s.PutCode(ctx, "acc_cc1", "h3", exp)
	_ = s.PutCode(ctx, "acc_cc1", "h4", exp)
	if ok, _ := s.VerifyCode(ctx, "acc_cc1", "h3", at, 5); ok {
		t.Fatal("a replaced code worked")
	}
	_ = s.PutCode(ctx, "acc_cc1", "h5", exp)
	if ok, _ := s.VerifyCode(ctx, "acc_cc1", "h5", exp, 5); ok {
		t.Fatal("an expired code worked")
	}
	if ok, _ := s.VerifyCode(ctx, "acc_zz9", "h", at, 5); ok {
		t.Fatal("an unknown account verified")
	}
	_ = s.Record(ctx, "acc_cc1", "src", at)
	_ = s.Record(ctx, "acc_cc1", "src", at.Add(3*time.Second))
	if last, n, _ := s.Latest(ctx, "acc_cc1", "src", at.Add(-time.Minute)); n != 2 || !last.Equal(at.Add(3*time.Second)) {
		t.Fatalf("latest: %v %d", last, n)
	}
	if _, n, _ := s.Latest(ctx, "acc_cc1", "other", at.Add(-time.Minute)); n != 0 {
		t.Fatal("another source's failures counted")
	}
}

// A roles change is one transaction the database itself guards: the actor must be an administrator of the same workspace and not the target; the target's sessions end; the change is
// audited.
func TestSetRolesIsGuardedByTheDatabaseAndAudited(t *testing.T) {
	s, _, admin := fixture(t)
	ctx := context.Background()
	adminAcc := account("acc_rr1", "ten_aa", "boss@example.invalid")
	adminAcc.Roles = []accounts.Role{accounts.RoleAdministrator}
	_ = s.Create(ctx, adminAcc)
	_ = s.Create(ctx, account("acc_rr2", "ten_aa", "worker@example.invalid"))
	_ = s.Create(ctx, account("acc_rr3", "ten_bb", "away@example.invalid"))
	if err := s.Put(ctx, accounts.SessionRecord{ID: "ses_rr2", AccountID: "acc_rr2", WorkspaceID: "ten_aa", Roles: []accounts.Role{accounts.RoleOps}, Origin: accounts.OriginConsole, TokenHash: "th_rr2", AuthTime: at, ExpiresAt: at.Add(time.Hour), LastSeen: at}); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string][2]string{"not an administrator": {"acc_rr2", "acc_rr1"}, "self": {"acc_rr1", "acc_rr1"}, "another workspace": {"acc_rr1", "acc_rr3"}, "unknown": {"acc_rr1", "acc_none"}} {
		if err := s.SetRoles(ctx, c[0], c[1], []accounts.Role{accounts.RoleAudit}, at); err == nil {
			t.Errorf("%s: the database allowed it", name)
		}
	}
	if err := s.SetRoles(ctx, "acc_rr1", "acc_rr2", []accounts.Role{accounts.RoleAudit}, at); err != nil {
		t.Fatal(err)
	}
	if a, _, _ := s.ByID(ctx, "acc_rr2"); len(a.Roles) != 1 || a.Roles[0] != accounts.RoleAudit {
		t.Fatalf("roles: %v", a.Roles)
	}
	if rec, ok, _ := s.ByTokenHash(ctx, "th_rr2"); ok && !rec.Revoked {
		t.Fatal("the target's session is still live")
	}
	var n int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM account_role_audit WHERE actor_account_id = 'acc_rr1' AND target_account_id = 'acc_rr2' AND old_roles = '{ops}' AND new_roles = '{audit}'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows: %d %v", n, err)
	}
}
