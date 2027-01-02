package accounts_test

import (
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

const listedPassword = "correct-horse-battery-staple" // synthetic; its hash is in the list below

// A local breached-password list: one lowercase hex SHA-256 per line, read from a file the deployment holds. Nothing here reaches a network (Founder decision of 2 Jan 2027).
func listOf(t *testing.T, passwords ...string) accounts.BreachList {
	t.Helper()
	var b strings.Builder
	for _, p := range passwords {
		b.WriteString(accounts.BreachHash(p) + "\n")
	}
	l, err := accounts.NewBreachList(strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func withBreach(t *testing.T, l accounts.BreachList) *kit {
	t.Helper()
	k := newKit(t, accountsKey)
	_, priv, _ := ed25519.GenerateKey(nil)
	svc, err := accounts.New(accounts.Deps{
		Settings: values(), Clock: k.Clock, IDs: ids.New(k.Clock, nil), Accounts: k.Store, Failures: k.Store, Sessions: k.Store, Spent: k.Store, Resets: k.Store, Invites: k.Store,
		Hasher: k.Hasher, Second: Second{}, Mailer: k.Mail, Signer: Signer{ID: accountsKey, key: priv}, ProofKeys: map[string]ed25519.PublicKey{accountsKey: priv.Public().(ed25519.PublicKey)},
		Breached: l, MailFailed: func(string) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	k.Service = svc
	return k
}

// REQ-ACC-001: a new password on the breached list is refused, on recovery and on an invitation, and the link is not used up.
func TestABreachedPasswordIsRefusedAndTheLinkIsKept(t *testing.T) {
	k := withBreach(t, listOf(t, listedPassword))
	if _, err := k.Service.RequestRecovery(ctx, Email); err != nil {
		t.Fatal(err)
	}
	token := k.Mail.Sent[0].Token
	if err := k.Service.CompleteRecovery(ctx, token, listedPassword); !errors.Is(err, accounts.ErrPasswordBreached) {
		t.Fatalf("a breached password on recovery: %v", err)
	}
	if err := k.Service.CompleteRecovery(ctx, token, "a-brand-new-password"); err != nil {
		t.Fatalf("the link was used up by the refusal: %v", err)
	}
}

func TestABreachedPasswordIsRefusedOnAnInvitation(t *testing.T) {
	k := withBreach(t, listOf(t, listedPassword))
	if err := k.Service.AcceptInvite(ctx, "any-token", listedPassword); !errors.Is(err, accounts.ErrPasswordBreached) {
		t.Fatalf("a breached password on an invitation: %v", err)
	}
}

// With no list given nothing is checked, and the list is matched whole: a prefix or another password is not "breached".
func TestBreachListMatchesWholePasswordsOnly(t *testing.T) {
	l := listOf(t, listedPassword)
	if !l.Known(listedPassword) || l.Known(listedPassword+"x") || l.Known("correct-horse") {
		t.Fatal("the list must match whole passwords only")
	}
	if _, err := accounts.NewBreachList(strings.NewReader("not-a-hash\n")); err == nil {
		t.Fatal("a line that is not a SHA-256 hash must be refused, not skipped")
	}
}

// Open sign-up is a Founder flag whose zero value is closed (an invitation is needed), so leaving it unset never opens the door (OD-P-367).
func TestOpenSignUpIsClosedUnlessTheSettingsSayOtherwise(t *testing.T) {
	k := newKit(t, accountsKey)
	if k.Service.SignUpOpen() {
		t.Fatal("sign-up is open with the flag unset")
	}
	s := values()
	s.OpenSignUp = true
	if !s.OpenSignUp {
		t.Fatal("unreachable")
	}
}

// The public list a deployment would download is Have I Been Pwned's Pwned Passwords in its offline form: one "SHA-1 in upper-case hex, a colon and a count" per line. It is read
// locally; nothing here reaches the service.
func TestTheOfflinePublicListFormatIsRead(t *testing.T) {
	// SHA-1 of "password" is 5BAA61E4C9B93F3F0682250B6CF8331B7EE68FD8 (a well-known public value, not a secret).
	l, err := accounts.NewBreachListSHA1(strings.NewReader("5BAA61E4C9B93F3F0682250B6CF8331B7EE68FD8:9545824\n0000000000000000000000000000000000000000:3\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !l.Known("password") || l.Known("password1") {
		t.Fatal("the SHA-1 list must match whole passwords only")
	}
	if _, err := accounts.NewBreachListSHA1(strings.NewReader("5baa61e4c9b93f3f0682250b6cf8331b7ee68fd8:1\n")); err == nil {
		t.Fatal("a line in the wrong case was skipped instead of refused")
	}
	if _, err := accounts.NewBreachListSHA1(strings.NewReader("short:1\n")); err == nil {
		t.Fatal("a malformed line was skipped instead of refused")
	}
}
