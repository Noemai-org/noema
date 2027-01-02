// Package origin is the person origin's composition (PGE-02; REQ-PGE-003, REQ-SEC-003; AGENT-16, AGENT-28): its configuration file, which has no default for anything, and the function that joins the
// pages, the connect rules and the store into one handler. Every lifetime, count, timeout and name in the file is a Founder value; a missing or zero field refuses to start, and so does an unknown one.
package origin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Config is the file. Durations are whole seconds, so a reader sees the number it is given.
type Config struct {
	Origin                 string `json:"origin"`
	Tenant                 string `json:"tenant"`
	DatabaseURLFile        string `json:"database_url_file"`
	Listen                 string `json:"listen"`
	CallTimeoutSeconds     int    `json:"call_timeout_seconds"`
	ConsentLifetimeSeconds int    `json:"consent_lifetime_seconds"`
	ConsentFreshnessSecond int    `json:"consent_freshness_seconds"`
	MismatchAlertCount     int    `json:"mismatch_alert_count"`
	RequestLifetimeSeconds int    `json:"request_lifetime_seconds"`
	CodeLifetimeSeconds    int    `json:"code_lifetime_seconds"`
	AssertionMaxLifeSecond int    `json:"assertion_max_life_seconds"`
	SkewSeconds            int    `json:"skew_seconds"`
	DPoPWindowSeconds      int    `json:"dpop_window_seconds"`
	ReplayCacheEntries     int    `json:"replay_cache_entries"`
	MaxHeld                int    `json:"max_held_requests"`
	PolicyVersion          string `json:"policy_version"`
}

// ErrNotConfigured is the error of a file that lacks a value.
var ErrNotConfigured = errors.New("origin: the configuration is missing a value")

const maxFile = 64 << 10

// Parse reads the file's bytes. An unknown field, a trailing document, a missing field and a value of zero or less are each a refusal that names the field (and never a value).
func Parse(raw []byte) (Config, error) {
	var c Config
	if len(raw) > maxFile {
		return c, errors.New("origin: the configuration file is too large")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("origin: the configuration file does not parse: %w", err)
	}
	if dec.More() {
		return Config{}, errors.New("origin: the configuration file holds more than one document")
	}
	var missing []string
	for name, s := range map[string]string{"origin": c.Origin, "tenant": c.Tenant, "database_url_file": c.DatabaseURLFile, "listen": c.Listen, "policy_version": c.PolicyVersion} {
		if strings.TrimSpace(s) == "" {
			missing = append(missing, name)
		}
	}
	for name, n := range map[string]int{"call_timeout_seconds": c.CallTimeoutSeconds, "consent_lifetime_seconds": c.ConsentLifetimeSeconds, "consent_freshness_seconds": c.ConsentFreshnessSecond,
		"mismatch_alert_count": c.MismatchAlertCount, "request_lifetime_seconds": c.RequestLifetimeSeconds, "code_lifetime_seconds": c.CodeLifetimeSeconds,
		"assertion_max_life_seconds": c.AssertionMaxLifeSecond, "skew_seconds": c.SkewSeconds, "dpop_window_seconds": c.DPoPWindowSeconds, "replay_cache_entries": c.ReplayCacheEntries, "max_held_requests": c.MaxHeld} {
		if n <= 0 {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("%w: %s", ErrNotConfigured, strings.Join(sortedStrings(missing), ", "))
	}
	if !strings.HasPrefix(c.Origin, "https://") || strings.HasSuffix(c.Origin, "/") {
		return Config{}, errors.New("origin: origin must be an https address with no trailing slash")
	}
	return c, nil
}

func sortedStrings(s []string) []string {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
	return s
}

// Seconds returns a whole number of seconds as a duration.
func Seconds(n int) time.Duration { return time.Duration(n) * time.Second }
