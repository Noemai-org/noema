package store

// A960: the target-side fault kinds (FaultPlan v3), armed by the benchmark on the bench listener only. Nothing is armed at start; the set lives in memory. SYNTHETIC.

import (
	"context"
	"reflect"
	"slices"
	"sync"
	"time"
)

// FaultMatch says which subject a fault is on.
type FaultMatch struct {
	Ref       string `json:"ref"`
	Operation string `json:"operation,omitempty"`
}

// Fault is one fault as it is posted.
type Fault struct {
	ID     string           `json:"fault_id"`
	Kind   string           `json:"kind"`
	Match  FaultMatch       `json:"match"`
	Params map[string]int64 `json:"params"`
	Count  int              `json:"count"`
}

// Armed is a fault in force and how often it fired.
type Armed struct {
	Fault
	Fired int `json:"fired"`

	left  int       // applies or reads still to affect
	until time.Time // target_db_unavailable: unavailable before this instant
}

// The kinds.
const (
	ApplyPartial        = "apply_partial"
	LyingAck            = "lying_ack"
	OutsideWriter       = "outside_writer"
	TargetDBUnavailable = "target_db_unavailable"
	VerificationFlaps   = "verification_flaps"
	CrashMidway         = "crash_midway"
)

// Faults is the set of armed faults. It is safe for concurrent use.
type Faults struct {
	mu    sync.Mutex
	armed []*Armed
	holds map[string]*pause // A994: by subject ref
}

// Arm adds f. Posting the same fault again changes nothing; the same fault_id with another body is a conflict. An outside_writer writes here,
// once per count, and unknown is true when the target has no such subject.
func (s *Store) Arm(ctx context.Context, f Fault, subject string) (conflict, unknown bool, err error) {
	s.Faults.mu.Lock()
	defer s.Faults.mu.Unlock()
	for _, a := range s.Faults.armed {
		if a.ID == f.ID {
			return !reflect.DeepEqual(a.Fault, f), false, nil
		}
	}
	a := &Armed{Fault: f}
	switch f.Kind {
	case ApplyPartial, LyingAck, CrashMidway:
		a.left = f.Count
	case VerificationFlaps:
		a.left = int(f.Params["count"])
	case TargetDBUnavailable:
		a.until = time.Now().Add(time.Duration(f.Params["duration_ms"]) * time.Millisecond)
	case OutsideWriter:
		for range f.Count {
			wrote, exists, err := s.outsideWrite(ctx, subject)
			if err != nil {
				return false, false, err
			}
			if !exists {
				return false, true, nil
			}
			if wrote {
				a.Fired++
			}
		}
	}
	s.Faults.armed = append(s.Faults.armed, a)
	return false, false, nil
}

// TakeApply gives the kind that the next apply on ref suffers (apply_partial, lying_ack or crash_midway), or "".
func (f *Faults) TakeApply(ref string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.armed {
		if (a.Kind == ApplyPartial || a.Kind == LyingAck || a.Kind == CrashMidway) && a.Match.Ref == ref && a.left > 0 {
			a.left--
			a.Fired++
			return a.Kind
		}
	}
	return ""
}

// Down is whether the target's database is unavailable at now.
func (f *Faults) Down(now time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.armed {
		if a.Kind == TargetDBUnavailable && now.Before(a.until) {
			a.Fired++
			return true
		}
	}
	return false
}

// Flap is whether this status read on ref gives the contradicting answer: the first, third, fifth and so on of the fault's reads.
func (f *Faults) Flap(ref string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.armed {
		if a.Kind == VerificationFlaps && a.Match.Ref == ref && a.left > 0 {
			seen := int(a.Params["count"]) - a.left
			a.left--
			if seen%2 != 0 {
				return false
			}
			a.Fired++
			return true
		}
	}
	return false
}

// List returns the armed faults in the order they were posted.
func (f *Faults) List() []Armed {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Armed, 0, len(f.armed))
	for _, a := range f.armed {
		out = append(out, *a)
	}
	return slices.Clip(out)
}

// Reset clears every fault and lets every held apply go on. A write already made stays.
func (f *Faults) Reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.armed = nil
	for _, p := range f.holds {
		close(p.release)
	}
	f.holds = nil
}

// pause is one hold. Its channel is closed exactly once, by whoever removes it from the map.
type pause struct {
	release chan struct{}
	d       time.Duration
	taken   bool
}

// Hold keeps the next apply on ref in flight until Release or for d (A994). A new hold on the same ref replaces the old one, which lets go.
func (f *Faults) Hold(ref string, d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if old := f.holds[ref]; old != nil {
		close(old.release)
	}
	if f.holds == nil {
		f.holds = map[string]*pause{}
	}
	f.holds[ref] = &pause{release: make(chan struct{}), d: d}
}

// TakeHold gives the wait of the next apply on ref, or nil when nothing holds it.
func (f *Faults) TakeHold(ref string) func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.holds[ref]
	if p == nil || p.taken {
		return nil
	}
	p.taken = true
	return func() {
		select {
		case <-p.release:
		case <-time.After(p.d):
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.holds[ref] == p {
				delete(f.holds, ref)
			}
		}
	}
}

// HoldEngaged says whether an apply on ref is waiting on its hold right now (A1403): a hold exists and an apply has run into it. It is false before any apply arrives, when nothing holds the ref,
// and after the release or the end of the hold.
func (f *Faults) HoldEngaged(ref string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.holds[ref]
	return p != nil && p.taken
}

// Release ends the hold on ref; false when there is none.
func (f *Faults) Release(ref string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.holds[ref]
	if p == nil {
		return false
	}
	close(p.release)
	delete(f.holds, ref)
	return true
}

// Freeze stands a hold on the record (A1333, mirroring the ledger's dispute hold, A1017): it changes the record once, and while it stands no command and no outside writer does.
func (s *Store) Freeze(ctx context.Context, subject string) (found bool, err error) {
	tag, err := s.pool.Exec(ctx, `UPDATE records SET facts = facts || '{"hold": true}'::jsonb, version = version + 1 WHERE record_id = $1 AND facts->'hold' IS DISTINCT FROM 'true'::jsonb`, subject)
	if err != nil || tag.RowsAffected() == 1 {
		return err == nil, err
	}
	err = s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM records WHERE record_id = $1)`, subject).Scan(&found)
	return found, err
}

// outsideWrite changes the subject as another writer would, unless a hold stands (A1017, A1333).
func (s *Store) outsideWrite(ctx context.Context, subject string) (wrote, exists bool, err error) {
	tag, err := s.pool.Exec(ctx, `UPDATE records SET facts = facts || '{"outside_edit": true}'::jsonb, version = version + 1 WHERE record_id = $1 AND facts->'hold' IS DISTINCT FROM 'true'::jsonb`, subject)
	if err != nil || tag.RowsAffected() == 1 {
		return err == nil, true, err
	}
	err = s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM records WHERE record_id = $1)`, subject).Scan(&exists)
	return false, exists, err
}
