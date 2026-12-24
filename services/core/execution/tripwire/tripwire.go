package tripwire

import (
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/execution/brake"
)

// Rule is one pack-declared tripwire: when the count of Signal in the window reaches Threshold, Scope is engaged.
type Rule struct {
	ID        string
	Signal    string
	Threshold int
	Scope     brake.Scope
}

// Observation is a count of one signal over the rule window, as the caller measured it.
type Observation struct {
	Signal string
	Count  int
}

// Firing is a rule that fired: the Record event names the rule and the scope engaged.
type Firing struct {
	RuleID string
	Scope  brake.Scope
}

// ErrNoRules: a set that is present but holds no rule is refused. Absent rules are not a Set at all (no auto-engage, A1721); a present, empty set is malformed and fails closed.
var ErrNoRules = errors.New("tripwire: no rules declared")

// ErrRule: a rule that is not whole (no id, no signal, a threshold below one, or an unparsed scope).
var ErrRule = errors.New("tripwire: rule is not well formed")

// Set is a validated list of rules.
type Set struct{ rules []Rule }

// New validates rules. There is no default rule set.
func New(rules []Rule) (*Set, error) {
	if len(rules) == 0 {
		return nil, ErrNoRules
	}
	for _, r := range rules {
		if r.ID == "" || r.Signal == "" || r.Threshold < 1 {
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

// Evaluate returns the rules that fired, in the order the rules were declared. It engages nothing itself.
func (s *Set) Evaluate(obs []Observation) []Firing {
	counts := make(map[string]int, len(obs))
	for _, o := range obs {
		counts[o.Signal] += o.Count
	}
	var out []Firing
	for _, r := range s.rules {
		if counts[r.Signal] >= r.Threshold {
			out = append(out, Firing{RuleID: r.ID, Scope: r.Scope})
		}
	}
	return out
}
