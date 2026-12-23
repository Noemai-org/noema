package confirm_test

// TRU-24 (REQ-TRU-017 (b), (d); INV-17, INV-03; A1787; SYNTHETIC): standing fails closed. A source that panics, a typed nil source and a nil source are each a refusal, never a pass and never a crash.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

type panicSource struct{}

func (panicSource) Standing(context.Context, string, string) (confirm.Standing, error) {
	panic("synthetic source panic")
}

type ptrSource struct{ n int }

func (s *ptrSource) Standing(context.Context, string, string) (confirm.Standing, error) {
	s.n++ // a nil receiver panics here
	return confirm.StandingActive, nil
}

func liveCtx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

func TestASourceThatPanicsIsARefusalNotACrash(t *testing.T) { // REQ-TRU-017, INV-17
	if err := confirm.CheckStanding(liveCtx(t), panicSource{}, "ten_a", "usr_a"); !errors.Is(err, confirm.ErrStanding) {
		t.Fatalf("a panicking source: %v", err)
	}
}

func TestATypedNilSourceIsARefusalNotACrash(t *testing.T) { // REQ-TRU-017, INV-17: a nil pointer inside the interface is "no source"
	var s *ptrSource
	if err := confirm.CheckStanding(liveCtx(t), s, "ten_a", "usr_a"); !errors.Is(err, confirm.ErrStanding) {
		t.Fatalf("a typed nil source: %v", err)
	}
	if err := confirm.CheckStanding(liveCtx(t), nil, "ten_a", "usr_a"); !errors.Is(err, confirm.ErrStanding) {
		t.Fatalf("a nil source: %v", err)
	}
}
