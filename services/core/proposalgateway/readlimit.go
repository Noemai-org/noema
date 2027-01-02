package proposalgateway

// ING-24 (the Founder's configuration of 3 Jan 2027, R27; REQ-TRU-012, REQ-API-006; AGENT-16). The status read's server-side token buckets: one per session, one per agent
// and one per tenant. A read spends a token from all three or from none, so a refused read drains nothing. Every value is configuration with no default; the bucket
// state is a rate counter and nothing else: it holds no action state and decides nothing about a write (INV-30 concerns the Record, which a read never touches).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"sync"
	"time"
)

// ReadLimits are the three buckets of the status read. The rate is per minute; the burst is the bucket's capacity.
type ReadLimits struct {
	SessionPerMinute int
	SessionBurst     int
	AgentPerMinute   int
	AgentBurst       int
	TenantPerMinute  int
	TenantBurst      int
}

// ErrReadLimitsNotSet: a read limit is missing or not positive, or the document that carries them is not one. The gateway then answers no status read (fail closed).
var ErrReadLimitsNotSet = errors.New("proposalgateway: the status read limits are not configured (no default, AGENT-16)")

// Valid is nil only when every value is set and positive.
func (l ReadLimits) Valid() error {
	if l.SessionPerMinute <= 0 || l.SessionBurst <= 0 || l.AgentPerMinute <= 0 || l.AgentBurst <= 0 || l.TenantPerMinute <= 0 || l.TenantBurst <= 0 {
		return ErrReadLimitsNotSet
	}
	return nil
}

type bucket struct {
	tokens float64
	at     time.Time
}

// ReadLimiter holds the buckets. It is safe for concurrent use.
type ReadLimiter struct {
	l       ReadLimits
	now     func() time.Time
	mu      sync.Mutex
	buckets map[string]*bucket
	sweepAt time.Time
}

// NewReadLimiter builds the limiter. It refuses limits that are not all set and positive, and a missing clock.
func NewReadLimiter(l ReadLimits, now func() time.Time) (*ReadLimiter, error) {
	if err := l.Valid(); err != nil {
		return nil, err
	}
	if now == nil {
		return nil, errors.New("proposalgateway: the read limiter needs the gateway's clock")
	}
	return &ReadLimiter{l: l, now: now, buckets: map[string]*bucket{}}, nil
}

// lane is one bucket's key and its shape.
type lane struct {
	key   string
	rate  float64 // tokens per nanosecond
	burst float64
}

func perNano(perMinute int) float64 { return float64(perMinute) / float64(time.Minute) }

func (r *ReadLimiter) lanes(tenant, agent, sessionRef string) []lane {
	return []lane{
		{"s\x00" + tenant + "\x00" + agent + "\x00" + sessionRef, perNano(r.l.SessionPerMinute), float64(r.l.SessionBurst)},
		{"a\x00" + tenant + "\x00" + agent, perNano(r.l.AgentPerMinute), float64(r.l.AgentBurst)},
		{"t\x00" + tenant, perNano(r.l.TenantPerMinute), float64(r.l.TenantBurst)},
	}
}

// refilled is the bucket's tokens at now, at most its burst. A bucket not yet seen is full.
func (l lane) refilled(b *bucket, now time.Time) float64 {
	if b == nil {
		return l.burst
	}
	t := b.tokens + float64(now.Sub(b.at))*l.rate
	if t > l.burst {
		return l.burst
	}
	return t
}

// Allow spends n tokens from the session's, the agent's and the tenant's bucket, or from none. When it refuses it returns how long until the emptiest bucket could
// serve n, rounded up to a whole second and at least one; a read of more than a bucket can ever hold is refused with no wait (the caller must send fewer).
func (r *ReadLimiter) Allow(tenant, agent, sessionRef string, n int) (bool, time.Duration) {
	cost := float64(n)
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sweep(now)
	ls := r.lanes(tenant, agent, sessionRef)
	have := make([]float64, len(ls))
	var wait time.Duration
	ok := true
	for i, l := range ls {
		if cost > l.burst {
			return false, 0
		}
		have[i] = l.refilled(r.buckets[l.key], now)
		if have[i] < cost {
			ok = false
			if w := time.Duration(math.Ceil((cost - have[i]) / l.rate)); w > wait {
				wait = w
			}
		}
	}
	if !ok {
		if secs := (wait + time.Second - 1) / time.Second * time.Second; secs > time.Second {
			return false, secs
		}
		return false, time.Second
	}
	for i, l := range ls {
		r.buckets[l.key] = &bucket{tokens: have[i] - cost, at: now}
	}
	return true, 0
}

