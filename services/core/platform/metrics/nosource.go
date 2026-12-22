package metrics

// nosource.go: a counter that nothing counts (OBS-06; REQ-OBS-001; SoT 38.3 and 49; AGENT-21). A must-be-zero counter that no component increments reads 0 whatever happens, so a 0 is no evidence
// that its gate holds. A counter marked here has no sample while it is zero: its HELP line begins "NO SOURCE" and its series is absent, never 0. Its alert rule stays (an absent series is quiet in a
// rule, and the family stays registered so the rule is not a rule on a missing metric). A count on a marked counter is never hidden: the mark says there is no source, and a value is a value.

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ErrNoFamily is the answer to a name that is not a registered counter.
var ErrNoFamily = errors.New("metrics: no counter of that name is registered")

// NoSourcePrefix begins the HELP text of a counter that has no source. A scrape reads it as metadata; the series is absent besides.
const NoSourcePrefix = "NO SOURCE: no component counts this yet, so an absent series is not a clean zero. "

type counted interface {
	family
	helpText() string
	total() uint64
}

func (f *counterFamily) helpText() string { return f.help }
func (f *counterFamily) total() uint64    { return f.c.Value() }
func (v *CounterVec) helpText() string    { return v.help }
func (v *CounterVec) total() uint64 {
	var n uint64
	for _, ch := range v.sortedChildren() {
		n += ch.c.Value()
	}
	return n
}

func (r *Registry) counter(name string) (counted, error) {
	f, ok := r.families[name]
	if !ok {
		return nil, ErrNoFamily
	}
	c, ok := f.(counted)
	if !ok {
		return nil, ErrNoFamily
	}
	return c, nil
}

// MarkNoSource marks a registered counter (labelled or not) as having no source. Marking twice is no error.
func (r *Registry) MarkNoSource(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.counter(name); err != nil {
		return err
	}
	r.noSource[name] = true
	return nil
}

// ClearNoSource says that a source now counts the counter: it is exposed at zero from here on. Clearing a counter that is not marked is no error.
func (r *Registry) ClearNoSource(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.counter(name); err != nil {
		return err
	}
	delete(r.noSource, name)
	return nil
}

// NoSource lists the counters that are marked, sorted.
func (r *Registry) NoSource() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.noSource))
	for n := range r.noSource {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// silent reports whether f is marked and has never been counted: only then is it exposed without a sample.
func (r *Registry) silentNoSource(f family) bool {
	r.mu.Lock()
	marked := r.noSource[f.name()]
	r.mu.Unlock()
	if !marked {
		return false
	}
	c, ok := f.(counted)
	return ok && c.total() == 0
}

// writeNoSource writes the head of a marked, never-counted counter and nothing else, and reports whether it did.
func (r *Registry) writeNoSource(sb *strings.Builder, f family) bool {
	if !r.silentNoSource(f) {
		return false
	}
	c := f.(counted)
	head(sb, f.name(), NoSourcePrefix+c.helpText(), "counter")
	fmt.Fprintf(sb, "# NO SOURCE %s\n", f.name())
	return true
}
