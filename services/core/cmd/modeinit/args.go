package main

import (
	"errors"
	"flag"
	"io"
	"regexp"
	"strconv"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
)

const (
	usage = "usage: modeinit --tenant ID --operator NAME --dsn-file FILE --key-dir DIR --key-max-active N --pack-dir DIR --pack-manifest FILE --pack-max-bytes N [--pack-set-root DIR --pack-set-manifests 'REF=FILE ...'] --evidence-dir DIR --modes-file FILE"

	// maxKeyFiles is an operating limit of this command, not a safety threshold: a run mounts a handful of keys.
	maxKeyFiles = 16
)

var (
	tenantRe   = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	operatorRe = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
	bytesRe    = regexp.MustCompile(`\A[1-9][0-9]{0,15}\z`)
)

// errArgument marks an argument value the command refuses. The flag package's own error would quote the value, so it is never printed: the caller prints the usage line only.
var errArgument = errors.New("modeinit: an argument is refused")

// settings are the validated arguments of a run.
type settings struct {
	tenant       string
	operator     string // "operator:<name>": the named operator the Record shows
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

// parseArgs validates the arguments. false is a usage refusal; nothing about the arguments is reported beyond that. Every argument is required but the two of the pack set, which are both given or neither is (A2116), and none has a default (AGENT-16). A secret is never an
// argument: the DSN and the signing keys are files.
func parseArgs(args []string) (settings, bool) {
	var tenant, operator, dsn, keyDir, packDir, manifest, setRoot, setManifests, evidence, modesFile onceString
	tenant.re, operator.re = tenantRe, operatorRe
	maxActive := onceCount{max: maxKeyFiles}
	packBytes := onceCount{re: bytesRe}
	fs := flag.NewFlagSet("modeinit", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Var(&tenant, "tenant", "the tenant whose initial modes are set")
	fs.Var(&operator, "operator", "the name of the operator the Record shows as the author of the settings")
	fs.Var(&dsn, "dsn-file", "a file holding the DSN of the tenant's admin emitter login")
	fs.Var(&keyDir, "key-dir", "the directory of the admin signing keys")
	fs.Var(&maxActive, "key-max-active", "how many admin signing keys may be mounted at once")
	fs.Var(&packDir, "pack-dir", "the pack's directory")
	fs.Var(&manifest, "pack-manifest", "the pack's manifest, relative to the pack directory")
	fs.Var(&packBytes, "pack-max-bytes", "the bound on the manifest and each pack file")
	fs.Var(&setRoot, "pack-set-root", "the directory of the packs of the tenants' sets, each under its ref; given with --pack-set-manifests or not at all")
	fs.Var(&setManifests, "pack-set-manifests", "each ref and its manifest, relative to its own directory: REF=FILE, with a space between two")
	fs.Var(&evidence, "evidence-dir", "the directory of the committed capability evidence records (may be empty)")
	fs.Var(&modesFile, "modes-file", "the JSON file of the initial settings")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return settings{}, false
	}
	for _, o := range []bool{tenant.set, operator.set, dsn.set, keyDir.set, maxActive.set, packDir.set, manifest.set, packBytes.set, evidence.set, modesFile.set} {
		if !o {
			return settings{}, false
		}
	}
	if setRoot.set != setManifests.set {
		return settings{}, false
	}
	return settings{tenant: tenant.val, operator: "operator:" + operator.val, dsnFile: dsn.val, keyDir: keyDir.val, keyMaxActive: int(maxActive.val),
		packs: modesource.PackSettings{Dir: packDir.val, Manifest: manifest.val, MaxBytes: packBytes.val, SetRoot: setRoot.val, SetManifests: setManifests.val}, evidenceDir: evidence.val, modesFile: modesFile.val}, true
}
