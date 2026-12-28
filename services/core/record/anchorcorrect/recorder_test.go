package anchorcorrect_test

// REC-07 / REQ-AUD-007 (A2301 to A2306 ruling; PERD 32.4, EC-E16; INV-11, INV-12): the Recorder of a correction on a real PostgreSQL. It appends SECURITY_EVENT ANCHOR_CORRECTED as the admin emitter
// (the identity that already writes the operator's security events, KILL_SWITCH_CLEARED among them), naming the operator, with the object reference "cor_" and the 32 hex characters of the correction's
// key, and no payload. It is written BEFORE the object is stored: if the append fails nothing is stored. Every tenant, person and key is SYNTHETIC; the expected reference is computed here, not by the code under test.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/anchorcorrect"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

const otherTenant = "ten_Bbbb2222"

type failingIDs struct {
	mu    sync.Mutex
	inner chain.IDSource
	fail  bool
}

func (f *failingIDs) ID(prefix string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail && prefix == "recev" {
		return "", errors.New("synthetic: the Record refused the event")
	}
	return f.inner.ID(prefix)
}

func (f *failingIDs) set(v bool) { f.mu.Lock(); f.fail = v; f.mu.Unlock() }

type logins map[string]*pgxpool.Pool

func (l logins) For(tenant string) (controlplane.Beginner, error) {
	p, ok := l[tenant]
	if !ok {
		return nil, errors.New("synthetic: no admin login for this tenant")
	}
	return p, nil
}

type pgWorld struct {
	admin  *pgxpool.Pool
	ver    *pgxpool.Pool
	fail   *failingIDs
	writer anchorcorrect.RecordWriter
}

