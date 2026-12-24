package dbexport_test

// REC-15, the DB export (REQ-AUD-004; INV-21, INV-11, INV-12, AGENT-13; rulings A20 and A1025; SYNTHETIC). These tests run without a database: a fake transaction serves the rows of a real
// hashed chain through the one read path, so the checks of the export (the session's tenant, the chain verified whole before any cut, the exact range, the allowlist) are seen on their own.
// The same behaviour against PostgreSQL, with the tenant binding of the login and row security, is in db_test.go (CI only: it needs pgsodium).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/disclosure"
	"github.com/Noemai-org/noema/services/core/record/disclosure/dbexport"
)

const (
	tenantA = "ten_aa"
	tenantB = "ten_bb"
)

func jsonOf(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

// spec is one synthetic event: its type and the payload object it refers to.
type spec struct {
	typ     string
	payload map[string]any
}

// rowsOf builds a real chain for a tenant: bodies, hashes and payload hashes as the Record computes them, in the form record_read_chain_t returns them.
func rowsOf(t testing.TB, tenant string, specs []spec) []chain.Row {
	t.Helper()
	var rows []chain.Row
	prev := chain.GenesisHash(tenant)
	for i, s := range specs {
		n := int64(i + 1)
		var p any
		if s.payload != nil {
			p = s.payload
		}
		ph, canon, err := chain.PayloadHash(p)
		if err != nil {
			t.Fatal(err)
		}
		ev := chain.Event{TenantID: tenant, CorrelationID: "corr_abc123", WrittenBy: "core-trust", Actor: "core-trust", EventType: s.typ, ObjectRef: fmt.Sprintf("dec_%04d", n)}
		body := chain.Body(ev, fmt.Sprintf("recev_%026d", n), n, prev, ph, time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC).Add(time.Duration(n)*time.Minute))
		h, err := chain.Hash(prev, body)
		if err != nil {
			t.Fatal(err)
		}
		bj, err := jsonOf(body)
		if err != nil {
			t.Fatal(err)
		}
		r := chain.Row{Seq: n, EventID: body["event_id"].(string), PrevHash: prev, Hash: h, WrittenBy: ev.WrittenBy, Actor: ev.Actor, EventType: s.typ, ObjectRef: ev.ObjectRef,
			PayloadHash: ph, CorrelationID: ev.CorrelationID, SchemaVersion: chain.SchemaVersion, Body: bj}
		if canon != nil {
			pj, err := jsonOf(s.payload)
			if err != nil {
				t.Fatal(err)
			}
			r.Payload = &pj
		}
		rows = append(rows, r)
		prev = h
	}
	return rows
}

// story is the Record of a tenant: a decision that failed a control, an event of a type the allowlist does not list, and a verdict. The members that are not on the allowlist hold values
// that must never leave.
func story() []spec {
	return []spec{
		{"SESSION_VALIDATED", map[string]any{"channel": "TEXT"}},
		{"INPUT_RECEIVED", map[string]any{"request_id": "req_synth0001", "text_note": "LEAK-CANARY-7731 caller words"}},
		{"EVIDENCE_READ", map[string]any{"fact_status": "KNOWN", "source": "mock-source"}},
		{"DECISION_MADE", map[string]any{"decision_id": "dec_synth0001", "decision_outcome": "REJECT", "policy_version": "x.policy@3.1", "reason_codes": []any{"EVIDENCE_STALE"}, "note": "LEAK-CANARY-5521 free text"}},
		{"DECISION_MADE", map[string]any{"decision_id": "dec_synth0002", "decision_outcome": "ALLOW", "policy_version": "x.policy@3.1", "reason_codes": []any{"OK"}}},
		{"GRANT_ISSUED", map[string]any{"grant_id": "grt_synth0001"}},
		{"RECEIPT", map[string]any{"receipt_id": "rcp_synth0001", "execution_state": "OUTCOME_UNKNOWN"}},
		{"VERDICT", map[string]any{"verdict": "FAILED", "verdict_id": "ver_synth0001", "detail": "LEAK-CANARY-9911 detail"}},
	}
}

