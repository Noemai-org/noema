package anchorcorrect_test

// REC-07 / REQ-AUD-007 (A2301 to A2306; the 27 Dec ruling on the operator action; PERD 32.4; INV-11, INV-12, INV-21): the Recorder of a correction a person's own token authorised, on a real PostgreSQL. The
// token's once-only ID is spent in the SAME transaction as the Record event (the control plane's rule for a release, A2268), so a replay appends nothing, a refused append spends nothing, and the event
// comes before the object is stored. SYNTHETIC tenants, persons and keys.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchorcorrect"
)

func (w *pgWorld) spent(t *testing.T, tenantID string) (n int, by string) {
	t.Helper()
	if err := w.admin.QueryRow(tctx(t), `SELECT count(*), COALESCE(max(spent_by), '') FROM operator_token_spent WHERE tenant_id = $1`, tenantID).Scan(&n, &by); err != nil {
		t.Fatal(err)
	}
	return n, by
}

func (w *pgWorld) person() anchorcorrect.PersonRecorder {
	return anchorcorrect.PersonRecorder{Writer: w.writer, Clock: clock.NewManual(time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC))}
}

func TestAPersonsCorrectionSpendsTheTokenAndAppendsTheEventInOneTransaction(t *testing.T) {
	w := newPGWorld(t)
	doc := document()
	if err := w.person().RecordCorrectionSpending(tctx(t), operator(), doc, "jti_0001"); err != nil {
		t.Fatal(err)
	}
	if n, by := w.spent(t, tenant); n != 1 || by != "operator:usr_op1" {
		t.Fatalf("spent %d by %q, want one by operator:usr_op1", n, by)
	}
	ev := w.events(t, tenant)
	if len(ev) != 1 || ev[0].Kind != "ANCHOR_CORRECTED" || ev[0].WrittenBy != "admin" || ev[0].Actor != "admin:usr_op1" || ev[0].ObjectRef != refOf(doc) {
		t.Fatalf("events %+v, want one ANCHOR_CORRECTED by admin:usr_op1", ev)
	}
}

func TestAReplayedTokenAppendsNothingAndIsToldApart(t *testing.T) {
	w := newPGWorld(t)
	doc := document()
	if err := w.person().RecordCorrectionSpending(tctx(t), operator(), doc, "jti_0001"); err != nil {
		t.Fatal(err)
	}
	err := w.person().RecordCorrectionSpending(tctx(t), operator(), doc, "jti_0001")
	if !errors.Is(err, anchorcorrect.ErrTokenReplayed) {
		t.Fatalf("a replay: %v, want ErrTokenReplayed", err)
	}
	if n, _ := w.spent(t, tenant); n != 1 {
		t.Fatalf("%d spent rows after a replay, want 1", n)
	}
	if ev := w.events(t, tenant); len(ev) != 1 {
		t.Fatalf("%d events after a replay, want 1: the replay appended", len(ev))
	}
}

func TestARefusedAppendSpendsNoToken(t *testing.T) {
	w := newPGWorld(t)
	w.fail.set(true)
	if err := w.person().RecordCorrectionSpending(tctx(t), operator(), document(), "jti_0001"); err == nil {
		t.Fatal("the append was refused and the call said nothing")
	}
	if n, _ := w.spent(t, tenant); n != 0 {
		t.Fatalf("%d tokens spent by a call that recorded nothing", n)
	}
	w.fail.set(false)
	if err := w.person().RecordCorrectionSpending(tctx(t), operator(), document(), "jti_0001"); err != nil {
		t.Fatalf("the same token after a refused append: %v: it must still be usable", err)
	}
}

func TestAnotherTenantsDocumentSpendsNothingAndAppendsNothing(t *testing.T) {
	w := newPGWorld(t)
	other := document()
	other.TenantID = otherTenant
	if err := w.person().RecordCorrectionSpending(tctx(t), operator(), other, "jti_0001"); err == nil {
		t.Fatal("a document of another tenant was recorded for this operator")
	}
	for _, id := range []string{tenant, otherTenant} {
		if n, _ := w.spent(t, id); n != 0 {
			t.Errorf("%s: %d spent", id, n)
		}
		if ev := w.events(t, id); len(ev) != 0 {
			t.Errorf("%s: %d events", id, len(ev))
		}
	}
}

func TestATokenIDThatIsNotTheStoredShapeIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	w := newPGWorld(t)
	for _, id := range []string{"", " jti", "jti 1", "j\n1", string(make([]byte, 200))} {
		if err := w.person().RecordCorrectionSpending(tctx(t), operator(), document(), id); err == nil {
			t.Errorf("token id %q accepted", id)
		}
	}
	if n, _ := w.spent(t, tenant); n != 0 {
		t.Fatalf("%d spent", n)
	}
	if ev := w.events(t, tenant); len(ev) != 0 {
		t.Fatalf("%d events", len(ev))
	}
}

func TestAPersonRecorderWithoutItsPartsRefuses(t *testing.T) {
	w := newPGWorld(t)
	if err := (anchorcorrect.PersonRecorder{Writer: w.writer}).RecordCorrectionSpending(tctx(t), operator(), document(), "jti_0001"); err == nil {
		t.Fatal("a recorder with no clock recorded")
	}
	if ev := w.events(t, tenant); len(ev) != 0 {
		t.Fatalf("%d events", len(ev))
	}
}

func TestAPersonsEventIsTheEventOfTheCertificatesRecorder(t *testing.T) { // the two writers make one event: the verifier's Holds reads the same members
	a, b := newPGWorld(t), newPGWorld(t)
	doc := document()
	if err := a.writer.RecordCorrection(tctx(t), operator(), doc); err != nil {
		t.Fatal(err)
	}
	if err := b.person().RecordCorrectionSpending(tctx(t), operator(), doc, "jti_0001"); err != nil {
		t.Fatal(err)
	}
	ea, eb := a.events(t, tenant), b.events(t, tenant)
	if len(ea) != 1 || len(eb) != 1 || ea[0] != eb[0] {
		t.Fatalf("%+v vs %+v", ea, eb)
	}
}
