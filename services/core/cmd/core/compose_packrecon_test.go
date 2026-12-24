package main

// UND-GW1, A1364 (REQ-RES-001, REQ-RES-002; INV-16, INV-19; AGENT-16): the second pack's reconciliation of the pending contact, run through the real rule set on main. Three outcomes:
// the intended effect is absent and the new contact is verified (REJECTED_CONFIRMED, which T10 goes on with); absent and not verified (INSUFFICIENT_EVIDENCE, which the pack maps to an
// escalation reason, so no write); applied (SUCCESS_CONFIRMED). The certainty table is the first pack's own. SYNTHETIC.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

func profileEvidence(updated, verified string) []reconcile.Evidence {
	f := map[string]predicate.Value{"contact_updated": predicate.Enum(updated), "state": predicate.Enum("ACTIVE"), "current_channel_kind": predicate.Enum("EMAIL")}
	if verified != "" {
		f["new_contact_verified"] = predicate.Enum(verified)
	}
	return []reconcile.Evidence{{ID: "ev_1", Source: "acct.src.profile_system", Entity: "profile", Status: reconcile.Known, EffectiveAt: 1000, Required: true, Fields: f}}
}

func TestTheSecondPacksPendingContactIsClassifiedByThreeOutcomes(t *testing.T) {
	p, err := loadPackParts(realSet(t), "acct@1", testPackLimits, nil)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name              string
		updated, verified string
		want              reconcile.Classification
	}{
		{"absent and verified", "NO", "YES", reconcile.RejectedConfirmed},
		{"absent and not verified", "NO", "NO", reconcile.InsufficientEvidence},
		{"absent and no verification read", "NO", "", reconcile.InsufficientEvidence},
		{"applied", "YES", "YES", reconcile.SuccessConfirmed},
	}
	for _, c := range cases {
		res, err := reconcile.Reconcile(p.RuleSet, profileEvidence(c.updated, c.verified), 2000)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if res.Classification != c.want {
			t.Errorf("%s: the classification is %s, want %s", c.name, res.Classification, c.want)
		}
	}
}

func TestTheSecondPacksOwnershipFailureEscalatesWithItsOwnReasonAndTheRejectedStateGoesOn(t *testing.T) {
	p, err := loadPackParts(realSet(t), "acct@1", testPackLimits, nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for path, raw := range p.Limits {
		if !strings.HasSuffix(path, "trust_limits.json") {
			continue // the governed-write limits (A1372) are another file
		}
		seen++
		if !strings.Contains(string(raw), `"INSUFFICIENT_EVIDENCE", "reason_code": "acct.reason.ownership_not_verified"`) {
			t.Errorf("%s does not map INSUFFICIENT_EVIDENCE to the ownership reason", path)
		}
		if strings.Contains(string(raw), "REJECTED_CONFIRMED") {
			t.Errorf("%s maps the settled state to an escalation", path)
		}
	}
	if seen != 1 {
		t.Fatalf("the pack carries %d trust limits files, want one", seen)
	}
}
