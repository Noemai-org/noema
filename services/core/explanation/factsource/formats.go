package factsource

// The words and shapes of a fact value are data the caller reads from the pack (EXP-07, N7 and N8; INV-14, AGENT-04, AGENT-16): the fact kinds, each unit's money patterns, the
// digit grouping, the suffix words and the time layouts. Nothing here has a default. A member that is missing, or that would drop or change a figure, makes no fact (INV-13).
// pack.v2 gives the units and formats (frompack.go) and the explanation vocabulary the kinds and the suffix word (vocabulary.go).

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// ErrConfig is returned for a Config with a missing or unusable kind, unit or format. It names no value.
var ErrConfig = errors.New("factsource: the kinds, units or formats are missing or unusable")

// Unit is one currency of the pack: money is an integer count of its minor unit. Pattern holds {major} and {minor}; WholePattern holds {major} and is used when the minor part is
// zero. Each carries the unit's own mark (a code or a symbol) as written text. An exponent of 0 needs no Pattern.
type Unit struct {
	MinorExponent         int
	Pattern, WholePattern string
}

// Formats are the pack's locale formats. Suffix holds {digits}. Time and TimeOtherYear are Go time layouts, for a time in the year of the facts and in another year.
type Formats struct {
	GroupSeparator      string
	GroupSize           int
	Suffix              string
	Time, TimeOtherYear string
}

// Kinds are the pack's names of the fact kinds this package makes: the subject's amount, identifier suffix and time, and the case's reference, team and committed time.
type Kinds struct{ Amount, Suffix, Time, CaseRef, CaseTeam, CaseClock string }

const (
	maxExponent = 4
	maxKind     = 60 // the fact id is a four-character prefix and the kind, at most 64 (explanation-facts.v3)
)

var kindShape = regexp.MustCompile(`\A[a-z][a-z0-9_.]*\z`) // explanation-facts.v3 kind

// Subject lists the kinds of the resolved subject. A pack with no amounts has no Amount kind (A1151), and then there are two.
func (k Kinds) Subject() []string {
	if k.Amount == "" {
		return []string{k.Suffix, k.Time}
	}
	return []string{k.Amount, k.Suffix, k.Time}
}
func (k Kinds) ofCase() []string { return []string{k.CaseRef, k.CaseTeam, k.CaseClock} }

func (k Kinds) usable() bool {
	seen := map[string]bool{}
	for _, s := range append(k.Subject(), k.ofCase()...) {
		if len(s) > maxKind || !kindShape.MatchString(s) || seen[strings.ReplaceAll(s, ".", "_")] { // the fact id is the kind with its dots as underscores: one id is one fact
			return false
		}
		seen[strings.ReplaceAll(s, ".", "_")] = true
	}
	return true
}

// Validate refuses a Config that could not make every kind: it is for the constructors, so that a bad pack is refused at start and not found as unknowns later.
func (c Config) Validate() error {
	if !c.Kinds.usable() || c.Zone == nil || (c.Kinds.Amount != "" && len(c.Units) == 0) || !c.Formats.grouping() || !c.Formats.suffix() || !c.Formats.times() {
		return ErrConfig
	}
	for code, u := range c.Units {
		if !u.usable(code) {
			return ErrConfig
		}
	}
	return nil
}

// words is true when pattern holds exactly the placeholders, once each and in order, with text between two of them, and its written text has no digit and no stray brace. It returns
// the written text.
func words(pattern string, placeholders ...string) (string, bool) {
	rest, written := pattern, ""
	for i, p := range placeholders {
		before, after, found := strings.Cut(rest, p)
		if !found || (i > 0 && before == "") {
			return "", false
		}
		written, rest = written+before, after
	}
	written += rest
	return written, !strings.ContainsAny(written, "{}") && strings.IndexFunc(written, unicode.IsDigit) < 0
}

// names is true when the written text carries the unit's own mark: an ISO code written as it is, or a pack unit's name (the last part of its ID) in any case. A mark that
// is another unit's would show a wrong figure as known (INV-13).
func names(written, code string) bool {
	if i := strings.LastIndex(code, "."); i >= 0 {
		return strings.Contains(strings.ToLower(written), strings.ToLower(code[i+1:]))
	}
	return strings.Contains(written, code)
}

func (u Unit) usable(code string) bool {
	if u.MinorExponent < 0 || u.MinorExponent > maxExponent {
		return false
	}
	if w, ok := words(u.WholePattern, "{major}"); !ok || !names(w, code) {
		return false
	}
	if u.MinorExponent == 0 {
		return true
	}
	w, ok := words(u.Pattern, "{major}", "{minor}")
	return ok && names(w, code)
}

func (f Formats) grouping() bool {
	return f.GroupSize > 0 && f.GroupSeparator != "" && strings.IndexFunc(f.GroupSeparator, unicode.IsDigit) < 0
}

func (f Formats) suffix() bool {
	_, ok := words(f.Suffix, "{digits}")
	return ok
}

func (f Formats) times() bool { return tells(f.Time, false) && tells(f.TimeOtherYear, true) }

// tells is true when the layout writes instants that differ in the minute, the hour of day (twelve hours included), the day or the month (and, when asked, the year) differently.
func tells(layout string, year bool) bool {
	base := time.Date(2001, 2, 3, 4, 5, 0, 0, time.UTC)
	others := []time.Time{base.Add(time.Minute), base.Add(time.Hour), base.Add(12 * time.Hour), base.AddDate(0, 0, 1), base.AddDate(0, 1, 0)}
	if year {
		others = append(others, base.AddDate(1, 0, 0))
	}
	for _, o := range others {
		if o.Format(layout) == base.Format(layout) {
			return false
		}
	}
	return true
}
