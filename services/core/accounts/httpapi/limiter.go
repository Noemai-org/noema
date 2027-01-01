package httpapi

import (
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// FixedWindow is an in-memory Limiter: at most Max requests for one key in each Window. Its memory is bounded by MaxKeys: when full, a new key is refused (it fails closed), so an
// attacker with many addresses cannot grow it. Max, Window and MaxKeys are Founder values with no default; the process's own memory is not shared between instances, so a
// deployment with more than one copy needs a shared limiter behind this interface.
type FixedWindow struct {
	mu      sync.Mutex
	clock   clock.Clock
	window  time.Duration
	max     int
	maxKeys int
	keys    map[string]*bucket
}

type bucket struct {
	start time.Time
	n     int
}

// NewFixedWindow returns a limiter, or nil when a value is not positive.
func NewFixedWindow(c clock.Clock, window time.Duration, max, maxKeys int) *FixedWindow {
	if c == nil || window <= 0 || max <= 0 || maxKeys <= 0 {
		return nil
	}
	return &FixedWindow{clock: c, window: window, max: max, maxKeys: maxKeys, keys: map[string]*bucket{}}
}

// Allow counts one request under key and says whether it may go ahead.
func (f *FixedWindow) Allow(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.clock.Now()
	b, ok := f.keys[key]
	if ok && now.Sub(b.start) >= f.window {
		ok = false
	}
	if !ok {
		if _, known := f.keys[key]; !known && len(f.keys) >= f.maxKeys {
			f.sweep(now)
			if len(f.keys) >= f.maxKeys {
				return false
			}
		}
		f.keys[key] = &bucket{start: now, n: 1}
		return true
	}
	if b.n >= f.max {
		return false
	}
	b.n++
	return true
}

func (f *FixedWindow) sweep(now time.Time) {
	for k, b := range f.keys {
		if now.Sub(b.start) >= f.window {
			delete(f.keys, k)
		}
	}
}
