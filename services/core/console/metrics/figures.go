// Package metrics counts the console's dashboard and analytics from the facts the console login reads (UI-08 CONSOLE-5; REQ-UI-003, REQ-AUD-003; INV-12, AGENT-13, AGENT-21; A1901 items 1 and 2, A1903, A1904).
//
// Every figure is a VALUE, `No data` or `No source` and never a zero that was not read (A1903): a count over an empty view is `No data`; a figure no stored fact can give is `No source`, with the reason in
// plain words; a rate always carries its numerator and its denominator, and a denominator of zero is `No data`; money is one row per currency and is never added; open actions are shown and never counted as
// failures; a success needs a verified ACHIEVED outcome, and an unknown outcome is never merged into one. The formulas are the ones of docs/design/console-metrics.v1.json, and each figure carries the id of its
// definition.
//
// The package reads facts and returns the body of a contract as a map; the caller checks it against the generated type before it is sent, so a body no one defined never leaves. It reads no database, no clock
// (the instant and the period are the caller's), no log and no file, and it writes nothing. Analytics reaches Trust, Execution and Outcome through no import: those packages never import this one (A1904; the
// boundary test of this package's directory).
//
// May import: the standard library, console/read (the facts' types) and nothing of trust, execution, outcome, record or any adapter.
//
// Must never: show a zero for a figure that was not read; add one currency to another; name a code, a person, an action or a target; decide anything.
package metrics

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// the statuses of console-measure.v1
const (
	stValue    = "VALUE"
	stNoData   = "NO_DATA"
	stNoSource = "NO_SOURCE"

	wordsNoData   = "No data"
	wordsNoSource = "No source"
)

type obj = map[string]any

// grouped writes a whole number with commas: a number of five or more digits is never an unbroken run of digits (AGENT-13), and a comma is not a separator of the shared digit-run rule.
func grouped(n int64) string {
	neg := n < 0
	s := strconv.FormatInt(n, 10)
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// pct is a whole percentage, half up, of n out of d (d at least one).
func pct(n, d int64) int64 { return (n*100 + d/2) / d }

func opens(screen, filter string) any {
	if screen == "" {
		return nil
	}
	return obj{"screen": screen, "filter": filter}
}

func noSource(id, name, why string) obj {
	return obj{"metric_id": id, "name": name, "status": stNoSource, "value": nil, "text": wordsNoSource, "why": why, "opens": nil}
}

func noData(id, name string) obj {
	return obj{"metric_id": id, "name": name, "status": stNoData, "value": nil, "text": wordsNoData, "why": nil, "opens": nil}
}

// count is one count over a view: when nothing is in the view (universe is zero) it is `No data`, never zero; when something is and none of it counts, it is a zero the source holds.
func count(id, name string, universe int, n int64, open any) obj {
	if universe == 0 {
		m := noData(id, name)
		m["opens"] = open
		return m
	}
	return obj{"metric_id": id, "name": name, "status": stValue, "value": n, "text": grouped(n), "why": nil, "opens": open}
}

func rateNoSource(id, name, why string) obj {
	return obj{"metric_id": id, "name": name, "status": stNoSource, "numerator": nil, "denominator": nil, "text": wordsNoSource, "why": why, "opens": nil}
}

func rate(id, name string, num, den int64) obj {
	if den == 0 {
		return obj{"metric_id": id, "name": name, "status": stNoData, "numerator": nil, "denominator": nil, "text": wordsNoData, "why": nil, "opens": nil}
	}
	return obj{"metric_id": id, "name": name, "status": stValue, "numerator": num, "denominator": den, "text": fmt.Sprintf("%s of %s (%d%%)", grouped(num), grouped(den), pct(num, den)), "why": nil, "opens": nil}
}

// change says in words how this period's figure moved against the previous: only when both are numbers read from the source.
func change(cur, prev obj) string {
	c, cok := cur["value"].(int64)
	p, pok := prev["value"].(int64)
	if cur["status"] != stValue || prev["status"] != stValue || !cok || !pok {
		return "No comparison"
	}
	switch {
	case c > p:
		return "Up " + grouped(c-p)
	case c < p:
		return "Down " + grouped(p-c)
	}
	return "No change"
}

func comparison(name string, cur, prev obj) obj {
	return obj{"name": name, "current": cur, "previous": prev, "change": change(cur, prev)}
}

type row struct {
	label string
	count int64
}

// breakdown ranks counts by label, largest first and then by label; the rows add up to the total. An empty list is `No data`.
func breakdown(id, name, unit string, rows []row, open any) obj {
	merged := map[string]int64{}
	for _, r := range rows {
		merged[r.label] += r.count
	}
	var out []row
	var total int64
	for l, c := range merged {
		if c > 0 {
			out = append(out, row{l, c})
			total += c
		}
	}
	if total == 0 {
		return obj{"metric_id": id, "name": name, "status": stNoData, "unit": unit, "total": nil, "rows": []obj{}, "text": wordsNoData, "why": nil}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].count != out[j].count {
			return out[i].count > out[j].count
		}
		return out[i].label < out[j].label
	})
	rs := make([]obj, 0, len(out))
	for _, r := range out {
		rs = append(rs, obj{"label": r.label, "count": r.count, "share": fmt.Sprintf("%d%%", pct(r.count, total))})
	}
	return obj{"metric_id": id, "name": name, "status": stValue, "unit": unit, "total": total, "rows": rs, "text": grouped(total) + " " + singular(total, unit), "why": nil}
}

