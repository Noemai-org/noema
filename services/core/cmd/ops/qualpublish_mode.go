package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
)

// publishQualificationKeysCommand is the one argument ops takes. With it, ops runs once and exits: it publishes the public halves of the connector qualification signing ring and does nothing else.
const publishQualificationKeysCommand = "publish-qualification-keys"

// runCommand is what main runs: no argument is the normal start (run); `publish-qualification-keys` is the publish-only mode; any other argument is refused, so a misspelt command never starts
// the listener (A2010).
func runCommand(ctx context.Context, args []string, env Env, out io.Writer) error {
	switch {
	case len(args) == 0:
		return run(ctx, env, out)
	case len(args) == 1 && args[0] == publishQualificationKeysCommand:
		return publishQualificationKeys(env, out)
	default:
		return fmt.Errorf("ops: unknown command; the only command is %s", publishQualificationKeysCommand)
	}
}

// publishQualificationKeys is the publish-only mode (A2010, CONFLICT 3 of status/SEC-21-qualsig.md): the core refuses an empty qualification public-key directory and only this binary writes the
// `.pub` files, so the bench stack runs it once, before the core. It loads the private ring, publishes each public key, reads the directory back as the core does and signs and verifies a probe under
// the newest key, all through loadQualificationSigner, the code of the normal start. It reads three settings (the ring directory, the public directory and the overlap), opens no listener, reads no
// tenant login and no operator-token or listener setting, and returns. An error names a setting, never a value, a path or a key.
func publishQualificationKeys(env Env, out io.Writer) error {
	var missing []string
	for _, name := range []string{EnvQualificationKeyDir, EnvQualificationPublicKeyDir, EnvQualificationKeyMaxActive} {
		if env.Getenv(name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("ops: required settings are missing: %v", missing)
	}
	if !overlapRe.MatchString(env.Getenv(EnvQualificationKeyMaxActive)) {
		return fmt.Errorf("ops: %s must be a whole number from 1 to 999", EnvQualificationKeyMaxActive)
	}
	maxActive, err := strconv.Atoi(env.Getenv(EnvQualificationKeyMaxActive))
	if err != nil {
		return errors.New("ops: the overlap is not a number")
	}
	if _, err := loadQualificationSigner(env.Getenv(EnvQualificationKeyDir), env.Getenv(EnvQualificationPublicKeyDir), maxActive); err != nil {
		return fmt.Errorf("ops: %s: the qualification public keys cannot be published: %s", EnvQualificationPublicKeyDir, publishCause(err))
	}
	_, _ = fmt.Fprintln(out, "ops: the qualification public keys are published")
	return nil
}

// publishCause is the cause of a failed publication, fit for the operator: where the error wraps a file-system error it is that error's operation and reason (`open: no such file or directory`), never
// its path; any other error of the ring, the publication or the probe is already written without a path or a key and is given as it is (AGENT-13).
func publishCause(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Op + ": " + pe.Err.Error()
	}
	return err.Error()
}
