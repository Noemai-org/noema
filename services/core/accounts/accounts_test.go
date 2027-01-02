package accounts_test

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

const accountsKey = "accounts.ed25519.1"

var ctx = context.Background()

func signIn(t *testing.T, k *kit, origin accounts.Origin) accounts.Issued {
	t.Helper()
	got, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: Password, Code: SecondCode, Origin: origin})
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
	if err := values().Validate(); err != nil {
		t.Fatalf("injected values: %v", err)
	}
	for name, mutate := range map[string]func(*accounts.Settings){
		"SessionLifetime":   func(s *accounts.Settings) { s.SessionLifetime = 0 },
		"ProofLifetime":     func(s *accounts.Settings) { s.ProofLifetime = 0 },
		"RecoveryLifetime":  func(s *accounts.Settings) { s.RecoveryLifetime = 0 },
		"LockoutDuration":   func(s *accounts.Settings) { s.LockoutDuration = 0 },
		"LockoutThreshold":  func(s *accounts.Settings) { s.LockoutThreshold = 0 },
		"MinPasswordLength": func(s *accounts.Settings) { s.MinPasswordLength = 0 },
		"MaxPasswordLength": func(s *accounts.Settings) { s.MaxPasswordLength = 0 },
		"MaxEmailLength":    func(s *accounts.Settings) { s.MaxEmailLength = 0 },
		"InviteLifetime":    func(s *accounts.Settings) { s.InviteLifetime = 0 },
	} {
		s := values()
		mutate(&s)
		if err := s.Validate(); err == nil {
			t.Errorf("%s at zero must be refused", name)
		}
	}
}

// REQ-ACC-001, INV-12: the session view states what the service verified.
func TestSignInIssuesTheSessionShape(t *testing.T) {
	k := newKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	v := got.Session
	if got.Token == "" || string(v.AccountId) != AccountID || string(v.WorkspaceId) != Workspace {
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
	k := newKit(t, accountsKey)
	_, e1 := k.Service.SignIn(ctx, accounts.SignInRequest{Email: "nobody@example.invalid", Password: "x", Origin: accounts.OriginConsole})
	callsUnknown := k.Hasher.Calls
	k.Hasher.Calls = 0
	_, e2 := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: "wrong", Code: SecondCode, Origin: accounts.OriginConsole})
	if !errors.Is(e1, accounts.ErrRefused) || e1.Error() != e2.Error() || !errors.Is(e2, accounts.ErrRefused) {
		t.Fatalf("answers differ: %v / %v", e1, e2)
	}
	if callsUnknown != k.Hasher.Calls {
		t.Fatalf("an unknown email did %d password checks, a wrong password %d", callsUnknown, k.Hasher.Calls)
	}
}

// REQ-ACC-001: lockout is a Founder value; a locked account is refused with the same answer, and it ends with time.
func TestLockout(t *testing.T) {
	k := newKit(t, accountsKey)
	bad := accounts.SignInRequest{Email: Email, Password: "wrong", Code: SecondCode, Origin: accounts.OriginConsole}
	for i := 0; i < values().LockoutThreshold; i++ {
		if _, err := k.Service.SignIn(ctx, bad); !errors.Is(err, accounts.ErrRefused) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	good := accounts.SignInRequest{Email: Email, Password: Password, Code: SecondCode, Origin: accounts.OriginConsole}
	if _, err := k.Service.SignIn(ctx, good); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a locked account must refuse the right password: %v", err)
	}
	k.Clock.Advance(values().LockoutDuration + time.Second)
	if _, err := k.Service.SignIn(ctx, good); err != nil {
		t.Fatalf("after the lockout: %v", err)
	}
}

// REQ-ACC-001: an enrolled account needs its second factor; one without it gets a session that says so.
func TestSecondFactor(t *testing.T) {
	k := newKit(t, accountsKey)
	for _, code := range []string{"", "wrong"} {
		_, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: Password, Code: code, Origin: accounts.OriginConsole})
		if !errors.Is(err, accounts.ErrRefused) {
			t.Fatalf("code %q: %v", code, err)
		}
		k.Clock.Advance(values().DelayCap) // past the progressive delay after a failure
	}
	a := k.Store.Accounts[AccountID]
	a.SecondFactorEnrolled = false
	k.Store.Accounts[AccountID] = a
	got, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: Password, Origin: accounts.OriginConsole})
	if err != nil || got.Session.SecondFactor {
		t.Fatalf("not enrolled: %v %+v", err, got.Session)
	}
}

