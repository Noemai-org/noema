package approval_test

// TRU-RELEASE-2c, A2135 (REQ-TRU-009, REQ-TRU-017; INV-12): an approval token whose subject holds a colon is refused by the verifier: such an approver cannot approve, and so cannot be an approver that cannot be
// suspended (the colon is the actor separator). The route and the store refuse it again behind this. SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/approval"
)

func TestAnApprovalTokenForAColonSubjectIsRefused(t *testing.T) {
	key := newKey(t)
	v := verifier(t, key)
	for _, sub := range []string{"apr:1", ":", "approver:apr_1"} {
		c := goodClaims()
		c["sub"] = sub
		ap, err := v.Verify(mint(t, key, goodHeader(), c))
		if !errors.Is(err, approval.ErrInvalid) || ap.SubjectID != "" {
			t.Errorf("%q: %+v %v", sub, ap, err)
		}
		if len(sub) > 3 && err != nil && strings.Contains(err.Error(), sub) {
			t.Errorf("the error holds the subject: %v", err)
		}
	}
	if _, err := v.Verify(mint(t, key, goodHeader(), goodClaims())); err != nil {
		t.Fatalf("a subject with no colon: %v", err)
	}
}
