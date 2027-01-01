package connection_test

// PGE-02 (REQ-PGE-003; design v3.3 sections 2.3, 2.4, 8.3 and 8.6; tests E8, E26 and the connect rules). SYNTHETIC values only.
// The rules are pure: the clock, the freshness age and the enterprise ceiling are passed in, so no limit lives in the code (AGENT-16).

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/personpage/connection"
)

var t0 = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

func offer() connection.Offer {
	return connection.Offer{
		Look:      []string{"look_orders", "look_profile"},
		Change:    []string{"change_orders"},
		Sensitive: []string{"sensitive_pay"},
	}
}

func ceiling() connection.Ceiling {
	return connection.Ceiling{Allowed: []string{"look_orders", "look_profile", "change_orders", "sensitive_pay"}}
}

func connected(t *testing.T, c connection.Choice) connection.Connection {
	t.Helper()
	got, _, err := connection.Connect("work.connection:C1", "work.person:P1", offer(), c, ceiling(), t0)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	return got
}

func TestNothingIsSwitchedOnUntilThePersonChooses(t *testing.T) { // design 8.3
	c := connected(t, connection.Choice{})
	if len(c.Grants.Look)+len(c.Grants.Change)+len(c.Grants.Sensitive) != 0 {
		t.Fatalf("an empty choice granted %+v", c.Grants)
	}
	if c.State != connection.StateActive || c.Version != 1 {
		t.Fatalf("state %s version %d", c.State, c.Version)
	}
}

func TestAChoiceOutsideTheOfferIsRefused(t *testing.T) {
	_, _, err := connection.Connect("work.connection:C1", "work.person:P1", offer(), connection.Choice{Look: []string{"look_everything"}}, ceiling(), t0)
	if !errors.Is(err, connection.ErrNotOffered) {
		t.Fatalf("got %v", err)
	}
}

func TestAChoiceAboveTheEnterpriseCeilingIsRefused(t *testing.T) {
	low := connection.Ceiling{Allowed: []string{"look_orders"}}
	_, _, err := connection.Connect("work.connection:C1", "work.person:P1", offer(), connection.Choice{Change: []string{"change_orders"}}, low, t0)
	if !errors.Is(err, connection.ErrAboveCeiling) {
		t.Fatalf("got %v", err)
	}
}

func TestTheChoiceCannotCarryDelegation(t *testing.T) { // R12: the type has no delegation member; an unknown choice id is refused
	_, _, err := connection.Connect("work.connection:C1", "work.person:P1", offer(), connection.Choice{Change: []string{"delegate_everything"}}, ceiling(), t0)
	if !errors.Is(err, connection.ErrNotOffered) {
		t.Fatalf("got %v", err)
	}
}

func TestTheConnectionRecordsWhoWhatBeforeAndAfter(t *testing.T) {
	_, ch, err := connection.Connect("work.connection:C1", "work.person:P1", offer(), connection.Choice{Look: []string{"look_orders"}}, ceiling(), t0)
	if err != nil {
		t.Fatal(err)
	}
	if ch.Who != "work.person:P1" || ch.What != connection.WhatConnected || ch.Before != "" || ch.After == "" || !ch.At.Equal(t0) {
		t.Fatalf("change %+v", ch)
	}
}

func TestThePersonCanPauseAndResumeTheirOwnPauseWithAFreshProofBoundToTheAction(t *testing.T) {
	c := connected(t, connection.Choice{Look: []string{"look_orders"}})
	p, _, err := c.Pause(connection.ByPerson, t0)
	if err != nil || p.State != connection.StatePausedByYou {
		t.Fatalf("pause: %v %s", err, p.State)
	}
	proof := connection.Proof{Ref: "work.proof:X1", Action: connection.ActionResume, Connection: c.Ref, IssuedAt: t0}
	r, _, err := p.Resume(connection.ByPerson, proof, t0.Add(time.Minute), 5*time.Minute)
	if err != nil || r.State != connection.StateActive {
		t.Fatalf("resume: %v %s", err, r.State)
	}
}

