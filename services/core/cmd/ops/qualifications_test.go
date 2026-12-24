package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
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

func provKeys(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "qualification.hmac.1.key")
	if err := os.WriteFile(p, []byte(strings.Repeat("a1", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o400); err != nil {
		t.Fatal(err)
	}
	return dir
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

func provisioner(t *testing.T) (*qualificationProvisioner, *fakeLogins, string) {
	t.Helper()
	dir := provKeys(t)
	s, err := sign.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	logins := &fakeLogins{tx: &fakeTx{}}
	return &qualificationProvisioner{Logins: logins, Signer: s, Clock: clock.NewManual(provNow), Timeout: 5 * time.Second}, logins, dir
}

func TestARecordTheEvidenceSupportsIsSignedAndStoredThroughTheDefinerFunction(t *testing.T) { // REQ-OPS-006, A1024
	p, logins, dir := provisioner(t)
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
	v, err := qualsig.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	q, err := connector.FromSigned(v, raw, "x-conn", "x.cmd")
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
