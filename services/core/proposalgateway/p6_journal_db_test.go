package proposalgateway

// BEN-39 P6, A1679 on noema#1588 (SR B1, B2, B3; A1518; A1490 D3, D8, (h); EC-E16; INV-30), on a real PostgreSQL with every migration: a refusal after a valid
// agent session is a SECURITY_EVENT the chain admits, and the Record alone answers a refused signature's code; a received proposal's admission is read from its
// correlation; the hold excludes a second request on the same key until it is released, and does not block Receive's own lock; a receipt names its delegation.
// SYNTHETIC data only (AGENT-25).

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestARefusalIsRecordedAndItsSignatureAnsweredFromTheRecord(t *testing.T) {
	w := newDBWorld(t)
	ctx := context.Background()
	e := SecurityEvent{TenantID: "ten_aa", CorrelationID: "corr_SECURITY1", PrincipalKind: "end_user", PrincipalID: "usr_SYNTH01", Kind: "DELEGATION_INVALID", AgentID: "agt_SYNTH01",
		SignatureSHA256: s1, Code: "OUT_OF_SCOPE", At: w.clk.Now()}
	if err := w.j.Security(ctx, e); err != nil {
		t.Fatalf("the Record refused the security event: %v", err)
	}
	if err := w.j.Security(ctx, SecurityEvent{TenantID: "ten_aa", CorrelationID: "corr_SECURITY3", PrincipalKind: "end_user", PrincipalID: "usr_SYNTH01",
		Kind: "SIGNATURE_INVALID", AgentID: "agt_SYNTH01", Code: "SESSION_INVALID", At: w.clk.Now()}); err != nil {
		t.Fatalf("the Record refused a v3 kind naming no signature: %v", err)
	}
	// The signed body's version: a v6-only kind at major 6, a v3 kind at the contract table's version (the declared writer, record/chain writer_versions_test).
	for corr, want := range map[string]string{"corr_SECURITY1": chain.SchemaVersionV6, "corr_SECURITY3": "3.0"} {
		var got string
		if err := w.admin.QueryRow(ctx, `SELECT body->>'schema_version' FROM record_event WHERE correlation_id = $1 AND event_type = 'SECURITY_EVENT'`, corr).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: schema_version %q %v; want %s", corr, got, err, want)
		}
	}
	if code, ok, err := w.j.RefusedSignature(ctx, "ten_aa", s1); err != nil || !ok || code != "OUT_OF_SCOPE" {
		t.Fatalf("the recorded refusal read %q %v %v", code, ok, err)
	}
	for _, q := range [][2]string{{"ten_aa", s2}, {"ten_bb", s1}} { // another signature, another tenant: nothing
		if _, ok, err := w.j.RefusedSignature(ctx, q[0], q[1]); err != nil || ok {
			t.Fatalf("%v: found %v %v", q, ok, err)
		}
	}
	if err := w.j.Security(ctx, SecurityEvent{TenantID: "ten_zz", CorrelationID: "corr_SECURITY2", PrincipalKind: "end_user", PrincipalID: "usr_SYNTH01", Kind: "SIGNATURE_INVALID",
		AgentID: "agt_SYNTH01", SignatureSHA256: s2, Code: "SESSION_INVALID", At: w.clk.Now()}); err == nil {
		t.Fatal("a tenant with no Record login recorded a refusal")
	}
}

func TestTheAdmissionOfAProposalIsReadFromItsCorrelation(t *testing.T) {
	w := newDBWorld(t)
	ctx := context.Background()
	if p, err := w.j.Progress(ctx, "ten_aa", "corr_STUCK1"); err != nil || p.IntentRef != "" || p.Rejected != nil {
		t.Fatalf("a receipt with nothing after it read %+v %v", p, err)
	}
	wf := testpg.EmitterLogin(t, w.admin, w.dsn, "ten_aa", "core-workflows")
	add := func(corr, eventType, ref string, payload map[string]any) {
		t.Helper()
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		tx, err := wf.Begin(cctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.j.Appender.Append(cctx, tx, chain.Event{TenantID: "ten_aa", CorrelationID: corr, WrittenBy: "core-workflows", Actor: chain.StoredKind("end_user") + ":usr_SYNTH01",
			EventType: eventType, ObjectRef: ref, Payload: payload}); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(cctx); err != nil {
			t.Fatal(err)
		}
	}
	add("corr_ADMIT1", eventAdmitted, "int_ADMIT1", map[string]any{"intent_node": "work.move", "intent_id": "int_ADMIT1", "version": 1, "intent_hash": h1})
	add("corr_REJECT1", eventRejected, "int_REJECT1", map[string]any{"reason_codes": []string{"SLOT_INVALID"}})
	if p, err := w.j.Progress(ctx, "ten_aa", "corr_ADMIT1"); err != nil || p.IntentRef != "int_ADMIT1@1" {
		t.Fatalf("an admitted proposal read %+v %v", p, err)
	}
	if p, err := w.j.Progress(ctx, "ten_aa", "corr_REJECT1"); err != nil || !slices.Equal(p.Rejected, []string{"SLOT_INVALID"}) {
		t.Fatalf("a refused proposal read %+v %v", p, err)
	}
	if p, err := w.j.Progress(ctx, "ten_bb", "corr_ADMIT1"); err != nil || p.IntentRef != "" {
		t.Fatalf("another tenant read %+v %v", p, err)
	}
}

func TestTheHoldExcludesASecondRequestUntilReleased(t *testing.T) {
	w := newDBWorld(t)
	ctx := context.Background()
	held, err := w.j.Hold(ctx, "ten_aa", "ten_aa|usr_SYNTH01|agt_SYNTH01|"+rq1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.j.Hold(ctx, "ten_aa", "ten_aa|usr_SYNTH01|agt_SYNTH01|"+rq1); !errors.Is(err, ErrInFlight) {
		t.Fatalf("a second hold of the same key: %v; want ErrInFlight", err)
	}
	// The holder's own receipt, on the hold's connection (A1727), is not blocked by its hold (a different lock from Receive's transaction lock).
	got, err := held.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_FIRST1", h1, s1))
	if err != nil || got.DelegationRef != "dlg_SYNTH01" {
		t.Fatalf("the holder's receipt %+v %v; want it received under its delegation", got, err)
	}
	if found, err := w.j.Find(ctx, "ten_aa", "usr_SYNTH01", "agt_SYNTH01", "prp_FIRST1"); err != nil || found.DelegationRef != "dlg_SYNTH01" {
		t.Fatalf("the status read %+v %v; want the delegation it was received under", found, err)
	}
	held.Release()
	held.Release() // idempotent
	if _, err := held.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq2, "prp_LATE01", h2, s2)); err == nil {
		t.Fatal("a receipt was made under a released hold")
	}
	again, err := w.j.Hold(ctx, "ten_aa", "ten_aa|usr_SYNTH01|agt_SYNTH01|"+rq1)
	if err != nil {
		t.Fatalf("the key after release: %v", err)
	}
	if _, err := again.Receive(ctx, received("ten_bb", "usr_SYNTH01", "agt_SYNTH01", rq2, "prp_OTHER2", h2, s2)); err == nil {
		t.Fatal("a hold of ten_aa wrote for ten_bb (INV-12)")
	}
	again.Release()
}
