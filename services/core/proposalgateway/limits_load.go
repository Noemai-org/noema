package proposalgateway

// BEN-39 P7 (A2101, AGENT-16, design v4.3 §19): the agent-edge limits are read from a settings document the deployment supplies, never from code. The document is one
// JSON object with the six settings of Limits, in whole seconds for the windows. A setting that is missing, null, not a whole number, zero or negative is refused; so is
// an unknown or repeated setting, a window too long to count in nanoseconds, and anything after the object. There is no default: a refusal returns the zero Limits and an
// error that wraps ErrLimitsNotSet, which the journal already treats as "receive nothing" (fail closed). The values are the Founders' (A1490 D16); this file holds none.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"time"
)

// maxLimitsDocument bounds the document read: six numbers need far less.
const maxLimitsDocument = 4096

// limitSettings names the six settings and where each is stored.
func limitSettings(l *Limits) map[string]func(int64) {
	secs := func(d *time.Duration) func(int64) { return func(n int64) { *d = time.Duration(n) * time.Second } }
	return map[string]func(int64){
		"agent_requests":    func(n int64) { l.AgentRequests = int(n) },
		"agent_window_s":    secs(&l.AgentWindow),
		"target_denials":    func(n int64) { l.TargetDenials = int(n) },
		"denial_window_s":   secs(&l.DenialWindow),
		"security_events":   func(n int64) { l.SecurityEvents = int(n) },
		"security_window_s": secs(&l.SecurityWindow),
	}
}

func notSet(why string, err error) error {
	if err != nil {
		return fmt.Errorf("%w: %s: %v", ErrLimitsNotSet, why, err)
	}
	return fmt.Errorf("%w: %s", ErrLimitsNotSet, why)
}

// LoadLimits reads one agent-edge limits document.
func LoadLimits(r io.Reader) (Limits, error) {
	dec := json.NewDecoder(io.LimitReader(r, maxLimitsDocument))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return Limits{}, notSet("the document is not one JSON object", err)
	}
	var l Limits
	setters := limitSettings(&l)
	seen := map[string]bool{}
	for dec.More() {
		kt, err := dec.Token()
		key, ok := kt.(string)
		if err != nil || !ok {
			return Limits{}, notSet("a setting name cannot be read", err)
		}
		set, known := setters[key]
		if !known {
			return Limits{}, notSet("unknown setting "+strconv.Quote(key), nil)
		}
		if seen[key] {
			return Limits{}, notSet("repeated setting "+key, nil)
		}
		seen[key] = true
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return Limits{}, notSet("the value of "+key+" cannot be read", err)
		}
		n, err := strconv.ParseInt(string(raw), 10, 64)
		if err != nil || n <= 0 {
			return Limits{}, notSet(key+" is not a positive whole number", nil)
		}
		if (key == "agent_window_s" || key == "denial_window_s" || key == "security_window_s") && n > math.MaxInt64/int64(time.Second) {
			return Limits{}, notSet(key+" is too long to count", nil)
		}
		if key == "agent_requests" || key == "target_denials" || key == "security_events" {
			if n > math.MaxInt32 {
				return Limits{}, notSet(key+" is out of range", nil)
			}
		}
		set(n)
	}
	if _, err := dec.Token(); err != nil {
		return Limits{}, notSet("the object is not closed", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Limits{}, notSet("anything after the document is refused", nil)
	}
	for key := range setters {
		if !seen[key] {
			return Limits{}, notSet("missing setting "+key, nil)
		}
	}
	if err := l.Valid(); err != nil {
		return Limits{}, err
	}
	return l, nil
}
