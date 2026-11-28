package epochport

// LANE-5 (A783, interim, relayed; REQ-VER-001, REQ-SEC-004; INV-12, INV-19): the Outcome request builder reads the subject's epoch through this adapter, with the tenant and the
// principal of the grant and the intent's whole resource reference `<vertical>.<kind>:<id>`. It answers exactly what EpochOf answers, as a 64-bit whole number; a refused subject,
// a list that cannot be relied on and a missing adapter give an error and never an epoch of 1. Identifiers are SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
)

func TestCurrentAnswersWhatEpochOfAnswersForTheGrantsScope(t *testing.T) {
	src := &caseSource{complete: true, cases: []adapters.CaseRecord{epCase("cas_1", "txn_1", "CLOSED", 1), epCase("cas_2", "txn_1", "CLOSED", 2)}}
	a := epAdapter(t, src)
	got, err := a.Current(context.Background(), epTenant, epPrincipal, epKind+":txn_1")
	if err != nil || got != 3 {
		t.Fatalf("got %d, %v; want 3", got, err)
	}
	if len(src.queries) != 1 || src.queries[0].TenantID != epTenant || src.queries[0].PrincipalID != epPrincipal || src.queries[0].TransactionRef != "txn_1" {
		t.Errorf("the case list was asked %+v; want one query for txn_1 in the grant's scope", src.queries)
	}
}

func TestCurrentRefusesWhatEpochOfRefusesAndNeverAnswersOne(t *testing.T) {
	for _, subject := range []string{"", "txn_1", epKind + ":", "fin.other:txn_1", epKind + ":txn_1:x"} {
		src := &caseSource{complete: true}
		got, err := epAdapter(t, src).Current(context.Background(), epTenant, epPrincipal, subject)
		if err == nil || got != 0 || src.calls() != 0 {
			t.Errorf("subject %q: got %d, %v, %d calls; want a refusal and no read", subject, got, err, src.calls())
		}
	}
	got, err := epAdapter(t, &caseSource{complete: false}).Current(context.Background(), epTenant, epPrincipal, epKind+":txn_1")
	if !errors.Is(err, portread.ErrEpochUnknown) || got != 0 {
		t.Errorf("an incomplete list: got %d, %v; want 0 and ErrEpochUnknown", got, err)
	}
}
