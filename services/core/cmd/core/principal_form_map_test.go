package main

// TRU-RELEASE-2 (REQ-TRU-017, REQ-AUD-001; INV-12; A761, A1836): a principal id outside the one grammar (platform/principalid) is refused by the route explicitly (the same 403 and counted outcome as a colon),
// never reported as an outage (503). The store's typed refusal maps to the route's. SYNTHETIC.

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
)

func TestAPrincipalOutsideTheOneFormatIsTheRoutesPrincipalFormRefusalNotAnOutage(t *testing.T) {
	for name, in := range map[string]error{
		"outside the grammar": fmt.Errorf("answer: %w", trustpg2.ErrPrincipalForm),
		"a colon":             fmt.Errorf("answer: %w", trustpg2.ErrPrincipalColon),
	} {
		if got := mapConfirmationError(in); !errors.Is(got, ErrConfirmationPrincipalForm) {
			t.Errorf("%s: mapped to %v, want ErrConfirmationPrincipalForm", name, got)
		}
	}
	// any other form error is not this refusal
	if got := mapConfirmationError(fmt.Errorf("answer: %w", trustpg2.ErrRequestForm)); errors.Is(got, ErrConfirmationPrincipalForm) {
		t.Errorf("a plain form error was mapped to the principal-form refusal: %v", got)
	}
}
