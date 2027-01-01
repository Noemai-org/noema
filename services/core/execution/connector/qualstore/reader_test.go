package qualstore_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualstore"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

// EXE-15 (REQ-EXE-010, REQ-OPS-006, REQ-SEC-004; INV-34, INV-03; A1024; SYNTHETIC keys and records): the reader of the latest signed qualification row. It reads as the tenant's own Execution login,
// verifies the signature through connector.FromSigned before it reads the tier, and answers "no qualification" (nil, never an error and never a stale or unverified tier) for a row that does not
// verify. A read that cannot be made is an error, which the controller treats as "could not read".

type fakeRow struct {
	raw []byte
	err error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*(dest[0].(*[]byte)) = r.raw
	return nil
}

type fakePool struct {
	row  fakeRow
	sql  string
	args []any
}

func (p *fakePool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.sql, p.args = sql, args
	return p.row
}

// ring makes a SYNTHETIC qualification key; records are sealed for tenant ten_a, the tenant the tests read as.
func ring(t *testing.T) (*sealer, *qualsig.Verifier) {
	t.Helper()
	r := sigtest.NewRing(t, "qualstore", "qualification.ed25519.1")
	s, err := sign.New(r, r.Public("qualification.ed25519.1"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := qualsig.NewVerifier(r.Registry(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	return &sealer{s}, v
}

// sealer seals for the tenant the reader tests read as.
type sealer struct{ s *sign.Signer }

func (z *sealer) Seal(r contracts.ConnectorQualificationRecordV1) ([]byte, error) {
	return z.s.Seal(context.Background(), "ten_a", r)
}

func record(tier contracts.ConnectorQualificationRecordV1Tier, connectorID, command string) contracts.ConnectorQualificationRecordV1 {
	lag := int64(120)
	return contracts.ConnectorQualificationRecordV1{
		SchemaVersion: "1.0", ConnectorId: connectorID, Command: command, Tier: tier, QualifiedAt: "2026-12-05T08:00:00Z", ValidUntil: "2026-12-05T10:00:00Z",
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{},
		KitRunSha256:      contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64)),
	}
}

func deadline(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return c
}

func TestTheLatestSignedRecordOfTheCommandBecomesItsQualification(t *testing.T) { // REQ-EXE-010
	s, v := ring(t)
	raw, err := s.Seal(record(contracts.ConnectorQualificationRecordV1TierA, "x-conn", "x.cmd"))
	if err != nil {
		t.Fatal(err)
	}
	p := &fakePool{row: fakeRow{raw: raw}}
	q, err := (&qualstore.Reader{Pool: p, Verifier: v}).Qualification(deadline(t), "ten_a", "x-conn", "x.cmd")
	if err != nil || q == nil || q.Tier != connector.TierA || !q.ExpiresAt.Equal(time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("got %+v %v", q, err)
	}
	if len(p.args) != 3 || p.args[0] != "ten_a" || p.args[1] != "x-conn" || p.args[2] != "x.cmd" {
		t.Errorf("args %v: the tenant, the connector and the command are bound, never concatenated", p.args)
	}
	for _, want := range []string{"connector_qualification", "tenant_id = $1", "connector_id = $2", "command = $3", "ORDER BY qualified_at DESC", "LIMIT 1"} {
		if !strings.Contains(p.sql, want) {
			t.Errorf("query %q lacks %q: the reader asks for the one latest row of the tenant's own command", p.sql, want)
		}
	}
	if strings.Contains(p.sql, "x-conn") || strings.Contains(p.sql, "ten_a") {
		t.Errorf("a value is in the query text: %q", p.sql)
	}
}

func TestACommandWithNoRecordHasNoQualification(t *testing.T) { // REQ-OPS-006: a command with no current record does not run autonomously
	_, v := ring(t)
	q, err := (&qualstore.Reader{Pool: &fakePool{row: fakeRow{err: pgx.ErrNoRows}}, Verifier: v}).Qualification(deadline(t), "ten_a", "x-conn", "x.cmd")
	if err != nil || q != nil {
		t.Fatalf("got %+v %v, want no qualification and no error", q, err)
	}
}

func TestAStoredRecordThatDoesNotVerifyIsNoQualification(t *testing.T) { // INV-34, A1024: unsigned, forged, another command, not a record
	s, v := ring(t)
	good, err := s.Seal(record(contracts.ConnectorQualificationRecordV1TierC, "x-conn", "x.cmd"))
	if err != nil {
		t.Fatal(err)
	}
	forged := strings.Replace(string(good), `"tier":"C"`, `"tier":"A"`, 1)
	other, err := s.Seal(record(contracts.ConnectorQualificationRecordV1TierA, "x-conn", "y.cmd"))
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string][]byte{
		"a tier raised after signing":       []byte(forged),
		"a valid record of another command": other,
		"bytes that are not a record":       []byte(`{"tier":"A"}`),
		"no bytes":                          nil,
	} {
		q, err := (&qualstore.Reader{Pool: &fakePool{row: fakeRow{raw: raw}}, Verifier: v}).Qualification(deadline(t), "ten_a", "x-conn", "x.cmd")
		if err != nil || q != nil {
			t.Errorf("%s: got %+v %v, want no qualification and no error", name, q, err)
		}
	}
}

func TestAReadThatCannotBeMadeIsAnErrorNeverANilQualification(t *testing.T) { // INV-03: the controller must tell "none" from "could not read"
	_, v := ring(t)
	boom := errors.New("synthetic database failure")
	q, err := (&qualstore.Reader{Pool: &fakePool{row: fakeRow{err: boom}}, Verifier: v}).Qualification(deadline(t), "ten_a", "x-conn", "x.cmd")
	if !errors.Is(err, boom) || q != nil {
		t.Fatalf("got %+v %v", q, err)
	}
}

func TestAReaderWithAMissingPartOrNoDeadlineRefusesEverything(t *testing.T) { // INV-03, AGENT-16
	_, v := ring(t)
	pool := &fakePool{row: fakeRow{err: pgx.ErrNoRows}}
	for name, c := range map[string]struct {
		r   *qualstore.Reader
		ctx context.Context
	}{
		"no pool":     {&qualstore.Reader{Verifier: v}, deadline(t)},
		"no verifier": {&qualstore.Reader{Pool: pool}, deadline(t)},
		"no deadline": {&qualstore.Reader{Pool: pool, Verifier: v}, context.Background()},
		"nil reader":  {nil, deadline(t)},
	} {
		q, err := c.r.Qualification(c.ctx, "ten_a", "x-conn", "x.cmd")
		if err == nil || q != nil {
			t.Errorf("%s: got %+v %v", name, q, err)
		}
	}
	for name, args := range map[string][3]string{"no tenant": {"", "x-conn", "x.cmd"}, "no connector": {"ten_a", "", "x.cmd"}, "no command": {"ten_a", "x-conn", ""}} {
		q, err := (&qualstore.Reader{Pool: pool, Verifier: v}).Qualification(deadline(t), args[0], args[1], args[2])
		if err == nil || q != nil {
			t.Errorf("%s: got %+v %v", name, q, err)
		}
	}
}

func TestTheReaderSatisfiesTheControllersQualifierPort(t *testing.T) { // EXE-15: compile-time pin through a use
	var _ interface {
		Qualification(ctx context.Context, tenantID, connectorRef, command string) (*connector.Qualification, error)
	} = (*qualstore.Reader)(nil)
}

func TestTheInFlightHorizonIsReadOnlyFromARecordThatVerifies(t *testing.T) { // REQ-OUT-006, INV-34, A1024: the horizon of a finding comes from the signed record, never from a default
	s, v := ring(t)
	raw, err := s.Seal(record(contracts.ConnectorQualificationRecordV1TierA, "x-conn", "x.cmd"))
	if err != nil {
		t.Fatal(err)
	}
	r := &qualstore.Reader{Pool: &fakePool{row: fakeRow{raw: raw}}, Verifier: v}
	got, err := r.InFlightHorizon(deadline(t), "ten_a", "x-conn", "x.cmd")
	if err != nil || got != 30 {
		t.Fatalf("got %d %v, want 30", got, err)
	}
	forged := []byte(strings.Replace(string(raw), `"in_flight_horizon_seconds":30`, `"in_flight_horizon_seconds":1`, 1))
	for name, row := range map[string]fakeRow{"no row": {err: pgx.ErrNoRows}, "a forged record": {raw: forged}, "a read that failed": {err: errors.New("synthetic")}} {
		if got, err := (&qualstore.Reader{Pool: &fakePool{row: row}, Verifier: v}).InFlightHorizon(deadline(t), "ten_a", "x-conn", "x.cmd"); err == nil || got != 0 {
			t.Errorf("%s: got %d %v, want an error and no number", name, got, err)
		}
	}
	if _, err := r.InFlightHorizon(context.Background(), "ten_a", "x-conn", "x.cmd"); err == nil {
		t.Error("a read with no deadline was served")
	}
}

// A2010 (2): the newest row is an HMAC-signed record (the old form): the command has no qualification until the record is posted again, whatever tier the row says.
func TestAnHMACSignedRowIsNoQualification(t *testing.T) { // A2010, INV-34
	_, v := ring(t)
	r := record(contracts.ConnectorQualificationRecordV1TierA, "x-conn", "x.cmd")
	canon, err := qualsig.LegacyCanonical(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = contracts.CommonV1Sig{KeyId: "qualification.hmac.1", Value: crypto.Sign(make([]byte, 32), crypto.SigningMessage("noema/connector-qualification/v1", canon))}
	raw, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	rd := &qualstore.Reader{Pool: &fakePool{row: fakeRow{raw: raw}}, Verifier: v}
	if q, err := rd.Qualification(deadline(t), "ten_a", "x-conn", "x.cmd"); err != nil || q != nil {
		t.Fatalf("an HMAC row became %+v (%v)", q, err)
	}
	if h, err := rd.InFlightHorizon(deadline(t), "ten_a", "x-conn", "x.cmd"); err == nil || h != 0 {
		t.Fatalf("an HMAC row gave a horizon %d (%v)", h, err)
	}
}

// A2010 wrong tenant: a record signed for tenant ten_a read for ten_b is no qualification and gives no horizon.
func TestARowSignedForAnotherTenantIsNoQualification(t *testing.T) { // REQ-SEC-004, A2010
	s, v := ring(t)
	raw, err := s.Seal(record(contracts.ConnectorQualificationRecordV1TierA, "x-conn", "x.cmd"))
	if err != nil {
		t.Fatal(err)
	}
	rd := &qualstore.Reader{Pool: &fakePool{row: fakeRow{raw: raw}}, Verifier: v}
	if q, err := rd.Qualification(deadline(t), "ten_b", "x-conn", "x.cmd"); err != nil || q != nil {
		t.Fatalf("another tenant's row became %+v (%v)", q, err)
	}
	if h, err := rd.InFlightHorizon(deadline(t), "ten_b", "x-conn", "x.cmd"); err == nil || h != 0 {
		t.Fatalf("another tenant's row gave a horizon %d (%v)", h, err)
	}
}
