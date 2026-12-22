package main

// SEC-09 (SR), REQ-SEC-005, INV-03, INV-25: the drill's own logic, with rings made in memory (no file is opened, so these run on every system). The drill must be able to fail:
// each test below makes the run go wrong in one way and requires the count that says so. All keys are SYNTHETIC.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// attackerPriv is the attacker's key: SYNTHETIC, derived, never stored.
var attackerPriv = ed25519.NewKeyFromSeed(func() []byte { s := sha256.Sum256([]byte("SYNTHETIC grantdrill attacker (AGENT-25)")); return s[:] }())

func attackerSigner(id string) grants.Signer { return edSigner{id: id, priv: attackerPriv} }

func state(t *testing.T, signer grants.Signer, reg *sigverify.Registry) defender {
	t.Helper()
	v, err := grants.NewVerifier(reg)
	if err != nil {
		t.Fatal(err)
	}
	return defender{signer: signer, verifier: v}
}

// operator is the order an operator follows; keepOld leaves the old key active after the time it should have been retired; leak puts the attacker's public key in under the old key's id.
func operator(t *testing.T, retireAt time.Duration, keepOld, leak bool) ringAt {
	t.Helper()
	oneRing := sigtest.NewRing(t, "drill", oldID)
	bothRing := sigtest.NewRing(t, "drill", newID, oldID)
	onlyRing := sigtest.NewRing(t, "drill", newID)
	registry := func(r *sigtest.Ring, retired ...string) *sigverify.Registry {
		keys := []sigverify.Key{}
		for _, id := range []string{newID, oldID} {
			pub := bothRing.Public(id)
			if id == oldID && leak {
				pub = attackerPriv.Public().(ed25519.PublicKey)
			}
			st := sigverify.StatusActive
			for _, rid := range retired {
				if rid == id {
					st = sigverify.StatusRetired
				}
			}
			if r.Public(id) != nil || st == sigverify.StatusRetired {
				keys = append(keys, sigverify.Key{ID: id, Algorithm: sigverify.Ed25519, Public: pub, Status: st})
			}
		}
		reg, err := sigverify.NewRegistry(keys)
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	one, both, only := state(t, oneRing, registry(oneRing)), state(t, bothRing, registry(bothRing)), state(t, onlyRing, registry(onlyRing, oldID))
	return func(at time.Duration) (defender, error) {
		switch {
		case at < overlap:
			return one, nil
		case at < retireAt || keepOld:
			return both, nil
		default:
			return only, nil
		}
	}
}

func drill(t *testing.T, retireAt time.Duration, keepOld, leak bool) result {
	t.Helper()
	r, err := run(plan{ring: operator(t, retireAt, keepOld, leak), retireAt: retireAt, old: sigtest.NewRing(t, "drill", oldID), attacker: attackerSigner})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTheSafeRuleRejectsNoValidGrantAndAcceptsNoForgery(t *testing.T) {
	r := drill(t, overlap+validity, false, false)
	if f := r.failures(); len(f) != 0 {
		t.Fatalf("%v (%+v)", f, r)
	}
	if r.issued != int(length/tick) || r.signedOld != int(overlap/tick) || r.signedNew != int((length-overlap)/tick) {
		t.Fatalf("the run did not sign as planned: %+v", r)
	}
}

func TestRetiringTheOldKeyTooEarlyIsCountedAsRejectedValidGrants(t *testing.T) {
	r := drill(t, overlap, false, false)
	if r.rejectedValid == 0 {
		t.Fatalf("no valid grant was rejected when the old key was retired while its grants were live: %+v", r)
	}
	if len(r.failures()) == 0 {
		t.Fatal("failures() did not report it")
	}
}

func TestAnOldKeyThatIsNeverRetiredIsCountedAsAcceptedForgery(t *testing.T) {
	r := drill(t, overlap+validity, true, false)
	if r.forgedAccepted == 0 {
		t.Fatalf("a grant signed with the retired key was accepted and not counted: %+v", r)
	}
	if len(r.failures()) == 0 {
		t.Fatal("failures() did not report it")
	}
}

func TestARingThatHoldsTheAttackersSecretIsCountedAsAcceptedForgery(t *testing.T) {
	r := drill(t, overlap+validity, false, true)
	if r.forgedAccepted == 0 {
		t.Fatalf("forgeries made with the attacker's secret were accepted and not counted: %+v", r)
	}
}

func TestARunThatCannotBuildItsRingStopsInsteadOfPassing(t *testing.T) {
	_, err := run(plan{ring: func(time.Duration) (defender, error) { return defender{}, errors.New("no ring") }, retireAt: overlap + validity, old: sigtest.NewRing(t, "drill", oldID), attacker: attackerSigner})
	if err == nil {
		t.Fatal("a ring that could not be loaded produced a result")
	}
}

func TestAResultWithTooFewChecksOrOnlyOneKeyIsNotAPass(t *testing.T) {
	if len((result{}).failures()) == 0 {
		t.Error("an empty result passed")
	}
	r := drill(t, overlap+validity, false, false)
	r.signedNew = 0
	if len(r.failures()) == 0 {
		t.Error("a run that never signed under the new key passed")
	}
}
