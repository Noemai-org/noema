// Package metrics is the core's metric registry (OBS-04; PERD 44.1, REQ-OBS-001; SoT 49). Standard library only.
//
// STUB for the red commit: every constructor refuses and every method does nothing, so that the tests of this package fail on their assertions.
package metrics

import (
	"errors"
	"io"
	"net/http"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

var (
	ErrName      = errors.New("metrics: invalid name")
	ErrLabel     = errors.New("metrics: invalid label")
	ErrDuplicate = errors.New("metrics: duplicate name")
	ErrBuckets   = errors.New("metrics: invalid buckets")
	ErrValue     = errors.New("metrics: invalid value")
)

type Label struct {
	Name   string
	Values []string
}
type Sample struct {
	Name   string
	Labels map[string]string
	Value  float64
}
type Registry struct{}
type Counter struct{}
type CounterVec struct{}
type Histogram struct{}

func NewRegistry() *Registry { return &Registry{} }
func (r *Registry) NewCounter(name, help string) (*Counter, error) {
	return nil, errors.New("not built")
}
func (r *Registry) NewCounterVec(name, help string, labels ...Label) (*CounterVec, error) {
	return nil, errors.New("not built")
}
func (r *Registry) NewHistogram(name, help string, bucketsMS []float64) (*Histogram, error) {
	return nil, errors.New("not built")
}
func (r *Registry) Samples() []Sample           { return nil }
func (r *Registry) WriteText(w io.Writer) error { return errors.New("not built") }
func (r *Registry) Handler() http.Handler       { return nil }
func (c *Counter) Inc()                         {}
func (c *Counter) Add(n uint64)                 {}
func (c *Counter) Value() uint64                { return 0 }
func (v *CounterVec) With(values ...string) (*Counter, error) {
	return nil, errors.New("not built")
}
func (h *Histogram) Observe(ms float64) error   { return errors.New("not built") }
func (h *Histogram) Count() uint64              { return 0 }
func (h *Histogram) Quantile(q float64) float64 { return 0 }
func (h *Histogram) Time(clk clock.Clock) func() error {
	return func() error { return errors.New("not built") }
}
