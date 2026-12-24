// Package labeller is the candidate labelling port of the Trust Candidates adapter (REQ-AMB-004; AGENT-13, AGENT-16, INV-14; A676, A778 D1, A1108). It renders the pack's own templates
// over a candidate of candidates-response.v3: no name is among its attributes, so the other party is shown by its ordinal inside the pack's own words. The words, the order, the field names
// and the currency exponents are the pack's; this package holds none, and an unknown placeholder is a refusal, never an empty string.
//
// A template may use the name of every field the candidates read fills, and of the time field. What each shows follows the field's source role: a quantity is major units with grouping,
// over its currency's exponent, without the minor part when it is zero; the time is the pack's zone and layout (A1972); every other is its text.
package labeller

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// ErrConfig is returned for templates that are absent, use an unknown placeholder, or a currency with no exponent.
var ErrConfig = errors.New("labeller: the templates or the currency exponents are not usable")

// ErrLabel is returned for a candidate the templates cannot be rendered over.
var ErrLabel = errors.New("labeller: the candidate cannot be labelled")

var (
	placeholder  = regexp.MustCompile(`\{attr:([a-z_0-9]+)\}`)
	ordinalShape = regexp.MustCompile(`\A[1-9][0-9]{0,2}\z`)
	suffixShape  = regexp.MustCompile(`\A[0-9]{4}\z`)
)

// Config is the pack's data: the display template of OPTIONS mode, the label template of each askable attribute, the exponent of each currency (minor units per major, as a power of ten)
// and the candidate field table.
type Config struct {
	DisplayTemplate string
	// FallbackTemplate is the display of a candidate that lacks a value DisplayTemplate shows and a source may leave out (AMB-03). It is the pack's own wording too: there is no default.
	FallbackTemplate string
	AttributeLabels  map[string]string
	Exponents        map[string]int
	Fields           candidatefields.Table
	Local            Local
}

// Local is how the pack writes a time and an amount (A1972): its zone, the Go layouts of its day (without the year for a day of the reader's own year, and with it for any other) and of its
// clock, its digit grouping, and, by unit, the text its pattern puts between the major and the minor part. Now is the reader's clock, which only decides whether the year is written.
type Local struct {
	Zone                     *time.Location
	Day, DayOtherYear, Clock string
	GroupSeparator           string
	GroupSize                int
	MinorMark                map[string]string
	Now                      func() time.Time
}

// Labeller implements trustport.CandidateLabeller.
type Labeller struct{ c Config }

var _ trustport.CandidateLabeller = Labeller{}

// New refuses a configuration with no display template, no field table, a template that uses a placeholder the table does not give, a display that shows a value a source may leave out with no
// fallback that does without it, or no exponent for any currency.
func New(c Config) (Labeller, error) {
	if strings.TrimSpace(c.DisplayTemplate) == "" || len(c.AttributeLabels) == 0 || len(c.Exponents) == 0 || len(c.Fields.Fields()) == 0 || !c.Local.usable() {
		return Labeller{}, ErrConfig
	}
	known, always := map[string]bool{}, map[string]bool{}
	for _, f := range c.Fields.Fields() {
		if candidatefields.Filled(f.Role) || f.Role == sourceread.RoleOccurredAt {
			known[f.Key], always[f.Key] = true, true
		}
		if f.Role == sourceread.RolePartySuffix {
			known[f.Key] = true
		}
	}
	for _, t := range append([]string{c.DisplayTemplate}, valuesOf(c.AttributeLabels)...) {
		if !within(t, known) {
			return Labeller{}, ErrConfig
		}
	}
	blank := strings.TrimSpace(c.FallbackTemplate) == ""
	if (blank && !within(c.DisplayTemplate, always)) || !within(c.FallbackTemplate, always) {
		return Labeller{}, ErrConfig // a set without the value would have no words, and the core has none of its own (AMB-03)
	}
	return Labeller{c: c}, nil
}

// within reports that a template shows only fields of the set.
func within[V any](t string, fields map[string]V) bool {
	for _, m := range placeholder.FindAllStringSubmatch(t, -1) {
		if _, ok := fields[m[1]]; !ok {
			return false
		}
	}
	return true
}

