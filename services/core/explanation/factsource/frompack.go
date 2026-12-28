package factsource

// The pack's own members fill the formats (EXP-07 slice 2; A909, A922; INV-14, AGENT-04, AGENT-16): pack.v3 `units` and `locale_formats` (A1171, A1173). The contract leaves the
// pattern syntax to this package, and it is defined here, small and closed:
//
//   - a unit's display_patterns hold {major} and {minor}; the first pattern with both is the unit's Pattern, the first with {major} alone is its WholePattern;
//   - a locale's `number` is digits and one separator, as `#,###` (the separator, then the size of a group);
//   - a locale's `date` has one YYYY and the tokens MMMM MMM MM M DD D, and a locale's `time` has the tokens HH hh h mm A; between tokens only a space and , . / - : are allowed,
//     so no word, no digit and no letter of the pack can be mistaken for a token.
//
// A format that cannot be read gives no Config (ErrConfig); nothing is guessed or defaulted. The suffix word and the kinds come from the pack's explanation vocabulary (vocabulary.go).

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// UnitsFromPack reads the pack's units. A unit whose patterns the core cannot write safely, a code twice, or no unit at all, is ErrConfig.
func UnitsFromPack(items []contracts.PackV3UnitsItem) (map[string]Unit, error) {
	out := make(map[string]Unit, len(items))
	for _, it := range items {
		if _, dup := out[it.Code]; dup || it.MinorExponent < 0 || it.MinorExponent > maxExponent {
			return nil, ErrConfig
		}
		u := Unit{MinorExponent: int(it.MinorExponent)}
		for _, p := range it.DisplayPatterns {
			hasMajor, hasMinor := strings.Contains(p, "{major}"), strings.Contains(p, "{minor}")
			switch {
			case !hasMajor:
				return nil, ErrConfig
			case hasMinor && u.Pattern == "":
				u.Pattern = p
			case !hasMinor && u.WholePattern == "":
				u.WholePattern = p
			}
		}
		if !u.usable(it.Code) {
			return nil, ErrConfig
		}
		out[it.Code] = u
	}
	if len(out) == 0 {
		return nil, ErrConfig
	}
	return out, nil
}

// MinorMark is the text the unit's pattern puts between the major and the minor part; empty for a unit with no minor part.
func (u Unit) MinorMark() string {
	_, after, _ := strings.Cut(u.Pattern, "{major}")
	mark, _, _ := strings.Cut(after, "{minor}")
	return mark
}

// Parts are the formats of one locale before they are put together: the Go layouts of the day, without its year and with it, and of the clock, and the digit grouping.
type Parts struct {
	Day, DayOtherYear, Clock string
	GroupSeparator           string
	GroupSize                int
}

// FormatsFromPack reads the formats of one locale as an explanation writes them (PartsFromPack), the day and the clock with a space between them. Suffix is left empty.
func FormatsFromPack(locale string, items []contracts.PackV3LocaleFormatsItem) (Formats, error) {
	p, err := PartsFromPack(locale, items)
	if err != nil {
		return Formats{}, err
	}
	return p.formats(), nil
}

func (p Parts) formats() Formats {
	return Formats{GroupSeparator: p.GroupSeparator, GroupSize: p.GroupSize, Time: p.Day + " " + p.Clock, TimeOtherYear: p.DayOtherYear + " " + p.Clock}
}

// PartsFromPack reads the formats of one locale: the entry of that exact locale, else the entry of its language, else ErrConfig.
func PartsFromPack(locale string, items []contracts.PackV3LocaleFormatsItem) (Parts, error) {
	var found *contracts.PackV3LocaleFormatsItem
	language, _, _ := strings.Cut(locale, "-")
	for _, want := range []string{locale, language} {
		for i := range items {
			if items[i].Locale == want {
				found = &items[i]
				break
			}
		}
		if found != nil {
			break
		}
	}
	if found == nil {
		return Parts{}, ErrConfig
	}
	sep, size, ok := groups(found.Number)
	if !ok {
		return Parts{}, ErrConfig
	}
	date, okDate := dateLayouts(found.Date)
	clock, okTime := layout(found.Time, timeTokens)
	if !okDate || !okTime {
		return Parts{}, ErrConfig
	}
	p := Parts{Day: date.sameYear, DayOtherYear: date.otherYear, Clock: clock, GroupSeparator: sep, GroupSize: size}
	if !p.formats().times() {
		return Parts{}, ErrConfig
	}
	return p, nil
}

// groups reads `#,###`: digits, one separator that is no letter, digit or #, digits again.
func groups(pattern string) (string, int, bool) {
	first := strings.IndexFunc(pattern, func(r rune) bool { return r != '#' })
	if first <= 0 {
		return "", 0, false
	}
	r, w := utf8.DecodeRuneInString(pattern[first:])
	rest := pattern[first+w:]
	if r == utf8.RuneError || unicode.IsLetter(r) || unicode.IsDigit(r) || rest == "" || strings.Trim(rest, "#") != "" {
		return "", 0, false
	}
	return string(r), len(rest), true
}

type tokenSet []struct{ token, goLayout string }

// Longest first, so MMMM is read before MMM.
var (
	dateTokens = tokenSet{{"YYYY", "2006"}, {"MMMM", "January"}, {"MMM", "Jan"}, {"MM", "01"}, {"M", "1"}, {"DD", "02"}, {"D", "2"}}
	timeTokens = tokenSet{{"HH", "15"}, {"hh", "03"}, {"h", "3"}, {"mm", "04"}, {"A", "PM"}}
)

const between = " ,./-:"

// layout translates a pattern into a Go time layout, or false when anything but a token or a separator is in it.
func layout(pattern string, tokens tokenSet) (string, bool) {
	var b strings.Builder
	for rest := pattern; rest != ""; {
		matched := false
		for _, t := range tokens {
			if strings.HasPrefix(rest, t.token) {
				b.WriteString(t.goLayout)
				rest, matched = rest[len(t.token):], true
				break
			}
		}
		if !matched {
			if !strings.ContainsRune(between, rune(rest[0])) {
				return "", false
			}
			b.WriteByte(rest[0])
			rest = rest[1:]
		}
	}
	return b.String(), b.Len() > 0
}

type dated struct{ sameYear, otherYear string }

// dateLayouts has the date with its year, and without it for a time in the year of the facts.
func dateLayouts(pattern string) (dated, bool) {
	if strings.Count(pattern, "YYYY") != 1 {
		return dated{}, false
	}
	with, ok := layout(pattern, dateTokens)
	without, ok2 := layout(strings.Trim(strings.Replace(pattern, "YYYY", "", 1), between), dateTokens)
	if !ok || !ok2 {
		return dated{}, false
	}
	return dated{sameYear: without, otherYear: with}, true
}
