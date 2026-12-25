package actions_test

// UI-08 slice 3 (REQ-SEC-001, REQ-TRU-010; INV-12, INV-16, INV-21; A1905, A2021): an action the console starts is bound to one exact action and one use. The hash the console puts in the authorisation
// request is the one the control plane's verifier computes for the same tenant and handoff, and a pending action is spent by the first call to Take, right or wrong. All data is SYNTHETIC.

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/actions"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const (
	tenant = "ten_aa"
	ref    = "hof_01A"
)

// The console computes the hash without importing the verifier; this test, which may, proves the two are one value for a spread of inputs (A2021: bound to that exact action).
func TestTheHashIsTheOneTheVerifierComputes(t *testing.T) {
	for _, c := range [][2]string{{tenant, ref}, {"ten_Zz9", "hof_" + strings.Repeat("a", 32)}, {"ten_ab", "hof_Ab"}} {
		want, err := operator.OpenActionHash(c[0], c[1])
		if err != nil {
			t.Fatal(err)
		}
		got, err := actions.OpenHash(c[0], c[1])
		if err != nil || got != want {
			t.Errorf("%v: got %q (%v), the verifier computes %q", c, got, err, want)
		}
	}
}

func TestTheHashRefusesWhatIsNotATenantAndAHandoff(t *testing.T) {
	for _, c := range [][2]string{{"", ref}, {tenant, ""}, {"tenant_1", ref}, {tenant, "case_1"}, {tenant, "hof_a"}, {tenant, "hof_" + strings.Repeat("a", 33)}, {tenant, ref + `","x":"`}, {tenant + "\n", ref}, {tenant, ref + "\n"}} {
		if h, err := actions.OpenHash(c[0], c[1]); err == nil {
			t.Errorf("%q %q gave %q", c[0], c[1], h)
		}
	}
	a, _ := actions.OpenHash(tenant, ref)
	b, _ := actions.OpenHash(tenant, "hof_01B")
	c, _ := actions.OpenHash("ten_bb", ref)
	if a == b || a == c || b == c {
		t.Error("two different actions have one hash")
	}
}

// tclock is a clock a test can move forward and back (clock jumps); clock.Manual never runs backwards.
type tclock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *tclock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *tclock) After(d time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	ch <- c.Now().Add(d)
	return ch
}
func (c *tclock) Advance(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

var _ clock.Clock = (*tclock)(nil)

func store(t *testing.T) (*actions.Store, *tclock) {
	t.Helper()
	clk := &tclock{t: time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)}
	s, err := actions.New(actions.Config{Clock: clk, TTL: time.Minute, Max: 3})
	if err != nil {
		t.Fatal(err)
	}
	return s, clk
}

func pend(session string) actions.Pending {
	return actions.Pending{Session: session, Kind: actions.KindHandoffOpen, HandoffRef: ref}
}

func TestAPendingActionIsSpentByTheFirstTake(t *testing.T) {
	s, _ := store(t)
	if err := s.Add("state_1", pend("sess_a")); err != nil {
		t.Fatal(err)
	}
	p, ok := s.Take("state_1")
	if !ok || p.HandoffRef != ref || p.Kind != actions.KindHandoffOpen || p.Session != "sess_a" {
		t.Fatalf("%+v %v", p, ok)
	}
	if _, ok := s.Take("state_1"); ok {
		t.Error("a pending action was taken twice (replayed callback)")
	}
	if _, ok := s.Take("never_given"); ok {
		t.Error("a guessed state was taken")
	}
}

func TestAPendingActionExpiresAndAClockThatJumpedBackEndsIt(t *testing.T) {
	s, clk := store(t)
	_ = s.Add("state_1", pend("sess_a"))
	clk.Advance(time.Minute + time.Second)
	if _, ok := s.Take("state_1"); ok {
		t.Error("an expired pending action was taken")
	}
	_ = s.Add("state_2", pend("sess_a"))
	clk.Advance(-2 * time.Hour)
	if _, ok := s.Take("state_2"); ok {
		t.Error("a pending action was taken after the clock jumped back past its start")
	}
}

func TestASessionHoldsOnePendingActionAndTheStoreIsBounded(t *testing.T) {
	s, _ := store(t)
	_ = s.Add("state_1", pend("sess_a"))
	_ = s.Add("state_2", pend("sess_a"))
	if _, ok := s.Take("state_1"); ok {
		t.Error("a session kept two pending actions")
	}
	_ = s.Add("state_3", pend("sess_b"))
	_ = s.Add("state_4", pend("sess_c"))
	_ = s.Add("state_5", pend("sess_d"))
	if s.Len() > 3 {
		t.Errorf("%d held, the bound is 3", s.Len())
	}
}

func TestTheStoreRefusesWhatItCannotBind(t *testing.T) {
	s, _ := store(t)
	for name, p := range map[string]actions.Pending{
		"no session":                 {Kind: actions.KindHandoffOpen, HandoffRef: ref},
		"no kind":                    {Session: "s", HandoffRef: ref},
		"a kind of the next release": {Session: "s", Kind: "mode.change", HandoffRef: ref},
		"no handoff":                 {Session: "s", Kind: actions.KindHandoffOpen},
	} {
		if err := s.Add("state_x", p); err == nil {
			t.Errorf("%s: added", name)
		}
	}
	if err := s.Add("", pend("s")); err == nil {
		t.Error("an empty state was added")
	}
	if _, err := actions.New(actions.Config{}); err == nil {
		t.Error("a store with no clock, no length and no bound was built")
	}
}
