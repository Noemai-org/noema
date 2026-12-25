package tripwire

import (
	"errors"
	"fmt"
	"math"

	"github.com/Noemai-org/noema/services/core/execution/brake"
)

// Rule is one pack-declared tripwire: when the count of Signal in the window reaches Threshold, Scope is engaged.
type Rule struct {
	ID        string
	Signal    string
	Threshold int
	Scope     brake.Scope
	// WindowMS is the window the observer counts the signal over, in milliseconds; it comes from the pack document (zero for a hand-built rule).
	WindowMS int
	// DistinctPrincipals, when above zero, is the least number of different principals the signal must come from before the rule fires (A833).
	DistinctPrincipals int
	// RulesHash is the sha256 of the pinned document the rule was loaded from, as TRIPWIRE_FIRED names it (A1768); empty for a hand-built rule, which can then not be recorded.
	RulesHash string
}

// Observation is a count of one signal over the rule window, as the caller measured it.
type Observation struct {
	Signal string
	Count  int
	// Principals is the number of different principals the Count came from; a rule with DistinctPrincipals above zero does not fire on fewer.
	Principals int
}

// Firing is a rule that fired: the Record event names the rule, its signal, the document it is from and the scope engaged.
type Firing struct {
	// TenantID is the observer's tenant; empty for a firing of a hand-run Evaluate, which no engager and no recorder of a tenant takes.
	TenantID  string
	RuleID    string
	Scope     brake.Scope
	Signal    string
	RulesHash string
}

// ErrNoRules: a set that is present but holds no rule is refused. Absent rules are not a Set at all (no auto-engage, A1721); a present, empty set is malformed and fails closed.
var ErrNoRules = errors.New("tripwire: no rules declared")

// ErrRule: a rule that is not whole (no id, no signal, a threshold below one, a negative or overflowing window, a negative number of principals, or an unparsed scope), or one whose id another rule of the set has.
var ErrRule = errors.New("tripwire: rule is not well formed")

// ErrObservation: an observation whose numbers cannot be a count (a negative number, or more principals than events). It moves no count.
var ErrObservation = errors.New("tripwire: the observation is not a count")

// Set is a validated list of rules.
type Set struct{ rules []Rule }

// New validates rules. There is no default rule set.
func New(rules []Rule) (*Set, error) {
	if len(rules) == 0 {
		return nil, ErrNoRules
	}
	seen := make(map[string]bool, len(rules))
	for _, r := range rules {
		if seen[r.ID] {
			return nil, fmt.Errorf("%w: %q is the id of two rules", ErrRule, r.ID)
		}
		seen[r.ID] = true
		if r.ID == "" || r.Signal == "" || r.Threshold < 1 || !windowFits(r.WindowMS) || r.DistinctPrincipals < 0 {
			return nil, fmt.Errorf("%w: %q", ErrRule, r.ID)
		}
		if r.Scope.Kind == brake.Tenant {
			return nil, fmt.Errorf("%w: %q: a rule may not stop the whole tenant (A1529)", ErrRule, r.ID)
		}
		if _, err := brake.Parse(string(r.Scope.Kind), r.Scope.Key); err != nil {
			return nil, fmt.Errorf("%w: %q: %v", ErrRule, r.ID, err)
		}
	}
	return &Set{rules: append([]Rule(nil), rules...)}, nil
}

// Join is the one rule set of a tenant that is served by several packs. Two rules with one id are refused, whatever pack each is from: a firing is recorded by the rule's id.
func Join(sets ...*Set) (*Set, error) {
	var all []Rule
	seen := map[string]bool{}
	for _, s := range sets {
		if s == nil {
			return nil, ErrNoRules
		}
		for _, r := range s.rules {
			if seen[r.ID] {
				return nil, fmt.Errorf("%w: %q is a rule of two packs", ErrRule, r.ID)
			}
			seen[r.ID] = true
			all = append(all, r)
		}
	}
	return New(all)
}

// Rules returns a copy of the validated rules, in the order they were declared (the observer reads each rule's window).
func (s *Set) Rules() []Rule { return append([]Rule(nil), s.rules...) }

// Evaluate returns the rules that fired, in the order the rules were declared. It engages nothing itself. An observation that cannot be a count is refused with ErrObservation and moves no count, and
// the rules the other observations meet are still returned: a bad one neither hides a real count nor adds to it.
func (s *Set) Evaluate(obs []Observation) ([]Firing, error) {
	counts := make(map[string]int, len(obs))
	principals := make(map[string]int, len(obs))
	var refused error
	for _, o := range obs {
		if o.Count < 0 || o.Principals < 0 || o.Principals > o.Count {
			refused = ErrObservation
			continue
		}
		if o.Count > math.MaxInt-counts[o.Signal] { // the sum stays at the top; it never wraps to a small number
			counts[o.Signal] = math.MaxInt
		} else {
			counts[o.Signal] += o.Count
		}
		if o.Principals > principals[o.Signal] {
			principals[o.Signal] = o.Principals
		}
	}
	var out []Firing
	for _, r := range s.rules {
		if counts[r.Signal] >= r.Threshold && principals[r.Signal] >= r.DistinctPrincipals {
			out = append(out, Firing{RuleID: r.ID, Scope: r.Scope, Signal: r.Signal, RulesHash: r.RulesHash})
		}
	}
	return out, refused
}
