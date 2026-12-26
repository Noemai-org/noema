package main

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/record/verify"
)

// openResultWriter is the scaffold of A2240: it opens nothing yet.
func openResultWriter(_ context.Context, _ string) (verify.ResultStore, func(), error) {
	return nil, nil, errors.New("record-anchor: the result writer is not built")
}
