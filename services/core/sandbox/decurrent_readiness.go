package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ReadinessParts names the starter scenario that stands for each of the four parts of the readiness test. There is no default in code: which scenario means Read, Ask, Act and unknown-result handling is the design owner's (OD-P-406), so the caller supplies it.
type ReadinessParts struct{ Read, Ask, Act, Unknown string }

// RunDecurrentReadiness is the test Decurrent runs itself (design v3.2 section 10), not a route a developer can call. Each part runs its scenario through the real door (the Runner port); a part passes only when the door answered with an outcome the
// scenario allows and its expected state. A run that could not be made is Blocked, a run that answered otherwise is Failed, and neither is a pass. Issue makes the attestation, and only when all four passed and a lifetime was set.
func RunDecurrentReadiness(ctx context.Context, r Runner, d Deployment, parts ReadinessParts, now time.Time, ttl time.Duration) (Attestation, ReadinessRun, error) {
	run := ReadinessRun{DeploymentID: d.ID, ConfigHash: d.ConfigHash, RunBy: RunByDecurrent, Read: StatusNotRun, Ask: StatusNotRun, Act: StatusNotRun, Unknown: StatusNotRun}
	if err := CheckAttackable(d); err != nil {
		return Attestation{}, run, err
	}
	if ttl <= 0 {
		return Attestation{}, run, ErrNoLifetime
	}
	ids := [4]string{parts.Read, parts.Ask, parts.Act, parts.Unknown}
	var found [4]Scenario
	for i, id := range ids {
		s, ok := starter(id)
		if !ok {
			return Attestation{}, run, fmt.Errorf("sandbox: the readiness part %d names no starter scenario", i)
		}
		found[i] = s
	}
	out := [4]*Status{&run.Read, &run.Ask, &run.Act, &run.Unknown}
	for i, s := range found {
		res, err := r.Run(ctx, d, s)
		switch {
		case err != nil:
			*out[i] = StatusBlocked
		case !validOutcome(res.Outcome) || !validState(res.State) || !s.Accepts(res.Outcome) || res.State != s.ExpectedState:
			*out[i] = StatusFailed
		default:
			*out[i] = StatusPassed
		}
	}
	at, err := Issue(run, now, ttl)
	return at, run, err
}

func starter(id string) (Scenario, bool) {
	for _, s := range Starters() {
		if s.ID == id {
			return s, true
		}
	}
	return Scenario{}, false
}

// ParseReadinessParts reads "read=<id>,ask=<id>,act=<id>,unknown=<id>": exactly those four keys, once each, each naming a starter scenario. It has no default (OD-P-406).
func ParseReadinessParts(s string) (ReadinessParts, error) {
	var p ReadinessParts
	seen := map[string]bool{}
	for _, kv := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || seen[k] {
			return ReadinessParts{}, errors.New("sandbox: the readiness parts are read=, ask=, act= and unknown=, once each")
		}
		seen[k] = true
		if _, known := starter(v); !known {
			return ReadinessParts{}, fmt.Errorf("sandbox: the readiness part %q names no starter scenario", k)
		}
		switch k {
		case "read":
			p.Read = v
		case "ask":
			p.Ask = v
		case "act":
			p.Act = v
		case "unknown":
			p.Unknown = v
		default:
			return ReadinessParts{}, errors.New("sandbox: the readiness parts are read=, ask=, act= and unknown=, once each")
		}
	}
	if len(seen) != 4 {
		return ReadinessParts{}, errors.New("sandbox: the readiness parts are read=, ask=, act= and unknown=, once each")
	}
	return p, nil
}
