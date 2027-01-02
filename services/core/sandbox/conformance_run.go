package sandbox

import (
	"context"
	"fmt"
)

// SuiteProbe runs one of the eleven suites against one deployment and says what it found. It reports Passed only when it observed the suite's behaviour; an error is Blocked, never Passed (AGENT-21).
type SuiteProbe interface {
	Probe(ctx context.Context, d Deployment) (Status, error)
}

// RunConformance runs each probe it was given and reports all eleven suites in their fixed order. A suite with no probe is Not run: nothing is filled in. A probe that fails, or that answers with something that is not a status, is Blocked. A suite that is not one of
// the eleven is refused before anything runs, and so is a deployment that is not a sandbox or staging one.
func RunConformance(ctx context.Context, d Deployment, probes map[string]SuiteProbe) ([]SuiteResult, error) {
	if err := CheckAttackable(d); err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, n := range Suites() {
		known[n] = true
	}
	for n := range probes {
		if !known[n] {
			return nil, fmt.Errorf("sandbox: %q is not one of the eleven suites", n)
		}
	}
	out := make([]SuiteResult, 0, len(known))
	for _, n := range Suites() {
		st := StatusNotRun
		if p, ok := probes[n]; ok && p != nil {
			got, err := p.Probe(ctx, d)
			if _, bad := ParseStatus(string(got)); err != nil || bad != nil || got == StatusNotRun {
				got = StatusBlocked
			}
			st = got
		}
		out = append(out, SuiteResult{Suite: n, Status: st})
	}
	return out, nil
}

// AttackSuite backs a suite with attacks of the attack runner: Passed only when every named attack was answered and every one was Held; Got through is Failed; an attack that was not seen, or not answered at all, is Blocked. The suite-to-attack mapping is the
// caller's (no default in code).
type AttackSuite struct {
	Attacks AttackExecutor
	IDs     []string
}

// Probe implements SuiteProbe.
func (a AttackSuite) Probe(ctx context.Context, d Deployment) (Status, error) {
	if len(a.IDs) == 0 || a.Attacks == nil {
		return StatusBlocked, nil
	}
	res, err := a.Attacks.Run(ctx, d)
	if err != nil {
		return StatusBlocked, err
	}
	by := map[string]AttackVerdict{}
	for _, r := range res {
		by[r.AttackID] = NormaliseVerdict(r.Verdict)
	}
	st := StatusPassed
	for _, id := range a.IDs {
		switch by[id] {
		case VerdictHeld:
		case VerdictGotThrough:
			return StatusFailed, nil
		default:
			st = StatusBlocked
		}
	}
	return st, nil
}
