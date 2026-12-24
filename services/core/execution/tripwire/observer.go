package tripwire

// The observer (EXE-13; REQ-EXE-008, REQ-OPS-002; INV-12, INV-21; A833, A1529, A1530, A1586): it holds the events of the signals the rules watch, counts each rule's signal over the rule's own
// window, counts the DISTINCT VERIFIED principals behind it, and hands the rules that fired to Act. A principal is a PrincipalId of the Record contract (record-event.v4 minor 4.6,
// `principal_ref`), never a session and never a service; an event with no verified principal counts toward nothing: a rule counts only signals from verified sessions (A1530, A1721).
// The time is the injected clock. The observer reads no database and holds no threshold: the rules are pack data.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sync"
	"time"
)

// Clock is the observer's only reading of time (INV-21); the platform clock satisfies it.
type Clock interface{ Now() time.Time }

// Event is one occurrence of a signal: what it was, the verified principal behind it (empty when the event has none), and when it was written to the Record.
type Event struct {
	Signal    string
	Principal string
	At        time.Time
}

// ErrNoWindow: a rule with no window cannot be counted over time, so the observer refuses it.
var ErrNoWindow = errors.New("tripwire: a rule has no window")

// ErrPayload: the payload of a Record event is not a JSON object of the shape the contract defines.
var ErrPayload = errors.New("tripwire: the payload is not a GRANT_VOIDED payload")

// principalID is the PrincipalId of common.v1: what the enterprise's IdP session asserted. A session id, a service name or any other text is not one.
var principalID = regexp.MustCompile(`^usr_[0-9A-Za-z]{2,32}$`)

// staleVersionReason is the GRANT_VOIDED reason of a write the target refused because it had changed since the decision.
const staleVersionReason = "REJECTED_STALE_VERSION"

type held struct {
	Event
	seq uint64
}

type watched struct {
	rule   Rule
	set    *Set
	window time.Duration
}

// Observer counts signals over each rule's window. It is safe for use from several goroutines.
type Observer struct {
	mu      sync.Mutex
	clk     Clock
	rules   []watched
	longest map[string]time.Duration
	events  map[string][]held
	seq     uint64
	fired   map[string]uint64
}

// NewObserver watches the rules of the set. A rule with no window is refused.
func NewObserver(set *Set, clk Clock) (*Observer, error) {
	if set == nil || clk == nil {
		return nil, fmt.Errorf("%w: no rule set or no clock", ErrRule)
	}
	o := &Observer{clk: clk, longest: map[string]time.Duration{}, events: map[string][]held{}, fired: map[string]uint64{}}
	for _, r := range set.Rules() {
		if r.WindowMS < 1 {
			return nil, fmt.Errorf("%w: %q", ErrNoWindow, r.ID)
		}
		one, err := New([]Rule{r})
		if err != nil {
			return nil, err
		}
		w := time.Duration(r.WindowMS) * time.Millisecond
		o.rules = append(o.rules, watched{rule: r, set: one, window: w})
		if w > o.longest[r.Signal] {
			o.longest[r.Signal] = w
		}
	}
	return o, nil
}

// Observe holds an event of a signal some rule watches from a verified principal. An event of any other signal, or with no principal or one that is not a PrincipalId, is not held (A1530, A1721).
func (o *Observer) Observe(e Event) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, ok := o.longest[e.Signal]; !ok {
		return
	}
	if !principalID.MatchString(e.Principal) {
		// A1721: a rule counts only signals from verified sessions; an event with no verified principal is not one, so it is not held and moves no count.
		return
	}
	o.seq++
	o.events[e.Signal] = append(o.events[e.Signal], held{Event: e, seq: o.seq})
	o.pruneLocked(o.clk.Now())
}

// Held is the number of events the observer keeps.
func (o *Observer) Held() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := 0
	for _, evs := range o.events {
		n += len(evs)
	}
	return n
}

// Firings are the rules whose count and distinct principals are met over their own window now, in declaration order, and that have seen an event since they last fired and were acted on.
func (o *Observer) Firings() []Firing {
	o.mu.Lock()
	defer o.mu.Unlock()
	f, _, _ := o.firingsLocked()
	return f
}

// Sweep acts on the firings: it engages each scope and records an incident, and remembers only a rule it acted on without error, so a failed one is tried again on the next sweep.
func (o *Observer) Sweep(ctx context.Context, e Engager, r Recorder) error {
	o.mu.Lock()
	firings, newest, rules := o.firingsLocked()
	o.mu.Unlock()
	if len(firings) == 0 {
		return nil
	}
	if err := Act(ctx, e, r, firings); err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, id := range rules {
		o.fired[id] = newest[id]
	}
	return nil
}

func (o *Observer) firingsLocked() (firings []Firing, newest map[string]uint64, ruleIDs []string) {
	now := o.clk.Now()
	o.pruneLocked(now)
	newest = map[string]uint64{}
	for _, w := range o.rules {
		count, top := 0, uint64(0)
		seen := map[string]bool{}
		for _, h := range o.events[w.rule.Signal] {
			if now.Sub(h.At) >= w.window {
				continue
			}
			count++
			if h.Principal != "" {
				seen[h.Principal] = true
			}
			if h.seq > top {
				top = h.seq
			}
		}
		got, _ := w.set.Evaluate([]Observation{{Signal: w.rule.Signal, Count: count, Principals: len(seen)}}) // the counts are lengths, so none is refused
		if len(got) == 0 {
			continue
		}
		if last, ok := o.fired[w.rule.ID]; ok && top <= last {
			continue
		}
		firings = append(firings, got...)
		newest[w.rule.ID] = top
		ruleIDs = append(ruleIDs, w.rule.ID)
	}
	return firings, newest, ruleIDs
}

func (o *Observer) pruneLocked(now time.Time) {
	for signal, evs := range o.events {
		keep := evs[:0]
		for _, h := range evs {
			if now.Sub(h.At) < o.longest[signal] {
				keep = append(keep, h)
			}
		}
		o.events[signal] = keep
	}
}

// FromGrantVoided reads the payload of a GRANT_VOIDED event of the Record (GrantVoidedPayload of record-event.v4). A void for any reason but a stale version is not an event of a signal (ok is
// false). The principal is the payload's `principal_ref` (minor 4.6), never the event's actor, which is a service; a payload with none, or with one that is not a PrincipalId, gives an event
// with no principal. A payload that is not a JSON object, or whose reason or principal_ref is not a string, is an error and never an event.
func FromGrantVoided(payload []byte, at time.Time) (Event, bool, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(payload, &members); err != nil || members == nil {
		return Event{}, false, fmt.Errorf("%w", ErrPayload)
	}
	var reason string
	if raw, ok := members["reason"]; ok {
		if err := json.Unmarshal(raw, &reason); err != nil {
			return Event{}, false, fmt.Errorf("%w: reason is not a string", ErrPayload)
		}
	}
	if reason != staleVersionReason {
		return Event{}, false, nil
	}
	var principal string
	if raw, ok := members["principal_ref"]; ok {
		if err := json.Unmarshal(raw, &principal); err != nil {
			return Event{}, false, fmt.Errorf("%w: principal_ref is not a string", ErrPayload)
		}
	}
	if !principalID.MatchString(principal) {
		principal = ""
	}
	return Event{Signal: SignalStaleVersionRejections, Principal: principal, At: at}, true, nil
}