func TestAResumeNeedsAProofBoundToThisActionAndThisConnection(t *testing.T) { // widening or re-enabling needs a fresh sign-in bound to the one action
	c := connected(t, connection.Choice{Look: []string{"look_orders"}})
	p, _, _ := c.Pause(connection.ByPerson, t0)
	cases := map[string]connection.Proof{
		"empty":            {},
		"other action":     {Ref: "work.proof:X1", Action: connection.ActionDisconnect, Connection: c.Ref, IssuedAt: t0},
		"other connection": {Ref: "work.proof:X1", Action: connection.ActionResume, Connection: "work.connection:C2", IssuedAt: t0},
	}
	for name, proof := range cases {
		if _, _, err := p.Resume(connection.ByPerson, proof, t0, time.Minute); !errors.Is(err, connection.ErrProofNotBound) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestAStaleProofIsRefused(t *testing.T) {
	c := connected(t, connection.Choice{})
	p, _, _ := c.Pause(connection.ByPerson, t0)
	proof := connection.Proof{Ref: "work.proof:X1", Action: connection.ActionResume, Connection: c.Ref, IssuedAt: t0}
	if _, _, err := p.Resume(connection.ByPerson, proof, t0.Add(10*time.Minute), 5*time.Minute); !errors.Is(err, connection.ErrProofStale) {
		t.Fatalf("got %v", err)
	}
	if _, _, err := p.Resume(connection.ByPerson, proof, t0.Add(-time.Minute), 5*time.Minute); !errors.Is(err, connection.ErrProofStale) {
		t.Fatalf("a proof from the future: got %v", err)
	}
	if _, _, err := p.Resume(connection.ByPerson, proof, t0, 0); !errors.Is(err, connection.ErrProofStale) {
		t.Fatalf("no configured age must refuse, never default: got %v", err)
	}
}

func TestAnOperatorPauseCannotBeResumedByThePerson(t *testing.T) { // E8
	c := connected(t, connection.Choice{})
	p, _, err := c.Pause(connection.ByOperator, t0)
	if err != nil || p.State != connection.StatePausedByOrganisation {
		t.Fatalf("%v %s", err, p.State)
	}
	proof := connection.Proof{Ref: "work.proof:X1", Action: connection.ActionResume, Connection: c.Ref, IssuedAt: t0}
	if _, _, err := p.Resume(connection.ByPerson, proof, t0, time.Minute); !errors.Is(err, connection.ErrOperatorPause) {
		t.Fatalf("got %v", err)
	}
	if p.PersonCanResume() {
		t.Fatal("the card must say the person cannot resume")
	}
}

func TestThePersonsPauseDoesNotOverwriteAnOperatorPause(t *testing.T) { // E8
	c := connected(t, connection.Choice{})
	p, _, _ := c.Pause(connection.ByOperator, t0)
	q, _, err := p.Pause(connection.ByPerson, t0)
	if err != nil || q.State != connection.StatePausedByOrganisation {
		t.Fatalf("%v %s", err, q.State)
	}
}

func TestAnEnterpriseStopCannotBeResumedByThePerson(t *testing.T) {
	c := connected(t, connection.Choice{})
	s, _, _ := c.Stop(connection.ByOperator, t0)
	if s.State != connection.StateStoppedByOrganisation || s.PersonCanResume() {
		t.Fatalf("%s", s.State)
	}
	proof := connection.Proof{Ref: "work.proof:X1", Action: connection.ActionResume, Connection: c.Ref, IssuedAt: t0}
	if _, _, err := s.Resume(connection.ByPerson, proof, t0, time.Minute); !errors.Is(err, connection.ErrOperatorPause) {
		t.Fatalf("got %v", err)
	}
}

func TestAnUnrecognisedKeyChangeBreaksTheConnectionAndNothingResumesByItself(t *testing.T) { // design 2.3; OD-P-411
	c := connected(t, connection.Choice{Look: []string{"look_orders"}})
	b, _, err := c.KeyChanged(connection.KeyRotationUnrecognised, t0)
	if err != nil || b.State != connection.StateBrokenByKeyChange || b.PersonCanResume() {
		t.Fatalf("%v %s", err, b.State)
	}
	proof := connection.Proof{Ref: "work.proof:X1", Action: connection.ActionResume, Connection: c.Ref, IssuedAt: t0}
	if _, _, err := b.Resume(connection.ByPerson, proof, t0, time.Minute); !errors.Is(err, connection.ErrBrokenByKeyChange) {
		t.Fatalf("got %v", err)
	}
	if _, _, err := b.Resume(connection.ByOperator, proof, t0, time.Minute); !errors.Is(err, connection.ErrBrokenByKeyChange) {
		t.Fatalf("an operator cannot resume it either: got %v", err)
	}
}

func TestAVerifiedRotationKeepsTheConnection(t *testing.T) {
	c := connected(t, connection.Choice{Look: []string{"look_orders"}})
	k, ch, err := c.KeyChanged(connection.KeyRotationVerified, t0)
	if err != nil || k.State != connection.StateActive || k.Version != c.Version {
		t.Fatalf("%v %s v%d", err, k.State, k.Version)
	}
	if ch.What != connection.WhatKeyRotated {
		t.Fatalf("%+v", ch)
	}
}

func TestAlwaysAskMeOnlyNarrows(t *testing.T) { // E26
	c := connected(t, connection.Choice{Change: []string{"change_orders"}})
	a, ch, err := c.AlwaysAskMe(t0)
	if err != nil || !a.AlwaysAsk {
		t.Fatalf("%v", err)
	}
	if a.State != c.State || len(a.Grants.Change) != len(c.Grants.Change) {
		t.Fatalf("it changed more than the flag: %+v", a)
	}
	if ch.What != connection.WhatAlwaysAsk {
		t.Fatalf("%+v", ch)
	}
	// it never switches the enterprise's agent off, even when paused by the organisation
	o, _, _ := c.Pause(connection.ByOperator, t0)
	b, _, err := o.AlwaysAskMe(t0)
	if err != nil || b.State != connection.StatePausedByOrganisation || !b.AlwaysAsk {
		t.Fatalf("%v %s", err, b.State)
	}
}

func TestThereIsNoWayToTurnAlwaysAskMeOffForTheAgent(t *testing.T) {
	c := connected(t, connection.Choice{})
	a, _, _ := c.AlwaysAskMe(t0)
	// widening is Resume or a new Connect; neither clears the flag by itself
	p, _, _ := a.Pause(connection.ByPerson, t0)
	proof := connection.Proof{Ref: "work.proof:X1", Action: connection.ActionResume, Connection: c.Ref, IssuedAt: t0}
	r, _, err := p.Resume(connection.ByPerson, proof, t0, time.Minute)
	if err != nil || !r.AlwaysAsk {
		t.Fatalf("resume cleared Always ask me: %v %+v", err, r)
	}
}

func TestNarrowOnlyRemovesAndVersionsThePermission(t *testing.T) {
	c := connected(t, connection.Choice{Look: []string{"look_orders", "look_profile"}, Change: []string{"change_orders"}})
	n, _, err := c.Narrow(connection.Grants{Look: []string{"look_orders"}}, t0)
	if err != nil || len(n.Grants.Look) != 1 || len(n.Grants.Change) != 0 || n.Version != c.Version+1 {
		t.Fatalf("%v %+v v%d", err, n.Grants, n.Version)
	}
	if _, _, err := c.Narrow(connection.Grants{Look: []string{"look_orders", "look_everything"}}, t0); !errors.Is(err, connection.ErrWouldWiden) {
		t.Fatalf("narrowing to something never granted: got %v", err)
	}
}

func TestNarrowingAnExpiredOrDisconnectedConnectionIsRefused(t *testing.T) {
	c := connected(t, connection.Choice{Look: []string{"look_orders"}})
	d, _, _ := c.Disconnect(t0)
	if _, _, err := d.Narrow(connection.Grants{}, t0); !errors.Is(err, connection.ErrDisconnected) {
		t.Fatalf("got %v", err)
	}
}

func TestDisconnectIsFinalAndRemovesEveryGrant(t *testing.T) {
	c := connected(t, connection.Choice{Look: []string{"look_orders"}, Change: []string{"change_orders"}})
	d, ch, err := c.Disconnect(t0)
	if err != nil || d.State != connection.StateDisconnected || len(d.Grants.Look)+len(d.Grants.Change)+len(d.Grants.Sensitive) != 0 || ch.What != connection.WhatDisconnected {
		t.Fatalf("%v %+v", err, d)
	}
	proof := connection.Proof{Ref: "work.proof:X1", Action: connection.ActionResume, Connection: c.Ref, IssuedAt: t0}
	if _, _, err := d.Resume(connection.ByPerson, proof, t0, time.Minute); !errors.Is(err, connection.ErrDisconnected) {
		t.Fatalf("a disconnected connection resumes only through the connect flow: got %v", err)
	}
}

func TestAnExpiredPermissionStopsActing(t *testing.T) {
	exp := t0.Add(24 * time.Hour)
	c, _, err := connection.Connect("work.connection:C1", "work.person:P1", offer(), connection.Choice{Look: []string{"look_orders"}, ExpiresAt: &exp}, ceiling(), t0)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Effective(t0).Allows("look_orders") || c.Effective(exp).Allows("look_orders") {
		t.Fatal("the grant must end at its expiry")
	}
	past := t0.Add(-time.Hour)
	if _, _, err := connection.Connect("work.connection:C1", "work.person:P1", offer(), connection.Choice{ExpiresAt: &past}, ceiling(), t0); !errors.Is(err, connection.ErrExpiryInPast) {
		t.Fatalf("got %v", err)
	}
}

func TestAPausedConnectionAllowsNothing(t *testing.T) {
	c := connected(t, connection.Choice{Look: []string{"look_orders"}})
	p, _, _ := c.Pause(connection.ByPerson, t0)
	if p.Effective(t0).Allows("look_orders") {
		t.Fatal("a paused connection must allow nothing")
	}
}

func TestExcludedRecordsAreCarried(t *testing.T) {
	c := connected(t, connection.Choice{Look: []string{"look_orders"}, ExcludeRefs: []string{"work.order:O9"}})
	if !c.Effective(t0).Excludes("work.order:O9") {
		t.Fatal("an excluded record must stay excluded")
	}
}

// PGE-02 (noema#2098 review; E8, E26; design v3.4 section 8.3C): an operator pause never overwrites a stronger stop, and setting an expiry or accepting an offer needs a fresh sign-in bound to that one action.

func proofFor(c connection.Connection, a connection.Action) connection.Proof {
	return connection.Proof{Ref: "work.proof:Y1", Action: a, Connection: c.Ref, IssuedAt: t0}
}

func TestAnOperatorPauseDoesNotOverwriteAStrongerState(t *testing.T) { // E8
	base := connected(t, connection.Choice{Look: []string{"look_orders"}})
	stopped, _, _ := base.Stop(connection.ByOperator, t0)
	broken, _, _ := base.KeyChanged(connection.KeyRotationUnrecognised, t0)
	held := base
	held.State = connection.StateHeldForSecurity
	for name, c := range map[string]connection.Connection{"stopped": stopped, "key_broken": broken, "held": held} {
		got, _, err := c.Pause(connection.ByOperator, t0)
		if err != nil || got.State != c.State {
			t.Fatalf("%s: an operator pause changed %s to %s (err %v)", name, c.State, got.State, err)
		}
	}
}

func TestAnOperatorPauseStillReplacesThePersonsOwnPause(t *testing.T) {
	c := connected(t, connection.Choice{})
	p, _, _ := c.Pause(connection.ByPerson, t0)
	got, _, err := p.Pause(connection.ByOperator, t0)
	if err != nil || got.State != connection.StatePausedByOrganisation || got.PersonCanResume() {
		t.Fatalf("%v %s", err, got.State)
	}
}

func TestSettingAnExpiryNeedsAFreshProofBoundToThatAction(t *testing.T) {
	c := connected(t, connection.Choice{Look: []string{"look_orders"}})
	at := t0.Add(48 * time.Hour)
	if _, _, err := c.SetExpiry(connection.ByPerson, connection.Proof{}, &at, t0, 5*time.Minute); !errors.Is(err, connection.ErrProofNotBound) {
		t.Fatalf("no proof: %v", err)
	}
	if _, _, err := c.SetExpiry(connection.ByPerson, proofFor(c, connection.ActionResume), &at, t0, 5*time.Minute); !errors.Is(err, connection.ErrProofNotBound) {
		t.Fatalf("a proof for another action: %v", err)
	}
	if _, _, err := c.SetExpiry(connection.ByPerson, proofFor(c, connection.ActionSetExpiry), &at, t0.Add(time.Hour), 5*time.Minute); !errors.Is(err, connection.ErrProofStale) {
		t.Fatalf("a stale proof: %v", err)
	}
	if _, _, err := c.SetExpiry(connection.ByPerson, proofFor(c, connection.ActionSetExpiry), &at, t0, 0); !errors.Is(err, connection.ErrProofStale) {
		t.Fatalf("a zero freshness age must refuse: %v", err)
	}
	got, ch, err := c.SetExpiry(connection.ByPerson, proofFor(c, connection.ActionSetExpiry), &at, t0, 5*time.Minute)
	if err != nil || got.ExpiresAt == nil || !got.ExpiresAt.Equal(at) || ch.What != connection.WhatExpirySet || ch.Before == ch.After {
		t.Fatalf("set: %v %+v", err, ch)
	}
}

func TestAnExpiryInThePastOrOnAStrongerStateIsRefused(t *testing.T) {
	c := connected(t, connection.Choice{})
	past := t0.Add(-time.Hour)
	if _, _, err := c.SetExpiry(connection.ByPerson, proofFor(c, connection.ActionSetExpiry), &past, t0, 5*time.Minute); !errors.Is(err, connection.ErrExpiryInPast) {
		t.Fatalf("past: %v", err)
	}
	stopped, _, _ := c.Stop(connection.ByOperator, t0)
	at := t0.Add(time.Hour)
	if _, _, err := stopped.SetExpiry(connection.ByPerson, proofFor(stopped, connection.ActionSetExpiry), &at, t0, 5*time.Minute); !errors.Is(err, connection.ErrOperatorPause) {
		t.Fatalf("stopped: %v", err)
	}
	if _, _, err := c.SetExpiry(connection.ByOperator, proofFor(c, connection.ActionSetExpiry), &at, t0, 5*time.Minute); !errors.Is(err, connection.ErrOperatorPause) {
		t.Fatalf("an operator cannot set the person's expiry: %v", err)
	}
}

func TestAcceptingAnOfferNeedsAFreshProofAndStaysInsideTheOfferAndTheCeiling(t *testing.T) {
	c := connected(t, connection.Choice{Look: []string{"look_orders"}})
	more := connection.Grants{Look: []string{"look_orders", "look_profile"}}
	if _, _, err := c.AcceptOffer(connection.ByPerson, connection.Proof{}, more, offer(), ceiling(), t0, 5*time.Minute); !errors.Is(err, connection.ErrProofNotBound) {
		t.Fatalf("no proof: %v", err)
	}
	if _, _, err := c.AcceptOffer(connection.ByPerson, proofFor(c, connection.ActionSetExpiry), more, offer(), ceiling(), t0, 5*time.Minute); !errors.Is(err, connection.ErrProofNotBound) {
		t.Fatalf("another action's proof: %v", err)
	}
	p := proofFor(c, connection.ActionAcceptOffer)
	outside := connection.Grants{Look: []string{"look_orders", "look_everything"}}
	if _, _, err := c.AcceptOffer(connection.ByPerson, p, outside, offer(), ceiling(), t0, 5*time.Minute); !errors.Is(err, connection.ErrNotOffered) {
		t.Fatalf("outside the offer: %v", err)
	}
	low := connection.Ceiling{Allowed: []string{"look_orders"}}
	if _, _, err := c.AcceptOffer(connection.ByPerson, p, more, offer(), low, t0, 5*time.Minute); !errors.Is(err, connection.ErrAboveCeiling) {
		t.Fatalf("above the ceiling: %v", err)
	}
	got, ch, err := c.AcceptOffer(connection.ByPerson, p, more, offer(), ceiling(), t0, 5*time.Minute)
	if err != nil || got.Version != c.Version+1 || len(got.Grants.Look) != 2 || ch.What != connection.WhatOfferAccepted {
		t.Fatalf("accept: %v %+v", err, got)
	}
}

func TestAcceptingAnOfferIsRefusedWhenTheConnectionIsNotTheirOwnToWiden(t *testing.T) {
	c := connected(t, connection.Choice{})
	more := connection.Grants{Look: []string{"look_orders"}}
	for name, s := range map[string]connection.Connection{"paused_by_org": mustPause(c), "disconnected": mustDisconnect(c)} {
		if _, _, err := s.AcceptOffer(connection.ByPerson, proofFor(s, connection.ActionAcceptOffer), more, offer(), ceiling(), t0, 5*time.Minute); err == nil {
			t.Fatalf("%s: a widening was accepted", name)
		}
	}
}

func mustPause(c connection.Connection) connection.Connection {
	p, _, _ := c.Pause(connection.ByOperator, t0)
	return p
}

func mustDisconnect(c connection.Connection) connection.Connection {
	d, _, _ := c.Disconnect(t0)
	return d
}