// E18: a session from one origin is refused on every other, and after it ends.
func TestSessionIsBoundToOneOrigin(t *testing.T) {
	k := newKit(t, accountsKey)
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
	k.Clock.Advance(values().SessionLifetime + time.Second)
	if _, err := k.Service.Session(ctx, got.Token, accounts.OriginConsole); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("expired: %v", err)
	}
}

func fresh(t *testing.T, k *kit, token string, hash string) contracts.FreshSignInProofV1 {
	t.Helper()
	p, err := k.Service.FreshSignIn(ctx, accounts.FreshRequest{Token: token, Origin: accounts.OriginConsole, Password: Password, Code: SecondCode, ActionHash: hash})
	if err != nil {
		t.Fatalf("fresh sign-in: %v", err)
	}
	return p
}

// REQ-ACC-002, E24, BD-05: the proof is bound to one session, one origin and one action, signed by the accounts key only.
func TestFreshSignInProof(t *testing.T) {
	k := newKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	p := fresh(t, k, got.Token, ActionHash)
	if p.Source != "noema_account" || !p.SingleUse || string(p.ActionHash) != ActionHash || p.SessionId != got.Session.SessionId || p.Origin != contracts.FreshSignInProofV1OriginConsole {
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
	if err := k.Service.VerifyProof(ctx, p, accounts.ProofCheck{SessionID: string(got.Session.SessionId), Origin: accounts.OriginConsole, ActionHash: ActionHash}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

// REQ-ACC-002: a wrong password or an unenrolled code does not issue a proof; a session of another origin cannot.
func TestFreshSignInRefusals(t *testing.T) {
	k := newKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	for name, r := range map[string]accounts.FreshRequest{
		"wrong password": {Token: got.Token, Origin: accounts.OriginConsole, Password: "wrong", Code: SecondCode, ActionHash: ActionHash},
		"wrong code":     {Token: got.Token, Origin: accounts.OriginConsole, Password: Password, Code: "wrong", ActionHash: ActionHash},
		"no code":        {Token: got.Token, Origin: accounts.OriginConsole, Password: Password, ActionHash: ActionHash},
		"other origin":   {Token: got.Token, Origin: accounts.OriginDeveloper, Password: Password, Code: SecondCode, ActionHash: ActionHash},
		"no hash":        {Token: got.Token, Origin: accounts.OriginConsole, Password: Password, Code: SecondCode},
		"hash not sha":   {Token: got.Token, Origin: accounts.OriginConsole, Password: Password, Code: SecondCode, ActionHash: "abc"},
		"no session":     {Token: "nope", Origin: accounts.OriginConsole, Password: Password, Code: SecondCode, ActionHash: ActionHash},
	} {
		if _, err := k.Service.FreshSignIn(ctx, r); !errors.Is(err, accounts.ErrRefused) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// REQ-ACC-002, E24: one use, one session, one origin, one action, within its time, unaltered.
func TestVerifyProofRefusals(t *testing.T) {
	k := newKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	sid := string(got.Session.SessionId)
	ok := accounts.ProofCheck{SessionID: sid, Origin: accounts.OriginConsole, ActionHash: ActionHash}
	p := fresh(t, k, got.Token, ActionHash)

	other := fresh(t, k, got.Token, ActionHash)
	tampered := other
	tampered.ActionHash = contracts.CommonV2Hash(OtherHash)
	rekeyed := fresh(t, k, got.Token, ActionHash)
	rekeyed.Signature.KeyId = "trust.ed25519.1"
	notSingle := fresh(t, k, got.Token, ActionHash)
	notSingle.SingleUse = false
	for name, c := range map[string]struct {
		proof contracts.FreshSignInProofV1
		check accounts.ProofCheck
	}{
		"another session":      {fresh(t, k, got.Token, ActionHash), accounts.ProofCheck{SessionID: "ses_01JOTHER", Origin: accounts.OriginConsole, ActionHash: ActionHash}},
		"another origin":       {fresh(t, k, got.Token, ActionHash), accounts.ProofCheck{SessionID: sid, Origin: accounts.OriginDeveloper, ActionHash: ActionHash}},
		"another action":       {fresh(t, k, got.Token, ActionHash), accounts.ProofCheck{SessionID: sid, Origin: accounts.OriginConsole, ActionHash: OtherHash}},
		"a changed action":     {tampered, accounts.ProofCheck{SessionID: sid, Origin: accounts.OriginConsole, ActionHash: OtherHash}},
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
	late := fresh(t, k, got.Token, ActionHash)
	k.Clock.Advance(values().ProofLifetime + time.Second)
	if err := k.Service.VerifyProof(ctx, late, ok); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("expired: %v", err)
	}
}

// BD-05: the service cannot be built on a key that is not the accounts identity.
func TestRefusesAKeyThatIsNotTheAccountsIdentity(t *testing.T) {
	for _, id := range []string{"trust.ed25519.1", "grant.hmac.1", "accounts.ed25519", ""} {
		if _, err := build(id); err == nil {
			t.Errorf("key %q was accepted", id)
		}
	}
}

// REQ-ACC-001, design 6: one reply for found and not found; the link is single use, expires, and ends every session.
func TestRecovery(t *testing.T) {
	k := newKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	r1, e1 := k.Service.RequestRecovery(ctx, Email)
	r2, e2 := k.Service.RequestRecovery(ctx, "nobody@example.invalid")
	if e1 != nil || e2 != nil || r1 != r2 {
		t.Fatalf("replies differ: %+v %v / %+v %v", r1, e1, r2, e2)
	}
	if len(k.Mail.Sent) != 1 || k.Mail.Sent[0].Email != Email {
		t.Fatalf("mail: %+v", k.Mail.Sent)
	}
	token := k.Mail.Sent[0].Token
	if err := k.Service.CompleteRecovery(ctx, token, "short"); !errors.Is(err, accounts.ErrPasswordLength) {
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
	if _, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: "a-brand-new-password", Code: SecondCode, Origin: accounts.OriginConsole}); err != nil {
		t.Fatalf("sign in with the new password: %v", err)
	}
}

func TestRecoveryLinkExpires(t *testing.T) {
	k := newKit(t, accountsKey)
	if _, err := k.Service.RequestRecovery(ctx, Email); err != nil {
		t.Fatal(err)
	}
	k.Clock.Advance(values().RecoveryLifetime + time.Second)
	if err := k.Service.CompleteRecovery(ctx, k.Mail.Sent[0].Token, "a-brand-new-password"); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("expired link: %v", err)
	}
}

// REQ-ACC-001: a failed send changes nothing the caller sees; the failure is reported to operations through a hook.
func TestRecoveryMailFailureIsInvisibleToTheCaller(t *testing.T) {
	k := newKit(t, accountsKey)
	k.Mail.Fail = errors.New("smtp down")
	r, err := k.Service.RequestRecovery(ctx, Email)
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
	k := newKit(t, accountsKey)
	a := k.Store.Accounts[AccountID]
	a.Verified = false
	k.Store.Accounts[AccountID] = a
	if _, err := k.Service.RequestRecovery(ctx, Email); err != nil || len(k.Mail.Sent) != 0 {
		t.Fatalf("%v %+v", err, k.Mail.Sent)
	}
}

// REQ-ACC-002, E24: a proof does not verify once its session is revoked or ended, or when no such session exists.
func TestProofIsRefusedAfterItsSessionEnds(t *testing.T) {
	k := newKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	check := accounts.ProofCheck{SessionID: string(got.Session.SessionId), Origin: accounts.OriginConsole, ActionHash: ActionHash}
	p := fresh(t, k, got.Token, ActionHash)
	if err := k.Store.RevokeAll(ctx, AccountID); err != nil {
		t.Fatal(err)
	}
	if err := k.Service.VerifyProof(ctx, p, check); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a proof verified after its session was revoked: %v", err)
	}
	k2 := newKit(t, accountsKey)
	g2 := signIn(t, k2, accounts.OriginConsole)
	p2 := fresh(t, k2, g2.Token, ActionHash)
	k2.Store.sessions = map[string]accounts.SessionRecord{}
	if err := k2.Service.VerifyProof(ctx, p2, accounts.ProofCheck{SessionID: string(g2.Session.SessionId), Origin: accounts.OriginConsole, ActionHash: ActionHash}); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a proof verified with no session: %v", err)
	}
}

// REQ-ACC-001: a password or an address past the Founder's maximum is refused before any hashing or lookup.
func TestOverLongInputsAreRefusedBeforeAnyWork(t *testing.T) {
	k := newKit(t, accountsKey)
	long := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = 'a'
		}
		return string(b)
	}
	v := values()
	if _, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: long(v.MaxPasswordLength + 1), Code: SecondCode, Origin: accounts.OriginConsole}); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("long password: %v", err)
	}
	if _, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: long(v.MaxEmailLength+1) + "@example.invalid", Password: Password, Code: SecondCode, Origin: accounts.OriginConsole}); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("long email: %v", err)
	}
	if k.Hasher.Calls != 0 {
		t.Fatalf("the hasher ran %d times on over-long input", k.Hasher.Calls)
	}
	if _, err := k.Service.RequestRecovery(ctx, long(v.MaxEmailLength+1)+"@example.invalid"); err != nil || k.Store.PutResets != 0 {
		t.Fatalf("long email recovery: %v, %d records", err, k.Store.PutResets)
	}
	if _, err := k.Service.RequestRecovery(ctx, Email); err != nil {
		t.Fatal(err)
	}
	if err := k.Service.CompleteRecovery(ctx, k.Mail.Sent[0].Token, long(v.MaxPasswordLength+1)); !errors.Is(err, accounts.ErrPasswordLength) {
		t.Fatalf("long new password: %v", err)
	}
	if err := k.Service.CompleteRecovery(ctx, k.Mail.Sent[0].Token, "a-brand-new-password"); err != nil {
		t.Fatalf("the link must survive a refused password: %v", err)
	}
}

