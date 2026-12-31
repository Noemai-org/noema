package investigations_test

// BEN-39 P6b (A161 for Mode 2; A1490 D3; INV-12; SYNTHETIC): an investigation of a proposal is made only for the Record's PROPOSAL_RECEIVED of the session's
// tenant and principal and the request's correlation; the Mode 1 confirmation still takes an INPUT_RECEIVED only, so neither door opens for the other's event.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
)

func TestConfirmProposalWithTakesTheRecordedProposalOnly(t *testing.T) {
	good := investigations.Recorded{EventType: "PROPOSAL_RECEIVED", TenantID: tenantA, PrincipalID: "usr_01", CorrelationID: "corr_AA11"}
	ask := func(r investigations.Recorded, err error) error {
		return investigations.ConfirmProposalWith(fakeLookup{r: r, err: err}).Confirm(ctx(t), sessA, "recev_AA11", "corr_AA11")
	}
	if err := ask(good, nil); err != nil {
		t.Fatalf("a matching proposal: %v", err)
	}
	for name, mutate := range map[string]func(r *investigations.Recorded){
		"an INPUT_RECEIVED":   func(r *investigations.Recorded) { r.EventType = "INPUT_RECEIVED" },
		"a deduplication":     func(r *investigations.Recorded) { r.EventType = "PROPOSAL_DEDUPLICATED" },
		"another tenant":      func(r *investigations.Recorded) { r.TenantID = tenantB },
		"another principal":   func(r *investigations.Recorded) { r.PrincipalID = "usr_02" },
		"no principal":        func(r *investigations.Recorded) { r.PrincipalID = "" },
		"another correlation": func(r *investigations.Recorded) { r.CorrelationID = "corr_BB22" },
	} {
		r := good
		mutate(&r)
		if err := ask(r, nil); !errors.Is(err, investigations.ErrNoRecordedInput) {
			t.Errorf("%s: %v; want ErrNoRecordedInput", name, err)
		}
	}
	if err := ask(good, errors.New("SYNTHETIC: down")); !errors.Is(err, investigations.ErrNoRecordedInput) {
		t.Errorf("a lookup failure: %v", err)
	}
	if err := investigations.ConfirmWith(fakeLookup{r: good}).Confirm(ctx(t), sessA, "recev_AA11", "corr_AA11"); !errors.Is(err, investigations.ErrNoRecordedInput) {
		t.Errorf("the Mode 1 confirmation took a proposal: %v", err)
	}
}
