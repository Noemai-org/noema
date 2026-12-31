package accounts_test

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/accounts/accountstest"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

const accountsKey = "accounts.ed25519.1"

var ctx = context.Background()

func signIn(t *testing.T, k *accountstest.Kit, origin accounts.Origin) accounts.Issued {
	t.Helper()
	got, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: accountstest.Email, Password: accountstest.Password, Code: accountstest.SecondCode, Origin: origin})
	if err != nil {
		t.Fatalf("sign in: %v", err)
	}
	return got
}

// REQ-ACC-001, AGENT-16: every Founder value is required and none has a default in code.
func TestSettingsHaveNoDefaults(t *testing.T) {
	if err := (accounts.Settings{}).Validate(); err == nil {
		t.Fatal("the zero Settings must be refused")
	}
	if err := accountstest.Values().Validate(); err != nil {
		t.Fatalf("injected values: %v", err)
	}
	for name, mutate := range map[string]func(*accounts.Settings){
		"SessionLifetime":   func(s *accounts.Settings) { s.SessionLifetime = 0 },
		"ProofLifetime":     func(s *accounts.Settings) { s.ProofLifetime = 0 },
		"RecoveryLifetime":  func(s *accounts.Settings) { s.RecoveryLifetime = 0 },
		"LockoutDuration":   func(s *accounts.Settings) { s.LockoutDuration = 0 },
		"LockoutThreshold":  func(s *accounts.Settings) { s.LockoutThreshold = 0 },
		"MinPasswordLength": func(s *accounts.Settings) { s.MinPasswordLength = 0 },
	} {
		s := accountstest.Values()
		mutate(&s)
		if err := s.Validate(); err == nil {
			t.Errorf("%s at zero must be refused", name)
		}
	}
}

// REQ-ACC-001, INV-12: the session view states what the service verified.
func TestSignInIssuesTheSessionShape(t *testing.T) {
	k := accountstest.NewKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	v := got.Session
	if got.Token == "" || string(v.AccountId) != accountstest.AccountID || string(v.WorkspaceId) != accountstest.Workspace {
		t.Fatalf("view: %+v", v)
	}
	if v.Origin != contracts.AccountSessionV1OriginConsole || !v.SecondFactor || len(v.Roles) != 2 {
		t.Fatalf("view: %+v", v)
	}
	if string(v.AuthTime) != "2026-12-31T09:00:00Z" || string(v.SessionExpiresAt) != "2026-12-31T17:00:00Z" {
		t.Fatalf("times: %s %s", v.AuthTime, v.SessionExpiresAt)
	}
}

// REQ-ACC-001, design 6: one answer for an unknown email and a wrong password, and the same work is done for both.
func TestUnknownEmailAndWrongPasswordLookTheSame(t *testing.T) {
	k := accountstest.NewKit(t, accountsKey)
	_, e1 := k.Service.SignIn(ctx, accounts.SignInRequest{Email: "nobody@example.invalid", Password: "x", Origin: accounts.OriginConsole})
	callsUnknown := k.Hasher.Calls
	k.Hasher.Calls = 0
	_, e2 := k.Service.SignIn(ctx, accounts.SignInRequest{Email: accountstest.Email, Password: "wrong", Code: accountstest.SecondCode, Origin: accounts.OriginConsole})
	if !errors.Is(e1, accounts.ErrRefused) || e1.Error() != e2.Error() || !errors.Is(e2, accounts.ErrRefused) {
		t.Fatalf("answers differ: %v / %v", e1, e2)
	}
	if callsUnknown != k.Hasher.Calls {
		t.Fatalf("an unknown email did %d password checks, a wrong password %d", callsUnknown, k.Hasher.Calls)
	}
}

