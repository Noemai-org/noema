package alerting

// gates.go: the ONE list of must-be-zero metrics (OBS-04; REQ-OBS-001; SoT 38.3 and 49; PERD 44.1), read from gates.json, which is embedded. The registry, the alert rules and the tests all read
// this list and keep no list of their own.
//
// Where a gate has a name in SoT 49 or PERD 44.1 that name is used. The SoT 38.3 gates that have no name there carry a name proposed here (status/OBS-04.md, open question 1): every name follows
// noema_<name>_total, and none changes a threshold. A name is a label for a count, not a measurement: nothing here computes whether a gate was breached; the component that detects the breach
// (Trust, Execution, Outcome, the leak scanner, the validator of a run) counts it, and this package makes sure the count cannot go unnoticed.
//
// The list has every must-be-zero gate but one. The gate of SoT 38.3 row 15 is about something the core has no path to (INV-22), so the side that guards it owns its counter and its alert rule, and the core does
// not name it (A2154). That side's test reads gates.json and fails unless every row and every named metric is in exactly one of the two halves.

import (
	"bytes"
	_ "embed" // gates.json
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/services/core/platform/metrics"
)

//go:embed gates.json
var gatesJSON []byte

// Gate is one metric that must remain zero, or an alert-only metric.
type Gate struct {
	// Metric is the metric's name.
	Metric string
	// Row is the row of the SoT 38.3 table this metric belongs to (1 to 18, in the table's order); zero when the metric is not a 38.3 gate.
	Row int
	// Sources name where the requirement is: SoT 38.3, SoT 49, PERD 44.1, an INV, DEBT-02.
	Sources []string
	// Text is what a non-zero value means. Fixed text; it never carries a value.
	Text string
	// Labels are the enum labels of the metric; empty for an unlabelled counter.
	Labels []metrics.Label
}

type gateDoc struct {
	Metric  string   `json:"metric"`
	Row     int      `json:"row"`
	Sources []string `json:"sources"`
	Text    string   `json:"text"`
	Labels  []struct {
		Name   string   `json:"name"`
		Values []string `json:"values"`
	} `json:"labels"`
}

type gatesDoc struct {
	MustBeZero []gateDoc `json:"must_be_zero"`
	AlertOnly  []gateDoc `json:"alert_only"`
}

var gateNameShape = regexp.MustCompile(`^noema_[a-z][a-z0-9]*(_[a-z0-9]+)*_total$`)

// ParseGates reads a gates document: the two lists, strictly. An unknown member, a second document, a repeated or malformed name, a missing text or source, a row outside 1 to 18, or an empty
// list is refused whole. Labels are checked again when the metric is registered (metrics.NewCounterVec).
func ParseGates(data []byte) (mustBeZero, alertOnly []Gate, err error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var d gatesDoc
	if err := dec.Decode(&d); err != nil {
		return nil, nil, errors.New("alerting: the gates document is not the list's shape")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("alerting: the gates document holds more than one document")
	}
	if len(d.MustBeZero) == 0 {
		return nil, nil, errors.New("alerting: the must-be-zero list is empty")
	}
	seen := map[string]bool{}
	conv := func(in []gateDoc) ([]Gate, error) {
		var out []Gate
		for _, g := range in {
			switch {
			case !gateNameShape.MatchString(g.Metric) || seen[g.Metric]:
				return nil, errors.New("alerting: a gate's metric name is malformed or listed twice")
			case g.Text == "" || strings.ContainsAny(g.Text, "\"\\\n\r") || len(g.Sources) == 0:
				return nil, fmt.Errorf("alerting: gate %s has no plain text or no source", g.Metric)
			case g.Row < 0 || g.Row > 18:
				return nil, fmt.Errorf("alerting: gate %s names a row outside SoT 38.3", g.Metric)
			}
			seen[g.Metric] = true
			out2 := Gate{Metric: g.Metric, Row: g.Row, Sources: g.Sources, Text: g.Text}
			for _, l := range g.Labels {
				out2.Labels = append(out2.Labels, metrics.Label{Name: l.Name, Values: l.Values})
			}
			for _, l := range out2.Labels { // the enum rules are the registry's: check them now, so that a bad list fails at load and not at registration
				if _, err := metrics.NewRegistry().NewCounterVec(g.Metric, "x", l); err != nil {
					return nil, fmt.Errorf("alerting: gate %s: %w", g.Metric, err)
				}
			}
			out = append(out, out2)
		}
		return out, nil
	}
	if mustBeZero, err = conv(d.MustBeZero); err != nil {
		return nil, nil, err
	}
	if alertOnly, err = conv(d.AlertOnly); err != nil {
		return nil, nil, err
	}
	return mustBeZero, alertOnly, nil
}

// MustBeZero is the SoT 38.3 table's gates in the table's order, all but row 15 (above), then the SoT 49 and PERD 44.1 additions. AlertOnly are metrics that alert but are not a must-be-zero gate of the SoT:
// DEBT-02, a failed receipt signature must reach a person. The delivery channel and the recipient are deferred to pre-production (OD-P-71) and are not chosen here: this is the rule and its
// fixture only, and DEBT-02 stays open. Both are empty, and every function here fails, when gates.json does not parse (loadErr).
var MustBeZero, AlertOnly = loadGates()

var loadErr error

func loadGates() (m, a []Gate) {
	m, a, loadErr = ParseGates(gatesJSON)
	return m, a
}

// All returns MustBeZero then AlertOnly.
func All() []Gate { return append(append([]Gate(nil), MustBeZero...), AlertOnly...) }