func newPGWorld(t *testing.T) *pgWorld {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(tctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC))
	fail := &failingIDs{inner: ids.New(clk, nil)}
	l := logins{}
	for _, id := range []string{tenant, otherTenant} {
		if _, err := admin.Exec(tctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		l[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
	}
	gen := ids.New(clk, nil)
	return &pgWorld{admin: admin, ver: testpg.VerifierLogin(t, admin, dsn), fail: fail, writer: anchorcorrect.RecordWriter{Logins: l,
		Appender:      &chain.Appender{Clock: clk, IDs: fail, Signers: recordsig.All(t, admin, "anchorcorrect", nil)},
		CorrelationID: func() (string, error) { return gen.ID("corr") }, Timeout: 5 * time.Second}}
}

type eventRow struct {
	Tenant, WrittenBy, Actor, EventType, Kind, ObjectRef string
	PayloadHash                                          string
}

func (w *pgWorld) events(t *testing.T, tenantID string) []eventRow {
	t.Helper()
	rows, err := w.admin.Query(tctx(t), `SELECT tenant_id, written_by, actor, event_type, COALESCE(body->>'kind', ''), object_ref, payload_hash FROM record_event WHERE tenant_id = $1 ORDER BY seq`, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []eventRow
	for rows.Next() {
		var e eventRow
		if err := rows.Scan(&e.Tenant, &e.WrittenBy, &e.Actor, &e.EventType, &e.Kind, &e.ObjectRef, &e.PayloadHash); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func refOf(c anchor.Correction) string {
	sum := sha256.Sum256([]byte(c.WrongKey + "\x00" + c.WrongVersionID))
	return "cor_" + hex.EncodeToString(sum[:16])
}

func document() anchor.Correction {
	return anchor.Correction{Version: anchor.CorrectionVersion, TenantID: tenant, WrongKey: wrongKey, WrongVersionID: wrongVer, Reason: reason, CorrectedAt: "2026-12-26T10:00:00Z", KeyID: "core-record.ed25519.1"}
}

// The event: one SECURITY_EVENT ANCHOR_CORRECTED, written as the admin emitter, naming the operator, under the reference of the correction's key, with no payload.
func TestTheRecorderAppendsTheCorrectionsEventAsTheAdminEmitterNamingTheOperator(t *testing.T) {
	w := newPGWorld(t)
	doc := document()
	if err := w.writer.RecordCorrection(tctx(t), operator(), doc); err != nil {
		t.Fatal(err)
	}
	ev := w.events(t, tenant)
	if len(ev) != 1 {
		t.Fatalf("%d events, want exactly one", len(ev))
	}
	e := ev[0]
	want := eventRow{Tenant: tenant, WrittenBy: "admin", Actor: "admin:usr_op1", EventType: "SECURITY_EVENT", Kind: "ANCHOR_CORRECTED", ObjectRef: refOf(doc), PayloadHash: e.PayloadHash}
	if e != want {
		t.Fatalf("event %+v, want %+v", e, want)
	}
	if got := w.events(t, otherTenant); len(got) != 0 {
		t.Fatalf("another tenant's chain holds %d events", len(got))
	}
	var payloadStored bool
	if err := w.admin.QueryRow(tctx(t), `SELECT payload IS NOT NULL FROM record_event WHERE tenant_id = $1`, tenant).Scan(&payloadStored); err != nil || payloadStored {
		t.Fatalf("payload stored %v (%v): the event carries no payload", payloadStored, err)
	}
}

// INV-12: the tenant is the operator's. A document of another tenant is refused and nothing is appended anywhere.
func TestTheRecorderRefusesADocumentOfAnotherTenantThanTheOperators(t *testing.T) {
	w := newPGWorld(t)
	doc := document()
	doc.TenantID = otherTenant
	doc.WrongKey = anchor.TenantPrefix(otherTenant) + "00000000000000000042-SCHEDULED.json"
	if err := w.writer.RecordCorrection(tctx(t), operator(), doc); err == nil {
		t.Fatal("a document of another tenant was recorded")
	}
	if len(w.events(t, tenant))+len(w.events(t, otherTenant)) != 0 {
		t.Fatal("an event was appended for a refused document")
	}
}

// An operator with no principal is no operator (INV-12): nothing is recorded under the emitter's name.
func TestTheRecorderRefusesAnOperatorWithNoPrincipal(t *testing.T) {
	w := newPGWorld(t)
	a := operator()
	a.PrincipalID = ""
	if err := w.writer.RecordCorrection(tctx(t), a, document()); err == nil || len(w.events(t, tenant)) != 0 {
		t.Fatalf("err %v, events %d", err, len(w.events(t, tenant)))
	}
}

// A writer that is not fully configured appends nothing (there are no defaults, AGENT-16).
func TestAnIncompleteRecordWriterAppendsNothing(t *testing.T) {
	w := newPGWorld(t)
	for name, mut := range map[string]func(*anchorcorrect.RecordWriter){
		"no logins":         func(r *anchorcorrect.RecordWriter) { r.Logins = nil },
		"no appender":       func(r *anchorcorrect.RecordWriter) { r.Appender = nil },
		"no correlation ID": func(r *anchorcorrect.RecordWriter) { r.CorrelationID = nil },
		"no timeout":        func(r *anchorcorrect.RecordWriter) { r.Timeout = 0 },
	} {
		r := w.writer
		mut(&r)
		if err := r.RecordCorrection(tctx(t), operator(), document()); err == nil {
			t.Fatalf("%s: recorded", name)
		}
	}
	if len(w.events(t, tenant)) != 0 {
		t.Fatal("an event was appended by an incomplete writer")
	}
}

// A tenant with no admin login cannot be recorded for: an error and nothing stored by the corrector.
func TestWhenThereIsNoLoginForTheTenantNothingIsRecordedOrStored(t *testing.T) {
	w := newPGWorld(t)
	w.writer.Logins = logins{}
	r := newRig(t)
	r.c.Recorder = w.writer
	if _, err := r.c.Correct(tctx(t), operator(), request()); !errors.Is(err, anchorcorrect.ErrNotRecorded) || len(r.st.puts) != 0 {
		t.Fatalf("err %v, puts %v", err, r.st.puts)
	}
}

// PERD 32.4, EC-E16: the Record comes first. When the append fails the corrector stores nothing and the chain is unchanged; a retry after the Record recovers records once and stores once.
func TestWhenTheAppendFailsNothingIsStoredAndARetryRecordsOnce(t *testing.T) {
	w := newPGWorld(t)
	r := newRig(t)
	r.c.Recorder = w.writer
	w.fail.set(true)
	if _, err := r.c.Correct(tctx(t), operator(), request()); !errors.Is(err, anchorcorrect.ErrNotRecorded) {
		t.Fatalf("err %v, want ErrNotRecorded", err)
	}
	if len(r.st.puts) != 0 || len(w.events(t, tenant)) != 0 {
		t.Fatalf("puts %v, events %d: a failed append must leave nothing", r.st.puts, len(w.events(t, tenant)))
	}
	w.fail.set(false)
	res, err := r.c.Correct(tctx(t), operator(), request())
	if err != nil || len(r.st.puts) != 1 || len(w.events(t, tenant)) != 1 {
		t.Fatalf("retry: %v, puts %v, events %d", err, r.st.puts, len(w.events(t, tenant)))
	}
	if w.events(t, tenant)[0].ObjectRef != refOf(res.Document) {
		t.Fatalf("the event names %s, the stored correction is %s", w.events(t, tenant)[0].ObjectRef, refOf(res.Document))
	}
}

// The two halves meet: what the corrector records is exactly what the verifier's production evidence looks for, as the read-only verification login, and nothing else.
func TestWhatTheCorrectorRecordsIsWhatTheVerifiersEvidenceReads(t *testing.T) {
	w := newPGWorld(t)
	r := newRig(t)
	r.c.Recorder = w.writer
	ev := verify.RecordEvidence{DB: w.ver}
	before, err := ev.Holds(tctx(t), tenant, anchor.FoundCorrection{Doc: document(), Key: document().Key(), VersionID: "cv1"})
	if err != nil || before {
		t.Fatalf("before: %v, %v", before, err)
	}
	res, err := r.c.Correct(tctx(t), operator(), request())
	if err != nil {
		t.Fatal(err)
	}
	fc := anchor.FoundCorrection{Doc: res.Document, Key: res.Key, VersionID: res.VersionID}
	if ok, err := ev.Holds(tctx(t), tenant, fc); err != nil || !ok {
		t.Fatalf("after: %v, %v; the event the corrector recorded must be the evidence", ok, err)
	}
	if ok, err := ev.Holds(tctx(t), otherTenant, fc); err != nil || ok {
		t.Fatalf("another tenant: %v, %v", ok, err)
	}
}
