package session_test

// TRU-RELEASE-2c, A2135 (REQ-SEC-001, REQ-TRU-017, REQ-AUD-001; INV-12, INV-16): a principal whose id holds a colon cannot sign in and cannot act at all. The token is refused with a typed reason
// (PrincipalFormError, which is session.ErrInvalid, so the client sees the one 401), and the refusal is recorded once for each session: the Record event carries a digest of the id and never the
// id. Half one: the principal cannot sign in or act. Half two: the refusal is recorded. SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/principalid"
)

func colonClaims(now time.Time, sub string) map[string]any {
	c := goodClaims(now)
	c["sub"] = sub
	return c
}

// Half one, at the verifier: a valid token for a colon id is refused with the typed reason and the facts the Record needs, and no principal.
func TestAColonPrincipalCannotSignIn(t *testing.T) {
	k := newKeys(t)
	v, _ := verifier(t, k, epoch)
	for _, sub := range []string{"usr:1", ":", "a:", ":a", "operator:op_1"} {
		p, err := v.Verify(mint(t, k.priv, goodHeader(), colonClaims(epoch, sub)))
		if err == nil || !errors.Is(err, session.ErrInvalid) || p != (session.Principal{}) {
			t.Fatalf("%q: signed in: %+v %v", sub, p, err)
		}
		var pf *session.PrincipalFormError
		if !errors.As(err, &pf) {
			t.Fatalf("%q: not a PrincipalFormError: %v", sub, err)
		}
		if pf.TenantID != tenantA || pf.Reason != session.PrincipalRefusalColon || pf.IDDigest != principalid.Digest(sub) || !strings.HasPrefix(pf.AuthnRef, "ses_") || !pf.Expires.Equal(epoch.Add(5*time.Minute)) {
			t.Errorf("%q: %+v", sub, pf)
		}
		if len(sub) > 3 && strings.Contains(err.Error(), sub) {
			t.Errorf("%q: the error holds the id: %v", sub, err)
		}
	}
	// a principal with no colon still signs in
	if _, err := v.Verify(mint(t, k.priv, goodHeader(), colonClaims(epoch, "usr_1"))); err != nil {
		t.Fatalf("%v", err)
	}
}

// Half one, at the shared check: whatever Authenticator hands the core, a principal with a colon is not usable.
func TestAColonPrincipalCannotAct(t *testing.T) {
	k := newKeys(t)
	v, _ := verifier(t, k, epoch)
	p, err := v.Verify(mint(t, k.priv, goodHeader(), colonClaims(epoch, "usr_1")))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.ValidatePrincipal(p); err != nil {
		t.Fatalf("a valid principal: %v", err)
	}
	p.ID = "usr:1"
	if err := session.ValidatePrincipal(p); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("a principal with a colon was usable: %v", err)
	}
}

type sinkRec struct {
	mu   sync.Mutex
	got  []session.PrincipalRefusal
	fail error
}

func (s *sinkRec) PrincipalRefused(_ context.Context, r session.PrincipalRefusal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = append(s.got, r)
	return s.fail
}

func (s *sinkRec) events() []session.PrincipalRefusal {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]session.PrincipalRefusal(nil), s.got...)
}

type hostile struct{ p session.Principal }

func (h hostile) Authenticate(context.Context, string) (session.Principal, error) { return h.p, nil }

// Half two: the refusal is recorded, once for each session until it expires, with the tenant, the reason, the digest and the session reference, and the id nowhere.
func TestTheRefusalOfAColonPrincipalIsRecordedOncePerSession(t *testing.T) {
	k := newKeys(t)
	v, clk := verifier(t, k, epoch)
	sink := &sinkRec{}
	a := session.WithPrincipalRefusals(v, sink, clk)
	tok := mint(t, k.priv, goodHeader(), colonClaims(epoch, "usr:1"))
	ctx := session.WithCorrelation(context.Background(), "corr_Edge01")
	for i := 0; i < 5; i++ {
		if p, err := a.Authenticate(ctx, tok); err == nil || !errors.Is(err, session.ErrInvalid) || p != (session.Principal{}) {
			t.Fatalf("attempt %d: %+v %v", i, p, err)
		}
	}
	ev := sink.events()
	if len(ev) != 1 {
		t.Fatalf("%d events for one session, want 1", len(ev))
	}
	if ev[0].TenantID != tenantA || ev[0].Reason != session.PrincipalRefusalColon || ev[0].IDDigest != principalid.Digest("usr:1") || ev[0].CorrelationID != "corr_Edge01" || !strings.HasPrefix(ev[0].AuthnRef, "ses_") {
		t.Errorf("%+v", ev[0])
	}
	// another session of the same id is another event; the same one after its token has expired is recorded again, from the clock
	tok2 := mint(t, k.priv, goodHeader(), colonClaims(epoch.Add(time.Second), "usr:1"))
	if _, err := a.Authenticate(ctx, tok2); err == nil {
		t.Fatal("signed in")
	}
	if len(sink.events()) != 2 {
		t.Fatalf("%d events, want 2", len(sink.events()))
	}
	clk.Advance(10 * time.Minute)
	tok3 := mint(t, k.priv, goodHeader(), func() map[string]any { c := colonClaims(epoch.Add(10*time.Minute), "usr:1"); return c }())
	if _, err := a.Authenticate(ctx, tok3); err == nil {
		t.Fatal("signed in")
	}
	if len(sink.events()) != 3 {
		t.Fatalf("%d events, want 3", len(sink.events()))
	}
}

