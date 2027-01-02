// Command personorigin is the person origin (PGE-02; REQ-PGE-003, REQ-SEC-003; INV-12, A2305): the pages where a person connects an agent and confirms an action, and the authorization server's routes
// beside them. Everything it is told comes from one configuration file with no default (origin/config.go); it refuses to start without any value, and without the ports only the deployment can supply.
// It holds no signing key and no password, and shows no sign-in page: the person signs in with the enterprise's own provider.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/Noemai-org/noema/services/core/personpage/origin"
)

const configEnv = "NOEMA_PERSON_ORIGIN_CONFIG"

// errNoPorts is what the command says while the enterprise's session, sign-in, facts source and the Record signer of the edge login are not committed (A2305): it starts nothing rather than half of it.
var errNoPorts = errors.New("personorigin: the deployment's session, sign-in, facts source, ceilings and Record signer are not supplied; nothing was started")

// load reads the configuration file named by the flag or the environment and checks it.
func load(args []string, getenv func(string) string, stderr io.Writer) (origin.Config, error) {
	fs := flag.NewFlagSet("personorigin", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("config", "", "path of the configuration file (or "+configEnv+")")
	if err := fs.Parse(args); err != nil {
		return origin.Config{}, err
	}
	p := *path
	if p == "" {
		p = getenv(configEnv)
	}
	if p == "" {
		return origin.Config{}, errors.New("personorigin: no configuration file: give -config or " + configEnv)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return origin.Config{}, fmt.Errorf("personorigin: the configuration file cannot be read: %w", err)
	}
	return origin.Parse(raw)
}

func run(_ context.Context, args []string, getenv func(string) string, stderr io.Writer) error {
	if _, err := load(args, getenv, stderr); err != nil {
		return err
	}
	return errNoPorts
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
