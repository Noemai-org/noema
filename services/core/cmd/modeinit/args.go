package main

import (
	"errors"
	"flag"
	"io"
	"regexp"
	"strconv"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/internal/operatorkeys"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
)

const (
	usage = "usage: modeinit --tenant ID --operator-key-dir DIR --operator-issuer ISSUER --operator-max-lifetime-seconds N --operator-skew-seconds N [--operator-stepup-max-age-seconds N --operator-stepup-allowed-amr LIST --operator-stepup-possession-amr LIST] --dsn-file FILE --key-dir DIR --key-max-active N --pack-dir DIR --pack-manifest FILE --pack-max-bytes N [--pack-set-root DIR --pack-set-manifests 'REF=FILE ...'] [--profile NAME] --evidence-dir DIR --modes-file FILE < TOKENS (one operator token for each setting of the file, one on a line)"

	// maxKeyFiles is an operating limit of this command, not a safety threshold: a run mounts a handful of keys.
	maxKeyFiles = 16
	// maxSeconds only keeps a number of seconds inside a time.Duration.
	maxSeconds = 1 << 30
)

var (
	tenantRe = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	issuerRe = regexp.MustCompile(`\A[\x21-\x7e]{1,256}\z`)
	skewRe   = regexp.MustCompile(`\A(0|[1-9][0-9]{0,8})\z`)
	// profileRe: the run profile is one plain word; which one it is, the verifier judges.
	profileRe = regexp.MustCompile(`\A[a-z]{1,16}\z`)
	bytesRe   = regexp.MustCompile(`\A[1-9][0-9]{0,15}\z`)
)

// errArgument marks an argument value the command refuses. The flag package's own error would quote the value, so it is never printed: the caller prints the usage line only.
var errArgument = errors.New("modeinit: an argument is refused")

// settings are the validated arguments of a run.
type settings struct {
	tenant       string
	identity     identitySettings
	dsnFile      string
	keyDir       string
	keyMaxActive int
	packs        modesource.PackSettings
	evidenceDir  string
	modesFile    string
}

// onceString is a single-value flag: empty is refused, so is a second occurrence, and so is a value that does not match its pattern (when one is given).
type onceString struct {
	set bool
	val string
	re  *regexp.Regexp
}

func (o *onceString) String() string { return o.val }

func (o *onceString) Set(v string) error {
	if o.set || v == "" || (o.re != nil && !o.re.MatchString(v)) {
		return errArgument
	}
	o.set, o.val = true, v
	return nil
}

// onceCount is a whole number from 1 to max, given once.
type onceCount struct {
	set bool
	val int64
	max int64
	re  *regexp.Regexp
}

func (o *onceCount) String() string { return strconv.FormatInt(o.val, 10) }

func (o *onceCount) Set(v string) error {
	n, err := strconv.ParseInt(v, 10, 64)
	if o.set || err != nil || (o.re != nil && !o.re.MatchString(v)) || n < 1 || (o.max > 0 && n > o.max) {
		return errArgument
	}
	o.set, o.val = true, n
	return nil
}

