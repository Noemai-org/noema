package store_test

// OBS-06 · A1790(a) (interim, relayed; REQ-SEC-005, REQ-AUD-001, REQ-AUD-006, REQ-OBS-001; INV-04, INV-11, INV-12, AGENT-21). A stored receipt that fails re-verification is refused by the
// request source before the verifier sees it; Store.RaiseStoredReceiptInvalid then appends ONE SECURITY_EVENT SIGNATURE_INVALID for it, once per receipt however often it is refused, in one
// transaction with the row that remembers it. All data is SYNTHETIC. Run against a real database; the Record's own signing is the test fixture's.

import (
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/request"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

const securityCount = `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'SECURITY_EVENT' AND body->>'kind' = 'SIGNATURE_INVALID'`

func storedReceipt(t *testing.T, f *flow) verifier.Receipt {
	t.Helper()
	r, err := f.st.LoadReceipt(ctx(t), tenant, receipt1)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// REQ-SEC-005, REQ-AUD-001: one event, naming the receipt, with the fixed cause, written by Outcome on the tenant's chain, which still verifies.
func TestAForgedStoredReceiptWritesOneSignatureInvalidEvent(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	r := storedReceipt(t, f)
	if err := f.st.RaiseStoredReceiptInvalid(ctx(t), r); err != nil {
		t.Fatal(err)
	}
	if got := f.events(t); !eq(got, []string{"SECURITY_EVENT"}) {
		t.Fatalf("events = %v", got)
	}
	var writer, objectRef, cause, receiptID, corrID, kind string
	var attempt float64
	if err := f.admin.QueryRow(ctx(t), `SELECT written_by, object_ref, correlation_id, body->>'kind', payload->>'cause', payload->>'receipt_id', (payload->>'attempt')::float8
		FROM record_event WHERE tenant_id = $1 AND event_type = 'SECURITY_EVENT'`, tenant).Scan(&writer, &objectRef, &corrID, &kind, &cause, &receiptID, &attempt); err != nil {
		t.Fatal(err)
	}
	if writer != "core-outcome" || objectRef != receipt1 || kind != "SIGNATURE_INVALID" || cause != request.CauseStoredReceiptFailedReverification || receiptID != receipt1 || attempt != 1 || corrID != r.CorrelationID {
		t.Errorf("event: writer %q object %q kind %q cause %q receipt %q attempt %v corr %q", writer, objectRef, kind, cause, receiptID, attempt, corrID)
	}
	var keys []string
	rows, err := f.admin.Query(ctx(t), `SELECT jsonb_object_keys(payload) FROM record_event WHERE tenant_id = $1 AND event_type = 'SECURITY_EVENT' ORDER BY 1`, tenant)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	rows.Close()
	if !eq(keys, []string{"attempt", "cause", "receipt_id"}) {
		t.Errorf("payload members = %v; want attempt, cause and receipt_id only (never the signature, the key id or the document: AGENT-13)", keys)
	}
	f.verifyChain(t)
}

// REQ-OBS-001: refusing the same receipt again, however often, appends nothing more.
func TestTheSameReceiptRefusedAgainAppendsNothingMore(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	r := storedReceipt(t, f)
	for i := 0; i < 4; i++ {
		if err := f.st.RaiseStoredReceiptInvalid(ctx(t), r); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	if n := f.count(t, securityCount, tenant); n != 1 {
		t.Fatalf("SIGNATURE_INVALID events = %d after four refusals; want 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM outcome_receipt_refusal WHERE tenant_id = $1 AND receipt_id = $2`, tenant, receipt1); n != 1 {
		t.Fatalf("refusal rows = %d; want 1", n)
	}
}

// REQ-OBS-001, INV-11: N concurrent refusals of one receipt write exactly one event.
func TestConcurrentRefusalsOfOneReceiptWriteExactlyOneEvent(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	r := storedReceipt(t, f)
	const n = 16
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs[i] = f.st.RaiseStoredReceiptInvalid(ctx(t), r)
		}(i)
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("goroutine %d: %v", i, err)
		}
	}
	if got := f.count(t, securityCount, tenant); got != 1 {
		t.Fatalf("SIGNATURE_INVALID events = %d after %d concurrent refusals; want 1", got, n)
	}
	f.verifyChain(t)
}

// EC-E16: if the Record append fails nothing is kept: no event and no row that would stop a retry; the error is returned, and the retry writes the event once.
func TestAFailedAppendKeepsNothingAndTheRetryWritesTheEvent(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 1)
	r := storedReceipt(t, f)
	if err := f.st.RaiseStoredReceiptInvalid(ctx(t), r); err == nil {
		t.Fatal("a failed append was reported as success")
	}
	if n := f.count(t, securityCount, tenant); n != 0 {
		t.Fatalf("events = %d after a failed append", n)
	}
	if n := f.count(t, `SELECT count(*) FROM outcome_receipt_refusal`); n != 0 {
		t.Fatalf("a refusal row stayed after a failed append: %d", n)
	}
	if err := f.st.RaiseStoredReceiptInvalid(ctx(t), r); err != nil {
		t.Fatalf("the retry: %v", err)
	}
	if n := f.count(t, securityCount, tenant); n != 1 {
		t.Fatalf("events = %d after the retry; want 1", n)
	}
}

