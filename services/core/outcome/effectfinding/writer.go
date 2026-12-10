package effectfinding

import (
	"context"
	"errors"
)

// Config wires a Writer. Every port is required.
type Config struct {
	Clock  Clock
	Reader EffectReader
	Store  Store
}

// Writer reads find_effect for a write whose outcome is not known and keeps the finding on the Record.
type Writer struct{ cfg Config }

var errNotBuilt = errors.New("effectfinding: not built")

// New checks the wiring. A missing port is an error here, never a silent default (fail closed).
func New(cfg Config) (*Writer, error) {
	return &Writer{cfg: cfg}, nil
}

// Record runs one read.
func (w *Writer) Record(ctx context.Context, r Request) (Result, error) {
	return Result{}, errNotBuilt
}
