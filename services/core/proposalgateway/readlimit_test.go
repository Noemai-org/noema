package proposalgateway

// ING-24 (the Founder's configuration of 3 Jan 2027, R27; REQ-TRU-012, REQ-API-006; INV-30, AGENT-16). The status read's token buckets: per session, per agent and per tenant. The
// values are configuration with no default (these tests inject their own, SYNTHETIC); a refused read reaches neither the Journal nor the Runner, so the action's state is unchanged.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// testReads are SYNTHETIC test values, not the Founder's: a small session burst makes the tests short.
var testReads = ReadLimits{SessionPerMinute: 60, SessionBurst: 3, AgentPerMinute: 120, AgentBurst: 5, TenantPerMinute: 1200, TenantBurst: 8}

// roomyReads is a limiter no test of another subject can reach: SYNTHETIC values far above what any of them sends.
func roomyReads(t *testing.T, now func() time.Time) *ReadLimiter {
	t.Helper()
	const room = 1 << 20
	rl, err := NewReadLimiter(ReadLimits{SessionPerMinute: room, SessionBurst: room, AgentPerMinute: room, AgentBurst: room, TenantPerMinute: room, TenantBurst: room}, now)
	if err != nil {
		t.Fatal(err)
	}
	return rl
}

func newReadLimiter(t *testing.T, l ReadLimits) (*ReadLimiter, *time.Time) {
	t.Helper()
	now := time.Date(2027, 1, 3, 9, 0, 0, 0, time.UTC)
	rl, err := NewReadLimiter(l, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	return rl, &now
}

func TestTheSessionBucketHoldsItsBurstAndRefillsAtItsRate(t *testing.T) {
	rl, now := newReadLimiter(t, testReads)
	for i := 0; i < testReads.SessionBurst; i++ {
		if ok, _ := rl.Allow("ten_A", "agt_A", "ses_A", 1); !ok {
			t.Fatalf("read %d of the burst was refused", i+1)
		}
	}
	ok, wait := rl.Allow("ten_A", "agt_A", "ses_A", 1)
	if ok || wait != time.Second {
		t.Fatalf("a read over the burst: ok=%v, wait=%v; want refused and a 1 s wait (60 per minute)", ok, wait)
	}
	*now = now.Add(time.Second)
	if ok, _ := rl.Allow("ten_A", "agt_A", "ses_A", 1); !ok {
		t.Error("a second later, one token was not back")
	}
	if ok, _ := rl.Allow("ten_A", "agt_A", "ses_A", 1); ok {
		t.Error("a second later only one token was back, yet two reads passed")
	}
}

func TestTheAgentBucketIsSharedBySessionsAndTheTenantBucketByAgents(t *testing.T) {
	rl, _ := newReadLimiter(t, testReads)
	n := 0
	for i := 0; i < 20; i++ {
		ses := "ses_" + string(rune('A'+i%4)) // four sessions of one agent, each under its own burst
		if ok, _ := rl.Allow("ten_A", "agt_A", ses, 1); ok {
			n++
		}
	}
	if n != testReads.AgentBurst {
		t.Errorf("one agent got %d reads through four sessions; want its burst of %d", n, testReads.AgentBurst)
	}
	m := 0
	for i := 0; i < 30; i++ {
		agent := "agt_" + string(rune('B'+i%6))
		if ok, _ := rl.Allow("ten_B", agent, "ses_"+agent+string(rune('a'+i)), 1); ok {
			m++
		}
	}
	if m != testReads.TenantBurst {
		t.Errorf("one tenant got %d reads through six agents; want its burst of %d", m, testReads.TenantBurst)
	}
	if ok, _ := rl.Allow("ten_C", "agt_A", "ses_A", 1); !ok {
		t.Error("another tenant's bucket was drained by the first tenant")
	}
}

// A refused read takes nothing from any bucket: it must not drain the agent's or the tenant's tokens.
func TestARefusedReadConsumesNothing(t *testing.T) {
	rl, _ := newReadLimiter(t, testReads)
	for i := 0; i < testReads.SessionBurst; i++ {
		rl.Allow("ten_A", "agt_A", "ses_A", 1)
	}
	for i := 0; i < 50; i++ {
		rl.Allow("ten_A", "agt_A", "ses_A", 1) // all refused by the session bucket
	}
	if ok, _ := rl.Allow("ten_A", "agt_A", "ses_B", 1); !ok {
		t.Error("the refused reads of one session drained its agent's bucket")
	}
}

func TestTheRetryAfterIsTheLongestWaitOfTheEmptyBucketsRoundedUpToASecond(t *testing.T) {
	l := ReadLimits{SessionPerMinute: 120, SessionBurst: 1, AgentPerMinute: 30, AgentBurst: 1, TenantPerMinute: 1200, TenantBurst: 5}
	rl, _ := newReadLimiter(t, l)
	rl.Allow("ten_A", "agt_A", "ses_A", 1)
	ok, wait := rl.Allow("ten_A", "agt_A", "ses_A", 1)
	if ok || wait != 2*time.Second {
		t.Fatalf("ok=%v wait=%v; want refused and 2 s (the agent refills at 30 per minute, the session at 0.5 s)", ok, wait)
	}
}

// A read that costs more than a bucket can ever hold is refused at once and takes nothing.
func TestAReadLargerThanTheBurstIsRefusedAndTakesNothing(t *testing.T) {
	rl, _ := newReadLimiter(t, testReads)
	if ok, _ := rl.Allow("ten_A", "agt_A", "ses_A", testReads.SessionBurst+1); ok {
		t.Error("a read larger than the session burst passed")
	}
	if ok, _ := rl.Allow("ten_A", "agt_A", "ses_A", testReads.SessionBurst); !ok {
		t.Error("the refused oversize read took tokens")
	}
}

func TestIdleBucketsAreSweptSoTheMapDoesNotGrowWithoutBound(t *testing.T) {
	rl, now := newReadLimiter(t, testReads)
	for i := 0; i < 100; i++ {
		rl.Allow("ten_A", "agt_A", "ses_"+strings.Repeat("x", i%7)+string(rune('a'+i%26)), 1)
	}
	before := rl.size()
	*now = now.Add(time.Hour)
	rl.Allow("ten_Z", "agt_Z", "ses_Z", 1)
	if after := rl.size(); after >= before {
		t.Errorf("buckets before %d, after an idle hour %d; want fewer", before, after)
	}
}

func TestNoDefaultsForTheReadLimits(t *testing.T) {
	for _, m := range []func(l *ReadLimits){
		func(l *ReadLimits) { l.SessionPerMinute = 0 }, func(l *ReadLimits) { l.SessionBurst = 0 }, func(l *ReadLimits) { l.AgentPerMinute = 0 },
		func(l *ReadLimits) { l.AgentBurst = -1 }, func(l *ReadLimits) { l.TenantPerMinute = 0 }, func(l *ReadLimits) { l.TenantBurst = 0 },
	} {
		l := testReads
		m(&l)
		if _, err := NewReadLimiter(l, func() time.Time { return time.Time{} }); !errors.Is(err, ErrReadLimitsNotSet) {
			t.Errorf("limits %+v: err = %v, want ErrReadLimitsNotSet", l, err)
		}
	}
	if _, err := NewReadLimiter(ReadLimits{}, func() time.Time { return time.Time{} }); !errors.Is(err, ErrReadLimitsNotSet) {
		t.Error("the zero limits were accepted")
	}
	if _, err := NewReadLimiter(testReads, nil); err == nil {
		t.Error("a limiter without a clock was accepted")
	}
}

func TestLoadReadLimitsReadsOneDocumentAndRefusesTheRest(t *testing.T) {
	doc := `{"session_per_minute":60,"session_burst":10,"agent_per_minute":120,"agent_burst":20,"tenant_per_minute":1200,"tenant_burst":100}`
	l, err := LoadReadLimits(strings.NewReader(doc))
	if err != nil || l.SessionPerMinute != 60 || l.SessionBurst != 10 || l.AgentPerMinute != 120 || l.AgentBurst != 20 || l.TenantPerMinute != 1200 || l.TenantBurst != 100 {
		t.Fatalf("limits %+v, err %v", l, err)
	}
	for name, bad := range map[string]string{
		"missing": `{"session_per_minute":60}`, "zero": strings.Replace(doc, `"session_burst":10`, `"session_burst":0`, 1), "unknown": strings.Replace(doc, `{`, `{"x":1,`, 1),
		"repeated": strings.Replace(doc, `{`, `{"session_burst":1,`, 1), "text": strings.Replace(doc, `"session_burst":10`, `"session_burst":"10"`, 1), "empty": ``, "array": `[]`,
		"trailing": doc + `{}`,
	} {
		if _, err := LoadReadLimits(strings.NewReader(bad)); !errors.Is(err, ErrReadLimitsNotSet) {
			t.Errorf("%s: err = %v, want ErrReadLimitsNotSet", name, err)
		}
	}
}

type countingRunner struct {
	Runner
	calls int
}

func (c *countingRunner) State(ctx context.Context, s understanding.AgentSession, corr, proposal string) (View, error) {
	c.calls++
	return c.Runner.State(ctx, s, corr, proposal)
}

// R27: a read over the limit is answered 429 with Retry-After and the words "read rate-limited, action state unchanged"; the Runner and the Journal are not touched.
func TestAStatusReadOverTheLimitIsRefusedBeforeAnyStateIsRead(t *testing.T) {
	w := newWorld(t, true)
	run := &countingRunner{Runner: w.r}
	rl, _ := newReadLimiter(t, ReadLimits{SessionPerMinute: 60, SessionBurst: 1, AgentPerMinute: 60, AgentBurst: 1, TenantPerMinute: 60, TenantBurst: 1})
	w.g.c.Run, w.g.c.Reads = run, rl
	read := func() *Refusal {
		_, r := w.g.Status(context.Background(), w.signed(w.key, "agk_SYNTH01", http.MethodGet, tPath+"/prp_SYNTH01", nil), "prp_SYNTH01", "corr_SYNTH01")
		return r
	}
	first := read()
	if first != nil && first.Status == http.StatusTooManyRequests {
		t.Fatalf("the first read was refused: %+v", first)
	}
	before := run.calls
	r := read()
	if r == nil || r.Status != http.StatusTooManyRequests || r.Class != contracts.ErrorsV5AgentReasonClassTRYLATER || r.RetryAfter <= 0 {
		t.Fatalf("second read: %+v; want 429, TRY_LATER and a Retry-After", r)
	}
	if !strings.Contains(r.Message, "rate-limited") || !strings.Contains(r.Message, "unchanged") {
		t.Errorf("message %q does not say the read was rate-limited and the action unchanged", r.Message)
	}
	if run.calls != before {
		t.Error("a refused read reached the Runner")
	}
	env := Envelope(r, "corr_SYNTH01")
	if env.Error.Message != r.Message {
		t.Errorf("the envelope's message %q is not the refusal's %q", env.Error.Message, r.Message)
	}
}

// Fail closed: a gateway with no read limiter answers no status read.
func TestAGatewayWithoutReadLimitsAnswersNoStatusRead(t *testing.T) {
	if _, err := New(Config{Enabled: true, Audience: "a", Keys: nil}); err == nil {
		t.Fatal("an incomplete configuration was accepted")
	}
	w := newWorld(t, true)
	w.g.c.Reads = nil
	if _, r := w.g.Status(context.Background(), w.signed(w.key, "agk_SYNTH01", http.MethodGet, tPath+"/prp_SYNTH01", nil), "prp_SYNTH01", "corr_SYNTH01"); r == nil || r.Status != http.StatusServiceUnavailable || r.Code != "INTERNAL_ERROR" {
		t.Errorf("a status read without read limits: %+v; want the fail-closed 503", r)
	}
}
