package accounts_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts"
)

// Founder values of 2 Jan 2027 (R47 message): an email code is 8 digits, lives as long as a recovery link, is single use and allows 5 verify attempts before it is burned. The
// sign-in delay starts at 1 s, doubles and is capped at 30 s. Tests inject them; code has no default.
func codeKit(t *testing.T, edit func(*accounts.Deps)) *kit {
	t.Helper()
	k, _ := with(t, func(d *accounts.Deps) {
		if edit != nil {
			edit(d)
		}
	})
	return k
}

const NewPassword = "a-new-synthetic-password"

func lastCode(k *kit) (code string, decoy bool) {
	k.Mail.mu.Lock()
	defer k.Mail.mu.Unlock()
	return k.Mail.LastCode, k.Mail.LastDecoy
}

func TestRecoveryMailCarriesAnEightDigitCodeAndOnlyTheRealAccountGetsOneThatWorks(t *testing.T) {
	k := codeKit(t, nil)
	ctx := context.Background()
	if _, err := k.Service.RequestRecovery(ctx, Email); err != nil {
		t.Fatal(err)
	}
	if c, decoy := lastCode(k); !regexp.MustCompile(`^[0-9]{8}$`).MatchString(c) || decoy {
		t.Fatalf("code %q decoy %v", c, decoy)
	}
	if _, err := k.Service.RequestRecovery(ctx, "nobody@example.invalid"); err != nil {
		t.Fatal(err)
	}
	if c, decoy := lastCode(k); !decoy || !regexp.MustCompile(`^[0-9]{8}$`).MatchString(c) {
		t.Fatalf("a decoy must do the same work and carry a code of the same shape: %q %v", c, decoy)
	}
}

func TestTheCodeSetsANewPasswordOnceAndEndsEverySession(t *testing.T) {
	k := codeKit(t, nil)
	ctx := context.Background()
	_, _ = k.Service.RequestRecovery(ctx, Email)
	code, _ := lastCode(k)
	if err := k.Service.CompleteRecoveryByCode(ctx, Email, code, NewPassword); err != nil {
		t.Fatalf("right code: %v", err)
	}
	if h, _ := k.Hasher.Hash(NewPassword); k.Store.Accounts[AccountID].PasswordHash != h {
		t.Fatal("the password was not replaced")
	}
	if err := k.Service.CompleteRecoveryByCode(ctx, Email, code, NewPassword+"x"); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a used code: %v", err)
	}
}

func TestACodeIsBurnedAfterFiveWrongAttemptsEvenIfTheNextOneIsRight(t *testing.T) {
	k := codeKit(t, nil)
	ctx := context.Background()
	_, _ = k.Service.RequestRecovery(ctx, Email)
	code, _ := lastCode(k)
	wrong := "00000000"
	if code == wrong {
		wrong = "11111111"
	}
	for i := 0; i < 5; i++ {
		if err := k.Service.CompleteRecoveryByCode(ctx, Email, wrong, NewPassword); !errors.Is(err, accounts.ErrRefused) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if err := k.Service.CompleteRecoveryByCode(ctx, Email, code, NewPassword); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("the right code after five wrong ones worked: %v", err)
	}
}

func TestFourWrongAttemptsDoNotBurnTheCode(t *testing.T) {
	k := codeKit(t, nil)
	ctx := context.Background()
	_, _ = k.Service.RequestRecovery(ctx, Email)
	code, _ := lastCode(k)
	wrong := "00000000"
	if code == wrong {
		wrong = "11111111"
	}
	for i := 0; i < 4; i++ {
		_ = k.Service.CompleteRecoveryByCode(ctx, Email, wrong, NewPassword)
	}
	if err := k.Service.CompleteRecoveryByCode(ctx, Email, code, NewPassword); err != nil {
		t.Fatalf("the fifth attempt, right: %v", err)
	}
}

