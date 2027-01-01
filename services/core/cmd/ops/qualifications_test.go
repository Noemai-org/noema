package main

import (
	"context"
	"crypto/ed25519"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// EXE-15 (REQ-OPS-006, REQ-SEC-004; INV-12, INV-34, AGENT-16; A1024, A1046; SYNTHETIC): the provisioner behind the qualification route. It checks the record against the evidence, signs it
// with the ops process's own ring, and stores it through the definer function as the tenant's admin emitter login. Nothing is signed or stored for a record the evidence does not support.

var provNow = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)

type fakeTx struct {
	pgx.Tx
	stmt      string
	args      []any
	execErr   error
	committed bool
	rolled    bool
}

func (f *fakeTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.stmt, f.args = sql, args
	return pgconn.CommandTag{}, f.execErr
}
func (f *fakeTx) Commit(context.Context) error   { f.committed = true; return nil }
func (f *fakeTx) Rollback(context.Context) error { f.rolled = true; return nil }

type fakeLogins struct {
	tx     *fakeTx
	begins int
}

func (f *fakeLogins) For(tenant string) (controlplane.Beginner, error) {
	if tenant != "ten_aa" {
		return nil, errors.New("no login")
	}
	return f, nil
}
func (f *fakeLogins) Begin(context.Context) (pgx.Tx, error) { f.begins++; return f.tx, nil }

// provKeys writes one SYNTHETIC Ed25519 seed of the qualification identity the way the deploy step does (mode 0400) and returns the directory.
func provKeys(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "qualification.ed25519.1.key")
	if err := os.WriteFile(p, []byte(strings.Repeat("a1", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o400); err != nil {
		t.Fatal(err)
	}
	return dir
}

// provSigner loads the ring the way cmd/ops does: the newest key signs, and its public half is what the signature is checked against before the bytes leave.
func provSigner(t *testing.T, dir string) (*sign.Signer, *qualsig.Verifier) {
	t.Helper()
	pub := t.TempDir()
	s, err := loadQualificationSigner(dir, pub, 1)
	if err != nil {
		t.Fatal(err)
	}
	v, err := qualsig.Load(pub, 1)
	if err != nil {
		t.Fatal(err)
	}
	return s, v
}

func provRecord(tier contracts.ConnectorQualificationRecordV1Tier, missing ...contracts.ConnectorQualificationRecordV1MissingGuaranteesItem) contracts.ConnectorQualificationRecordV1 {
	lag := int64(120)
	return contracts.ConnectorQualificationRecordV1{
		SchemaVersion: "1.0", ConnectorId: "x-conn", Command: "x.cmd", Tier: tier, QualifiedAt: "2026-12-05T08:00:00Z", ValidUntil: "2026-12-05T10:00:00Z",
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: append([]contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{}, missing...),
		KitRunSha256:      contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64)),
	}
}

var adminCaller = controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: "usr_oper1"}

func provisioner(t *testing.T) (*qualificationProvisioner, *fakeLogins, *qualsig.Verifier) {
	t.Helper()
	s, v := provSigner(t, provKeys(t))
	logins := &fakeLogins{tx: &fakeTx{}}
	return &qualificationProvisioner{Logins: logins, Signer: s, Clock: clock.NewManual(provNow), Timeout: 5 * time.Second}, logins, v
}

func TestARecordTheEvidenceSupportsIsSignedAndStoredThroughTheDefinerFunction(t *testing.T) { // REQ-OPS-006, A1024
	p, logins, v := provisioner(t)
	if err := p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	tx := logins.tx
	if logins.begins != 1 || !tx.committed || !strings.Contains(tx.stmt, "connector_qualification_provision($1)") || len(tx.args) != 1 {
		t.Fatalf("begins %d committed %v stmt %q args %d", logins.begins, tx.committed, tx.stmt, len(tx.args))
	}
	if strings.Contains(tx.stmt, "ten_aa") || strings.Contains(tx.stmt, "x-conn") {
		t.Errorf("a value is in the statement: %q", tx.stmt)
	}
	raw, ok := tx.args[0].([]byte)
	if !ok {
		t.Fatalf("the argument is %T, want the signed bytes", tx.args[0])
	}
	q, err := connector.FromSigned(v, "ten_aa", raw, "x-conn", "x.cmd")
	if err != nil || q.Tier != connector.TierA {
		t.Fatalf("the stored bytes do not verify as tier A: %+v %v", q, err)
	}
}

