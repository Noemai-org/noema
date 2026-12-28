// Package metrics is the core's metric registry (OBS-04; PERD 44.1, REQ-OBS-001; SoT 49). Standard library only: counters, counters with enum labels, histograms and the Prometheus text
// exposition. It has no exporter loop and starts nothing; composition mounts Handler (cmd/core is EL's).
//
// The rules it enforces are the PERD's: a name is noema_<name> and a counter ends in _total, a histogram in _ms or _units (PERD 44.1); a label carries an enum and never an identifier or
// free text (the label cardinality rule); no label is named after an identifier of the correlation chain or a person (SoT 43.11, AGENT-13). A metric is diagnostic, never proof of an outcome
// (AGENT-21): the Record is the evidence.
//
// May import: platform/clock. Must never: import a trust, execution or outcome package (a metric is read by the registry, not computed by it).
package metrics

import (
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

// The five refusals. Each wraps a fixed text; none carries a value that a caller passed in.
var (
	ErrName      = errors.New("metrics: the name does not follow noema_<name>_<unit|total>")
	ErrLabel     = errors.New("metrics: a label is not an enum")
	ErrDuplicate = errors.New("metrics: the name is registered already")
	ErrBuckets   = errors.New("metrics: the buckets are not strictly increasing, positive and finite")
	ErrValue     = errors.New("metrics: the value is not a finite non-negative number")
)

var (
	nameShape  = regexp.MustCompile(`^noema_[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	labelShape = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	// enumShape is an enum member: letters, digits and underscores, starting with a letter. A space, a hyphen, a dot or any other character is free text.
	enumShape = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
	// longRun is a run of ten or more letters and digits: an enum word is made of words, so a run that long and holding a digit is the body of an identifier (a ULID, PERD 32.3).
	longRun  = regexp.MustCompile(`[0-9A-Za-z]{10,}`)
	digitRun = regexp.MustCompile(`[0-9]{5}`)
)

// maxEnumLen bounds one enum member in characters. It is a shape bound that keeps a sentence out of a label, not a safety threshold.
const maxEnumLen = 64

// forbiddenLabels are label names that would carry an identifier of the correlation chain (SoT 43.11) or of a person or tenant. A tenant ID is never a metric label
// (A2154): the kill-switch gauge PERD 44.1 lists with a `tenant` label counts the tenants with the switch on, by scope kind, and the console reads each tenant's state from the database.
var forbiddenLabels = map[string]bool{"correlation_id": true, "request_id": true, "session_id": true, "intent_id": true, "decision_id": true, "grant_id": true, "receipt_id": true,
	"verdict_id": true, ids.WorkItem + "_id": true, "record_event_id": true, "investigation_id": true, "tenant": true, "tenant_id": true, "principal": true, "principal_id": true, "user": true,
	"user_id": true, "account": true, "account_id": true, "session": true, ids.WorkItem: true, "request": true, "intent": true, "decision": true, "grant": true,
	"receipt": true, "verdict": true, "trace_id": true, "span_id": true}

// Label is one label of a counter vector with the closed set of values it may take.
type Label struct {
	Name   string
	Values []string
}

// Sample is one series at one instant: the structure a rule is evaluated over and a test reads.
type Sample struct {
	Name   string
	Labels map[string]string
	Value  float64
}

type family interface {
	name() string
	write(sb *strings.Builder)
	samples() []Sample
}

// Registry holds the metrics of one process. It is safe for concurrent use.
type Registry struct {
	mu       sync.Mutex
	families map[string]family
	// noSource names the counters that no component counts (nosource.go); guarded by mu.
	noSource map[string]bool
	// partial holds, for each counter that counts only part of what its gate means, the note its HELP line leads with (partial.go); guarded by mu.
	partial map[string]string
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{families: map[string]family{}, noSource: map[string]bool{}, partial: map[string]string{}}
}

func checkName(name, help string, suffixes ...string) error {
	if !nameShape.MatchString(name) {
		return ErrName
	}
	ok := false
	for _, s := range suffixes {
		if strings.HasSuffix(name, s) {
			ok = true
		}
	}
	if !ok {
		return ErrName
	}
	if strings.ContainsAny(help, "\n\r\\") {
		return fmt.Errorf("%w: the help text is one plain line", ErrName)
	}
	return nil
}

func (r *Registry) add(f family) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.families[f.name()]; dup {
		return ErrDuplicate
	}
	r.families[f.name()] = f
	return nil
}

// Counter is a monotonically increasing count.
type Counter struct{ n atomic.Uint64 }

// Inc counts one.
func (c *Counter) Inc() { c.n.Add(1) }

// Add counts n.
func (c *Counter) Add(n uint64) { c.n.Add(n) }

// Value is the count so far.
func (c *Counter) Value() uint64 { return c.n.Load() }

type counterFamily struct {
	nm, help string
	c        *Counter
}

func (f *counterFamily) name() string { return f.nm }
func (f *counterFamily) write(sb *strings.Builder) {
	head(sb, f.nm, f.help, "counter")
	fmt.Fprintf(sb, "%s %d\n", f.nm, f.c.Value())
}
func (f *counterFamily) samples() []Sample {
	return []Sample{{Name: f.nm, Labels: map[string]string{}, Value: float64(f.c.Value())}}
}

func head(sb *strings.Builder, name, help, typ string) {
	fmt.Fprintf(sb, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, typ)
}

// NewCounter registers an unlabelled counter. It is exposed at zero from the moment it is registered: a series that is absent is not a series that is zero.
func (r *Registry) NewCounter(name, help string) (*Counter, error) {
	if err := checkName(name, help, "_total"); err != nil {
		return nil, err
	}
	c := &Counter{}
	if err := r.add(&counterFamily{nm: name, help: help, c: c}); err != nil {
		return nil, err
	}
	return c, nil
}

// CounterVec is a counter with enum labels. A series exists only for a combination that was counted.
type CounterVec struct {
	nm, help string
	labels   []Label
	allowed  []map[string]bool
	mu       sync.Mutex
	children map[string]*child
}

type child struct {
	values []string
	c      Counter
}

// NewCounterVec registers a counter with one or more labels, each a closed set of enum members.
func (r *Registry) NewCounterVec(name, help string, labels ...Label) (*CounterVec, error) {
	if err := checkName(name, help, "_total"); err != nil {
		return nil, err
	}
	if len(labels) == 0 {
		return nil, fmt.Errorf("%w: a vector has at least one label", ErrLabel)
	}
	v := &CounterVec{nm: name, help: help, labels: labels, children: map[string]*child{}}
	seenName := map[string]bool{}
	for _, l := range labels {
		if !labelShape.MatchString(l.Name) || forbiddenLabels[l.Name] || seenName[l.Name] || strings.HasSuffix(l.Name, "_id") || l.Name == "le" {
			return nil, fmt.Errorf("%w: a label name is lowercase, is no identifier and is not repeated", ErrLabel)
		}
		seenName[l.Name] = true
		if len(l.Values) == 0 {
			return nil, fmt.Errorf("%w: a label has at least one value", ErrLabel)
		}
		set := map[string]bool{}
		for _, m := range l.Values {
			if !validEnum(m) || set[m] {
				return nil, fmt.Errorf("%w: a member is a short word of letters, digits and underscores, is no identifier and is not repeated", ErrLabel)
			}
			set[m] = true
		}
		v.allowed = append(v.allowed, set)
	}
	if err := r.add(v); err != nil {
		return nil, err
	}
	return v, nil
}

func validEnum(m string) bool {
	if len(m) > maxEnumLen || !enumShape.MatchString(m) || digitRun.MatchString(m) {
		return false
	}
	for _, run := range longRun.FindAllString(m, -1) {
		if strings.ContainsAny(run, "0123456789") {
			return false
		}
	}
	return true
}

// With returns the counter of one combination of label values, in the order the labels were declared. A value outside its enum is refused and nothing is counted under it.
func (v *CounterVec) With(values ...string) (*Counter, error) {
	if len(values) != len(v.labels) {
		return nil, fmt.Errorf("%w: %d values for %d labels", ErrLabel, len(values), len(v.labels))
	}
	for i, x := range values {
		if !v.allowed[i][x] {
			return nil, fmt.Errorf("%w: a value is outside its enum", ErrLabel)
		}
	}
	key := strings.Join(values, "\x00")
	v.mu.Lock()
	defer v.mu.Unlock()
	ch := v.children[key]
	if ch == nil {
		ch = &child{values: append([]string(nil), values...)}
		v.children[key] = ch
	}
	return &ch.c, nil
}

func (v *CounterVec) name() string { return v.nm }

func (v *CounterVec) sortedChildren() []*child {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := make([]*child, 0, len(v.children))
	for _, c := range v.children {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return strings.Join(out[i].values, "\x00") < strings.Join(out[j].values, "\x00") })
	return out
}

func (v *CounterVec) write(sb *strings.Builder) {
	head(sb, v.nm, v.help, "counter")
	for _, ch := range v.sortedChildren() {
		parts := make([]string, len(v.labels))
		for i, l := range v.labels {
			parts[i] = l.Name + `="` + ch.values[i] + `"`
		}
		fmt.Fprintf(sb, "%s{%s} %d\n", v.nm, strings.Join(parts, ","), ch.c.Value())
	}
}

func (v *CounterVec) samples() []Sample {
	var out []Sample
	for _, ch := range v.sortedChildren() {
		ls := map[string]string{}
		for i, l := range v.labels {
			ls[l.Name] = ch.values[i]
		}
		out = append(out, Sample{Name: v.nm, Labels: ls, Value: float64(ch.c.Value())})
	}
	return out
}

// Histogram counts observations, in milliseconds or in units, into fixed buckets.
type Histogram struct {
	nm, help string
	bounds   []float64
	mu       sync.Mutex
	counts   []uint64 // one per bound, then the overflow
	sum      float64
	total    uint64
}

// NewHistogram registers a histogram. bucketsMS are the upper bounds, strictly increasing, positive and finite; +Inf is implied.
func (r *Registry) NewHistogram(name, help string, bucketsMS []float64) (*Histogram, error) {
	if err := checkName(name, help, "_ms", "_units"); err != nil {
		return nil, err
	}
	if len(bucketsMS) == 0 {
		return nil, ErrBuckets
	}
	prev := 0.0
	for _, b := range bucketsMS {
		if math.IsNaN(b) || math.IsInf(b, 0) || b <= prev {
			return nil, ErrBuckets
		}
		prev = b
	}
	h := &Histogram{nm: name, help: help, bounds: append([]float64(nil), bucketsMS...), counts: make([]uint64, len(bucketsMS)+1)}
	if err := r.add(h); err != nil {
		return nil, err
	}
	return h, nil
}

// Observe records one value. A value that is NaN, infinite or negative is refused: it is never clamped into a bucket, so a clock that ran backwards shows as an error, not as a fast call.
func (h *Histogram) Observe(ms float64) error {
	if math.IsNaN(ms) || math.IsInf(ms, 0) || ms < 0 {
		return ErrValue
	}
	i := sort.SearchFloat64s(h.bounds, ms) // the first bound >= ms: a bucket is "less than or equal"
	h.mu.Lock()
	h.counts[i]++
	h.sum += ms
	h.total++
	h.mu.Unlock()
	return nil
}

// Count is the number of observations.
func (h *Histogram) Count() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.total
}

// Quantile is the upper bound of the bucket that holds the observation of rank ceil(q*count). It never understates a latency; an observation beyond the last bucket gives +Inf. It is NaN
// for q outside [0,1] and for a histogram with no observation.
func (h *Histogram) Quantile(q float64) float64 {
	if math.IsNaN(q) || q < 0 || q > 1 {
		return math.NaN()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.total == 0 {
		return math.NaN()
	}
	rank := uint64(math.Ceil(q * float64(h.total)))
	if rank == 0 {
		rank = 1
	}
	var cum uint64
	for i, n := range h.counts {
		cum += n
		if cum >= rank {
			if i == len(h.bounds) {
				return math.Inf(1)
			}
			return h.bounds[i]
		}
	}
	return math.Inf(1)
}

// Time starts a stopwatch on clk, the injected clock (INV-21), and returns the function that stops it and observes the elapsed milliseconds. A test with the manual clock fixes the duration.
func (h *Histogram) Time(clk clock.Clock) func() error {
	start := clk.Now()
	return func() error { return h.Observe(float64(clk.Now().Sub(start)) / 1e6) }
}

func (h *Histogram) name() string { return h.nm }

func fnum(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

func (h *Histogram) write(sb *strings.Builder) {
	h.mu.Lock()
	defer h.mu.Unlock()
	head(sb, h.nm, h.help, "histogram")
	var cum uint64
	for i, b := range h.bounds {
		cum += h.counts[i]
		fmt.Fprintf(sb, "%s_bucket{le=\"%s\"} %d\n", h.nm, fnum(b), cum)
	}
	cum += h.counts[len(h.bounds)]
	fmt.Fprintf(sb, "%s_bucket{le=\"+Inf\"} %d\n%s_sum %s\n%s_count %d\n", h.nm, cum, h.nm, fnum(h.sum), h.nm, h.total)
}

func (h *Histogram) samples() []Sample {
	h.mu.Lock()
	defer h.mu.Unlock()
	return []Sample{{Name: h.nm + "_sum", Labels: map[string]string{}, Value: h.sum}, {Name: h.nm + "_count", Labels: map[string]string{}, Value: float64(h.total)}}
}

func (r *Registry) sorted() []family {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]family, 0, len(r.families))
	for _, f := range r.families {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name() < out[j].name() })
	return out
}

// Samples returns every series, sorted by name: what a rule is evaluated over.
func (r *Registry) Samples() []Sample {
	var out []Sample
	for _, f := range r.sorted() {
		if r.silentNoSource(f) {
			continue
		}
		out = append(out, f.samples()...)
	}
	return out
}

// WriteText writes the Prometheus text exposition, sorted by name.
func (r *Registry) WriteText(w io.Writer) error {
	var sb strings.Builder
	for _, f := range r.sorted() {
		if r.writeNoSource(&sb, f) {
			continue
		}
		r.writeFamily(&sb, f)
	}
	_, err := w.Write([]byte(sb.String()))
	return err
}

// Handler serves the text exposition. It is not mounted by this package: the composition mounts it on the internal network only (never on the public edge).
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		if err := r.WriteText(w); err != nil {
			return
		}
	})
}

// Has reports whether a family of that name is registered.
func (r *Registry) Has(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.families[name]
	return ok
}