// REQ-ACC-001: the new password, the end of every session and the reset of the failures happen in one step; if it fails nothing changes.
func TestRecoveryIsAtomic(t *testing.T) {
	k := newKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	if _, err := k.Service.RequestRecovery(ctx, Email); err != nil {
		t.Fatal(err)
	}
	k.Store.FailReplace = errors.New("database down")
	if err := k.Service.CompleteRecovery(ctx, k.Mail.Sent[0].Token, "a-brand-new-password"); err == nil {
		t.Fatal("a failed write must be an error")
	}
	if _, err := k.Service.Session(ctx, got.Token, accounts.OriginConsole); err != nil {
		t.Fatalf("a session ended although the password was not changed: %v", err)
	}
	if k.Store.Accounts[AccountID].PasswordHash != "plain$"+Password {
		t.Fatal("the password changed although the write failed")
	}
}

// REQ-ACC-001, design 6: a request for an unknown, an unverified and a known address does the same work on every port the caller's timing could reveal.
func TestRecoveryDoesTheSameWorkForKnownAndUnknownAddresses(t *testing.T) {
	work := func(email string, verified bool) (records, queued, real int) {
		k := newKit(t, accountsKey)
		a := k.Store.Accounts[AccountID]
		a.Verified = verified
		k.Store.Accounts[AccountID] = a
		if _, err := k.Service.RequestRecovery(ctx, email); err != nil {
			t.Fatal(err)
		}
		return k.Store.PutResets, k.Mail.Queued, len(k.Mail.Sent)
	}
	rk, qk, sk := work(Email, true)
	ru, qu, su := work("nobody@example.invalid", true)
	rv, qv, sv := work(Email, false)
	if rk != ru || rk != rv || qk != qu || qk != qv {
		t.Fatalf("work differs: known %d/%d, unknown %d/%d, unverified %d/%d", rk, qk, ru, qu, rv, qv)
	}
	if sk != 1 || su != 0 || sv != 0 {
		t.Fatalf("only a verified account may get a real message: %d %d %d", sk, su, sv)
	}
}