// REQ-ACC-001: lockout is a Founder value; a locked account is refused with the same answer, and it ends with time.
func TestLockout(t *testing.T) {
	k := accountstest.NewKit(t, accountsKey)
	bad := accounts.SignInRequest{Email: accountstest.Email, Password: "wrong", Code: accountstest.SecondCode, Origin: accounts.OriginConsole}
	for i := 0; i < accountstest.Values().LockoutThreshold; i++ {
		if _, err := k.Service.SignIn(ctx, bad); !errors.Is(err, accounts.ErrRefused) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	good := accounts.SignInRequest{Email: accountstest.Email, Password: accountstest.Password, Code: accountstest.SecondCode, Origin: accounts.OriginConsole}
	if _, err := k.Service.SignIn(ctx, good); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a locked account must refuse the right password: %v", err)
	}
	k.Clock.Advance(accountstest.Values().LockoutDuration + time.Second)
	if _, err := k.Service.SignIn(ctx, good); err != nil {
		t.Fatalf("after the lockout: %v", err)
	}
}

// REQ-ACC-001: an enrolled account needs its second factor; one without it gets a session that says so.
func TestSecondFactor(t *testing.T) {
	k := accountstest.NewKit(t, accountsKey)
	for _, code := range []string{"", "wrong"} {
		_, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: accountstest.Email, Password: accountstest.Password, Code: code, Origin: accounts.OriginConsole})
		if !errors.Is(err, accounts.ErrRefused) {
			t.Fatalf("code %q: %v", code, err)
		}
	}
	a := k.Store.Accounts[accountstest.AccountID]
	a.SecondFactorEnrolled = false
	k.Store.Accounts[accountstest.AccountID] = a
	got, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: accountstest.Email, Password: accountstest.Password, Origin: accounts.OriginConsole})
	if err != nil || got.Session.SecondFactor {
		t.Fatalf("not enrolled: %v %+v", err, got.Session)
	}
}

// E18: a session from one origin is refused on every other, and after it ends.
func TestSessionIsBoundToOneOrigin(t *testing.T) {
	k := accountstest.NewKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	if _, err := k.Service.Session(ctx, got.Token, accounts.OriginConsole); err != nil {
		t.Fatalf("own origin: %v", err)
	}
	for _, o := range []accounts.Origin{accounts.OriginDeveloper, accounts.OriginWebsite, "person", ""} {
		if _, err := k.Service.Session(ctx, got.Token, o); !errors.Is(err, accounts.ErrRefused) {
			t.Errorf("origin %q accepted a console session: %v", o, err)
		}
	}
	if _, err := k.Service.Session(ctx, "not-a-token", accounts.OriginConsole); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("unknown token: %v", err)
	}
	k.Clock.Advance(accountstest.Values().SessionLifetime + time.Second)
	if _, err := k.Service.Session(ctx, got.Token, accounts.OriginConsole); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("expired: %v", err)
	}
}

func fresh(t *testing.T, k *accountstest.Kit, token string, hash string) contracts.FreshSignInProofV1 {
	t.Helper()
	p, err := k.Service.FreshSignIn(ctx, accounts.FreshRequest{Token: token, Origin: accounts.OriginConsole, Password: accountstest.Password, Code: accountstest.SecondCode, ActionHash: hash})
	if err != nil {
		t.Fatalf("fresh sign-in: %v", err)
	}
	return p
}

