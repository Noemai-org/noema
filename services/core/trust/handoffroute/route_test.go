package handoffroute_test

// TRU-14 (R29 of 2 Jan 2027, O5; REQ-TRU-010, REQ-TRU-017; INV-01, INV-12; SYNTHETIC): a handoff has an authorised recipient when the tenant's pack names a role for it and at least one active
// principal of the tenant holds that role. If not, the result is a REFUSE with NO_AUTHORITY_ROUTE. The default is the Steward's, and the Founder can change it.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/handoffroute"
)

type dir struct {
	role    string
	named   bool
	holders int
	err     error
	asked   []string
}

func (d *dir) RoleFor(_ context.Context, tenant, handoff string) (string, bool, error) {
	d.asked = append(d.asked, "role:"+tenant+":"+handoff)
	return d.role, d.named, d.err
}
func (d *dir) ActiveHolders(_ context.Context, tenant, role string) (int, error) {
	d.asked = append(d.asked, "holders:"+tenant+":"+role)
	return d.holders, d.err
}

func TestARoleWithAnActiveHolderIsAnAuthorisedRoute(t *testing.T) {
	r, err := handoffroute.Check(context.Background(), &dir{role: "reviewer", named: true, holders: 1}, "ten_aa", "h1")
	if err != nil || !r.Authorised || r.Reason != "" || r.Role != "reviewer" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestNoRoleNamedOrNoActiveHolderIsARefuseWithNoAuthorityRoute(t *testing.T) {
	for name, d := range map[string]*dir{"no role named": {named: false, holders: 5}, "an empty role": {role: "", named: true, holders: 5}, "no holder": {role: "reviewer", named: true, holders: 0},
		"a negative count": {role: "reviewer", named: true, holders: -1}} {
		r, err := handoffroute.Check(context.Background(), d, "ten_aa", "h1")
		if err != nil || r.Authorised || r.Reason != "NO_AUTHORITY_ROUTE" || handoffroute.ReasonNoAuthorityRoute != "NO_AUTHORITY_ROUTE" {
			t.Errorf("%s: %+v %v, want a REFUSE with NO_AUTHORITY_ROUTE", name, r, err)
		}
	}
}

// A directory that cannot answer is a fault, never a guess in either direction.
func TestADirectoryFaultIsAnErrorAndNeverAnAuthorisedRoute(t *testing.T) {
	boom := errors.New("down")
	r, err := handoffroute.Check(context.Background(), &dir{role: "reviewer", named: true, holders: 3, err: boom}, "ten_aa", "h1")
	if !errors.Is(err, boom) || r.Authorised {
		t.Fatalf("%+v %v", r, err)
	}
}

// The holders are asked for the tenant's own role only; no role means the holders are not asked.
func TestTheHoldersAreAskedForTheNamedRoleOfTheTenant(t *testing.T) {
	d := &dir{named: false}
	_, _ = handoffroute.Check(context.Background(), d, "ten_aa", "h1")
	if len(d.asked) != 1 {
		t.Errorf("asked %v, want only the role lookup", d.asked)
	}
	d = &dir{role: "reviewer", named: true, holders: 1}
	_, _ = handoffroute.Check(context.Background(), d, "ten_aa", "h1")
	if len(d.asked) != 2 || d.asked[1] != "holders:ten_aa:reviewer" {
		t.Errorf("asked %v", d.asked)
	}
	if _, err := handoffroute.Check(context.Background(), d, "", "h1"); err == nil {
		t.Error("a request with no tenant was answered")
	}
}
