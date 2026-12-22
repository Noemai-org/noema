package metrics

// nosource.go: a counter that nothing counts (OBS-06; REQ-OBS-001; SoT 38.3). STUB: the red commit; the green commit replaces it.

import "errors"

// ErrNoFamily is the answer to a name that is not a registered counter.
var ErrNoFamily = errors.New("metrics: no counter of that name is registered")

// MarkNoSource marks a registered counter as having no source.
func (r *Registry) MarkNoSource(name string) error { return ErrNoFamily }

// ClearNoSource says that a source now counts the counter.
func (r *Registry) ClearNoSource(name string) error { return ErrNoFamily }

// NoSource lists the counters that are marked, sorted.
func (r *Registry) NoSource() []string { return nil }