// REQ-ACC-002, E24, BD-05: the proof is bound to one session, one origin and one action, signed by the accounts key only.
func TestFreshSignInProof(t *testing.T) {
	k := accountstest.NewKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	p := fresh(t, k, got.Token, accountstest.ActionHash)
	if p.Source != "noema_account" || !p.SingleUse || string(p.ActionHash) != accountstest.ActionHash || p.SessionId != got.Session.SessionId || p.Origin != contracts.FreshSignInProofV1OriginConsole {
		t.Fatalf("proof: %+v", p)
	}
	if string(p.IssuedAt) != "2026-12-31T09:00:00Z" || string(p.ExpiresAt) != "2026-12-31T09:05:00Z" || p.Signature.KeyId != accountsKey || len(p.AuthMethods) != 2 {
		t.Fatalf("proof: %+v", p)
	}
	unsigned := p
	unsigned.Signature = contracts.FreshSignInProofV1Signature{}
	body := map[string]any{}
	raw, _ := jsonMarshal(unsigned)
	_ = jsonUnmarshal(raw, &body)
	delete(body, "signature")
	canon, err := crypto.CanonicalJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	sig, _ := hex.DecodeString(p.Signature.Value)
	if !ed25519.Verify(k.Public, crypto.SigningMessage(accounts.ProofLabel, canon), sig) {
		t.Fatal("the signature does not verify over the label and the canonical proof")
	}
	if err := k.Service.VerifyProof(ctx, p, accounts.ProofCheck{SessionID: string(got.Session.SessionId), Origin: accounts.OriginConsole, ActionHash: accountstest.ActionHash}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

// REQ-ACC-002: a wrong password or an unenrolled code does not issue a proof; a session of another origin cannot.
func TestFreshSignInRefusals(t *testing.T) {
	k := accountstest.NewKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	for name, r := range map[string]accounts.FreshRequest{
		"wrong password": {Token: got.Token, Origin: accounts.OriginConsole, Password: "wrong", Code: accountstest.SecondCode, ActionHash: accountstest.ActionHash},
		"wrong code":     {Token: got.Token, Origin: accounts.OriginConsole, Password: accountstest.Password, Code: "wrong", ActionHash: accountstest.ActionHash},
		"no code":        {Token: got.Token, Origin: accounts.OriginConsole, Password: accountstest.Password, ActionHash: accountstest.ActionHash},
		"other origin":   {Token: got.Token, Origin: accounts.OriginDeveloper, Password: accountstest.Password, Code: accountstest.SecondCode, ActionHash: accountstest.ActionHash},
		"no hash":        {Token: got.Token, Origin: accounts.OriginConsole, Password: accountstest.Password, Code: accountstest.SecondCode},
		"hash not sha":   {Token: got.Token, Origin: accounts.OriginConsole, Password: accountstest.Password, Code: accountstest.SecondCode, ActionHash: "abc"},
		"no session":     {Token: "nope", Origin: accounts.OriginConsole, Password: accountstest.Password, Code: accountstest.SecondCode, ActionHash: accountstest.ActionHash},
	} {
		if _, err := k.Service.FreshSignIn(ctx, r); !errors.Is(err, accounts.ErrRefused) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// REQ-ACC-002, E24: one use, one session, one origin, one action, within its time, unaltered.
func TestVerifyProofRefusals(t *testing.T) {
	k := accountstest.NewKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	sid := string(got.Session.SessionId)
	ok := accounts.ProofCheck{SessionID: sid, Origin: accounts.OriginConsole, ActionHash: accountstest.ActionHash}
	p := fresh(t, k, got.Token, accountstest.ActionHash)

	other := fresh(t, k, got.Token, accountstest.ActionHash)
	tampered := other
	tampered.ActionHash = contracts.CommonV2Hash(accountstest.OtherHash)
	rekeyed := fresh(t, k, got.Token, accountstest.ActionHash)
	rekeyed.Signature.KeyId = "trust.ed25519.1"
	notSingle := fresh(t, k, got.Token, accountstest.ActionHash)
	notSingle.SingleUse = false
	for name, c := range map[string]struct {
		proof contracts.FreshSignInProofV1
		check accounts.ProofCheck
	}{
		"another session":      {fresh(t, k, got.Token, accountstest.ActionHash), accounts.ProofCheck{SessionID: "ses_01JOTHER", Origin: accounts.OriginConsole, ActionHash: accountstest.ActionHash}},
		"another origin":       {fresh(t, k, got.Token, accountstest.ActionHash), accounts.ProofCheck{SessionID: sid, Origin: accounts.OriginDeveloper, ActionHash: accountstest.ActionHash}},
		"another action":       {fresh(t, k, got.Token, accountstest.ActionHash), accounts.ProofCheck{SessionID: sid, Origin: accounts.OriginConsole, ActionHash: accountstest.OtherHash}},
		"a changed action":     {tampered, accounts.ProofCheck{SessionID: sid, Origin: accounts.OriginConsole, ActionHash: accountstest.OtherHash}},
		"a key that is not it": {rekeyed, ok},
		"not single use":       {notSingle, ok},
	} {
		if err := k.Service.VerifyProof(ctx, c.proof, c.check); !errors.Is(err, accounts.ErrRefused) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := k.Service.VerifyProof(ctx, p, ok); err != nil {
		t.Fatalf("first use: %v", err)
	}
	if err := k.Service.VerifyProof(ctx, p, ok); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("second use: %v", err)
	}
	late := fresh(t, k, got.Token, accountstest.ActionHash)
	k.Clock.Advance(accountstest.Values().ProofLifetime + time.Second)
	if err := k.Service.VerifyProof(ctx, late, ok); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("expired: %v", err)
	}
}

// BD-05: the service cannot be built on a key that is not the accounts identity.
func TestRefusesAKeyThatIsNotTheAccountsIdentity(t *testing.T) {
	for _, id := range []string{"trust.ed25519.1", "grant.hmac.1", "accounts.ed25519", ""} {
		if _, err := accountstest.Build(id); err == nil {
			t.Errorf("key %q was accepted", id)
		}
	}
}

// REQ-ACC-001, design 6: one reply for found and not found; the link is single use, expires, and ends every session.
func TestRecovery(t *testing.T) {
	k := accountstest.NewKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	r1, e1 := k.Service.RequestRecovery(ctx, accountstest.Email)
	r2, e2 := k.Service.RequestRecovery(ctx, "nobody@example.invalid")
	if e1 != nil || e2 != nil || r1 != r2 {
		t.Fatalf("replies differ: %+v %v / %+v %v", r1, e1, r2, e2)
	}
	if len(k.Mail.Sent) != 1 || k.Mail.Sent[0].Email != accountstest.Email {
		t.Fatalf("mail: %+v", k.Mail.Sent)
	}
	token := k.Mail.Sent[0].Token
	if err := k.Service.CompleteRecovery(ctx, token, "short"); !errors.Is(err, accounts.ErrWeakPassword) {
		t.Fatalf("a short password: %v", err)
	}
	if err := k.Service.CompleteRecovery(ctx, token, "a-brand-new-password"); err != nil {
		t.Fatalf("complete: %v", err)
	}
	if err := k.Service.CompleteRecovery(ctx, token, "another-new-password"); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("second use: %v", err)
	}
	if _, err := k.Service.Session(ctx, got.Token, accounts.OriginConsole); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a session survived recovery: %v", err)
	}
	if _, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: accountstest.Email, Password: "a-brand-new-password", Code: accountstest.SecondCode, Origin: accounts.OriginConsole}); err != nil {
		t.Fatalf("sign in with the new password: %v", err)
	}
}