// sweep drops the buckets that have refilled to full: they hold the same state as a bucket not yet seen. It runs at most once a minute.
func (r *ReadLimiter) sweep(now time.Time) {
	if now.Before(r.sweepAt) {
		return
	}
	r.sweepAt = now.Add(time.Minute)
	for k, b := range r.buckets {
		if b.tokens+float64(now.Sub(b.at))*r.rateOf(k) >= r.burstOf(k) {
			delete(r.buckets, k)
		}
	}
}

func (r *ReadLimiter) rateOf(key string) float64 {
	switch key[0] {
	case 's':
		return perNano(r.l.SessionPerMinute)
	case 'a':
		return perNano(r.l.AgentPerMinute)
	}
	return perNano(r.l.TenantPerMinute)
}

func (r *ReadLimiter) burstOf(key string) float64 {
	switch key[0] {
	case 's':
		return float64(r.l.SessionBurst)
	case 'a':
		return float64(r.l.AgentBurst)
	}
	return float64(r.l.TenantBurst)
}

func (r *ReadLimiter) size() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.buckets)
}

// maxReadLimitsDocument bounds the document read: six numbers need far less.
const maxReadLimitsDocument = 4096

func readLimitSettings(l *ReadLimits) map[string]*int {
	return map[string]*int{
		"session_per_minute": &l.SessionPerMinute, "session_burst": &l.SessionBurst, "agent_per_minute": &l.AgentPerMinute,
		"agent_burst": &l.AgentBurst, "tenant_per_minute": &l.TenantPerMinute, "tenant_burst": &l.TenantBurst,
	}
}

func readNotSet(why string, err error) error {
	if err != nil {
		return fmt.Errorf("%w: %s: %v", ErrReadLimitsNotSet, why, err)
	}
	return fmt.Errorf("%w: %s", ErrReadLimitsNotSet, why)
}

// LoadReadLimits reads one settings document: a JSON object with the six settings, each a positive whole number. A setting that is missing, repeated, unknown, not a
// whole number or not positive is refused, and so is anything after the object. There is no default.
func LoadReadLimits(r io.Reader) (ReadLimits, error) {
	dec := json.NewDecoder(io.LimitReader(r, maxReadLimitsDocument))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return ReadLimits{}, readNotSet("the document is not one JSON object", err)
	}
	var l ReadLimits
	set := readLimitSettings(&l)
	seen := map[string]bool{}
	for dec.More() {
		kt, err := dec.Token()
		key, isKey := kt.(string)
		if err != nil || !isKey {
			return ReadLimits{}, readNotSet("a setting name cannot be read", err)
		}
		dst, known := set[key]
		if !known {
			return ReadLimits{}, readNotSet("unknown setting "+strconv.Quote(key), nil)
		}
		if seen[key] {
			return ReadLimits{}, readNotSet("repeated setting "+key, nil)
		}
		seen[key] = true
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return ReadLimits{}, readNotSet("the value of "+key+" cannot be read", err)
		}
		n, err := strconv.ParseInt(string(raw), 10, 64)
		if err != nil || n <= 0 || n > math.MaxInt32 {
			return ReadLimits{}, readNotSet(key+" is not a positive whole number in range", nil)
		}
		*dst = int(n)
	}
	if _, err := dec.Token(); err != nil {
		return ReadLimits{}, readNotSet("the object is not closed", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return ReadLimits{}, readNotSet("something follows the object", nil)
	}
	if err := l.Valid(); err != nil {
		return ReadLimits{}, readNotSet("a setting is missing", nil)
	}
	return l, nil
}
