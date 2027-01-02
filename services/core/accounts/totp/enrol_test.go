package totp_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts/totp"
)

// memVault is an in-memory totp.Vault for tests.
type memVault struct {
	mu        sync.Mutex
	staged    map[string]string
	confirmed map[string]string
	spent     map[string]bool
}

func newVault() *memVault {
	return &memVault{staged: map[string]string{}, confirmed: map[string]string{}, spent: map[string]bool{}}
}
func (v *memVault) Stage(_ context.Context, id, secret string, _ time.Time) (bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.confirmed[id]; ok {
		return false, nil
	}
	v.staged[id] = secret
	return true, nil
}
func (v *memVault) Staged(_ context.Context, id string) (string, bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	s, ok := v.staged[id]
	return s, ok, nil
}
func (v *memVault) Secret(_ context.Context, id string) (string, bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	s, ok := v.confirmed[id]
	return s, ok, nil
}
func (v *memVault) Confirm(_ context.Context, id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.confirmed[id] = v.staged[id]
	delete(v.staged, id)
	return nil
}
func (v *memVault) Spend(_ context.Context, id string, counter uint64) (bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	k := id + "/" + string(rune(counter))
	if v.spent[k] {
		return false, nil
	}
	v.spent[k] = true
	return true, nil
}

// counting is an entropy reader whose bytes differ from call to call (tests only).
type counting struct{ n byte }

func (c *counting) Read(p []byte) (int, error) {
	for i := range p {
		c.n++
		p[i] = c.n
	}
	return len(p), nil
}

func enroller(t *testing.T, v *memVault) *totp.Enroller {
	t.Helper()
	one := 1
	e, err := totp.NewEnroller(totp.Config{Period: 30 * time.Second, Skew: &one}, fake{}, v, totp.EnrolConfig{Issuer: "Decurrent"}, &counting{})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// R55: Begin makes a fresh secret for the account, stages it (not yet in force) and returns the secret and the otpauth URI the person's app reads. Nothing is enrolled until a code from
// the app is confirmed.
func TestBeginStagesASecretAndTheAccountIsNotEnrolledUntilConfirmed(t *testing.T) {
	v := newVault()
	e := enroller(t, v)
	start, err := e.Begin(context.Background(), "acc_1", "ada@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	if len(start.Secret) < 16 || !strings.HasPrefix(start.URI, "otpauth://totp/Decurrent:ada@example.invalid?") || !strings.Contains(start.URI, "secret="+start.Secret) || !strings.Contains(start.URI, "issuer=Decurrent") {
		t.Fatalf("start: %+v", start)
	}
	if _, enrolled, _ := v.Secret(context.Background(), "acc_1"); enrolled {
		t.Fatal("Begin enrolled the account")
	}
	if ok, _ := e.Confirm(context.Background(), "acc_1", "000000", t0); ok {
		t.Fatal("a wrong code confirmed")
	}
	if _, enrolled, _ := v.Secret(context.Background(), "acc_1"); enrolled {
		t.Fatal("a wrong code enrolled the account")
	}
	code, _ := fake{}.Code(start.Secret, uint64(t0.Unix()/30))
	if ok, err := e.Confirm(context.Background(), "acc_1", code, t0); !ok || err != nil {
		t.Fatalf("a right code: %v %v", ok, err)
	}
	if _, enrolled, _ := v.Secret(context.Background(), "acc_1"); !enrolled {
		t.Fatal("a right code did not enrol the account")
	}
}

// The code that confirms an enrolment is spent: it cannot also be the next sign-in's code.
func TestTheConfirmingCodeIsSpent(t *testing.T) {
	v := newVault()
	e := enroller(t, v)
	start, _ := e.Begin(context.Background(), "acc_1", "ada@example.invalid")
	code, _ := fake{}.Code(start.Secret, uint64(t0.Unix()/30))
	if ok, _ := e.Confirm(context.Background(), "acc_1", code, t0); !ok {
		t.Fatal("confirm")
	}
	one := 1
	c, _ := totp.New(totp.Config{Period: 30 * time.Second, Skew: &one}, fake{}, v, v)
	if ok, _ := c.Verify(context.Background(), "acc_1", code, t0); ok {
		t.Fatal("the confirming code was accepted again at sign-in")
	}
}

// An account that is enrolled cannot be re-enrolled by Begin (a lost device needs a reset, which is the Administrator's and a later decision): Begin refuses and changes nothing.
func TestAnEnrolledAccountCannotBeReEnrolled(t *testing.T) {
	v := newVault()
	e := enroller(t, v)
	start, _ := e.Begin(context.Background(), "acc_1", "a@example.invalid")
	code, _ := fake{}.Code(start.Secret, uint64(t0.Unix()/30))
	_, _ = e.Confirm(context.Background(), "acc_1", code, t0)
	if _, err := e.Begin(context.Background(), "acc_1", "a@example.invalid"); !errors.Is(err, totp.ErrAlreadyEnrolled) {
		t.Fatalf("re-enrol: %v", err)
	}
}

func TestConfirmWithNothingStagedIsFalse(t *testing.T) {
	e := enroller(t, newVault())
	if ok, err := e.Confirm(context.Background(), "acc_9", "123456", t0); ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
}

// Two enrolments get two different secrets.
func TestEverySecretIsNew(t *testing.T) {
	e := enroller(t, newVault())
	a, _ := e.Begin(context.Background(), "acc_1", "a@example.invalid")
	b, _ := e.Begin(context.Background(), "acc_2", "b@example.invalid")
	if a.Secret == b.Secret {
		t.Fatal("two accounts got one secret")
	}
}
