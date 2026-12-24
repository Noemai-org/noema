// Command synthetic-operator-idp stands in, on the benchmark's stack only, for the identity provider of the operators (BEN-42; REQ-SEC-001, REQ-TRU-010; INV-12; A2021). It is not part of any image: like
// synthetic-idp, `deploy/compose/bench_tokens.sh` builds it into the benchmark's output when a stack starts.
//
//	operator-token init -ttl=DURATION                                  makes the stack's key pair, beside the program
//	operator-token -action=handoff.open -tenant=TENANT -handoff=REF    prints one token, for the opening of that handoff
//
// It signs nothing else, and always under one synthetic issuer: a core that was not told of that issuer and of this stack's key refuses every token. SYNTHETIC. Time comes from platform/clock (INV-21).
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const (
	issuer  = "bench-operator-idp" // deploy/compose/bench-gw1-handoffs.yml names it to the ops listener
	kid     = "bench-operator-k1"
	subject = "op_synthetic_bench"
	factor  = "synthetic" // no policy of a step-up login lists it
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
	var action, tenant, handoff string
	if err := parse("issue", args, func(fs *flag.FlagSet) {
		fs.StringVar(&action, "action", "", "the action, handoff.open")
		fs.StringVar(&tenant, "tenant", "", "the tenant")
		fs.StringVar(&handoff, "handoff", "", "the reference of the handoff")
	}); err != nil {
		return err
	}
	if action != operator.PermissionOpen || !tenantID.MatchString(tenant) || !handoffRef.MatchString(handoff) {
		return errors.New("a token is for -action=handoff.open, one -tenant and one -handoff of the contract's form")
	}
	key, ttl, err := readKey(dir)
	if err != nil {
		return err
	}
	hash, err := operator.OpenActionHash(tenant, handoff)
	if err != nil {
		return err
	}
	now := clk.Now()
	token, err := sign(key, claims{Iss: issuer, Aud: operator.Audience, Sub: subject, Tenant: tenant, Iat: now.Unix(), Exp: now.Add(ttl).Unix(), AuthTime: now.Unix(),
		AMR: []string{factor}, Permissions: []string{operator.PermissionOpen}, ActionHash: hash})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, token)
	return err
}
