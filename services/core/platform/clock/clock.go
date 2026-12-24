package clock

import (
	"sync"
	"time"
)

// Clock is the only way Noema code reads the time (INV-21).
type Clock interface {
	Now() time.Time
	// After returns a channel that receives the instant d later, once. A simulated clock fires it when it is advanced and never by waiting (STM-01, A1191); d of zero or less fires at once.
	After(d time.Duration) <-chan time.Time
}

// System is the real clock. It is the one place that calls time.Now.
type System struct{}

// Now returns the current instant in UTC.
func (System) Now() time.Time { return time.Now().UTC() }

// After waits for real: the system clock is the one place that does.
func (System) After(d time.Duration) <-chan time.Time { return time.After(d) }

// Manual is the simulated clock: it moves only when told to. Every simulated run labels its clock SYNTHETIC.
type Manual struct {
	mu      sync.Mutex
	now     time.Time
	waiters []waiter
}

// waiter is an After that has not fired: the instant it is due and the channel (buffered, so firing never blocks the clock).
type waiter struct {
	due time.Time
	ch  chan time.Time
}

// NewManual starts a simulated clock at the given instant.
func NewManual(start time.Time) *Manual { return &Manual{now: start.UTC()} }

// Now returns the simulated instant.
func (m *Manual) Now() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.now
}

// Advance moves the simulated clock forward by d. A negative step is ignored: time never runs backwards.
func (m *Manual) Advance(d time.Duration) {
	if d <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.now = m.now.Add(d)
	kept := m.waiters[:0]
	for _, w := range m.waiters {
		if w.due.After(m.now) {
			kept = append(kept, w)
			continue
		}
		w.ch <- w.due
	}
	m.waiters = kept
}

// After returns a channel that receives the instant d from now when the clock is advanced to or past it. A d of zero or less fires at once, with the instant of the call.
func (m *Manual) After(d time.Duration) <-chan time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch := make(chan time.Time, 1)
	if d <= 0 {
		ch <- m.now
		return ch
	}
	m.waiters = append(m.waiters, waiter{due: m.now.Add(d), ch: ch})
	return ch
}

// Pending is the number of Afters that have not fired. A test uses it to know that a goroutine is waiting on the clock before it advances it; no code outside tests needs it.
func (m *Manual) Pending() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.waiters)
}