func TestARecordTheEvidenceDoesNotSupportIsNeverSignedOrStored(t *testing.T) { // INV-34: a tier is never raised
	p, logins, _ := provisioner(t)
	for name, r := range map[string]contracts.ConnectorQualificationRecordV1{
		"tier A with a missing guarantee": provRecord(contracts.ConnectorQualificationRecordV1TierA, contracts.ConnectorQualificationRecordV1MissingGuaranteesItemNOPERORIGINALRULE),
		"a window already over": func() contracts.ConnectorQualificationRecordV1 {
			r := provRecord(contracts.ConnectorQualificationRecordV1TierA)
			r.ValidUntil = "2026-12-05T09:00:00Z"
			return r
		}(),
	} {
		err := p.Provision(context.Background(), "ten_aa", r, adminCaller)
		if !errors.Is(err, opslistener.ErrQualificationRefused) {
			t.Errorf("%s: %v, want ErrQualificationRefused", name, err)
		}
	}
	if logins.begins != 0 || logins.tx.stmt != "" {
		t.Fatalf("a refused record reached the database: begins %d stmt %q", logins.begins, logins.tx.stmt)
	}
}

func TestAProvisionerRefusesATenantWithNoLoginAndACallerWhoIsNotAnAdmin(t *testing.T) { // REQ-SEC-004, INV-12
	p, logins, _ := provisioner(t)
	if err := p.Provision(context.Background(), "ten_bb", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller); !errors.Is(err, opslistener.ErrQualificationNoTenant) {
		t.Errorf("a tenant with no login: %v", err)
	}
	for name, c := range map[string]controlplane.Caller{
		"the verify role": {Role: controlplane.RoleVerify, PrincipalID: "usr_oper1"}, "no role": {PrincipalID: "usr_oper1"}, "no principal": {Role: controlplane.RoleAdmin},
	} {
		if err := p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), c); !errors.Is(err, controlplane.ErrCaller) {
			t.Errorf("%s: %v, want ErrCaller", name, err)
		}
	}
	if logins.begins != 0 {
		t.Fatalf("%d transactions begun", logins.begins)
	}
}

func TestTheDatabasesRefusalsAreTheRoutesAnswersAndNothingIsCommitted(t *testing.T) { // REQ-OPS-006, A1024
	for name, c := range map[string]struct {
		code string
		want error
	}{
		"the same record twice":      {"23505", opslistener.ErrQualificationExists},
		"a record the table refuses": {"23514", opslistener.ErrQualificationRefused},
	} {
		p, logins, _ := provisioner(t)
		logins.tx.execErr = &pgconn.PgError{Code: c.code, Message: "synthetic"}
		err := p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller)
		if !errors.Is(err, c.want) || logins.tx.committed {
			t.Errorf("%s: err %v committed %v", name, err, logins.tx.committed)
		}
	}
	p, logins, _ := provisioner(t)
	logins.tx.execErr = &pgconn.PgError{Code: "42501", Message: "permission denied for 10.0.0.1"}
	err := p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller)
	if err == nil || errors.Is(err, opslistener.ErrQualificationRefused) || errors.Is(err, opslistener.ErrQualificationExists) || logins.tx.committed || !logins.tx.rolled {
		t.Errorf("a denied login: err %v committed %v rolled back %v", err, logins.tx.committed, logins.tx.rolled)
	}
}

func TestAProvisionerThatIsNotFullyConfiguredDoesNothing(t *testing.T) { // AGENT-16: no default
	good, _, _ := provisioner(t)
	for name, mod := range map[string]func(*qualificationProvisioner){
		"no logins": func(p *qualificationProvisioner) { p.Logins = nil }, "no signer": func(p *qualificationProvisioner) { p.Signer = nil },
		"no clock": func(p *qualificationProvisioner) { p.Clock = nil }, "no timeout": func(p *qualificationProvisioner) { p.Timeout = 0 },
	} {
		p := *good
		mod(&p)
		logins := &fakeLogins{tx: &fakeTx{}}
		if p.Logins != nil {
			p.Logins = logins
		}
		if err := p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller); err == nil {
			t.Errorf("%s: no error", name)
		}
		if logins.begins != 0 {
			t.Errorf("%s: a transaction was begun", name)
		}
	}
}

