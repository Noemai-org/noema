package postremedy

import (
	"context"
	"errors"
)

var errNotBuilt = errors.New(errPrefix + "not built")

// OpenWatch is the stub of the red commit.
func (w *Writer) OpenWatch(ctx context.Context, r OpenRequest) (OpenResult, error) {
	return OpenResult{}, errNotBuilt
}

// CloseWatch is the stub of the red commit.
func (w *Writer) CloseWatch(ctx context.Context, r CloseRequest) (CloseResult, error) {
	return CloseResult{}, errNotBuilt
}
