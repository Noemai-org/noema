package oidcidp_test

// TRU-RELEASE-2c, A2135 (REQ-SEC-001, REQ-TRU-017; INV-12): the adapter to the enterprise's provider refuses a verified token whose subject holds a colon with the typed PrincipalFormError, so the edge
// can record it, and the standing question about such a principal is refused: it can neither sign in nor be approved as in force. SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/principalid"
)

func TestAColonSubjectIsRefusedWithTheTypedReason(t *testing.T) {
	r := newRig(t, options{})
	for _, sub := range []string{"usr:1", "a:b", ":"} {
		p, err := r.authenticate(r.p.Mint(r.token(sub, tenantA, "grp-approvers")))
		var pf *session.PrincipalFormError
		if err == nil || !errors.As(err, &pf) || !errors.Is(err, session.ErrInvalid) || p != (session.Principal{}) {
			t.Fatalf("%q: %+v %v", sub, p, err)
		}
		if pf.TenantID != tenantA || pf.Reason != session.PrincipalRefusalColon || pf.IDDigest != principalid.Digest(sub) || !strings.HasPrefix(pf.AuthnRef, "ses_") || pf.Expires.IsZero() {
			t.Errorf("%q: %+v", sub, pf)
		}
		if len(sub) > 3 && strings.Contains(err.Error(), sub) {
			t.Errorf("the error holds the id: %v", err)
		}
	}
	// another form the Record cannot carry is the form reason, not the colon one
	_, err := r.authenticate(r.p.Mint(r.token("a b", tenantA, "grp-approvers")))
	var pf *session.PrincipalFormError
	if !errors.As(err, &pf) || pf.Reason != session.PrincipalRefusalForm {
		t.Fatalf("a space: %v", err)
	}
}

func TestAColonPrincipalIsNeverInForceAndNeverAskedAbout(t *testing.T) {
	r := newRig(t, options{})
	for _, id := range []string{"usr:1", ":", "a:b"} {
		if in, err := r.a.InForce(context.Background(), tenantA, id); in || err != nil {
			t.Fatalf("%q: in force %v, %v", id, in, err)
		}
	}
	if q := r.p.Questions(); len(q) != 0 {
		t.Fatalf("the provider was asked %d questions about principals it cannot name", len(q))
	}
}