// INV-12: the key is the tenant and the receipt. A row of another tenant for the same receipt id does not stop this tenant's event, and a receipt of another tenant than the login's writes nothing.
func TestTheDedupKeyIsTheTenantAndTheReceipt(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	if _, err := f.admin.Exec(ctx(t), `INSERT INTO outcome_receipt_refusal (tenant_id, receipt_id) VALUES ($1, $2)`, other, receipt1); err != nil {
		t.Fatal(err)
	}
	r := storedReceipt(t, f)
	if err := f.st.RaiseStoredReceiptInvalid(ctx(t), r); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, securityCount, tenant); n != 1 {
		t.Fatalf("events = %d; a row of another tenant stopped this tenant's event", n)
	}
	foreign := r
	foreign.TenantID = other
	if err := f.st.RaiseStoredReceiptInvalid(ctx(t), foreign); err == nil {
		t.Fatal("a receipt of another tenant than the login's was accepted")
	}
	if n := f.count(t, securityCount, other); n != 0 {
		t.Fatalf("events of the other tenant = %d", n)
	}
}

// A receipt with no id, no tenant or no correlation writes nothing and is refused with a typed error, never a panic.
func TestAnIncompleteReceiptWritesNothing(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	good := storedReceipt(t, f)
	for name, edit := range map[string]func(*verifier.Receipt){
		"no id":          func(r *verifier.Receipt) { r.ReceiptID = "" },
		"no tenant":      func(r *verifier.Receipt) { r.TenantID = "" },
		"no correlation": func(r *verifier.Receipt) { r.CorrelationID = "" },
		"a bad id":       func(r *verifier.Receipt) { r.ReceiptID = "x y" },
	} {
		r := good
		edit(&r)
		if err := f.st.RaiseStoredReceiptInvalid(ctx(t), r); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if n := f.count(t, securityCount, tenant); n != 0 {
		t.Fatalf("events = %d", n)
	}
}

// REQ-DATA-001, INV-12: the table is Outcome's alone, insert-only and tenant-bound: no update, no delete, no read of another tenant's rows, and no other power writes it.
func TestTheRefusalTableIsInsertOnlyAndTenantBound(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	r := storedReceipt(t, f)
	if err := f.st.RaiseStoredReceiptInvalid(ctx(t), r); err != nil {
		t.Fatal(err)
	}
	out := f.outcome(t)
	for name, q := range map[string]string{
		"update": `UPDATE outcome_receipt_refusal SET receipt_id = 'rcp_x'`,
		"delete": `DELETE FROM outcome_receipt_refusal`,
	} {
		if _, err := out.Exec(ctx(t), q); err == nil {
			t.Errorf("outcome_rw could %s a refusal row", name)
		}
	}
	if _, err := out.Exec(ctx(t), `INSERT INTO outcome_receipt_refusal (tenant_id, receipt_id) VALUES ($1, 'rcp_9999')`, other); err == nil {
		t.Error("outcome_rw wrote a row of another tenant")
	}
	if _, err := f.admin.Exec(ctx(t), `INSERT INTO outcome_receipt_refusal (tenant_id, receipt_id) VALUES ($1, 'rcp_9999')`, other); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := out.QueryRow(ctx(t), `SELECT count(*) FROM outcome_receipt_refusal WHERE tenant_id = $1`, other).Scan(&n); err != nil || n != 0 {
		t.Errorf("outcome_rw read %d rows of another tenant (%v)", n, err)
	}
	for _, role := range []string{"trust_rw", "execution_rw", "evidence_rw", "orchestrator_rw"} {
		p := f.as(t, role)
		if _, err := p.Exec(ctx(t), `INSERT INTO outcome_receipt_refusal (tenant_id, receipt_id) VALUES ($1, 'rcp_8888')`, tenant); err == nil {
			t.Errorf("%s wrote a refusal row", role)
		}
	}
}

// REQ-OBS-001, INV-12: the key is the receipt: two different forged receipts each raise their own event, once.
func TestTwoDifferentReceiptsEachRaiseTheirOwnEvent(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	f.seedFacts(t, tenant, rdGrant, rdReceipt, nil)
	first := storedReceipt(t, f)
	second, err := f.st.LoadReceipt(ctx(t), tenant, rdReceipt)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []verifier.Receipt{first, second, first, second} {
		if err := f.st.RaiseStoredReceiptInvalid(ctx(t), r); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.count(t, securityCount, tenant); n != 2 {
		t.Fatalf("events = %d for two receipts refused twice each; want 2", n)
	}
	for _, id := range []string{receipt1, rdReceipt} {
		if n := f.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'SECURITY_EVENT' AND object_ref = $2`, tenant, id); n != 1 {
			t.Errorf("events naming %s = %d; want 1", id, n)
		}
	}
}
