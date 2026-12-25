package operator_test

// UI-08 slice 2 (REQ-TRU-017, REQ-SEC-001, INV-12; A2021, A2022, A1905): an action is authorised by the person's own standard sign-in token, bound to this exact action and a random one-time ID (its
// hash is the token's nonce). The token's signed login time is the only source of a fresh sign-in; the enterprise's groups are mapped to permissions, and an unmapped group gets nothing.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

var stdNow = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

type fakeReader struct {
	claims operator.IDClaims
	err    error
	gotTok string
	gotNon string
	gotTen string
	calls  int
}

func (f *fakeReader) Read(token, nonce, tenantID string) (operator.IDClaims, error) {
	f.calls++
	f.gotTok, f.gotNon, f.gotTen = token, nonce, tenantID
	return f.claims, f.err
}

func perms(groups []string) []string {
	var out []string
	for _, g := range groups {
		switch g {
		case "synthetic-ops-all":
			out = append(out, "mode.change", "brake.engage", "brake.clear")
		case "synthetic-ops-stop":
			out = append(out, "brake.engage")
		}
	}
	return out
}

func newStd(t *testing.T, r *fakeReader, pol operator.Policy) *operator.Standard {
	t.Helper()
	s, err := operator.NewStandard(operator.StandardConfig{Reader: r, Permissions: perms, Policy: pol, Clock: clock.NewManual(stdNow)})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func action(t *testing.T, kind operatoraction.Kind) operatoraction.Action {
	t.Helper()
	id, err := operatoraction.NewOneTimeID(randReader{})
	if err != nil {
		t.Fatal(err)
	}
	p := operatoraction.BrakeParams("tenant", "")
	if kind == operatoraction.ModeChange {
		p = operatoraction.ModeChangeParams("tst.cap.example_write", "", 1, true, "SHADOW", "", "")
	}
	a, err := operatoraction.New(kind, "ten_SYNTH01", id, p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

type randReader struct{}

func (randReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(i*7 + 3)
	}
	return len(p), nil
}

func fresh() operator.IDClaims {
	return operator.IDClaims{Subject: "synthetic.alice", Groups: []string{"synthetic-ops-all"}, AMR: []string{"pwd", "hwk"}, AuthTime: stdNow.Add(-30 * time.Second), ExpiresAt: stdNow.Add(5 * time.Minute)}
}

var fiveMin = operator.Policy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"pwd", "hwk"}, PossessionAMR: []string{"hwk"}}

func TestTheTokenIsReadAgainstTheActionsOwnHashAsItsNonce(t *testing.T) { // A2021
	r := &fakeReader{claims: fresh()}
	a := action(t, operatoraction.BrakeClear)
	v, err := newStd(t, r, fiveMin).VerifyAction("tok", "ten_SYNTH01", a)
	if err != nil {
		t.Fatal(err)
	}
	if r.gotNon != a.Hash() || r.gotTen != "ten_SYNTH01" || r.gotTok != "tok" {
		t.Fatalf("reader was given %q %q %q", r.gotTok, r.gotNon, r.gotTen)
	}
	if v.Operator.PrincipalID != "operator:synthetic.alice" || v.Operator.TenantID != "ten_SYNTH01" || v.Operator.TokenID != a.OneTimeID || v.ActionHash != a.Hash() {
		t.Fatalf("verified %+v", v)
	}
	if v.Operator.Assurance != modes.AssuranceStepUp {
		t.Fatalf("assurance %s, want STEP_UP for a login 30 s old", v.Operator.Assurance)
	}
}

func TestFreshnessIsTheSignedLoginTimeAndNothingElse(t *testing.T) { // A2021 "fresh sign-in trusts ONLY the signed login time", A1905
	for _, c := range []struct {
		name string
		ago  time.Duration
		want modes.Assurance
	}{
		{"just now", 0, modes.AssuranceStepUp},
		{"exactly the limit", 5 * time.Minute, modes.AssuranceStepUp},
		{"a second over", 5*time.Minute + time.Second, modes.AssuranceSession},
		{"an hour", time.Hour, modes.AssuranceSession},
		{"in the future (clock jump back)", -time.Second, modes.AssuranceSession},
	} {
		cl := fresh()
		cl.AuthTime = stdNow.Add(-c.ago)
		v, err := newStd(t, &fakeReader{claims: cl}, fiveMin).VerifyAction("tok", "ten_SYNTH01", action(t, operatoraction.ModeChange))
		if err != nil || v.Operator.Assurance != c.want {
			t.Errorf("%s: %v %v, want %s", c.name, v.Operator.Assurance, err, c.want)
		}
	}
	// the token's expiry or issue time never make a login fresh: only auth_time is read (the reader hands over nothing else).
	cl := fresh()
	cl.AuthTime = stdNow.Add(-time.Hour)
	cl.ExpiresAt = stdNow.Add(time.Minute)
	v, _ := newStd(t, &fakeReader{claims: cl}, fiveMin).VerifyAction("tok", "ten_SYNTH01", action(t, operatoraction.ModeChange))
	if v.Operator.Assurance == modes.AssuranceStepUp {
		t.Fatal("a recent token over an old login counted as a fresh sign-in")
	}
}

