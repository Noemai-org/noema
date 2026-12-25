package main

import (
	"crypto/ecdsa"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// The settings of the mode route (TRU-22; REQ-TRU-017, REQ-SEC-001; AGENT-16). They are ALL given or NONE: with none, the process serves no mode route and no mode is changed through it (provisioning sets
// the initial modes); with some, it does not start, and the error names each missing setting. Nothing has a default. The step-up policy is the Founders' data (design note section 9, item 3) and is its own
// all-or-none group: with none of it no login is STEP_UP, so no raise is accepted and a lowering still is.
const (
	// EnvOperatorKeyDir is the directory of the public keys of the enterprise's operator identity provider: one regular file `<kid>.pem` for each key, a PKIX ECDSA P-256 public key.
	EnvOperatorKeyDir = "NOEMA_OPS_OPERATOR_KEY_DIR"
	// EnvOperatorIssuer is the issuer an operator token must carry, exactly.
	EnvOperatorIssuer = "NOEMA_OPS_OPERATOR_ISSUER"
	// EnvOperatorMaxLifetimeSeconds and EnvOperatorSkewSeconds are the longest a token may live (exp - iat) and the leeway on its times. A skew of 0 allows none.
	EnvOperatorMaxLifetimeSeconds = "NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS"
	EnvOperatorSkewSeconds        = "NOEMA_OPS_OPERATOR_SKEW_SECONDS"
	// The operator's step-up policy: how old a login may be, which factors count and which of them are possession factors (comma separated).
	EnvOperatorStepUpMaxAgeSeconds = "NOEMA_OPS_OPERATOR_STEPUP_MAX_AGE_SECONDS"
	EnvOperatorStepUpAllowedAMR    = "NOEMA_OPS_OPERATOR_STEPUP_ALLOWED_AMR"
	EnvOperatorStepUpPossessionAMR = "NOEMA_OPS_OPERATOR_STEPUP_POSSESSION_AMR"
	// EnvModeEvidenceDir is the directory of the committed capability evidence records (one `<capability id>.json` each). It may be empty, which is the default of the repository: no record.
	EnvModeEvidenceDir = "NOEMA_OPS_MODE_EVIDENCE_DIR"
	// The pack the caps are read from: the core's own settings, so the route and the grant path read one pack.
	EnvPackDir      = "NOEMA_PACK_DIR"
	EnvPackManifest = "NOEMA_PACK_MANIFEST"
	EnvPackMaxBytes = "NOEMA_PACK_MAX_BYTES"
	// The packs of the tenants' sets (A2116), the core's own settings too: both or neither. With neither, a tenant bound to another pack than the one above is refused GOVERNED.
	EnvPackSetRoot      = "NOEMA_PACK_SET_ROOT"
	EnvPackSetManifests = "NOEMA_PACK_SET_MANIFESTS"

	keyFileMaxBytes = 4096
)

var (
	skewRe   = regexp.MustCompile(`\A(0|[1-9][0-9]{0,8})\z`)
	issuerRe = regexp.MustCompile(`\A[\x21-\x7e]{1,256}\z`)
	amrRe    = regexp.MustCompile(`\A[A-Za-z0-9._:-]{1,64}\z`)
	kidFile  = regexp.MustCompile(`\A([A-Za-z0-9][A-Za-z0-9._-]{0,63})\.pem\z`)
)

// modeSettings is every setting of the mode route once all are given and valid.
type modeSettings struct {
	keyDir      string
	issuer      string
	maxLifetime time.Duration
	skew        time.Duration
	policy      operator.Policy
	evidenceDir string
	packs       modesource.PackSettings
}

// loadModeSettings reads the settings of the mode route. It returns nil and no error when none of them is set. A setting that is missing while others are set is named (all of them, in order); one that is present
// and invalid is an error naming it and never its value.
func loadModeSettings(env Env) (*modeSettings, error) {
	required := []string{EnvOperatorKeyDir, EnvOperatorIssuer, EnvOperatorMaxLifetimeSeconds, EnvOperatorSkewSeconds, EnvModeEvidenceDir, EnvPackDir, EnvPackManifest, EnvPackMaxBytes}
	policy := []string{EnvOperatorStepUpMaxAgeSeconds, EnvOperatorStepUpAllowedAMR, EnvOperatorStepUpPossessionAMR}
	given := func(names []string) (missing []string, any bool) {
		for _, n := range names {
			if env.Getenv(n) == "" {
				missing = append(missing, n)
			} else {
				any = true
			}
		}
		return missing, any
	}
	missing, anyRequired := given(required)
	missingPolicy, anyPolicy := given(policy)
	if !anyRequired && !anyPolicy {
		return nil, nil
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("ops: the mode route's settings are all given or none, and these are missing: %v", missing)
	}
	if anyPolicy && len(missingPolicy) > 0 {
		return nil, fmt.Errorf("ops: the operator step-up policy is all given or none, and these are missing: %v", missingPolicy)
	}
	var s modeSettings
	lifetime, err := strconv.Atoi(env.Getenv(EnvOperatorMaxLifetimeSeconds))
	if !wholeRe.MatchString(env.Getenv(EnvOperatorMaxLifetimeSeconds)) || err != nil {
		return nil, fmt.Errorf("ops: %s must be a whole positive number of seconds", EnvOperatorMaxLifetimeSeconds)
	}
	s.maxLifetime = time.Duration(lifetime) * time.Second
	if s.maxLifetime > session.CeilingLifetime {
		return nil, fmt.Errorf("ops: %s is above the ceiling of the session tokens", EnvOperatorMaxLifetimeSeconds)
	}
	skew, err := strconv.Atoi(env.Getenv(EnvOperatorSkewSeconds))
	if !skewRe.MatchString(env.Getenv(EnvOperatorSkewSeconds)) || err != nil {
		return nil, fmt.Errorf("ops: %s must be a whole number of seconds, zero or more", EnvOperatorSkewSeconds)
	}
	s.skew = time.Duration(skew) * time.Second
	if !issuerRe.MatchString(env.Getenv(EnvOperatorIssuer)) {
		return nil, fmt.Errorf("ops: %s must be printable text with no space", EnvOperatorIssuer)
	}
	s.issuer = env.Getenv(EnvOperatorIssuer)
	maxBytes, err := strconv.ParseInt(env.Getenv(EnvPackMaxBytes), 10, 64)
	if !wholeRe.MatchString(env.Getenv(EnvPackMaxBytes)) || err != nil {
		return nil, fmt.Errorf("ops: %s must be a whole positive number of bytes", EnvPackMaxBytes)
	}
	s.packs = modesource.PackSettings{Dir: env.Getenv(EnvPackDir), Manifest: env.Getenv(EnvPackManifest), MaxBytes: maxBytes, SetRoot: env.Getenv(EnvPackSetRoot), SetManifests: env.Getenv(EnvPackSetManifests)}
	if (s.packs.SetRoot == "") != (s.packs.SetManifests == "") {
		return nil, fmt.Errorf("ops: %s and %s are both given or neither is", EnvPackSetRoot, EnvPackSetManifests)
	}
	s.keyDir, s.evidenceDir = env.Getenv(EnvOperatorKeyDir), env.Getenv(EnvModeEvidenceDir)
	if anyPolicy {
		age, err := strconv.Atoi(env.Getenv(EnvOperatorStepUpMaxAgeSeconds))
		if !wholeRe.MatchString(env.Getenv(EnvOperatorStepUpMaxAgeSeconds)) || err != nil {
			return nil, fmt.Errorf("ops: %s must be a whole positive number of seconds", EnvOperatorStepUpMaxAgeSeconds)
		}
		s.policy.MaxAge = time.Duration(age) * time.Second
		if s.policy.AllowedAMR, err = factors(env.Getenv(EnvOperatorStepUpAllowedAMR), EnvOperatorStepUpAllowedAMR); err != nil {
			return nil, err
		}
		if s.policy.PossessionAMR, err = factors(env.Getenv(EnvOperatorStepUpPossessionAMR), EnvOperatorStepUpPossessionAMR); err != nil {
			return nil, err
		}
	}
	return &s, nil
}

// factors reads a comma-separated list of authentication factors: no empty item, no space, no repeat. The error names the setting and never the value.
func factors(raw, name string) ([]string, error) {
	items := strings.Split(raw, ",")
	seen := map[string]bool{}
	for _, f := range items {
		if !amrRe.MatchString(f) || seen[f] {
			return nil, fmt.Errorf("ops: %s must be a comma-separated list of distinct factor names, with no space", name)
		}
		seen[f] = true
	}
	return items, nil
}

// loadOperatorKeys reads the public keys of the operator identity provider: one regular file `<kid>.pem` each, read as a whole, a P-256 public key and nothing else. A directory with no key, a file that is
// not named for a kid, a link, a directory, a private key or a key of another curve stops the start: a key is never skipped quietly.
func loadOperatorKeys(env Env, dir string) (map[string]*ecdsa.PublicKey, error) {
	if env.ReadDir == nil || env.ReadFile == nil {
		return nil, errors.New("ops: the key reader is not configured")
	}
	entries, err := env.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		return nil, fmt.Errorf("ops: %s cannot be read or holds no key", EnvOperatorKeyDir)
	}
	keys := map[string]*ecdsa.PublicKey{}
	for _, e := range entries {
		m := kidFile.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() {
			return nil, fmt.Errorf("ops: %s: an entry is not a regular file named <kid>.pem", EnvOperatorKeyDir)
		}
		info, err := e.Info()
		if err != nil || info.Size() > keyFileMaxBytes {
			return nil, fmt.Errorf("ops: %s: a key file cannot be read within the bound", EnvOperatorKeyDir)
		}
		raw, err := env.ReadFile(dir + "/" + e.Name())
		if err != nil || len(raw) > keyFileMaxBytes {
			return nil, fmt.Errorf("ops: %s: a key file cannot be read within the bound", EnvOperatorKeyDir)
		}
		pub, err := session.ParsePublicKeyPEM(raw)
		if err != nil {
			return nil, fmt.Errorf("ops: %s: a key file is not a PKIX ECDSA P-256 public key", EnvOperatorKeyDir)
		}
		keys[m[1]] = pub
	}
	return keys, nil
}

// loadPackFacts reads the facts the caps need from the packs the settings name.
func loadPackFacts(s *modeSettings) ([]modesource.Pack, error) {
	facts, err := modesource.LoadPacks(s.packs)
	if err != nil {
		return nil, fmt.Errorf("ops: %s, %s: a pack cannot be used", EnvPackDir, EnvPackSetRoot)
	}
	return facts, nil
}
