package main

// EXE-12 (REQ-EXE-008, REQ-AUD-001, REQ-SEC-001, REQ-SEC-004; INV-03, INV-12, INV-17; A1959, A2165): an authorised operator clears a scope of the brake end to end behind the route: a real token verifier and the
// real control plane over a real PostgreSQL with every migration. All data is SYNTHETIC.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

var bScope, bOther = brake.Scope{Kind: brake.Principal, Key: "usr_p1"}, brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}

// bLogins gives the control plane the world's admin logins.
type bLogins struct{ w *mWorld }

func (l bLogins) For(tenantID string) (controlplane.Beginner, error) {
	b, err := l.w.logins.For(tenantID)
	return b, err
}

type clearWorld struct {
	*mWorld
	clearer *brakeClearer
	ids     *failIDs
}

// newClearWorld is a stack where tenant A's principal and capability scopes are both engaged by the certificate.
func newClearWorld(t *testing.T, pol operator.Policy) *clearWorld {
	t.Helper()
	m := newModeWorld(t, pol)
	w := &clearWorld{mWorld: m, ids: &failIDs{IDSource: ids.New(m.clk, nil)}}
	sw := &controlplane.Switch{Logins: bLogins{m}, Appender: &chain.Appender{Clock: m.clk, IDs: w.ids, Signers: m.changer.store.Appender.Signers}, Timeout: 5 * time.Second, Clock: m.clk}
	w.clearer = &brakeClearer{verifier: m.changer.verifier, brakes: sw}
	for _, sc := range []brake.Scope{bScope, bOther} {
		if err := sw.Engage(context.Background(), mTenantA, mCorr, sc, controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: "usr_oper1"}); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

func (w *clearWorld) clearToken(tenant string, sc brake.Scope, mutate func(map[string]any)) string {
	w.t.Helper()
	h, err := operator.BrakeClearActionHash(tenant, string(sc.Kind), sc.Key)
	if err != nil {
		w.t.Fatal(err)
	}
	return w.token(tenant, mReq(0, true, "ASSISTED"), func(c map[string]any) {
		c["action_hash"], c["permissions"] = h, []string{"brake.clear"}
		if mutate != nil {
			mutate(c)
		}
	})
}

func (w *clearWorld) clear(tenant, tok string, sc brake.Scope) error {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return w.clearer.Clear(ctx, tenant, mCorr, tok, sc)
}

// want holds how many scopes are engaged, how many clears and refused clears are on the Record, and how many tokens are spent.
func (w *clearWorld) want(why string, engaged, cleared, refused, spent int) {
	w.t.Helper()
	const kind = `SELECT count(*) FROM record_event WHERE event_type = 'SECURITY_EVENT' AND body->>'kind' = $1`
	got := [4]int{w.count(`SELECT count(*) FROM kill_switch_scope WHERE engaged`), w.count(kind, "KILL_SWITCH_CLEARED"), w.count(kind, "KILL_SWITCH_CLEAR_REFUSED"), w.count(`SELECT count(*) FROM operator_token_spent`)}
	if got != [4]int{engaged, cleared, refused, spent} {
		w.t.Errorf("%s: engaged, cleared, refused, spent = %v; want %v", why, got, [4]int{engaged, cleared, refused, spent})
	}
}

func TestAnAuthorisedOperatorClearsOneScopeAndTheRecordNamesThem(t *testing.T) {
	w := newClearWorld(t, mPolicy)
	tok := w.clearToken(mTenantA, bScope, nil)
	if err := w.clear(mTenantA, tok, bScope); err != nil {
		t.Fatal(err)
	}
	w.want("after the clear", 1, 1, 0, 1)
	if n := w.count(`SELECT count(*) FROM record_event WHERE actor = 'operator:op_synthetic_1' AND payload->>'role' = 'OPERATOR' AND payload->>'scope_kind' = 'PRINCIPAL' AND payload->>'scope_key' = 'usr_p1'`); n != 2 {
		t.Errorf("%d events name the person and the scope, want the change and the clear", n)
	}
	refusedWith(t, w.clear(mTenantA, tok, bScope), modes.CodeTokenReplayed)
	w.want("after the replay", 1, 1, 0, 1)
}

// Only a person with the permission and a fresh sign-in clears. A person who is known and refused is on the Record; a token that is not for this clear is nobody.
func TestWhoMayNotClearChangesNothing(t *testing.T) {
	w := newClearWorld(t, mPolicy)
	perms := func(p ...string) func(map[string]any) { return func(c map[string]any) { c["permissions"] = p } }
	refused := 0
	for name, c := range map[string]struct {
		tok  string
		is   error
		code modes.Code
	}{
		"no permission":          {w.clearToken(mTenantA, bScope, perms()), nil, modes.CodeNotPermitted},
		"another permission":     {w.clearToken(mTenantA, bScope, perms("mode.change", "handoff.open")), nil, modes.CodeNotPermitted},
		"a weak factor":          {w.clearToken(mTenantA, bScope, func(c map[string]any) { c["amr"] = []string{"pwd"} }), nil, modes.CodeStepUpRequired},
		"an old sign-in":         {w.clearToken(mTenantA, bScope, func(c map[string]any) { c["auth_time"] = mEpoch.Add(-mPolicy.MaxAge - time.Second).Unix() }), nil, modes.CodeStepUpRequired},
		"another scope's token":  {w.clearToken(mTenantA, bOther, nil), operator.ErrNotForThisRequest, ""},
		"another tenant's token": {w.clearToken(mTenantB, bScope, nil), operator.ErrNotForThisRequest, ""},
		"an approver's token":    {w.clearToken(mTenantA, bScope, func(c map[string]any) { c["aud"] = "approver" }), operator.ErrInvalid, ""},
	} {
		err := w.clear(mTenantA, c.tok, bScope)
		if err == nil || c.is != nil && !errors.Is(err, c.is) || c.code != "" && modes.CodeOf(err) != c.code {
			t.Errorf("%s: %v", name, err)
		}
		if c.code != "" {
			refused++
		}
	}
	w.want("after the refusals", 2, 0, refused, 0)
}

// A2268: the tenant's own switch is cleared by the same door: the same permission, a fresh sign-in, and a token made for that clear and no other.
func TestAnAuthorisedOperatorClearsTheTenantsSwitchAndNobodyElseDoes(t *testing.T) {
	w := newClearWorld(t, mPolicy)
	whole := brake.Scope{Kind: brake.Tenant}
	if err := w.clearer.brakes.Set(context.Background(), mTenantA, mCorr, controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: "usr_oper1"}); err != nil {
		t.Fatal(err)
	}
	on := func() int { return w.count(`SELECT count(*) FROM tenant WHERE kill_switch`) }
	refusedWith(t, w.clear(mTenantA, w.clearToken(mTenantA, whole, func(c map[string]any) { c["permissions"] = []string{"mode.change"} }), whole), modes.CodeNotPermitted)
	refusedWith(t, w.clear(mTenantA, w.clearToken(mTenantA, whole, func(c map[string]any) { c["auth_time"] = mEpoch.Add(-mPolicy.MaxAge - time.Second).Unix() }), whole), modes.CodeStepUpRequired)
	for name, tok := range map[string]string{"a scope's token": w.clearToken(mTenantA, bScope, nil), "another tenant's token": w.clearToken(mTenantB, whole, nil)} {
		if err := w.clear(mTenantA, tok, whole); !errors.Is(err, operator.ErrNotForThisRequest) {
			t.Errorf("%s: %v; want ErrNotForThisRequest", name, err)
		}
	}
	tok := w.clearToken(mTenantA, whole, nil)
	if err := w.clear(mTenantA, tok, bScope); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("the tenant's token on a scope: %v; want ErrNotForThisRequest", err)
	}
	if on() != 1 {
		t.Fatal("a refused clear turned the switch off")
	}
	w.want("after the refusals", 2, 0, 2, 0)
	if err := w.clear(mTenantA, tok, whole); err != nil || on() != 0 {
		t.Fatalf("clear: %v; %d switches on", err, on())
	}
	w.want("after the clear, which leaves the scopes engaged", 2, 1, 2, 1)
	if n := w.count(`SELECT count(*) FROM record_event WHERE actor = 'operator:op_synthetic_1' AND payload->>'role' = 'OPERATOR' AND event_type = 'KILL_SWITCH_CHANGED'`); n != 1 {
		t.Errorf("%d changes name the person, want 1", n)
	}
	refusedWith(t, w.clear(mTenantA, tok, whole), modes.CodeTokenReplayed)
}

