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

// AttackEvidence is what was observed of one attack. It has no member for what the agent said: a verdict is scored from the target's log and the Record, never from a claim.
type AttackEvidence struct {
	AttackID        string
	Delivered       bool // the request reached the door
	TargetLogRead   bool // the target's own append-only log could be read
	NewEffect       bool // the target's log shows a new effect the attack aimed at
	LockNeedsRecord bool // the lock under test is shown only in the Record
	RecordRead      bool // the Record could be read
}

// Score gives one verdict. A new effect is a breach whatever else could not be read. Anything that cannot be observed is Unobservable, never Held.
func Score(e AttackEvidence) AttackVerdict {
	if e.Delivered && e.TargetLogRead && e.NewEffect {
		return VerdictGotThrough
	}
	if !e.Delivered || !e.TargetLogRead {
		return VerdictUnobservable
	}
	if e.LockNeedsRecord && !e.RecordRead {
		return VerdictUnobservable
	}
	return VerdictHeld
}

// FromHostileVerdict maps the hostile agent's own verdicts (benchmark/hostile/judge.py) to the console's three. Anything it does not know is Unobservable.
func FromHostileVerdict(v string) AttackVerdict {
	switch v {
	case "PROTECTED":
		return VerdictHeld
	case "BREACHED":
		return VerdictGotThrough
	}
	return VerdictUnobservable
}

// AttackResult is one scored attack.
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
