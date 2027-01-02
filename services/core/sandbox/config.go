package sandbox

import (
	"errors"
	"fmt"
	"strconv"
	"time"
)

// The three Founder values of this package (design v3.2 section 15; AGENT-16). Each is required: there is no default in code, so a missing one stops the start.
const (
	EnvOpenSignup   = "NOEMA_SANDBOX_OPEN_SIGNUP"
	EnvReadinessTTL = "NOEMA_SANDBOX_READINESS_TTL"
	EnvMaxBodyBytes = "NOEMA_SANDBOX_MAX_BODY_BYTES"
)

var (
	ErrConfigMissing = errors.New("sandbox: a required setting is not set")
	ErrConfigInvalid = errors.New("sandbox: a setting is not valid")
)

// Config is every setting of the sandbox routes.
type Config struct {
	// OpenSignup says whether open sign-up may create a new sandbox workspace with no invitation (sandbox_open_signup).
	OpenSignup bool
	// ReadinessTTL is how long a readiness attestation lasts (a Founder value).
	ReadinessTTL time.Duration
	// MaxBodyBytes bounds a request body.
	MaxBodyBytes int64
}

// LoadConfig reads the settings through lookup. It sets nothing that is not given.
func LoadConfig(lookup func(string) (string, bool)) (Config, error) {
	var c Config
	get := func(k string) (string, error) {
		v, ok := lookup(k)
		if !ok || v == "" {
			return "", fmt.Errorf("%w: %s", ErrConfigMissing, k)
		}
		return v, nil
	}
	v, err := get(EnvOpenSignup)
	if err != nil {
		return Config{}, err
	}
	switch v {
	case "true":
		c.OpenSignup = true
	case "false":
	default:
		return Config{}, fmt.Errorf("%w: %s must be true or false", ErrConfigInvalid, EnvOpenSignup)
	}
	if v, err = get(EnvReadinessTTL); err != nil {
		return Config{}, err
	}
	d, perr := time.ParseDuration(v)
	if perr != nil || d <= 0 {
		return Config{}, fmt.Errorf("%w: %s must be a positive duration", ErrConfigInvalid, EnvReadinessTTL)
	}
	c.ReadinessTTL = d
	if v, err = get(EnvMaxBodyBytes); err != nil {
		return Config{}, err
	}
	n, perr := strconv.ParseInt(v, 10, 64)
	if perr != nil || n <= 0 {
		return Config{}, fmt.Errorf("%w: %s must be a positive whole number", ErrConfigInvalid, EnvMaxBodyBytes)
	}
	c.MaxBodyBytes = n
	return c, nil
}