// singular drops the plural of a unit when there is exactly one (`1 action`, `3 actions`).
func singular(n int64, unit string) string {
	switch {
	case n != 1:
		return unit
	case strings.HasSuffix(unit, "ies"):
		return unit[:len(unit)-3] + "y"
	case strings.HasSuffix(unit, "s") && !strings.HasSuffix(unit, "ss"):
		return unit[:len(unit)-1]
	}
	return unit
}

func breakdownNoSource(id, name, unit, why string) obj {
	return obj{"metric_id": id, "name": name, "status": stNoSource, "unit": unit, "total": nil, "rows": []obj{}, "text": wordsNoSource, "why": why}
}

// percentile is the linear interpolation of the ordered values, as percentile_cont: q is between zero and one, and the values are sorted and not empty.
func percentile(sorted []float64, q float64) float64 {
	if len(sorted) == 1 {
		return sorted[0]
	}
	pos := q * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	return sorted[lo] + (pos-float64(lo))*(sorted[hi]-sorted[lo])
}

func spreadNoSource(id, name, why string) obj {
	return obj{"metric_id": id, "name": name, "status": stNoSource, "median_seconds": nil, "p95_seconds": nil, "sample": nil, "still_open": nil, "text": wordsNoSource, "why": why, "clock_note": nil}
}

// spread is the median and the 95th percentile of whole pairs, with the open pairs counted beside them (never as zero) and the pairs left out because a clock ran backward said in the note.
func spread(id, name string, secs []float64, stillOpen int, note string, leftOut int) obj {
	if len(secs) == 0 {
		return obj{"metric_id": id, "name": name, "status": stNoData, "median_seconds": nil, "p95_seconds": nil, "sample": nil, "still_open": nil, "text": wordsNoData, "why": nil, "clock_note": nil}
	}
	sort.Float64s(secs)
	med := int64(math.Round(percentile(secs, 0.5)))
	p95 := int64(math.Round(percentile(secs, 0.95)))
	var n any
	if note != "" || leftOut > 0 {
		s := note
		if leftOut > 0 {
			if s != "" {
				s += " "
			}
			s += fmt.Sprintf("%s pair%s ran backward on the two clocks and %s left out.", grouped(int64(leftOut)), plural(leftOut, "", "s"), plural(leftOut, "was", "were"))
		}
		n = s
	}
	return obj{"metric_id": id, "name": name, "status": stValue, "median_seconds": med, "p95_seconds": p95, "sample": int64(len(secs)), "still_open": int64(stillOpen),
		"text": "Median " + duration(med) + ", 95th percentile " + duration(p95), "why": nil, "clock_note": n}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// duration says whole seconds in words: seconds under a minute, minutes and seconds under an hour, hours and minutes under a day, days and hours beyond.
func duration(s int64) string {
	unit := func(n int64, w string) string {
		if n == 1 {
			return "1 " + w
		}
		return grouped(n) + " " + w + "s"
	}
	switch {
	case s < 60:
		return unit(s, "second")
	case s < 3600:
		if s%60 == 0 {
			return unit(s/60, "minute")
		}
		return unit(s/60, "minute") + " " + unit(s%60, "second")
	case s < 86400:
		if (s%3600)/60 == 0 {
			return unit(s/3600, "hour")
		}
		return unit(s/3600, "hour") + " " + unit((s%3600)/60, "minute")
	}
	if (s%86400)/3600 == 0 {
		return unit(s/86400, "day")
	}
	return unit(s/86400, "day") + " " + unit((s%86400)/3600, "hour")
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

// midnight is the start of the UTC day of t.
func midnight(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