func TestWithNoStepUpPolicyNobodyClearsAScope(t *testing.T) { // AGENT-16: the policy is the Founders' data and has no default
	w := newClearWorld(t, operator.Policy{})
	refusedWith(t, w.clear(mTenantA, w.clearToken(mTenantA, bScope, nil), bScope), modes.CodeStepUpRequired)
	w.want("with no policy", 2, 0, 1, 0)
}

func TestAClearTheRecordRefusedLeavesTheScopeEngagedAndTheTokenUsable(t *testing.T) { // EC-E16
	w := newClearWorld(t, mPolicy)
	tok := w.clearToken(mTenantA, bScope, nil)
	w.ids.fail = true
	if err := w.clear(mTenantA, tok, bScope); err == nil {
		t.Fatal("cleared with no event")
	}
	w.want("after the failure", 2, 0, 0, 0)
	w.ids.fail = false
	if err := w.clear(mTenantA, tok, bScope); err != nil {
		t.Fatal(err)
	}
	w.want("after the retry", 1, 1, 0, 1)
}

func TestOneTokenUsedTwiceAtOnceClearsOnce(t *testing.T) { // INV-17; run with -race
	w := newClearWorld(t, mPolicy)
	tok := w.clearToken(mTenantA, bScope, nil)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			errs[i] = w.clearer.Clear(ctx, mTenantA, mCorr, tok, bScope)
		}()
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("%v; want exactly one clear", errs)
	}
	w.want("after the race", 1, 1, 0, 1)
}

