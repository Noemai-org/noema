package main

// INP-01 slice 6 (REQ-INP-004, EC-C03; INV-12, AGENT-13): the process builds, for each tenant with an orchestrator login, the resolver of the open investigation a follow-up is bound to: the intent
// store's reader, the state of the investigation row and the Interpreter's Record recorder for a denial. A tenant with no login has no resolver and no other tenant's stands in. These tests run in
// CI only (they need the real stack, as the other tests of the Understanding half do).

import (
	"errors"
	"net/http"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/resume"
)

func undSession(tenant, principal string) understanding.Session {
	return understanding.Session{PrincipalID: principal, TenantID: tenant, AuthnRef: authnRefOf(apiKid, principal, apiEpoch.Unix()), PrincipalType: "end_user", AssertedBy: "enterprise_idp"}
}

func TestTheFollowUpResolverOfATenantIsWholeAndAnUnknownTenantHasNone(t *testing.T) {
	u := newUndWorld(t, nil)
	r, err := u.parts.ResumeResolver("ten_aa")
	if err != nil {
		t.Fatalf("no resolver for a tenant with a login: %v", err)
	}
	// A resolver that lacks a part is a configuration error before anything is read; a whole one answers a reference that is not an investigation with ErrNotFound.
	if _, err := r.Open(t.Context(), undSession("ten_aa", "usr_88213"), "customer:usr_88213", "not-a-reference"); !errors.Is(err, resume.ErrNotFound) {
		t.Fatalf("a whole resolver answered %v; want ErrNotFound", err)
	}
	if _, err := u.parts.ResumeResolver("ten_zz"); !errors.Is(err, ErrNoInterpreterForTenant) {
		t.Fatalf("an unknown tenant: %v; want ErrNoInterpreterForTenant, with no fallback", err)
	}
}

func TestAFollowUpOnAnotherPrincipalsInvestigationIsNotFoundAndRecordsASecurityEvent(t *testing.T) {
	u := newUndWorld(t, nil)
	if code := u.as(t, session.RoleCustomer, "ten_aa", "usr_88213"); code != http.StatusNoContent || u.probe.err != nil {
		t.Fatalf("the first turn: %d, %v", code, u.probe.err)
	}
	r, err := u.parts.ResumeResolver("ten_aa")
	if err != nil {
		t.Fatal(err)
	}
	before := u.events(t, "ten_aa", "SECURITY_EVENT")
	if _, err := r.Open(t.Context(), undSession("ten_aa", "usr_99999"), "customer:usr_99999", "inv_"+undCorr[len("corr_"):]); !errors.Is(err, resume.ErrNotFound) {
		t.Fatalf("another principal's follow-up: %v; want ErrNotFound", err)
	}
	if got := u.events(t, "ten_aa", "SECURITY_EVENT"); got != before+1 {
		t.Errorf("%d SECURITY_EVENT rows; want %d: the denial is recorded", got, before+1)
	}
	if got := u.events(t, "ten_bb", "SECURITY_EVENT"); got != 0 {
		t.Errorf("another tenant holds %d SECURITY_EVENT rows; want none", got)
	}
}