// fakeDB serves rows through one fake transaction and records what the export did with it.
type fakeDB struct {
	rows     []chain.Row
	beginErr error
	queryErr error

	begun    int
	opts     pgx.TxOptions
	queries  []string
	args     [][]any
	rollback int
}

func (f *fakeDB) BeginTx(_ context.Context, o pgx.TxOptions) (pgx.Tx, error) {
	f.begun++
	f.opts = o
	if f.beginErr != nil {
		return nil, f.beginErr
	}
	return &fakeTx{db: f}, nil
}

type fakeTx struct {
	pgx.Tx
	db *fakeDB
}

func (x *fakeTx) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	x.db.queries = append(x.db.queries, sql)
	x.db.args = append(x.db.args, args)
	if x.db.queryErr != nil {
		return nil, x.db.queryErr
	}
	return &fakeRows{rows: x.db.rows, at: -1}, nil
}

func (x *fakeTx) Rollback(context.Context) error { x.db.rollback++; return nil }

type fakeRows struct {
	pgx.Rows
	rows []chain.Row
	at   int
}

func (r *fakeRows) Next() bool { r.at++; return r.at < len(r.rows) }
func (r *fakeRows) Close()     {}
func (r *fakeRows) Err() error { return nil }
func (r *fakeRows) Scan(dest ...any) error {
	x := r.rows[r.at]
	if len(dest) != 13 {
		return fmt.Errorf("fake rows: %d destinations, want 13", len(dest))
	}
	*(dest[0].(*int64)) = x.Seq
	for i, v := range []string{x.EventID, x.PrevHash, x.Hash, x.WrittenBy, x.Actor, x.EventType, x.ObjectRef, x.PayloadHash, x.CorrelationID, x.SchemaVersion, x.Body} {
		*(dest[i+1].(*string)) = v
	}
	*(dest[12].(**string)) = x.Payload
	return nil
}

func session(tenant string) dbexport.Session { return dbexport.Session{TenantID: tenant} }

func TestTheExportIsTheExactRangeOfTheSessionTenantsRecordAndVerifiesOffline(t *testing.T) { // REQ-AUD-004, INV-21, A1025
	db := &fakeDB{rows: rowsOf(t, tenantA, story())}
	doc, out, err := dbexport.Range(ctx(t), db, session(tenantA), 3, 6)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Format != disclosure.Format || doc.TenantID != tenantA || len(doc.Events) != 4 || doc.Events[0].Seq != 3 || doc.Events[3].Seq != 6 {
		t.Fatalf("document %+v", doc)
	}
	if doc.Signatures != disclosure.SignaturesNotChecked || !strings.Contains(string(out), `"signatures":"NOT_CHECKED"`) { // A1753: this path reads no signature, and the output says so
		t.Errorf("the exported document says %q of its signatures", doc.Signatures)
	}
	if doc.Head.Seq != 6 || doc.Head.Hash != doc.Events[3].Hash {
		t.Fatalf("head %+v", doc.Head)
	}
	res, err := disclosure.Verify(out)
	if err != nil {
		t.Fatalf("what leaves must verify offline: %v", err)
	}
	if res.From != 3 || res.To != 6 || res.Events != 4 || res.FromGenesis || res.Attestation != disclosure.AttestationNotChecked {
		t.Fatalf("result %+v", res)
	}
	// The failed control and the version in force are the allowed members of the DECISION_MADE event, as stored.
	if got := string(doc.Events[1].Payload); !strings.Contains(got, `"decision_outcome":"REJECT"`) || !strings.Contains(got, `"policy_version":"x.policy@3.1"`) || !strings.Contains(got, `"EVIDENCE_STALE"`) {
		t.Fatalf("decision payload %s", got)
	}
	if !doc.Events[1].Redacted || doc.Events[1].EventType != "DECISION_MADE" {
		t.Fatal("the decision lost its free-text member, so it is redacted")
	}
}