func TestRecoveryLinkExpires(t *testing.T) {
	k := accountstest.NewKit(t, accountsKey)
	if _, err := k.Service.RequestRecovery(ctx, accountstest.Email); err != nil {
		t.Fatal(err)
	}
	k.Clock.Advance(accountstest.Values().RecoveryLifetime + time.Second)
	if err := k.Service.CompleteRecovery(ctx, k.Mail.Sent[0].Token, "a-brand-new-password"); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("expired link: %v", err)
	}
}

// REQ-ACC-001: a failed send changes nothing the caller sees; the failure is reported to operations through a hook.
func TestRecoveryMailFailureIsInvisibleToTheCaller(t *testing.T) {
	k := accountstest.NewKit(t, accountsKey)
	k.Mail.Fail = errors.New("smtp down")
	r, err := k.Service.RequestRecovery(ctx, accountstest.Email)
	want, _ := k.Service.RequestRecovery(ctx, "nobody@example.invalid")
	if err != nil || r != want {
		t.Fatalf("reply changed: %+v %v", r, err)
	}
	if len(k.MailFailed) == 0 {
		t.Fatal("the failure was not reported")
	}
}

// A found-but-unverified account gets the same reply and no mail.
func TestRecoveryForAnUnverifiedAccountSendsNothing(t *testing.T) {
	k := accountstest.NewKit(t, accountsKey)
	a := k.Store.Accounts[accountstest.AccountID]
	a.Verified = false
	k.Store.Accounts[accountstest.AccountID] = a
	if _, err := k.Service.RequestRecovery(ctx, accountstest.Email); err != nil || len(k.Mail.Sent) != 0 {
		t.Fatalf("%v %+v", err, k.Mail.Sent)
	}
}
