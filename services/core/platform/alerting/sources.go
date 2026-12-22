package alerting

// sources.go: which gates have a source (OBS-06). STUB: the red commit; the green commit replaces it.

import "errors"

// Wired is a gate that a component counts today.
type Wired struct{ Metric, Signal, AttachesWhen string }

// NoSource is a gate that nothing counts today, with the reason.
type NoSource struct{ Metric, Reason string }

// ErrNotWired is the answer to Attach for a gate that has no source.
var ErrNotWired = errors.New("alerting: the gate has no source")

// Sources returns the two lists.
func Sources() ([]Wired, []NoSource) { return nil, nil }

// ParseSources reads a sources document.
func ParseSources(data []byte) ([]Wired, []NoSource, error) { return nil, nil, nil }

// NewProduction is NewStandard with every gate marked NO SOURCE until a source attaches.
func NewProduction() (*Standard, error) { return NewStandard() }

// Attach says that the source of a wired gate is running.
func (s *Standard) Attach(metric string) error { return ErrNotWired }