func TestARangeFromSequence1IsAnchoredToGenesis(t *testing.T) { // INV-21
	db := &fakeDB{rows: rowsOf(t, tenantA, story())}
	_, out, err := dbexport.Range(ctx(t), db, session(tenantA), 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := disclosure.Verify(out); err != nil || !res.FromGenesis {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestTheRecordIsReadOnlyThroughTheTenantBoundFunctionInOneReadOnlySnapshot(t *testing.T) { // ruling A20, INV-12, INV-11
	db := &fakeDB{rows: rowsOf(t, tenantA, story())}
	if _, _, err := dbexport.Range(ctx(t), db, session(tenantA), 2, 4); err != nil {
		t.Fatal(err)
	}
	if db.begun != 1 || db.opts.IsoLevel != pgx.RepeatableRead || db.opts.AccessMode != pgx.ReadOnly {
		t.Fatalf("begun %d, options %+v: one read-only REPEATABLE READ transaction", db.begun, db.opts)
	}
	if len(db.queries) != 1 || !strings.Contains(db.queries[0], "record_read_chain_t()") || strings.Contains(strings.ToLower(db.queries[0]), "record_event") {
		t.Fatalf("queries %q: the Record is read through record_read_chain_t only", db.queries)
	}
	if len(db.args[0]) != 0 {
		t.Fatalf("the query was given arguments %v: the tenant comes from the login, never from the caller", db.args[0])
	}
	if db.rollback != 1 {
		t.Fatalf("rollbacks %d, want the one read-only transaction closed", db.rollback)
	}
}

func TestAnotherTenantsRecordIsRefusedAsAMismatchAndNothingLeaves(t *testing.T) { // INV-12, REQ-SEC-004: a pool wired to the wrong tenant
	db := &fakeDB{rows: rowsOf(t, tenantB, story())}
	doc, out, err := dbexport.Range(ctx(t), db, session(tenantA), 1, 3)
	if !errors.Is(err, dbexport.ErrTenantMismatch) || len(doc.Events) != 0 || out != nil {
		t.Fatalf("got %v, %d events, %d bytes", err, len(doc.Events), len(out))
	}
}

func TestAChainThatDoesNotVerifyAnywhereIsNeverCut(t *testing.T) { // INV-11, A1025: the whole chain is verified before any cut, not only the range
	edits := map[string]func([]chain.Row){
		"an edited hashed body outside the range":  func(r []chain.Row) { r[6].Body = strings.Replace(r[6].Body, "dec_0007", "dec_9999", 1) },
		"a broken prior hash outside the range":    func(r []chain.Row) { r[7].PrevHash = "sha256:" + strings.Repeat("1", 64) },
		"an edited payload outside the range":      func(r []chain.Row) { p := `{"verdict": "ACHIEVED"}`; r[7].Payload = &p },
		"an edited payload inside the range":       func(r []chain.Row) { p := `{"decision_outcome": "ALLOW"}`; r[3].Payload = &p },
		"a deleted event before the range":         func(r []chain.Row) {},
		"a hash that is not the hash of the event": func(r []chain.Row) { r[0].Hash = "sha256:" + strings.Repeat("2", 64) },
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			rows := rowsOf(t, tenantA, story())
			if name == "a deleted event before the range" {
				rows = append(rows[:1], rows[2:]...)
			}
			edit(rows)
			doc, out, err := dbexport.Range(ctx(t), &fakeDB{rows: rows}, session(tenantA), 3, 5)
			var be *chain.BreakError
			if !errors.Is(err, dbexport.ErrIntegrity) || !errors.As(err, &be) || len(doc.Events) != 0 || out != nil {
				t.Fatalf("got %v, %d events, %d bytes: want ErrIntegrity with the break and nothing exported", err, len(doc.Events), len(out))
			}
		})
	}
}

func TestARangeThatIsEmptyInvertedOrOutsideTheRecordIsRefused(t *testing.T) { // REQ-AUD-004, A1025: the exact range
	db := &fakeDB{rows: rowsOf(t, tenantA, story())}
	for name, r := range map[string][2]int64{"zero start": {0, 3}, "inverted": {5, 2}, "past the head": {3, 99}, "one past the head": {3, 9}, "wholly past": {20, 30}} {
		if _, out, err := dbexport.Range(ctx(t), db, session(tenantA), r[0], r[1]); !errors.Is(err, disclosure.ErrRange) || out != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, err := dbexport.Range(ctx(t), &fakeDB{}, session(tenantA), 1, 1); !errors.Is(err, disclosure.ErrRange) {
		t.Errorf("a tenant with no Record: %v", err)
	}
}

func TestTheWholeRecordAndASingleEventAreRanges(t *testing.T) { // REQ-AUD-004
	rows := rowsOf(t, tenantA, story())
	db := &fakeDB{rows: rows}
	if doc, _, err := dbexport.Range(ctx(t), db, session(tenantA), 1, int64(len(rows))); err != nil || len(doc.Events) != len(rows) {
		t.Fatalf("whole: %v %d", err, len(doc.Events))
	}
	if doc, _, err := dbexport.Range(ctx(t), db, session(tenantA), 4, 4); err != nil || len(doc.Events) != 1 || doc.Events[0].Seq != 4 {
		t.Fatalf("single: %v %+v", err, doc.Events)
	}
}

func TestNothingButTheAllowlistLeaves(t *testing.T) { // AGENT-13, A1025: no principal, reference, correlation, body or free text
	db := &fakeDB{rows: rowsOf(t, tenantA, story())}
	_, out, err := dbexport.Range(ctx(t), db, session(tenantA), 1, 8)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, leak := range []string{"LEAK-CANARY-7731", "LEAK-CANARY-5521", "LEAK-CANARY-9911", "caller words", "req_synth0001", "mock-source", "corr_abc123", "dec_0004", "grt_synth0001", "rcp_synth0001",
		"\"actor\"", "\"object_ref\"", "\"correlation_id\"", "\"body\"", "\"sig_value\"", "schema_version", tenantB} {
		if strings.Contains(s, leak) {
			t.Errorf("%q is in the disclosure", leak)
		}
	}
	for _, kept := range []string{"x.policy@3.1", "EVIDENCE_STALE", "ver_synth0001", `"verdict":"FAILED"`} {
		if !strings.Contains(s, kept) {
			t.Errorf("%q, an allowed member, is missing", kept)
		}
	}
}

func TestTheSameRecordGivesTheSameBytes(t *testing.T) { // INV-21
	rows := rowsOf(t, tenantA, story())
	_, a, err := dbexport.Range(ctx(t), &fakeDB{rows: rows}, session(tenantA), 2, 7)
	if err != nil {
		t.Fatal(err)
	}
	_, b, err := dbexport.Range(ctx(t), &fakeDB{rows: rows}, session(tenantA), 2, 7)
	if err != nil || string(a) != string(b) {
		t.Fatalf("two exports differ: %v", err)
	}
}

func TestTheExportDoesNotEditTheStoredRowsItWasGiven(t *testing.T) { // INV-21
	rows := rowsOf(t, tenantA, story())
	want := *rows[3].Payload
	if _, _, err := dbexport.Range(ctx(t), &fakeDB{rows: rows}, session(tenantA), 1, 8); err != nil {
		t.Fatal(err)
	}
	if *rows[3].Payload != want {
		t.Fatal("a stored payload was edited by the export")
	}
}

func TestNoSessionNoConnectionNoDeadlineAreRefusedBeforeTheRecordIsTouched(t *testing.T) { // INV-12
	db := &fakeDB{rows: rowsOf(t, tenantA, story())}
	if _, _, err := dbexport.Range(ctx(t), db, dbexport.Session{}, 1, 2); !errors.Is(err, dbexport.ErrNoSession) {
		t.Errorf("no tenant: %v", err)
	}
	if _, _, err := dbexport.Range(ctx(t), db, session("not a tenant"), 1, 2); !errors.Is(err, dbexport.ErrNoSession) {
		t.Errorf("a tenant that is not of the tenant id shape: %v", err)
	}
	if _, _, err := dbexport.Range(ctx(t), nil, session(tenantA), 1, 2); !errors.Is(err, dbexport.ErrNoConnection) {
		t.Errorf("nil connection: %v", err)
	}
	var typedNil *fakeDB
	if _, _, err := dbexport.Range(ctx(t), typedNil, session(tenantA), 1, 2); !errors.Is(err, dbexport.ErrNoConnection) {
		t.Errorf("typed nil connection: %v", err)
	}
	if _, _, err := dbexport.Range(context.Background(), db, session(tenantA), 1, 2); err == nil {
		t.Errorf("no deadline: want a refusal")
	}
	if db.begun != 0 {
		t.Fatalf("the Record was touched %d times", db.begun)
	}
}

func TestAReadThatFailsIsAnErrorAndNotAnEmptyOrPartialDocument(t *testing.T) { // INV-11: no silent failure
	boom := errors.New("connection reset")
	for name, db := range map[string]*fakeDB{"begin": {beginErr: boom}, "query": {queryErr: boom}} {
		doc, out, err := dbexport.Range(ctx(t), db, session(tenantA), 1, 2)
		if !errors.Is(err, boom) || len(doc.Events) != 0 || out != nil || errors.Is(err, dbexport.ErrIntegrity) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAPayloadThatCannotBeReadForRedactionIsRefused(t *testing.T) { // AGENT-13: the export refuses what Disclose refuses
	rows := rowsOf(t, tenantA, story())
	bad := `{"decision_outcome": "REJECT"` // not JSON: the chain check refuses it first, as a payload that does not match its hash
	rows[3].Payload = &bad
	if _, out, err := dbexport.Range(ctx(t), &fakeDB{rows: rows}, session(tenantA), 3, 4); !errors.Is(err, dbexport.ErrIntegrity) || out != nil {
		t.Fatalf("got %v", err)
	}
}

func TestTheExportCarriesTheHashesOfTheRecordUnchanged(t *testing.T) { // A1025, INV-21
	rows := rowsOf(t, tenantA, story())
	doc, _, err := dbexport.Range(ctx(t), &fakeDB{rows: rows}, session(tenantA), 2, 5)
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range doc.Events {
		r := rows[i+1]
		if e.Hash != r.Hash || e.PrevHash != r.PrevHash || e.PayloadHash != r.PayloadHash || e.EventID != r.EventID || e.EventType != r.EventType {
			t.Errorf("event %d differs from the stored row", e.Seq)
		}
	}
}

// The disclosure package is the offline verifier an auditor runs: it must not import a database, a network or a file API, and this package must reach the Record only through the
// record packages and pgx's transaction type.
func TestImportsStayWhereTheyBelong(t *testing.T) { // INV-14 boundary, ruling A20
	imports := func(dir string) map[string][]string {
		out := map[string][]string{}
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			af, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, im := range af.Imports {
				out[filepath.Base(f)] = append(out[filepath.Base(f)], strings.Trim(im.Path.Value, `"`))
			}
		}
		return out
	}
	banned := func(im string) bool {
		return im == "os" || im == "database/sql" || im == "io/ioutil" || im == "net" || strings.HasPrefix(im, "net/") || strings.HasPrefix(im, "github.com/jackc/")
	}
	for file, list := range imports("..") {
		for _, im := range list {
			if banned(im) {
				t.Errorf("record/disclosure/%s imports %s: the offline verifier does no I/O", file, im)
			}
		}
	}
	allowed := func(im string) bool {
		if !strings.Contains(im, ".") {
			return true // standard library
		}
		for _, ok := range []string{"github.com/jackc/pgx/v5", "github.com/Noemai-org/noema/services/core/record/chain", "github.com/Noemai-org/noema/services/core/record/bundle",
			"github.com/Noemai-org/noema/services/core/record/disclosure"} {
			if im == ok {
				return true
			}
		}
		return false
	}
	for file, list := range imports(".") {
		for _, im := range list {
			if !allowed(im) {
				t.Errorf("dbexport/%s imports %s", file, im)
			}
		}
	}
}
