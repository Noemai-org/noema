package main

import (
	"context"
	"errors"
	"io"
)

// runCommand is a stub for the red commit: the publish-only mode is not built yet.
func runCommand(ctx context.Context, args []string, env Env, out io.Writer) error {
	return errors.New("ops: not implemented")
}