// A decoy link made for an address with no account can never be used.
func TestADecoyRecoveryLinkIsNeverAccepted(t *testing.T) {
	k := newKit(t, accountsKey)
	if _, err := k.Service.RequestRecovery(ctx, "nobody@example.invalid"); err != nil {
		t.Fatal(err)
	}
	for h := range k.Store.resets {
		rec := k.Store.resets[h]
		if rec.AccountID != "" {
			t.Fatalf("a decoy names an account: %+v", rec)
		}
	}
	if k.Store.PutResets != 1 {
		t.Fatalf("no decoy record stored: %d", k.Store.PutResets)
	}
}

// REQ-ACC-001, E18: signing out ends that session at once and leaves the account's other sessions.
func TestSignOutEndsOnlyThatSession(t *testing.T) {
	k := newKit(t, accountsKey)
	a := signIn(t, k, accounts.OriginConsole)
	b := signIn(t, k, accounts.OriginDeveloper)
	if err := k.Service.SignOut(ctx, a.Token, accounts.OriginConsole); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Service.Session(ctx, a.Token, accounts.OriginConsole); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("the session outlived sign-out: %v", err)
	}
	if _, err := k.Service.Session(ctx, b.Token, accounts.OriginDeveloper); err != nil {
		t.Fatalf("another session ended: %v", err)
	}
	if err := k.Service.SignOut(ctx, "not-a-token", accounts.OriginConsole); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("an unknown token signed out: %v", err)
	}
}

