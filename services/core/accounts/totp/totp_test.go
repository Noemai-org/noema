package totp_test

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts/totp"
)

// fake is a stand-in code generator for tests only: production supplies the approved library's generator behind totp.Generator (OD-P-363, the library is not in go.mod yet).
type fake struct{}

func (fake) Code(secret string, counter uint64) (string, error) {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], counter)
	h := sha256.Sum256(append([]byte(secret), b[:]...))
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(h[:4])%1000000), nil
}

type secrets map[string]string

func (s secrets) Secret(_ context.Context, id string) (string, bool, error) {
	v, ok := s[id]
	return v, ok, nil
}

type used struct {
	mu sync.Mutex
	m  map[string]bool
}

func (u *used) Spend(_ context.Context, id string, counter uint64) (bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	k := fmt.Sprintf("%s/%d", id, counter)
	if u.m[k] {
		return false, nil
	}
	u.m[k] = true
	return true, nil
}

var t0 = time.Date(2027, 1, 2, 9, 0, 10, 0, time.UTC)

func checker(t *testing.T) *totp.Checker {
	t.Helper()
	one := 1
	c, err := totp.New(totp.Config{Period: 30 * time.Second, Skew: &one}, fake{}, secrets{"acc_1": "synthetic-secret"}, &used{m: map[string]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func codeAt(t *testing.T, at time.Time) string {
	t.Helper()
	code, _ := fake{}.Code("synthetic-secret", uint64(at.Unix()/30))
	return code
}

// Founder decision of 2 Jan 2027: the period and the skew are required values with no default.
func TestPeriodAndSkewAreRequired(t *testing.T) {
	neg, one := -1, 1
	for _, cfg := range []totp.Config{{}, {Period: 30 * time.Second}, {Skew: &one}, {Period: 30 * time.Second, Skew: &neg}} {
		if _, err := totp.New(cfg, fake{}, secrets{}, &used{m: map[string]bool{}}); err == nil {
			t.Fatalf("accepted %+v", cfg)
		}
	}
}

// Right code, wrong code.
func TestARightCodeIsAcceptedAndAWrongOneIsNot(t *testing.T) {
	c := checker(t)
	if ok, err := c.Verify(context.Background(), "acc_1", "000000x", t0); ok || err != nil {
		t.Fatalf("a wrong code: %v %v", ok, err)
	}
	if ok, err := c.Verify(context.Background(), "acc_1", codeAt(t, t0), t0); !ok || err != nil {
		t.Fatalf("a right code: %v %v", ok, err)
	}
	if ok, _ := c.Verify(context.Background(), "nobody", codeAt(t, t0), t0); ok {
		t.Fatal("an account with no secret accepted a code")
	}
}

// Reused: each code is single use.
func TestACodeIsSingleUse(t *testing.T) {
	c := checker(t)
	code := codeAt(t, t0)
	if ok, _ := c.Verify(context.Background(), "acc_1", code, t0); !ok {
		t.Fatal("first use")
	}
	if ok, _ := c.Verify(context.Background(), "acc_1", code, t0); ok {
		t.Fatal("a code was accepted twice")
	}
	if ok, _ := c.Verify(context.Background(), "acc_1", code, t0.Add(time.Second)); ok {
		t.Fatal("a code was accepted twice at another instant of its step")
	}
}

// Skew: one step either side is accepted; two steps are not.
func TestOneStepOfSkewEitherSideAndNoMore(t *testing.T) {
	for _, tc := range []struct {
		offset time.Duration
		want   bool
	}{{-30 * time.Second, true}, {30 * time.Second, true}, {-60 * time.Second, false}, {60 * time.Second, false}} {
		c := checker(t)
		ok, err := c.Verify(context.Background(), "acc_1", codeAt(t, t0.Add(tc.offset)), t0)
		if err != nil || ok != tc.want {
			t.Fatalf("offset %v: got %v, want %v", tc.offset, ok, tc.want)
		}
	}
}

// Two racing uses of one code: exactly one wins.
func TestRacingUsesOfOneCodeHaveOneWinner(t *testing.T) {
	c := checker(t)
	code := codeAt(t, t0)
	var wins int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := c.Verify(context.Background(), "acc_1", code, t0); ok {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("%d winners", wins)
	}
}
