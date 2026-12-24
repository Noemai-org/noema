package store_test

// OBS-06 · A1790(a) (interim, relayed; REQ-SEC-005, REQ-AUD-006, REQ-OBS-001, REQ-VER-001; INV-04, INV-12, AGENT-21): the real path, no fake between the stored receipt and the Record. A receipt
// stored through receipt_insert is tampered with afterwards (as a superuser would, with the immutability triggers off); the real signature checker finds it INVALID; the real request source
// refuses it, however often it is asked, and the Record holds ONE SECURITY_EVENT SIGNATURE_INVALID for it, on a chain that verifies. A receipt that was not tampered with raises nothing.
// All data is SYNTHETIC. The in-database signing check of the Record (pgsodium) is the CI database's; the sandbox shim accepts every signature, so what refuses here is the Ed25519 checker.

import (
	"context"
	"crypto/ed25519"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/receiptsig"
	"github.com/Noemai-org/noema/services/core/outcome/request"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

type fixtureKeys struct{ f *flow }

func (k fixtureKeys) Lookup(_ context.Context, keyID string) (receiptsig.PublicKey, bool, error) {
	if keyID != k.f.key.ID {
		return receiptsig.PublicKey{}, false, nil
	}
	return receiptsig.PublicKey{Key: k.f.key.Priv.Public().(ed25519.PublicKey), Status: receiptsig.Active}, true, nil
}

type packFake struct{}

func (packFake) For(context.Context, string, string) (request.Outcome, error) {
	return request.Outcome{
		Definition:      request.Definition{OutcomeID: defn, SuccessPredicate: "exists(case where case.subject == subject_resource)", SettleWindowSeconds: 30},
		SubjectVariable: "subject_resource",
		Bindings:        map[string]request.Source{"subject_resource": {Kind: request.FromIntentID}},
		Capability:      request.Capability{ID: rdCap, RetrySafety: "QUERYABLE_BY_KEY"},
	}, nil
}

type idFake struct{}

func (idFake) ID(string) (string, error) { return "vrf_real01", nil }

func realSource(t *testing.T, f *flow) request.GrantRequests {
	t.Helper()
	return request.GrantRequests{Reader: store.Reader{Pool: f.outcome(t)}, Signatures: receiptsig.Checker{Keys: fixtureKeys{f}}, Outcomes: packFake{}, IDs: idFake{}, Alarm: f.st}
}

// tamper changes a stored receipt's column after it was written, with the triggers off for this one connection, as only a superuser could.
func tamper(t *testing.T, f *flow, receiptID string) {
	t.Helper()
	tamperSet(t, f, receiptID, `raw_status = 'HTTP_500'`)
}

// tamperSet is tamper with the column to change named by the caller (SYNTHETIC test data only).
func tamperSet(t *testing.T, f *flow, receiptID, set string) {
	t.Helper()
	c, err := f.admin.Acquire(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Release()
	for _, q := range []string{`SET session_replication_role = replica`, `UPDATE execution_receipt SET ` + set + ` WHERE receipt_id = '` + receiptID + `'`, `SET session_replication_role = origin`} {
		if _, err := c.Exec(ctx(t), q); err != nil {
			t.Fatalf("tamper: %v", err)
		}
	}
}

func TestATamperedStoredReceiptIsRefusedAndRaisesOneEventThroughTheRealPath(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	f.seedFacts(t, tenant, rdGrant, rdReceipt, nil)
	src := realSource(t, f)

	// A receipt that was not tampered with is accepted and raises nothing.
	if _, err := src.For(ctx(t), tenant, rdGrant); err != nil {
		t.Fatalf("an untouched receipt: %v", err)
	}
	if n := f.count(t, securityCount, tenant); n != 0 {
		t.Fatalf("an untouched receipt raised %d events", n)
	}

	tamper(t, f, rdReceipt)
	for i := 0; i < 3; i++ {
		got, err := src.For(ctx(t), tenant, rdGrant)
		if !errors.Is(err, request.ErrReceiptNotVerified) || got.ReceiptID != "" {
			t.Fatalf("call %d: got (%+v, %v); want ErrReceiptNotVerified and no request", i, got, err)
		}
	}
	if n := f.count(t, securityCount, tenant); n != 1 {
		t.Fatalf("SIGNATURE_INVALID events = %d after three refusals of one tampered receipt; want 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'SECURITY_EVENT' AND object_ref = $2 AND payload->>'cause' = $3`, tenant, rdReceipt, request.CauseStoredReceiptFailedReverification); n != 1 {
		t.Fatalf("events naming the receipt and the cause = %d; want 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM outcome_verdict`); n != 0 {
		t.Fatalf("a verdict was written for a refused receipt: %d", n)
	}
	f.verifyChain(t)
}

// REQ-SEC-005, INV-04 (SR condition 1 of noema#1636): the receipt's logical_action column is covered by its signature, so changing it after the write is a forgery that is refused AND raises
// the event once, through the real checker, reader and store; it is not left silent behind a mismatch with the capability.
func TestATamperedLogicalActionOfAStoredReceiptRaisesOneEventThroughTheRealPath(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	f.seedFacts(t, tenant, rdGrant, rdReceipt, nil)
	src := realSource(t, f)
	tamperSet(t, f, rdReceipt, `logical_action = 'another.capability'`)
	for i := 0; i < 2; i++ {
		got, err := src.For(ctx(t), tenant, rdGrant)
		if !errors.Is(err, request.ErrReceiptNotVerified) || got.ReceiptID != "" {
			t.Fatalf("call %d: got (%+v, %v); want ErrReceiptNotVerified and no request", i, got, err)
		}
	}
	if n := f.count(t, securityCount, tenant); n != 1 {
		t.Fatalf("SIGNATURE_INVALID events = %d after two refusals of a receipt whose logical_action was changed; want 1", n)
	}
	f.verifyChain(t)
}
