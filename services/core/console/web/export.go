package web

// UI-08 CONSOLE-5 (A1901 item 2, A1903): what the CSV export holds. It walks the analytics body, the same one the page shows, and writes only figures: an id, a name, which period, a row label, a number and
// words. A figure with no number says `No data` or `No source` in its text and leaves the number cell empty: never a zero that was not read. No member that names an action, a target or a person exists in the
// body, so none can reach the export.

import (
	"fmt"
	"sort"
	"strconv"
)

type csvFig struct{ metric, name, scope, row, value, num, den, text string }

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	}
	return fmt.Sprint(v)
}

var exportSections = []string{"volume", "resolution", "autonomy", "speed", "why_stopped", "approvals", "reliability", "value", "shadow", "versions"}

func exportFigures(body map[string]any) []csvFig {
	var out []csvFig
	for _, sec := range exportSections {
		if m, ok := body[sec].(map[string]any); ok {
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			if _, isFig := m["metric_id"]; isFig {
				out = visit(out, m, "")
				continue
			}
			for _, k := range keys {
				if child, ok := m[k].(map[string]any); ok {
					out = visit(out, child, "")
				}
			}
		}
	}
	return out
}

func visit(out []csvFig, m map[string]any, scope string) []csvFig {
	if cur, ok := m["current"].(map[string]any); ok {
		out = visit(out, cur, "This period")
		if prev, ok := m["previous"].(map[string]any); ok {
			out = visit(out, prev, "Previous period")
		}
		out = append(out, csvFig{metric: str(cur["metric_id"]), name: str(m["name"]), scope: "Change", text: str(m["change"])})
		return out
	}
	id, name, status := str(m["metric_id"]), str(m["name"]), str(m["status"])
	base := csvFig{metric: id, name: name, scope: scope}
	words := func() csvFig { b := base; b.text = str(m["text"]); return b }
	if status != "VALUE" {
		return append(out, words())
	}
	switch {
	case m["currency"] != nil:
		return out
	case m["median_seconds"] != nil || (m["sample"] != nil && m["p95_seconds"] != nil):
		for _, kv := range [][2]string{{"Median in seconds", "median_seconds"}, {"95th percentile in seconds", "p95_seconds"}, {"Pairs measured", "sample"}, {"Still open, left out", "still_open"}} {
			b := base
			b.row, b.value = kv[0], str(m[kv[1]])
			out = append(out, b)
		}
	case m["points"] != nil:
		pts, _ := m["points"].([]map[string]any)
		for _, p := range pts {
			b := base
			b.row, b.value = str(p["start"]), str(p["count"])
			out = append(out, b)
		}
	case m["rows"] != nil:
		rows, _ := m["rows"].([]map[string]any)
		if id == "ana.value.verified_corrected_amount" {
			return moneyRows(out, base, m)
		}
		for _, r := range rows {
			b := base
			b.row, b.value, b.text = str(r["label"]), str(r["count"]), str(r["share"])
			out = append(out, b)
		}
		out = append(out, csvFig{metric: id, name: name, scope: scope, row: "Total", value: str(m["total"]), text: str(m["text"])})
	case m["markers"] != nil:
		out = markersOf(out, base, m["markers"])
	case m["numerator"] != nil:
		b := base
		b.num, b.den, b.text = str(m["numerator"]), str(m["denominator"]), str(m["text"])
		out = append(out, b)
	default:
		b := base
		b.value, b.text = str(m["value"]), str(m["text"])
		out = append(out, b)
	}
	return out
}

func markersOf(out []csvFig, base csvFig, v any) []csvFig {
	ms, _ := v.([]map[string]any)
	for _, mk := range ms {
		b := base
		b.metric, b.name, b.scope = "ana.version_changes", "Version changes", "Marker"
		b.row, b.text = str(mk["at"]), str(mk["text"])
		out = append(out, b)
	}
	return out
}

func moneyRows(out []csvFig, base csvFig, m map[string]any) []csvFig {
	rows, _ := m["rows"].([]map[string]any)
	exposure := str(m["exposure_metric_id"])
	for _, r := range rows {
		cur := str(r["currency"])
		v := base
		v.row, v.value = cur+" verified corrected, minor units", str(r["verified_corrected_minor"])
		e := base
		e.metric, e.name = exposure, "Current exposure"
		e.row, e.value = cur+" current exposure, minor units", str(r["current_exposure_minor"])
		out = append(out, v, e)
		if lim, ok := r["limit"].(map[string]any); ok {
			l := e
			l.row, l.value = cur+" limit, minor units", str(lim["amount_minor"])
			out = append(out, l)
		}
	}
	return out
}