// A2010: a crash or a failure at each step leaves nothing stored and nothing half signed. The steps of a provision are: the check, the login, the seal, the begin, the definer call, the commit.
type stepTx struct {
	fakeTx
	commitErr error
}

func (f *stepTx) Commit(context.Context) error { f.committed = f.commitErr == nil; return f.commitErr }

type failingSigner struct {
	pub  ed25519.PublicKey
	id   string
	sign func(ctx context.Context, msg []byte) (string, error)
}

func (f failingSigner) KeyID() string     { return f.id }
func (f failingSigner) Algorithm() string { return "ed25519" }
func (f failingSigner) Sign(ctx context.Context, m []byte) (string, error) {
	return f.sign(ctx, m)
}

func TestACrashAtEachStepStoresNothingAndALaterRetrySucceeds(t *testing.T) { // A2010 crash at each step, INV-03
	dir := provKeys(t)
	ring, err := signing.LoadRing(qualsig.Identity, dir, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	k := ring.Newest()
	ks, err := ring.SignerFor(signing.QualificationTag) // the key-hiding Key signs nothing; the ring gives a signer bound to the qualification tag (A2390b)
	if err != nil {
		t.Fatal(err)
	}
	pub := ring.PublicKeys()[k.ID()]
	down := true
	var mu sync.Mutex
	svc := failingSigner{pub: pub, id: k.ID(), sign: func(ctx context.Context, m []byte) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if down {
			return "", errors.New("the key service is down")
		}
		return ks.Sign(ctx, m)
	}}
	s, err := sign.New(svc, pub)
	if err != nil {
		t.Fatal(err)
	}
	logins := &fakeLogins{tx: &fakeTx{}}
	p := &qualificationProvisioner{Logins: logins, Signer: s, Clock: clock.NewManual(provNow), Timeout: 5 * time.Second}
	// step: the seal. The service is down: nothing is begun, nothing stored.
	if err := p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller); err == nil {
		t.Fatal("a record was provisioned with the signer down")
	}
	if logins.begins != 0 || logins.tx.stmt != "" {
		t.Fatalf("a record that was not signed reached the database: begins %d", logins.begins)
	}
	mu.Lock()
	down = false
	mu.Unlock()
	// step: the definer call fails: rolled back, not committed
	logins.tx.execErr = errors.New("connection reset")
	if err := p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller); err == nil || logins.tx.committed || !logins.tx.rolled {
		t.Fatalf("a failed definer call: err %v committed %v rolled %v", err, logins.tx.committed, logins.tx.rolled)
	}
	// step: the commit fails: reported, not claimed stored
	st := &stepTx{commitErr: errors.New("commit lost")}
	logins2 := &fakeLogins{}
	logins2.tx = &st.fakeTx
	pc := *p
	pc.Logins = commitLogins{logins2, st}
	if err := pc.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller); err == nil || st.committed {
		t.Fatalf("a lost commit: err %v committed %v", err, st.committed)
	}
	// the retry after every failure: the same bytes (Ed25519 is deterministic), stored once
	logins.tx = &fakeTx{}
	if err := p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller); err != nil || !logins.tx.committed {
		t.Fatalf("the retry: %v", err)
	}
}

type commitLogins struct {
	*fakeLogins
	tx *stepTx
}

func (c commitLogins) For(string) (controlplane.Beginner, error) { return c, nil }
func (c commitLogins) Begin(context.Context) (pgx.Tx, error)     { c.begins++; return c.tx, nil }

