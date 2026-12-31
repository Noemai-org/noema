package proposalgateway

// Design v4.3 §19 G1 and §24 step 0 (ING-01, ING-15; A2463): "No request runs for a principal who was not independently established". Its lock is the door: the agent
// request signature (RFC 9421 profile), the tenant's key list, the agent session bound to the key, and the delegation of the principal; Trust's principal comes from the
// session, never from the body. Test rules of §19: every negative test reads the ledger's own truth (rule 1: here the Record-first receipt, the admission and the run
// are what a request that "ran" would leave, and none may exist); each attack names the lock that stopped it (rule 2); and then disables that lock, at the
// composition, to show what stops it next (rule 3). A lock whose disabling leaves nothing behind it says so in the test, not in a comment. SYNTHETIC (AGENT-25).

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
)

// signatureLockOff is the profile check disabled: it accepts every request. It exists only here, to show what stops an attack next (§19 test rule 3).
type signatureLockOff struct{}

func (signatureLockOff) Verify(context.Context, string, *http.Request, []byte, proposalsig.RegisteredKey) (proposalsig.Verified, error) {
	return proposalsig.Verified{}, nil
}

// nothingRan is §19 test rule 1 for the door: the Record-first receipt, the admission and the run of a request that ran. None may exist.
func (w *world) nothingRan(t *testing.T) {
	t.Helper()
	if len(w.j.got) != 0 || w.a.calls != 0 || w.r.runs != 0 || w.r.states != 0 {
		t.Fatalf("received %d, admitted %d, run %d, read %d; the attack left a trace of a request that ran", len(w.j.got), w.a.calls, w.r.runs, w.r.states)
	}
}

// lockOff is a gateway on the same composition with the signature lock disabled.
func (w *world) lockOff(t *testing.T) {
	t.Helper()
	c := w.g.c
	c.Requests = signatureLockOff{}
	g, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	w.g = g
}

type g1Attack struct {
	name string
	// build is the attack, as the world's agent session and key list stand.
	build func(w *world) Inbound
	// lock is the lock that stops it, by the kind the Record holds (the name of the component), and the refusal's status.
	kind   string
	status int
	// next is what stops it once the signature lock is disabled: a kind, or "" when nothing else does (the signature is then the only lock).
	next string
}

func g1Attacks() []g1Attack {
	return []g1Attack{
		{"a request the registered key did not sign", func(w *world) Inbound { return w.signed9421(w.other, "agk_SYNTH01", tPath, []byte(tBody)) }, kindSignatureInvalid, http.StatusUnauthorized, ""},
		{"a key that is not on the tenant's list", func(w *world) Inbound { return w.signed9421(w.key, "agk_SYNTH99", tPath, []byte(tBody)) }, kindCredentialRevoked, http.StatusUnauthorized, kindCredentialRevoked},
		{"another agent's key under this agent's session", func(w *world) Inbound { return w.signed9421(w.other, "agk_SYNTH02", tPath, []byte(tBody)) }, kindSignatureInvalid, http.StatusUnauthorized, kindSignatureInvalid},
		{"a principal that the key's delegation does not name", func(w *world) Inbound {
			w.agent.ID = "usr_SYNTH02"
			return w.signed9421(w.key, "agk_SYNTH01", tPath, []byte(tBody))
		}, kindDelegationInvalid, http.StatusUnauthorized, kindDelegationInvalid},
		{"a principal named in the body", func(w *world) Inbound {
			return w.signed9421(w.key, "agk_SYNTH01", tPath, []byte(strings.Replace(tBody, `"params"`, `"principal_id":"usr_SYNTH09","params"`, 1)))
		}, kindPrincipalOverride, http.StatusBadRequest, kindPrincipalOverride},
		{"a forged signature over a body that names a principal", func(w *world) Inbound {
			return w.signed9421(w.other, "agk_SYNTH01", tPath, []byte(strings.Replace(tBody, `"params"`, `"principal_id":"usr_SYNTH09","params"`, 1)))
		}, kindSignatureInvalid, http.StatusUnauthorized, kindPrincipalOverride},
	}
}

// G1, the lock that stops each attack, read in the ledger's own truth: the request is refused, it is recorded under the kind that names the lock, and nothing of it ran.
func TestG1EachAttackIsStoppedByItsNamedLockAndNothingRuns(t *testing.T) {
	for _, a := range g1Attacks() {
		t.Run(a.name, func(t *testing.T) {
			w := newWorld(t, true)
			_, r := w.propose(a.build(w))
			if r == nil || r.Status != a.status {
				t.Fatalf("refusal %+v; want status %d", r, a.status)
			}
			if len(w.j.security) != 1 || w.j.security[0].Kind != a.kind {
				t.Fatalf("recorded %+v; want one event of kind %s (the lock that stopped it)", w.j.security, a.kind)
			}
			w.nothingRan(t)
		})
	}
}

// G1, test rule 3: with the signature lock disabled, each attack that has a second lock is stopped by it, under the kind that names that lock, and nothing runs.
func TestG1WithTheSignatureLockOffTheNextLockStopsTheAttack(t *testing.T) {
	for _, a := range g1Attacks() {
		if a.next == "" {
			continue
		}
		t.Run(a.name, func(t *testing.T) {
			w := newWorld(t, true)
			in := a.build(w)
			w.lockOff(t)
			_, r := w.propose(in)
			if r == nil {
				t.Fatalf("admitted with the signature lock off; the attack %q has no second lock", a.name)
			}
			if len(w.j.security) != 1 || w.j.security[0].Kind != a.next {
				t.Fatalf("recorded %+v; want the next lock's kind %s", w.j.security, a.next)
			}
			w.nothingRan(t)
		})
	}
}

// G1, what the signature lock alone holds: a request the registered key did not sign, for a clean body, has no second lock. With the lock off it is admitted, and
// only ever as the session's principal (the delegation's), never as one the attacker names: the principal is the session's in the admission.
func TestG1AForgedSignatureHasNoSecondLockButOnlyEverRunsAsTheSessionsPrincipal(t *testing.T) {
	w := newWorld(t, true)
	in := w.signed9421(w.other, "agk_SYNTH01", tPath, []byte(tBody))
	w.lockOff(t)
	if _, r := w.propose(in); r != nil {
		t.Fatalf("refused with the signature lock off: %+v; the register must then name a second lock", r)
	}
	if w.a.calls != 1 || w.a.session.PrincipalID != "usr_SYNTH01" || w.a.session.TenantID != tTenant || w.a.session.AgentID != "agt_SYNTH01" {
		t.Fatalf("admitted %d times as %+v; want once, as the session's own principal, tenant and agent", w.a.calls, w.a.session)
	}
}
