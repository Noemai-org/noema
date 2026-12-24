package store_test

// A1181, A1156 (Outcome's verdict reader by correlation, scoped to the tenant; REQ-VER-001, REQ-SEC-004; INV-04, INV-12). The reader returns the verdicts the tenant's Outcome login stored for one
// correlation, oldest first, and never a row of another tenant; a correlation with none is an empty list, never an error. These tests need the pgsodium database and run in CI only. All rows are
// SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

func TestTheVerdictsOfACorrelationAreReadByThatCorrelationForTheTenantOnly(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	res, err := f.v.Verify(ctx(t), f.req)
	if err != nil || res.Verdict != verifier.Achieved {
		t.Fatalf("%+v %v", res, err)
	}
	got, err := f.st.VerdictsByCorrelation(ctx(t), tenant, corr)
	if err != nil || len(got) != 1 || got[0].VerdictID != res.VerdictID || got[0].Verdict != verifier.Achieved || got[0].ReceiptID != receipt1 {
		t.Fatalf("VerdictsByCorrelation = %+v, %v; want the one ACHIEVED verdict %s of receipt %s", got, err, res.VerdictID, receipt1)
	}
	if other, err := f.st.VerdictsByCorrelation(ctx(t), "ten_bb", corr); err != nil || len(other) != 0 {
		t.Fatalf("another tenant read %+v, %v under the correlation of %s", other, err, tenant)
	}
	if none, err := f.st.VerdictsByCorrelation(ctx(t), tenant, "corr_nothing1"); err != nil || len(none) != 0 {
		t.Fatalf("a correlation with no verdict: %+v, %v; want an empty list", none, err)
	}
}

func TestTheVerdictReaderRefusesAMalformedRequestAndACallWithNoDeadline(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	if _, err := f.st.VerdictsByCorrelation(ctx(t), tenant, "not a correlation"); !errors.Is(err, store.ErrRequest) {
		t.Fatalf("a malformed correlation: %v; want ErrRequest", err)
	}
	if _, err := f.st.VerdictsByCorrelation(ctx(t), "", corr); !errors.Is(err, store.ErrRequest) {
		t.Fatalf("no tenant: %v; want ErrRequest", err)
	}
	if _, err := f.st.VerdictsByCorrelation(context.Background(), tenant, corr); err == nil {
		t.Fatal("a call with no deadline was served")
	}
}
