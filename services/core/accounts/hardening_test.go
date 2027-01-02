package accounts_test

import (
	"context"
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

// rehashing is a hasher that reports its hash as old until it is replaced by one of the current cost.
type rehashing struct{ *Hasher }

func (rehashing) NeedsRehash(hash string) bool  { return strings.HasPrefix(hash, "plain$") }
func (rehashing) Hash(p string) (string, error) { return "v2$" + p, nil }
func (rehashing) Verify(hash, p string) (bool, error) {
	return hash == "plain$"+p || hash == "v2$"+p, nil
}

type events struct{ got []string }

func (e *events) note(kind, accountID, detail string) {
	e.got = append(e.got, kind+":"+accountID+":"+detail)
}

func with(t *testing.T, edit func(*accounts.Deps)) (*kit, *events) {
	t.Helper()
	k := newKit(t, accountsKey)
	ev := &events{}
	_, priv, _ := ed25519.GenerateKey(nil)
	d := accounts.Deps{
		Settings: values(), Clock: k.Clock, IDs: ids.New(k.Clock, nil), Accounts: k.Store, Failures: k.Store, Sessions: k.Store, Spent: k.Store, Resets: k.Store, Invites: k.Store, Codes: k.Store,
		Hasher: k.Hasher, Second: Second{}, Mailer: k.Mail, Signer: Signer{ID: accountsKey, key: priv}, ProofKeys: map[string]ed25519.PublicKey{accountsKey: priv.Public().(ed25519.PublicKey)},
		MailFailed: func(string) {}, Event: ev.note,
	}
	edit(&d)
	svc, err := accounts.New(d)
	if err != nil {
		t.Fatal(err)
	}
	k.Service = svc
	k.Public = priv.Public().(ed25519.PublicKey)
	return k, ev
}

// Founder decision of 2 Jan 2027: a session idle for longer than the idle limit ends, and every read inside the limit writes the last-seen time, so it slides.
func TestASessionEndsWhenIdleAndSlidesWhileUsed(t *testing.T) {
	k := newKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	k.Clock.Advance(values().SessionIdle - time.Minute)
	if _, err := k.Service.Session(ctx, got.Token, accounts.OriginConsole); err != nil {
		t.Fatalf("inside the idle limit: %v", err)
	}
	k.Clock.Advance(values().SessionIdle - time.Minute) // past the limit since sign-in, inside it since the last use
	if _, err := k.Service.Session(ctx, got.Token, accounts.OriginConsole); err != nil {
		t.Fatalf("the last use did not slide the limit: %v", err)
	}
	k.Clock.Advance(values().SessionIdle + time.Second)
	if _, err := k.Service.Session(ctx, got.Token, accounts.OriginConsole); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("an idle session was accepted: %v", err)
	}
}

// The absolute lifetime still ends a session that is used all the time.
func TestAnActiveSessionStillEndsAtTheAbsoluteLifetime(t *testing.T) {
	k := newKit(t, accountsKey)
	got := signIn(t, k, accounts.OriginConsole)
	for elapsed := time.Duration(0); elapsed < values().SessionLifetime; elapsed += 10 * time.Minute {
		k.Clock.Advance(10 * time.Minute)
		if _, err := k.Service.Session(ctx, got.Token, accounts.OriginConsole); err != nil && elapsed+10*time.Minute < values().SessionLifetime {
			t.Fatalf("at %v: %v", elapsed, err)
		}
	}
	if _, err := k.Service.Session(ctx, got.Token, accounts.OriginConsole); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a session outlived its absolute lifetime: %v", err)
	}
}

// Founder decision: the next sign-in over the session limit is refused with a choice, nothing is evicted silently, and a chosen end is logged.
func TestTheSessionLimitRefusesWithAChoiceAndNeverEvictsSilently(t *testing.T) {
	k, ev := with(t, func(*accounts.Deps) {})
	a := signIn(t, k, accounts.OriginConsole)
	b := signIn(t, k, accounts.OriginConsole)
	_, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: Password, Code: SecondCode, Origin: accounts.OriginConsole})
	var limit *accounts.SessionLimitError
	if !errors.Is(err, accounts.ErrSessionLimit) || !errors.As(err, &limit) || len(limit.Sessions) != 2 {
		t.Fatalf("over the limit: %v", err)
	}
	for _, tok := range []string{a.Token, b.Token} {
		if _, err := k.Service.Session(ctx, tok, accounts.OriginConsole); err != nil {
			t.Fatalf("a session was evicted by a refused sign-in: %v", err)
		}
	}
	if len(ev.got) != 0 {
		t.Fatalf("an event without an eviction: %v", ev.got)
	}
	// a wrong password is a plain refusal: the list of sessions is shown only to someone who proved the credentials
	if _, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: "wrong-wrong-wrong", Code: SecondCode, Origin: accounts.OriginConsole}); errors.Is(err, accounts.ErrSessionLimit) {
		t.Fatal("the session list was shown for a wrong password")
	}
	k.Clock.Advance(values().DelayCap) // past the progressive delay after that failure
	end := string(a.Session.SessionId)
	if _, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: Password, Code: SecondCode, Origin: accounts.OriginConsole, EndSessionID: end}); err != nil {
		t.Fatalf("a chosen end: %v", err)
	}
	if _, err := k.Service.Session(ctx, a.Token, accounts.OriginConsole); !errors.Is(err, accounts.ErrRefused) {
		t.Fatal("the chosen session is still live")
	}
	if len(ev.got) != 1 || !strings.HasPrefix(ev.got[0], "session_ended:"+AccountID+":"+end) {
		t.Fatalf("the end was not logged: %v", ev.got)
	}
	if _, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: Password, Code: SecondCode, Origin: accounts.OriginConsole, EndSessionID: "ses_not_mine"}); !errors.Is(err, accounts.ErrSessionLimit) {
		t.Fatalf("an id that is not one of the account's sessions: %v", err)
	}
}

// Founder decision: a cooling-off after the threshold of failures for one account from one source, never a hard lockout: another source still signs in, and it ends with time.
func TestCoolingOffIsPerAccountAndSourceNeverAHardLockout(t *testing.T) {
	k := newKit(t, accountsKey)
	bad := accounts.SignInRequest{Email: Email, Password: "wrong-wrong-wrong", Code: SecondCode, Origin: accounts.OriginConsole, Source: "src-a"}
	for i := 0; i < values().LockoutThreshold; i++ {
		_, _ = k.Service.SignIn(ctx, bad)
	}
	good := accounts.SignInRequest{Email: Email, Password: Password, Code: SecondCode, Origin: accounts.OriginConsole, Source: "src-a"}
	if _, err := k.Service.SignIn(ctx, good); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("the cooling-off did not hold for the source: %v", err)
	}
	good.Source = "src-b"
	if _, err := k.Service.SignIn(ctx, good); err != nil {
		t.Fatalf("another source was locked out with it: %v", err)
	}
}

// Founder decision: a hash of an older cost is replaced at the next successful sign-in, and the replacement ends no session.
func TestAnOldHashIsReplacedAtTheNextSignIn(t *testing.T) {
	k, _ := with(t, func(d *accounts.Deps) { d.Hasher = rehashing{&Hasher{}} })
	first := signIn(t, k, accounts.OriginConsole)
	if got := k.Store.Accounts[AccountID].PasswordHash; got != "v2$"+Password {
		t.Fatalf("the hash was not replaced: %q", got)
	}
	if _, err := k.Service.Session(ctx, first.Token, accounts.OriginConsole); err != nil {
		t.Fatalf("the rehash ended the session: %v", err)
	}
	_ = context.Background()
}
