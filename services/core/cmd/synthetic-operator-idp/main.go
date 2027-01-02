// Command synthetic-operator-idp stands in, on the benchmark's stack only, for the identity provider of the operators (BEN-42; REQ-SEC-001, REQ-TRU-010; INV-12; A2021). It is not part of any image: like
// synthetic-idp, `deploy/compose/bench_tokens.sh` builds it into the benchmark's output when a stack starts.
//
//	operator-token init -ttl=DURATION                                  makes the stack's key pair, beside the program
//	operator-token -action=handoff.open -tenant=TENANT -handoff=REF    prints one token, for the opening of that handoff
//	operator-token -action=mode.change -tenant=TENANT -modes-file=FILE prints one token for each setting of a modes file, one on a line and in its order, for modeinit (A2209)
//
// It signs nothing else, and always under one synthetic issuer: a core that was not told of that issuer and of this stack's key refuses every token. SYNTHETIC. Time comes from platform/clock (INV-21).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/internal/operatorkeys"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const (
	issuer  = "bench-operator-idp" // deploy/compose/bench-gw1-handoffs.yml names it to the ops listener
	kid     = "bench-operator-k1"
	subject = "op_synthetic_bench"
	factor  = operatorkeys.SyntheticFactor // a login by it is a step-up only where a policy names it, and only the Founders' value for the benchmark can (OD-P-321)

	maxModesBytes = 65536 // an operating limit: modeinit's own on the same file
)

var (
	tenantID   = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	handoffRef = regexp.MustCompile(`\Ahof_[0-9A-Za-z]{2,32}\z`)
)

func main() {
	self, err := os.Executable()
	if err == nil {
		err = run(os.Args[1:], filepath.Dir(self), os.Stdout, clock.System{})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "synthetic-operator-idp:", err)
		os.Exit(1)
	}
}

// run does one command. dir is the program's own folder: the key is found there and nowhere else, so whoever calls it names no key.
func run(args []string, dir string, out io.Writer, clk clock.Clock) error {
	if len(args) > 0 && args[0] == "init" {
		return initialise(args[1:], dir)
	}
	return issue(args, dir, out, clk)
}

func parse(name string, args []string, define func(*flag.FlagSet)) error {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	define(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("%s: an argument is not a setting", name)
	}
	return nil
}

func initialise(args []string, dir string) error {
	var ttl time.Duration
	if err := parse("init", args, func(fs *flag.FlagSet) { fs.DurationVar(&ttl, "ttl", 0, "the lifetime of a token, required") }); err != nil {
		return err
	}
	if !lifetimeValid(ttl) {
		return errLifetime
	}
	return makeKey(dir, ttl)
}

var errLifetime = errors.New("-ttl is required: whole seconds, at least one and at most the session ceiling")

func lifetimeValid(ttl time.Duration) bool {
	return ttl >= time.Second && ttl <= session.CeilingLifetime && ttl%time.Second == 0
}

func issue(args []string, dir string, out io.Writer, clk clock.Clock) error {
	var action, tenant, handoff, modesFile string
	if err := parse("issue", args, func(fs *flag.FlagSet) {
		fs.StringVar(&action, "action", "", "the action, handoff.open or mode.change")
		fs.StringVar(&tenant, "tenant", "", "the tenant")
		fs.StringVar(&handoff, "handoff", "", "the reference of the handoff to open")
		fs.StringVar(&modesFile, "modes-file", "", "the file of the settings to make")
	}); err != nil {
		return err
	}
	var hashes []string
	var err error
	switch {
	case !tenantID.MatchString(tenant):
		return errAsked
	case action == operator.PermissionOpen && handoffRef.MatchString(handoff) && modesFile == "":
		var hash string
		hash, err = operator.OpenActionHash(tenant, handoff)
		hashes = []string{hash}
	case action == modes.PermissionModeChange && handoff == "" && modesFile != "":
		hashes, err = settingHashes(tenant, modesFile)
	default:
		return errAsked
	}
	if err != nil {
		return err
	}
	key, ttl, err := readKey(dir)
	if err != nil {
		return err
	}
	now := clk.Now()
	var tokens strings.Builder // printed whole or not at all
	for _, hash := range hashes {
		token, err := sign(key, claims{Iss: issuer, Aud: operator.Audience, Sub: subject, Tenant: tenant, Iat: now.Unix(), Exp: now.Add(ttl).Unix(), AuthTime: now.Unix(),
			AMR: []string{factor}, Permissions: []string{action}, ActionHash: hash})
		if err != nil {
			return err
		}
		tokens.WriteString(token + "\n")
	}
	_, err = io.WriteString(out, tokens.String())
	return err
}

var errAsked = errors.New("a token is for one -tenant and either -action=handoff.open with one -handoff of the contract's form, or -action=mode.change with one -modes-file")

// settingHashes is what a token must carry for each setting of the file, in its order.
func settingHashes(tenant, path string) ([]string, error) {
	f, err := os.Open(path) // #nosec G304 -- the path is the modes file the operator names on the command line
	if err != nil {
		return nil, errors.New("the modes file cannot be read")
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxModesBytes+1))
	if err := errors.Join(err, f.Close()); err != nil || len(raw) > maxModesBytes {
		return nil, errors.New("the modes file cannot be read within the bound")
	}
	var settings []contracts.ModeChangeRequestV1
	if err := json.Unmarshal(raw, &settings); err != nil || len(settings) == 0 {
		return nil, errors.New("the modes file is not a list of mode-change-request.v1")
	}
	out := make([]string, 0, len(settings))
	for _, s := range settings {
		hash, err := operator.ActionHash(tenant, s)
		if err != nil {
			return nil, err
		}
		out = append(out, hash)
	}
	return out, nil
}
