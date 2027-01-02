package session_test

// UI-08 slice 1 (REQ-UI-003, REQ-SEC-001; A2021 design hook, A2028): the server-side session held in process memory. Lengths and bounds are required and have no default; the cookie
// value is 256 random bits and is never stored; an expired, ended or clock-jumped session is one "no". SYNTHETIC identities.

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

var t0 = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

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
func (c *tclock) Add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

var _ clock.Clock = (*tclock)(nil)

func newStore(t *testing.T, mod func(*session.Config)) (*session.Store, *tclock) {
	t.Helper()
	clk := &tclock{t: t0}
	cfg := session.Config{Clock: clk, Absolute: time.Hour, Idle: 10 * time.Minute, Max: 4, MaxPerPrincipal: 2}
	if mod != nil {
		mod(&cfg)
	}
	s, err := session.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s, clk
}

func who(sub string) session.Identity {
	return session.Identity{Subject: sub, Role: access.Ops, AuthTime: t0.Add(-30 * time.Second)}
}

func TestTheConfigurationHasNoDefault(t *testing.T) {
	clk := &tclock{t: t0}
	good := session.Config{Clock: clk, Absolute: time.Hour, Idle: time.Minute, Max: 2, MaxPerPrincipal: 1}
	if _, err := session.New(good); err != nil {
		t.Fatal(err)
	}
	for name, mod := range map[string]func(*session.Config){
		"no clock": func(c *session.Config) { c.Clock = nil }, "no absolute": func(c *session.Config) { c.Absolute = 0 }, "no idle": func(c *session.Config) { c.Idle = 0 },
		"no bound": func(c *session.Config) { c.Max = 0 }, "no per principal": func(c *session.Config) { c.MaxPerPrincipal = 0 },
		"idle above absolute": func(c *session.Config) { c.Idle = 2 * time.Hour }, "per principal above the bound": func(c *session.Config) { c.MaxPerPrincipal = 3 },
	} {
		c := good
		mod(&c)
		if _, err := session.New(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestACookieValueIs256RandomBitsAndIsNeverStored(t *testing.T) {
	s, _ := newStore(t, nil)
	seen := map[string]bool{}
	for i := 0; i < 3; i++ {
		tok, sess, err := s.Create(who("usr_a" + string(rune('a'+i))))
		if err != nil {
			t.Fatal(err)
		}
		if len(tok) != 43 { // 32 bytes, base64url, no padding
			t.Errorf("token length %d", len(tok))
		}
		if seen[tok] {
			t.Error("a token repeated")
		}
		seen[tok] = true
		if sess.CSRF == "" || sess.CSRF == tok || len(sess.CSRF) != 43 {
			t.Errorf("csrf %q", sess.CSRF)
		}
	}
	for tok := range seen {
		for _, k := range s.HeldKeys() {
			if strings.Contains(k, tok) || k == tok {
				t.Error("the cookie value is held in the store: only its hash may be")
			}
		}
	}
}

func TestLookupFindsTheSessionAndAnUnknownValueIsNo(t *testing.T) {
	s, _ := newStore(t, nil)
	tok, _, _ := s.Create(who("usr_a"))
	got, ok := s.Lookup(tok)
	if !ok || got.Subject != "usr_a" || got.Role != access.Ops {
		t.Fatalf("lookup: %+v %v", got, ok)
	}
	for _, bad := range []string{"", "x", tok + "x", tok[:len(tok)-1], strings.ToUpper(tok), strings.Repeat("A", 4096)} {
		if _, ok := s.Lookup(bad); ok {
			t.Errorf("%q found", bad)
		}
	}
}

func TestTheIdleEndSlidesAndTheAbsoluteEndDoesNot(t *testing.T) {
	s, clk := newStore(t, nil)
	tok, _, _ := s.Create(who("usr_a"))
	for i := 0; i < 5; i++ { // five 9-minute gaps: 45 minutes, always inside the idle length
		clk.Add(9 * time.Minute)
		if _, ok := s.Lookup(tok); !ok {
			t.Fatalf("the session ended at step %d inside the idle length", i)
		}
	}
	clk.Add(10*time.Minute + time.Second)
	if _, ok := s.Lookup(tok); ok {
		t.Fatal("the session lived past the idle length")
	}
	tok, _, _ = s.Create(who("usr_b"))
	for i := 0; i < 6; i++ { // 9, 18 ... 54 minutes since creation: never idle, inside the absolute hour
		clk.Add(9 * time.Minute)
		if _, ok := s.Lookup(tok); !ok {
			t.Fatalf("ended early at step %d", i)
		}
	}
	clk.Add(9 * time.Minute) // 63 minutes since creation: past the absolute hour though never idle
	if _, ok := s.Lookup(tok); ok {
		t.Fatal("the session lived past the absolute length")
	}
}

func TestAnEndedSessionIsGoneAndEndingTwiceIsHarmless(t *testing.T) {
	s, _ := newStore(t, nil)
	tok, _, _ := s.Create(who("usr_a"))
	s.End(tok)
	s.End(tok)
	s.End("unknown")
	if _, ok := s.Lookup(tok); ok {
		t.Fatal("found after End")
	}
	if s.Len() != 0 {
		t.Fatalf("len %d", s.Len())
	}
}

// A clock that moved back is not trusted: a session whose last use is in the future ends (INV-21, fail closed).
func TestAClockMovedBackEndsTheSession(t *testing.T) {
	s, clk := newStore(t, nil)
	tok, _, _ := s.Create(who("usr_a"))
	clk.Add(5 * time.Minute)
	if _, ok := s.Lookup(tok); !ok {
		t.Fatal("not found")
	}
	clk.Add(-20 * time.Minute)
	if _, ok := s.Lookup(tok); ok {
		t.Fatal("found with the clock behind the last use")
	}
	if s.Len() != 0 {
		t.Fatal("the session was kept")
	}
}

func TestTheBoundEndsTheOldestIdleSession(t *testing.T) {
	s, clk := newStore(t, nil) // Max 4, per principal 2
	var toks []string
	for _, u := range []string{"usr_a", "usr_b", "usr_c", "usr_d"} {
		tok, _, err := s.Create(who(u))
		if err != nil {
			t.Fatal(err)
		}
		toks = append(toks, tok)
		clk.Add(time.Second)
	}
	// touch the first so the second is now the oldest idle
	if _, ok := s.Lookup(toks[0]); !ok {
		t.Fatal("first lost")
	}
	clk.Add(time.Second)
	tok5, _, err := s.Create(who("usr_e"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Len() != 4 {
		t.Fatalf("len %d, want the bound 4", s.Len())
	}
	if _, ok := s.Lookup(toks[1]); ok {
		t.Error("the oldest idle session survived")
	}
	for _, tok := range []string{toks[0], toks[2], toks[3], tok5} {
		if _, ok := s.Lookup(tok); !ok {
			t.Error("a newer session was ended")
		}
	}
}

func TestOnePersonHoldsAtMostTheirShare(t *testing.T) {
	s, clk := newStore(t, nil) // per principal 2
	a1, _, _ := s.Create(who("usr_a"))
	clk.Add(time.Second)
	a2, _, _ := s.Create(who("usr_a"))
	clk.Add(time.Second)
	a3, _, _ := s.Create(who("usr_a"))
	if _, ok := s.Lookup(a1); ok {
		t.Error("the third sign-in of one person did not end their oldest")
	}
	for _, tok := range []string{a2, a3} {
		if _, ok := s.Lookup(tok); !ok {
			t.Error("a newer session of the person was ended")
		}
	}
	other, _, _ := s.Create(who("usr_b"))
	if _, ok := s.Lookup(other); !ok {
		t.Error("another person's session was ended")
	}
}

func TestSessionsAreIsolatedByPerson(t *testing.T) {
	s, _ := newStore(t, nil)
	ta, _, _ := s.Create(session.Identity{Subject: "usr_a", Role: access.Ops, AuthTime: t0})
	tb, _, _ := s.Create(session.Identity{Subject: "usr_b", Role: access.Approver, AuthTime: t0})
	a, _ := s.Lookup(ta)
	b, _ := s.Lookup(tb)
	if a.Subject == b.Subject || a.Role == b.Role || a.CSRF == b.CSRF {
		t.Fatal("two sessions share a field")
	}
}

// The hook of slice 2 (A2021, A1905): a fresh sign-in is judged only by the signed login time the provider gave, never by the age of the session.
func TestFreshnessIsTheSignedLoginTimeAndNotTheSessionAge(t *testing.T) {
	s, clk := newStore(t, nil)
	tok, _, _ := s.Create(session.Identity{Subject: "usr_a", Role: access.Ops, AuthTime: t0.Add(-100 * time.Second)})
	if !s.Fresh(tok, 300*time.Second) {
		t.Fatal("a login 100 s old is not fresh within 300 s")
	}
	clk.Add(5 * time.Minute) // the session is used and stays alive, the login ages
	if _, ok := s.Lookup(tok); !ok {
		t.Fatal("session ended")
	}
	if s.Fresh(tok, 300*time.Second) {
		t.Fatal("a session that is used stays fresh: freshness must be the login time")
	}
	if s.Fresh("unknown", time.Hour) || s.Fresh(tok, 0) {
		t.Fatal("fresh for an unknown session or a zero age")
	}
	late := session.Identity{Subject: "usr_b", Role: access.Ops, AuthTime: t0.Add(10 * time.Minute)} // a login time in the future of this clock
	tok2, _, _ := s.Create(late)
	if s.Fresh(tok2, time.Hour) {
		t.Fatal("a login time in the future counted as fresh")
	}
}

func TestConcurrentUseIsSafeAndHoldsTheBound(t *testing.T) {
	s, _ := newStore(t, func(c *session.Config) { c.Max = 8; c.MaxPerPrincipal = 8 })
	var wg sync.WaitGroup
	var made int32
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tok, _, err := s.Create(who("usr_" + string(rune('a'+i%20))))
			if err == nil {
				atomic.AddInt32(&made, 1)
				s.Lookup(tok)
				if i%3 == 0 {
					s.End(tok)
				}
			}
		}(i)
	}
	wg.Wait()
	if made != 64 {
		t.Errorf("%d created", made)
	}
	if s.Len() > 8 {
		t.Errorf("len %d over the bound", s.Len())
	}
}

// A page left open polls the server; the poll is liveness, not use. Peek reads a session and does not slide the idle end, so an unattended page does not keep a session alive for ever.
func TestPeekDoesNotSlideTheIdleEnd(t *testing.T) {
	s, clk := newStore(t, nil)
	tok, _, _ := s.Create(who("usr_a"))
	clk.Add(9 * time.Minute)
	if _, ok := s.Peek(tok); !ok {
		t.Fatal("peek: not found inside the idle length")
	}
	clk.Add(2 * time.Minute) // 11 minutes since the last use, the peek was not one
	if _, ok := s.Lookup(tok); ok {
		t.Fatal("a peek kept the session alive")
	}
	tok2, _, _ := s.Create(who("usr_b"))
	clk.Add(9 * time.Minute)
	if _, ok := s.Lookup(tok2); !ok {
		t.Fatal("lookup: not found")
	}
	clk.Add(9 * time.Minute)
	if _, ok := s.Peek(tok2); !ok {
		t.Fatal("a lookup did not slide the idle end")
	}
	if _, ok := s.Peek("unknown"); ok {
		t.Fatal("peek found an unknown session")
	}
}