// REQ-ACC-001, INV-12: only an administrator invites; the invitation is single use, expires, carries the roles the administrator chose in their own workspace, and the message is queued.
func TestAnInvitationCreatesOneAccountOnce(t *testing.T) {
	k := newKit(t, accountsKey)
	admin := signIn(t, k, accounts.OriginConsole)
	if _, err := k.Service.Invite(ctx, admin.Token, accounts.OriginConsole, "new.person@example.invalid", []accounts.Role{accounts.RoleAudit}); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("an account without the administrator role invited: %v", err)
	}
	a := k.Store.Accounts[AccountID]
	a.Roles = append(a.Roles, accounts.RoleAdministrator)
	k.Store.Accounts[AccountID] = a
	admin = signIn(t, k, accounts.OriginConsole)
	if _, err := k.Service.Invite(ctx, admin.Token, accounts.OriginConsole, "new.person@example.invalid", nil); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("an invitation with no role: %v", err)
	}
	if _, err := k.Service.Invite(ctx, admin.Token, accounts.OriginConsole, "new.person@example.invalid", []accounts.Role{accounts.RoleAudit}); err != nil {
		t.Fatal(err)
	}
	if len(k.Mail.Invites) != 1 {
		t.Fatalf("%d invitation messages queued", len(k.Mail.Invites))
	}
	token := k.Mail.Invites[0].Token
	if err := k.Service.AcceptInvite(ctx, token, "a-long-enough-password"); err != nil {
		t.Fatal(err)
	}
	made, found, _ := k.Store.ByEmail(ctx, "new.person@example.invalid")
	if !found || made.WorkspaceID != Workspace || len(made.Roles) != 1 || made.Roles[0] != accounts.RoleAudit || made.Verified != true {
		t.Fatalf("the account made: %+v %v", made, found)
	}
	if err := k.Service.AcceptInvite(ctx, token, "a-long-enough-password"); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("an invitation was used twice: %v", err)
	}
}

// An invitation that expired, or whose password is outside the limits, makes no account; a short password does not use the invitation up.
func TestAnInvitationExpiresAndItsPasswordIsChecked(t *testing.T) {
	k := newKit(t, accountsKey)
	a := k.Store.Accounts[AccountID]
	a.Roles = append(a.Roles, accounts.RoleAdministrator)
	k.Store.Accounts[AccountID] = a
	admin := signIn(t, k, accounts.OriginConsole)
	if _, err := k.Service.Invite(ctx, admin.Token, accounts.OriginConsole, "late@example.invalid", []accounts.Role{accounts.RoleOps}); err != nil {
		t.Fatal(err)
	}
	token := k.Mail.Invites[0].Token
	if err := k.Service.AcceptInvite(ctx, token, "short"); !errors.Is(err, accounts.ErrPasswordLength) {
		t.Fatalf("a short password: %v", err)
	}
	k.Clock.Advance(values().InviteLifetime + time.Second)
	if err := k.Service.AcceptInvite(ctx, token, "a-long-enough-password"); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("an expired invitation: %v", err)
	}
	if _, found, _ := k.Store.ByEmail(ctx, "late@example.invalid"); found {
		t.Fatal("an expired invitation made an account")
	}
}