func (l Local) usable() bool {
	return l.Zone != nil && l.Day != "" && l.DayOtherYear != "" && l.Clock != "" && l.GroupSeparator != "" && l.GroupSize > 0 && len(l.MinorMark) > 0 && l.Now != nil
}

// when is an instant in the pack's zone: the day, a comma and the clock, so that no figure of the day runs into the clock's (AGENT-13).
func (l Local) when(at string) (string, bool) {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return "", false
	}
	local, day := t.In(l.Zone), l.Day
	if local.Year() != l.Now().In(l.Zone).Year() {
		day = l.DayOtherYear
	}
	return local.Format(day) + ", " + local.Format(l.Clock), true
}

func valuesOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// Label renders the display and each attribute's value for one candidate. A value the source left out is in neither: the display is then the pack's fallback, and the attribute is not offered (AMB-03).
func (l Labeller) Label(c contracts.CandidatesResponseV3Candidate) (trustport.CandidateLabel, error) {
	vals, err := l.values(c)
	if err != nil {
		return trustport.CandidateLabel{}, err
	}
	display := l.c.DisplayTemplate
	if !within(display, vals) {
		display = l.c.FallbackTemplate
	}
	out := trustport.CandidateLabel{Display: render(display, vals), Attrs: map[string]string{}}
	for name, t := range l.c.AttributeLabels {
		if within(t, vals) {
			out.Attrs[name] = render(t, vals)
		}
	}
	return out, nil
}

func render(t string, vals map[string]string) string {
	return placeholder.ReplaceAllStringFunc(t, func(m string) string { return vals[placeholder.FindStringSubmatch(m)[1]] })
}

// values is what each placeholder shows for one candidate. A field the candidate lacks, unless its source may leave it out (then it has no value here), or a value that is not of its role's shape, is a refusal.
func (l Labeller) values(c contracts.CandidatesResponseV3Candidate) (map[string]string, error) {
	vals := map[string]string{}
	for _, f := range l.c.Fields.Fields() {
		switch {
		case f.Role == sourceread.RoleOccurredAt:
			at, ok := l.c.Local.when(string(c.OccurredAt))
			if !ok {
				return nil, ErrLabel
			}
			vals[f.Key] = at
		case f.Role == sourceread.RoleQuantityMinor:
			minor, unit, ok := candidatefields.Number(c, f.Key)
			exp, known := l.c.Exponents[unit]
			mark, written := l.c.Local.MinorMark[unit]
			if !ok || !known || !written || (exp > 0 && mark == "") || exp < 0 || exp > 6 || minor < 0 {
				return nil, ErrLabel
			}
			vals[f.Key] = l.c.Local.money(minor, exp, mark)
		case candidatefields.Filled(f.Role):
			v, ok := candidatefields.Text(c, f.Key)
			if !ok || (f.Role == sourceread.RolePartyOrdinal && !ordinalShape.MatchString(v)) || (f.Role == sourceread.RoleContainerSuffix && !suffixShape.MatchString(v)) {
				return nil, ErrLabel
			}
			vals[f.Key] = v
		case f.Role == sourceread.RolePartySuffix:
			if _, stated := candidatefields.Attribute(c, f.Key); !stated {
				continue
			}
			v, ok := candidatefields.Text(c, f.Key)
			if !ok || !suffixShape.MatchString(v) {
				return nil, ErrLabel
			}
			vals[f.Key] = v
		}
	}
	return vals, nil
}

// money shows minor units as major units over the exponent, grouped as the pack says, so no run of digits is long (the label's digit-run limit, AGENT-13). A minor part of zero is not written.
func (l Local) money(minor int64, exp int, mark string) string {
	s := strconv.FormatInt(minor, 10)
	if exp > 0 {
		for len(s) <= exp {
			s = "0" + s
		}
	}
	whole, frac := s[:len(s)-exp], s[len(s)-exp:]
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%l.GroupSize == 0 {
			b.WriteString(l.GroupSeparator)
		}
		b.WriteRune(r)
	}
	if strings.Trim(frac, "0") != "" {
		b.WriteString(mark)
		b.WriteString(frac)
	}
	return b.String()
}