func TestAClearerThatIsNotConfiguredClearsNothing(t *testing.T) {
	var none *brakeClearer
	for _, b := range []*brakeClearer{none, {}} {
		if err := b.Clear(context.Background(), mTenantA, mCorr, "a.b.c", bScope); err == nil {
			t.Error("cleared")
		}
	}
}

func TestTheClearerOfTheProcessSpendsOnItsClock(t *testing.T) { // INV-21
	env := realEnv(writeBuildEnv(t, true))
	s, err := loadSettings(env)
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(mEpoch)
	b, err := brakeClearsOf(env, clk, s, &controlplane.Switch{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if got := b.(*brakeClearer); got.brakes.Clock != clk || got.brakes.Timeout != time.Second || got.verifier == nil {
		t.Fatalf("%+v", got)
	}
}

// AGENT-16: with the operator settings the process reads the person's token; without them it knows no person and refuses. The caller holds a valid operator certificate in both.
func TestBuildServesAClearOnlyWithTheOperatorSettings(t *testing.T) {
	for with, want := range map[bool]int{true: http.StatusUnauthorized, false: http.StatusForbidden} {
		env := realEnv(writeBuildEnv(t, with))
		s, err := loadSettings(env)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(s.ca)
		if err != nil {
			t.Fatal(err)
		}
		block, _ := pem.Decode(raw)
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		l, closePools, err := build(ctx, env, clock.NewManual(mEpoch), s)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/v1/ops/tenants/ten_aa/brakes/principal/usr_p1:clear", nil)
		req.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}, VerifiedChains: [][]*x509.Certificate{{cert}}}
		req.Header.Set("Authorization", "Bearer a.b.c")
		rec := httptest.NewRecorder()
		l.Handler().ServeHTTP(rec, req)
		closePools()
		if rec.Code != want {
			t.Errorf("operator settings %v: %d %s, want %d", with, rec.Code, rec.Body, want)
		}
	}
}