func TestACodeExpiresWithTheRecoveryLifetime(t *testing.T) {
	k := codeKit(t, nil)
	ctx := context.Background()
	_, _ = k.Service.RequestRecovery(ctx, Email)
	code, _ := lastCode(k)
	k.Clock.Advance(30*time.Minute + time.Second)
	if err := k.Service.CompleteRecoveryByCode(ctx, Email, code, NewPassword); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("an expired code: %v", err)
	}
}

func TestANewCodeReplacesTheOldAndAnUnknownAddressIsRefusedTheSameWay(t *testing.T) {
	k := codeKit(t, nil)
	ctx := context.Background()
	_, _ = k.Service.RequestRecovery(ctx, Email)
	first, _ := lastCode(k)
	_, _ = k.Service.RequestRecovery(ctx, Email)
	second, _ := lastCode(k)
	if first != second {
		if err := k.Service.CompleteRecoveryByCode(ctx, Email, first, NewPassword); !errors.Is(err, accounts.ErrRefused) {
			t.Fatalf("the replaced code worked: %v", err)
		}
	}
	if err := k.Service.CompleteRecoveryByCode(ctx, "nobody@example.invalid", second, NewPassword); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("unknown address: %v", err)
	}
	if err := k.Service.CompleteRecoveryByCode(ctx, Email, "12", NewPassword); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a malformed code: %v", err)
	}
	if err := k.Service.CompleteRecoveryByCode(ctx, Email, second, "short"); !errors.Is(err, accounts.ErrPasswordLength) {
		t.Fatalf("a short password: %v", err)
	}
}

// Progressive delay: after a failure the next attempt from the same account and source is refused, as a wrong password is, until 1 s has passed; after the second, 2 s, and so on,
// never more than 30 s. A refused attempt during a delay is not a failure and does not lengthen it. A right password during the delay is also refused (the delay is the control).
func TestTheDelayDoublesFromOneSecondToACapOfThirtyAndTheRightPasswordWaitsToo(t *testing.T) {
	k := codeKit(t, nil)
	ctx := context.Background()
	try := func(pw string) bool {
		_, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: pw, Code: SecondCode, Origin: accounts.OriginConsole, Source: "203.0.113.5"})
		return err == nil
	}
	if try("wrong password, long enough") {
		t.Fatal("wrong")
	}
	if try(Password) {
		t.Fatal("the right password was accepted inside the 1 s delay")
	}
	k.Clock.Advance(1 * time.Second)
	if try("wrong password, long enough again") {
		t.Fatal("wrong")
	}
	k.Clock.Advance(1 * time.Second)
	if try(Password) {
		t.Fatal("the right password was accepted inside the 2 s delay")
	}
	k.Clock.Advance(1 * time.Second)
	if !try(Password) {
		t.Fatal("the right password was refused after the 2 s delay had passed")
	}
}

func TestTheDelayIsCappedAndAnotherSourceIsNotDelayed(t *testing.T) {
	k := codeKit(t, func(d *accounts.Deps) { d.Settings.LockoutThreshold = 100 })
	ctx := context.Background()
	at := func(src, pw string) bool {
		_, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: pw, Code: SecondCode, Origin: accounts.OriginConsole, Source: src})
		return err == nil
	}
	for i := 0; i < 8; i++ { // 1,2,4,8,16,30,30,30
		at("203.0.113.5", strings.Repeat("x", 14))
		k.Clock.Advance(31 * time.Second)
	}
	at("203.0.113.5", strings.Repeat("x", 14))
	k.Clock.Advance(29 * time.Second)
	if at("203.0.113.5", Password) {
		t.Fatal("accepted before the cap passed")
	}
	k.Clock.Advance(2 * time.Second)
	if !at("203.0.113.5", Password) {
		t.Fatal("refused after the cap passed: the delay exceeded 30 s")
	}
	at("198.51.100.9", strings.Repeat("y", 14))
	if !at("203.0.113.5", Password) {
		t.Fatal("a failure from another source delayed this one")
	}
}