// parseArgs validates the arguments. false is a usage refusal; nothing about the arguments is reported beyond that. Every argument is required but the profile, the two of the pack set (A2116) and the three of the step-up policy, each group given whole or not at all, and none has a default (AGENT-16): no profile is a deployment. A secret is never an
// argument: the DSN and the signing keys are files and the operator tokens are on standard input.
func parseArgs(args []string) (settings, bool) {
	var tenant, opKeys, issuer, skew, allowed, possession, dsn, keyDir, packDir, manifest, setRoot, setManifests, evidence, modesFile, profile onceString
	tenant.re, issuer.re, skew.re, profile.re = tenantRe, issuerRe, skewRe, profileRe
	lifetime, stepUpAge := onceCount{max: int64(session.CeilingLifetime / time.Second), re: bytesRe}, onceCount{max: maxSeconds, re: bytesRe}
	maxActive := onceCount{max: maxKeyFiles}
	packBytes := onceCount{re: bytesRe}
	fs := flag.NewFlagSet("modeinit", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Var(&tenant, "tenant", "the tenant whose initial modes are set")
	fs.Var(&opKeys, "operator-key-dir", "the directory of the public keys of the operators' identity provider, one <kid>.pem each")
	fs.Var(&issuer, "operator-issuer", "the issuer an operator token must carry, exactly")
	fs.Var(&lifetime, "operator-max-lifetime-seconds", "the longest an operator token may live")
	fs.Var(&skew, "operator-skew-seconds", "the leeway on a token's times; 0 allows none")
	fs.Var(&stepUpAge, "operator-stepup-max-age-seconds", "how old a step-up login may be; the three of the step-up policy are given together or not at all, and with none every raise is refused")
	fs.Var(&allowed, "operator-stepup-allowed-amr", "the factors a step-up login may use, with a comma between two")
	fs.Var(&possession, "operator-stepup-possession-amr", "which of them are possession factors")
	fs.Var(&dsn, "dsn-file", "a file holding the DSN of the tenant's admin emitter login")
	fs.Var(&keyDir, "key-dir", "the directory of the admin signing keys")
	fs.Var(&maxActive, "key-max-active", "how many admin signing keys may be mounted at once")
	fs.Var(&packDir, "pack-dir", "the pack's directory")
	fs.Var(&manifest, "pack-manifest", "the pack's manifest, relative to the pack directory")
	fs.Var(&packBytes, "pack-max-bytes", "the bound on the manifest and each pack file")
	fs.Var(&setRoot, "pack-set-root", "the directory of the packs of the tenants' sets, each under its ref; given with --pack-set-manifests or not at all")
	fs.Var(&setManifests, "pack-set-manifests", "each ref and its manifest, relative to its own directory: REF=FILE, with a space between two")
	fs.Var(&profile, "profile", "the run profile; without it, and in every profile but bench and test, the benchmark's synthetic login is refused (A2236)")
	fs.Var(&evidence, "evidence-dir", "the directory of the committed capability evidence records (may be empty)")
	fs.Var(&modesFile, "modes-file", "the JSON file of the initial settings")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return settings{}, false
	}
	for _, o := range []bool{tenant.set, opKeys.set, issuer.set, lifetime.set, skew.set, dsn.set, keyDir.set, maxActive.set, packDir.set, manifest.set, packBytes.set, evidence.set, modesFile.set} {
		if !o {
			return settings{}, false
		}
	}
	if setRoot.set != setManifests.set {
		return settings{}, false
	}
	id := identitySettings{profile: profile.val, keyDir: opKeys.val, issuer: issuer.val, maxLifetime: time.Duration(lifetime.val) * time.Second}
	leeway, err := strconv.Atoi(skew.val)
	if err != nil {
		return settings{}, false
	}
	id.skew = time.Duration(leeway) * time.Second
	if stepUpAge.set != allowed.set || allowed.set != possession.set {
		return settings{}, false
	}
	if stepUpAge.set {
		id.policy.MaxAge = time.Duration(stepUpAge.val) * time.Second
		var ok, okToo bool
		id.policy.AllowedAMR, ok = operatorkeys.Factors(allowed.val)
		id.policy.PossessionAMR, okToo = operatorkeys.Factors(possession.val)
		if !ok || !okToo {
			return settings{}, false
		}
	}
	return settings{tenant: tenant.val, identity: id, dsnFile: dsn.val, keyDir: keyDir.val, keyMaxActive: int(maxActive.val),
		packs: modesource.PackSettings{Dir: packDir.val, Manifest: manifest.val, MaxBytes: packBytes.val, SetRoot: setRoot.val, SetManifests: setManifests.val}, evidenceDir: evidence.val, modesFile: modesFile.val}, true
}