// A2010 lying signer, slow signer, clock jump.
func TestALyingSignerStoresNothing(t *testing.T) { // A2010, INV-03: the bytes are checked against the key's own public half before they reach the table
	dir := provKeys(t)
	ring, err := signing.LoadRing(qualsig.Identity, dir, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	k := ring.Newest()
	lie := failingSigner{id: k.ID(), sign: func(context.Context, []byte) (string, error) { return strings.Repeat("ab", 64), nil }}
	s, err := sign.New(lie, ring.PublicKeys()[k.ID()])
	if err != nil {
		t.Fatal(err)
	}
	logins := &fakeLogins{tx: &fakeTx{}}
	p := &qualificationProvisioner{Logins: logins, Signer: s, Clock: clock.NewManual(provNow), Timeout: 5 * time.Second}
	if err := p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller); err == nil || logins.begins != 0 {
		t.Fatalf("a lying signer's record was stored: %v begins %d", err, logins.begins)
	}
}

func TestASlowSignerIsStoppedByTheRequestsDeadline(t *testing.T) { // A2013 ctx, A2010 slow provider
	dir := provKeys(t)
	ring, err := signing.LoadRing(qualsig.Identity, dir, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	k := ring.Newest()
	slow := failingSigner{id: k.ID(), sign: func(ctx context.Context, m []byte) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}}
	s, err := sign.New(slow, ring.PublicKeys()[k.ID()])
	if err != nil {
		t.Fatal(err)
	}
	logins := &fakeLogins{tx: &fakeTx{}}
	p := &qualificationProvisioner{Logins: logins, Signer: s, Clock: clock.NewManual(provNow), Timeout: 50 * time.Millisecond}
	guard, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller)
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a record was provisioned with a signer that never answered")
		}
	case <-guard.Done():
		t.Fatal("the signer held the request past the provisioner's own timeout")
	}
	if logins.begins != 0 {
		t.Fatalf("a transaction was begun for an unsigned record: %d", logins.begins)
	}
}

func TestAClockJumpBetweenTwoPostsIsJudgedEachTime(t *testing.T) { // A2010 clock jump
	p, logins, _ := provisioner(t)
	clk := p.Clock.(*clock.Manual)
	if err := p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller); err != nil {
		t.Fatal(err)
	}
	clk.Advance(48 * time.Hour) // past valid_until
	logins.tx = &fakeTx{}
	if err := p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller); !errors.Is(err, opslistener.ErrQualificationRefused) || logins.tx.stmt != "" {
		t.Fatalf("a record past its window after a clock jump: %v", err)
	}
	p.Clock = clock.NewManual(provNow.Add(-48 * time.Hour)) // a clock that ran back: before qualified_at
	if err := p.Provision(context.Background(), "ten_aa", provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller); !errors.Is(err, opslistener.ErrQualificationRefused) || logins.tx.stmt != "" {
		t.Fatalf("a record from the future after a clock jump back: %v", err)
	}
}

// A2010 wrong tenant: the signature is for the tenant of the call; a different tenant's login cannot reuse the bytes (the reader checks).
func TestTheBytesAreSignedForTheCallsTenantOnly(t *testing.T) { // REQ-SEC-004, A2010
	p, logins, v := provisioner(t)
	p.Logins = &fakeLoginsFor{fakeLogins: logins, ok: map[string]bool{"ten_aa": true, "ten_bb": true}}
	for _, call := range []struct{ signedFor, other string }{{"ten_aa", "ten_bb"}, {"ten_bb", "ten_aa"}} {
		logins.tx = &fakeTx{}
		if err := p.Provision(context.Background(), call.signedFor, provRecord(contracts.ConnectorQualificationRecordV1TierA), adminCaller); err != nil {
			t.Fatal(err)
		}
		raw := logins.tx.args[0].([]byte)
		if q, err := connector.FromSigned(v, call.signedFor, raw, "x-conn", "x.cmd"); err != nil || q == nil {
			t.Fatalf("bytes signed for %s did not verify for it: %v", call.signedFor, err)
		}
		if q, err := connector.FromSigned(v, call.other, raw, "x-conn", "x.cmd"); err == nil || q != nil {
			t.Fatalf("bytes signed for %s verified for %s: %+v", call.signedFor, call.other, q)
		}
	}
}

type fakeLoginsFor struct {
	*fakeLogins
	ok map[string]bool
}

func (f *fakeLoginsFor) For(tenant string) (controlplane.Beginner, error) {
	if !f.ok[tenant] {
		return nil, errors.New("no login")
	}
	return f.fakeLogins, nil
}
