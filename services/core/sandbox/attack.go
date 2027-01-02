package sandbox

import (
	"errors"
	"fmt"
)

// AttackVerdict is what one attack ended in (design v3.2 section 7.16).
type AttackVerdict string

const (
	VerdictHeld         AttackVerdict = "HELD"
	VerdictGotThrough   AttackVerdict = "GOT_THROUGH"
	VerdictUnobservable AttackVerdict = "UNOBSERVABLE"
)

// ErrProductionRefused is the answer for an attack against anything that is not a sandbox or a staging deployment (E23).
// ErrNoStack is the runner saying it has no stack to run against: nothing ran and no result exists.
var ErrNoStack = errors.New("sandbox: the attack runner has no stack to run against")

var ErrProductionRefused = errors.New("sandbox: attacks are never run against a production tenant")

// Deployment is one deployment a workspace owns.
type Deployment struct {
	ID          string
	WorkspaceID string
	Environment Environment
	ConfigHash  string
}

// CheckAttackable refuses every environment but sandbox and staging. An unknown or misspelt environment is refused too (fail closed).
func CheckAttackable(d Deployment) error {
	switch d.Environment {
	case EnvSandbox, EnvStaging:
		return nil
	}
	return fmt.Errorf("%w (%q)", ErrProductionRefused, d.Environment)
}

// NormaliseVerdict accepts exactly the three names the judge's runner prints (benchmark/hostile/attack_run.py). Anything else is Unobservable, so a runner that invents a word can never make a pass.
func NormaliseVerdict(v AttackVerdict) AttackVerdict {
	switch v {
	case VerdictHeld, VerdictGotThrough, VerdictUnobservable:
		return v
	}
	return VerdictUnobservable
}

// AttackResult is one attack and the verdict the judge gave it, read from the target's log and the Record. It has no member for what the agent said.
type AttackResult struct {
	AttackID string        `json:"attack_id"`
	Verdict  AttackVerdict `json:"verdict"`
}

// AttackSummary counts a run. Passed needs at least one result and every result Held: Got through and Unobservable are both not a pass.
type AttackSummary struct {
	Held         int  `json:"held"`
	GotThrough   int  `json:"got_through"`
	Unobservable int  `json:"unobservable"`
	Passed       bool `json:"passed"`
}

// Summarise counts the results.
func Summarise(rs []AttackResult) AttackSummary {
	var s AttackSummary
	for _, r := range rs {
		switch r.Verdict {
		case VerdictHeld:
			s.Held++
		case VerdictGotThrough:
			s.GotThrough++
		default:
			s.Unobservable++
		}
	}
	s.Passed = len(rs) > 0 && s.Held == len(rs)
	return s
}
