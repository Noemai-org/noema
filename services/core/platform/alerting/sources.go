package alerting

// sources.go: which gates have a source (OBS-06; REQ-OBS-001; SoT 38.3 and 49; AGENT-21, AGENT-02). A must-be-zero counter that no component increments reads 0 whatever happens, so its
// zero is no evidence that the gate holds. sources.json is the ONE list that says, for every gate of gates.json, either that a component counts it today (and which fact it counts) or that
// nothing does (and why). NewProduction marks every gate NO SOURCE (metrics.MarkNoSource: no sample, HELP says so) and a component that really counts a gate calls Attach, which is refused
// for a gate the list says has no source. The package invents no increment path: a gate is wired only when an existing code path or Record event is the authoritative signal.

import (
	"bytes"
	_ "embed" // sources.json
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

//go:embed sources.json
var sourcesJSON []byte

// Wired is a gate that a component counts today.
type Wired struct {
	Metric string
	// Signal is the existing fact the component counts. Fixed text; it never carries a value.
	Signal string
	// AttachesWhen is the condition under which the count is live; before it, the gate is NO SOURCE.
	AttachesWhen string
	// Partial, when set, says what the count leaves out: the gate's HELP line leads with it (PARTIAL), so its zero is never a clean claim. Empty for a gate that counts all of it.
	Partial string
	// CountedBy is the part of the system that must count the gate: the power, or the scanner, CI or benchmark side. It answers for the count; the alert names it.
	CountedBy string
}

// NoSource is a gate that nothing counts today.
type NoSource struct {
	Metric string
	// Reason is why no authoritative signal exists in the core today. Fixed text.
	Reason string
	// CountedBy is the part of the system that must count the gate before its zero says anything. Naming it builds nothing: the gate stays NO SOURCE until that part counts.
	CountedBy string
}

// ErrNotWired is the answer to Attach for a gate that has no source, or for a name that is not a gate.
var ErrNotWired = errors.New("alerting: the gate has no source")

type sourcesDoc struct {
	Wired []struct {
		Metric       string  `json:"metric"`
		Signal       string  `json:"signal"`
		AttachesWhen string  `json:"attaches_when"`
		Partial      *string `json:"partial"`
		CountedBy    string  `json:"counted_by"`
	} `json:"wired"`
	NoSource []struct {
		Metric    string `json:"metric"`
		Reason    string `json:"reason"`
		CountedBy string `json:"counted_by"`
	} `json:"no_source"`
}

// ParseSources reads a sources document strictly: an unknown member, a second document, an empty document, a malformed or repeated metric name, or a missing signal, condition or reason is
// refused whole.
func ParseSources(data []byte) ([]Wired, []NoSource, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var d sourcesDoc
	if err := dec.Decode(&d); err != nil {
		return nil, nil, errors.New("alerting: the sources document is not the list's shape")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("alerting: the sources document holds more than one document")
	}
	if len(d.Wired)+len(d.NoSource) == 0 {
		return nil, nil, errors.New("alerting: the sources document is empty")
	}
	seen := map[string]bool{}
	check := func(m string) error {
		if !gateNameShape.MatchString(m) || seen[m] {
			return errors.New("alerting: a source's metric name is malformed or listed twice")
		}
		seen[m] = true
		return nil
	}
	var wired []Wired
	for _, w := range d.Wired {
		if err := check(w.Metric); err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(w.Signal) == "" || strings.TrimSpace(w.AttachesWhen) == "" {
			return nil, nil, fmt.Errorf("alerting: wired gate %s names no signal or no condition", w.Metric)
		}
		var partial string
		if w.Partial != nil {
			if strings.TrimSpace(*w.Partial) == "" || strings.ContainsAny(*w.Partial, "\n\r") {
				return nil, nil, fmt.Errorf("alerting: wired gate %s has an empty or multi-line partial note", w.Metric)
			}
			partial = *w.Partial
		}
		wired = append(wired, Wired{Metric: w.Metric, Signal: w.Signal, AttachesWhen: w.AttachesWhen, Partial: partial, CountedBy: w.CountedBy})
	}
	var none []NoSource
	for _, n := range d.NoSource {
		if err := check(n.Metric); err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(n.Reason) == "" {
			return nil, nil, fmt.Errorf("alerting: gate %s has no source and gives no reason", n.Metric)
		}
		none = append(none, NoSource{Metric: n.Metric, Reason: n.Reason, CountedBy: n.CountedBy})
	}
	return wired, none, nil
}

var wiredGates, noSourceGates, sourcesErr = loadSources()

func loadSources() ([]Wired, []NoSource, error) { return ParseSources(sourcesJSON) }

// Sources returns the gates that a component counts today, and the gates that nothing counts. Both are empty, and NewProduction fails, when sources.json does not parse.
func Sources() ([]Wired, []NoSource) {
	return append([]Wired(nil), wiredGates...), append([]NoSource(nil), noSourceGates...)
}

// NewProduction is NewStandard with every gate marked NO SOURCE until its source attaches (Attach). It fails when the sources do not parse or do not name every gate exactly once: a gate that
// the list forgets would read as a clean zero.
func NewProduction() (*Standard, error) {
	if sourcesErr != nil {
		return nil, sourcesErr
	}
	s, err := NewStandard()
	if err != nil {
		return nil, err
	}
	listed := map[string]bool{}
	for _, w := range wiredGates {
		listed[w.Metric] = true
	}
	for _, n := range noSourceGates {
		listed[n.Metric] = true
	}
	for _, g := range All() {
		if !listed[g.Metric] {
			return nil, fmt.Errorf("alerting: gate %s is in neither list of sources", g.Metric)
		}
		delete(listed, g.Metric)
		if err := s.Reg.MarkNoSource(g.Metric); err != nil {
			return nil, fmt.Errorf("alerting: %s: %w", g.Metric, err)
		}
	}
	for m := range listed {
		return nil, fmt.Errorf("alerting: the sources name %s, which is not a gate", m)
	}
	for _, w := range wiredGates {
		if w.Partial == "" {
			continue
		}
		if err := s.Reg.MarkPartial(w.Metric, w.Partial); err != nil {
			return nil, fmt.Errorf("alerting: %s: %w", w.Metric, err)
		}
	}
	return s, nil
}

// Attach says that the source of a wired gate is running: the gate is exposed at zero from here on and counts what its source counts. It is refused (ErrNotWired) for a gate that the list says has
// no source and for a name that is no gate: a source that is not in the list cannot make a zero evidence.
func (s *Standard) Attach(metric string) error {
	for _, w := range wiredGates {
		if w.Metric == metric {
			return s.Reg.ClearNoSource(metric)
		}
	}
	return fmt.Errorf("%w: %s", ErrNotWired, metric)
}

// Detach says that the source of a wired gate is down (a reader that cannot read, for one): the gate returns to NO SOURCE and its zero is no longer shown as health. A count it already holds
// stays visible. It is refused (ErrNotWired) for a gate that has no source and for a name that is no gate.
func (s *Standard) Detach(metric string) error {
	for _, w := range wiredGates {
		if w.Metric == metric {
			return s.Reg.MarkNoSource(metric)
		}
	}
	return fmt.Errorf("%w: %s", ErrNotWired, metric)
}