// A token that does not verify is nobody: no event (an unauthenticated caller cannot write to the Record), and a valid principal is never recorded.
func TestOnlyAVerifiedColonPrincipalIsRecorded(t *testing.T) {
	k := newKeys(t)
	v, clk := verifier(t, k, epoch)
	sink := &sinkRec{}
	a := session.WithPrincipalRefusals(v, sink, clk)
	ctx := context.Background()
	forged := mint(t, k.other, goodHeader(), colonClaims(epoch, "usr:1"))
	if _, err := a.Authenticate(ctx, forged); err == nil {
		t.Fatal("a forged token signed in")
	}
	if _, err := a.Authenticate(ctx, "not a token"); err == nil {
		t.Fatal("junk signed in")
	}
	if _, err := a.Authenticate(ctx, mint(t, k.priv, goodHeader(), colonClaims(epoch, "usr_1"))); err != nil {
		t.Fatalf("a valid principal: %v", err)
	}
	if n := len(sink.events()); n != 0 {
		t.Fatalf("%d events for tokens that are nobody or valid", n)
	}
}

// Whatever sits behind the seam: an Authenticator that returns a principal with a colon is refused and the refusal is recorded; a sink that fails does not let anyone in and the client learns nothing.
func TestAHostileAuthenticatorAndAFailingSinkNeverLetAColonPrincipalIn(t *testing.T) {
	clk := clock.NewManual(epoch)
	good := session.Principal{ID: "usr_1", Tenant: tenantA, Role: session.RoleEndUser, PrincipalType: "end_user", AssertedBy: "x", AuthnRef: "ses_" + "0123456789abcdef" + "0123456789abcdef", IssuedAt: epoch, ExpiresAt: epoch.Add(time.Minute)}
	bad := good
	bad.ID = "usr:1"
	sink := &sinkRec{fail: errors.New("the Record is down")}
	if p, err := session.WithPrincipalRefusals(hostile{bad}, sink, clk).Authenticate(context.Background(), "x"); err == nil || !errors.Is(err, session.ErrInvalid) || p != (session.Principal{}) {
		t.Fatalf("a hostile Authenticator got %+v, %v", p, err)
	} else if strings.Contains(err.Error(), "Record is down") || strings.Contains(err.Error(), "usr:1") {
		t.Errorf("the error tells more than one refusal: %v", err)
	}
	if n := len(sink.events()); n != 1 || sink.events()[0].Reason != session.PrincipalRefusalColon || sink.events()[0].IDDigest != principalid.Digest("usr:1") || sink.events()[0].TenantID != tenantA {
		t.Fatalf("events %+v", sink.events())
	}
	// the Record did not take it: the next request of the same session tries again (it is not marked as recorded)
	if _, err := session.WithPrincipalRefusals(hostile{bad}, sink, clk).Authenticate(context.Background(), "x"); err == nil {
		t.Fatal("signed in")
	}
	two := session.WithPrincipalRefusals(hostile{bad}, sink, clk)
	for i := 0; i < 2; i++ {
		_, _ = two.Authenticate(context.Background(), "x")
	}
	if n := len(sink.events()); n != 4 { // 1 + 1 (a new wrapper) + 2 (the same wrapper tried twice, because the first was not taken)
		t.Fatalf("%d events, want 4", n)
	}
	if p, err := session.WithPrincipalRefusals(hostile{good}, sink, clk).Authenticate(context.Background(), "x"); err != nil || p != good {
		t.Fatalf("a valid principal: %+v %v", p, err)
	}
	// no sink: still refused
	if _, err := session.WithPrincipalRefusals(hostile{bad}, nil, clk).Authenticate(context.Background(), "x"); err == nil {
		t.Fatal("with no sink a colon principal signed in")
	}
}

// Concurrent sign-ins of one session record once.
func TestConcurrentRefusalsOfOneSessionAreOneEvent(t *testing.T) {
	k := newKeys(t)
	v, clk := verifier(t, k, epoch)
	sink := &sinkRec{}
	a := session.WithPrincipalRefusals(v, sink, clk)
	tok := mint(t, k.priv, goodHeader(), colonClaims(epoch, "usr:1"))
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := a.Authenticate(context.Background(), tok); err == nil {
				t.Error("signed in")
			}
		}()
	}
	wg.Wait()
	if n := len(sink.events()); n != 1 {
		t.Fatalf("%d events", n)
	}
}
