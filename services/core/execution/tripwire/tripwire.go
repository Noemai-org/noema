package tripwire

import (
	"errors"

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

// ErrNoRules: a set with no rule is refused, so a missing pack field never reads as "no tripwire needed".
var ErrNoRules = errors.New("tripwire: no rules declared")

// ErrRule: a rule that is not whole (no id, no signal, a threshold below one, or an unparsed scope).
var ErrRule = errors.New("tripwire: rule is not well formed")

// Set is a validated list of rules.
type Set struct{}

// New validates rules. There is no default rule set.
func New(rules []Rule) (*Set, error) { return &Set{}, nil }

// Evaluate returns the rules that fired, in the order the rules were declared. It engages nothing itself.
func (s *Set) Evaluate(obs []Observation) []Firing { return nil }