func TestTheThreePartPolicyIsRequiredAndHeldOnEveryToken(t *testing.T) { // A2138.2, operator-role.md section 4: age, allowed factors and a possession factor, always
	pol := fiveMin
	for _, c := range []struct {
		amr  []string
		want modes.Assurance
	}{{[]string{"pwd", "hwk"}, modes.AssuranceStepUp}, {[]string{"pwd"}, modes.AssuranceSession}, {nil, modes.AssuranceSession}, {[]string{"hwk", "sms"}, modes.AssuranceSession}} {
		cl := fresh()
		cl.AMR = c.amr
		v, err := newStd(t, &fakeReader{claims: cl}, pol).VerifyAction("tok", "ten_SYNTH01", action(t, operatoraction.BrakeClear))
		if err != nil || v.Operator.Assurance != c.want {
			t.Errorf("amr %v: %v %v, want %s", c.amr, v.Operator.Assurance, err, c.want)
		}
	}
}

func TestAGroupThatIsNotMappedGetsNothing(t *testing.T) { // A2022
	for _, groups := range [][]string{nil, {}, {"Synthetic-Ops-All"}, {"synthetic-ops-all "}, {"someone-else"}} {
		cl := fresh()
		cl.Groups = groups
		_, err := newStd(t, &fakeReader{claims: cl}, fiveMin).VerifyAction("tok", "ten_SYNTH01", action(t, operatoraction.BrakeEngage))
		if !errors.Is(err, operator.ErrNotPermitted) {
			t.Errorf("groups %q: %v, want ErrNotPermitted", groups, err)
		}
	}
}

func TestAPersonHoldsOnlyThePermissionsTheirGroupsMap(t *testing.T) { // A2022
	cl := fresh()
	cl.Groups = []string{"synthetic-ops-stop"}
	s := newStd(t, &fakeReader{claims: cl}, fiveMin)
	if _, err := s.VerifyAction("tok", "ten_SYNTH01", action(t, operatoraction.BrakeEngage)); err != nil {
		t.Fatalf("a person who may stop was refused stopping: %v", err)
	}
	for _, k := range []operatoraction.Kind{operatoraction.BrakeClear, operatoraction.ModeChange} {
		if _, err := s.VerifyAction("tok", "ten_SYNTH01", action(t, k)); !errors.Is(err, operator.ErrNotPermitted) {
			t.Errorf("%s by a person who may only stop: %v", k, err)
		}
	}
}

func TestATokenTheReaderRefusesIsInvalidAndAnotherActionIsNotForThisRequest(t *testing.T) { // INV-16
	if _, err := newStd(t, &fakeReader{err: errors.New("bad")}, fiveMin).VerifyAction("tok", "ten_SYNTH01", action(t, operatoraction.BrakeClear)); !errors.Is(err, operator.ErrInvalid) {
		t.Errorf("a refused token: %v", err)
	}
	if _, err := newStd(t, &fakeReader{err: operator.ErrNotForThisRequest}, fiveMin).VerifyAction("tok", "ten_SYNTH01", action(t, operatoraction.BrakeClear)); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("a token of another action: %v", err)
	}
	r := &fakeReader{claims: fresh()}
	if _, err := newStd(t, r, fiveMin).VerifyAction("tok", "ten_SYNTH02", action(t, operatoraction.BrakeClear)); !errors.Is(err, operator.ErrNotForThisRequest) || r.calls != 0 {
		t.Errorf("an action for another tenant than the route's: %v (reader called %d times)", err, r.calls)
	}
}

func TestASubjectThatIsNotAPrincipalNameIsRefused(t *testing.T) { // INV-12: the recorded identity has one grammar
	for _, sub := range []string{"", "has space", "a:b", "-x", string(make([]byte, 80))} {
		cl := fresh()
		cl.Subject = sub
		if _, err := newStd(t, &fakeReader{claims: cl}, fiveMin).VerifyAction("tok", "ten_SYNTH01", action(t, operatoraction.BrakeClear)); !errors.Is(err, operator.ErrInvalid) {
			t.Errorf("subject %q: %v", sub, err)
		}
	}
}

func TestAStandardVerifierNeedsItsParts(t *testing.T) {
	for name, c := range map[string]operator.StandardConfig{
		"no reader":                      {Permissions: perms, Policy: fiveMin, Clock: clock.NewManual(stdNow)},
		"no permissions":                 {Reader: &fakeReader{}, Policy: fiveMin, Clock: clock.NewManual(stdNow)},
		"no clock":                       {Reader: &fakeReader{}, Permissions: perms, Policy: fiveMin},
		"no age":                         {Reader: &fakeReader{}, Permissions: perms, Clock: clock.NewManual(stdNow)},
		"half a policy":                  {Reader: &fakeReader{}, Permissions: perms, Policy: operator.Policy{MaxAge: time.Minute, AllowedAMR: []string{"pwd"}}, Clock: clock.NewManual(stdNow)},
		"age only":                       {Reader: &fakeReader{}, Permissions: perms, Policy: operator.Policy{MaxAge: time.Minute}, Clock: clock.NewManual(stdNow)},
		"possession outside the allowed": {Reader: &fakeReader{}, Permissions: perms, Policy: operator.Policy{MaxAge: time.Minute, AllowedAMR: []string{"pwd"}, PossessionAMR: []string{"hwk"}}, Clock: clock.NewManual(stdNow)},
	} {
		if _, err := operator.NewStandard(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
