package web

// UI-08 CONSOLE-5 (REQ-UI-003, REQ-SEC-001, REQ-AUD-003; INV-12, AGENT-13, AGENT-21; A1901 items 1 and 2, A1903, A1904, A1905): the dashboard, the analytics, the CSV export of the analytics and the definitions
// of every figure. Each is a GET with no effect: the page's numbers are the facts the console login reads (console/read), counted by console/metrics, and the body is checked against the generated
// contract before a byte leaves. A figure that no source can give says `No source`, an empty view says `No data`, and when the database does not answer the whole answer is one 503: nothing partial and no
// guess. Analytics never influences a Trust decision: the console imports no trust, execution or outcome package and none of them imports it (the boundary test of console/metrics).

import (
	"bytes"
	"context"
	"encoding/csv"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/metrics"
	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
)

func (h *handler) analyticsSide() bool { return h.c.Analytics != nil }

var (
	capabilityRe = regexp.MustCompile(`\A[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+\z`)
	reasonKeyRe  = regexp.MustCompile(`\A[a-z0-9]{8,32}\z`)
	packVersion  = regexp.MustCompile(`\A[0-9A-Za-z][0-9A-Za-z._+-]{0,79}\z`)
)

// webNames gives the metrics the pack's words: capability labels from the control service's facts, reason words from the pack's catalogue.
type webNames struct {
	labels  map[string]string
	reasons ReasonSource
}

func (n webNames) Capability(id string) string { return n.labels[id] }
func (n webNames) Reason(code string) (string, bool) {
	w, ok := n.reasons.Reason(code)
	if !ok || !plainText(w) {
		return "", false
	}
	return w, true
}

// control asks the control service for the facts of every capability, the same facts the capabilities screen shows; when it does not answer, the figures that come from it say `No source`.
func (h *handler) control(ctx context.Context) (metrics.Control, map[string]string) {
	labels := map[string]string{}
	if !h.writeSide() {
		return metrics.Control{}, labels
	}
	ans, err := h.c.Ops.Facts(ctx)
	if err != nil {
		h.c.Log.Warn("the control service's facts could not be read", "reason", "facts")
		return metrics.Control{}, labels
	}
	c := metrics.Control{OK: true}
	for _, f := range ans.Capabilities {
		l := label(f.Label, f.CapabilityID)
		labels[f.CapabilityID] = l
		c.Caps = append(c.Caps, controlFact(f, l))
	}
	return c, labels
}

func controlFact(f opsview.Facts, l string) metrics.CapFact {
	return metrics.CapFact{ID: f.CapabilityID, Label: l, Effective: f.Effective, SettingVersion: f.SettingVersion, ConnectorKnown: f.ConnectorKnown && f.ConnectorID != "", ConnectorFound: f.ConnectorFound, ConnectorExpired: f.ConnectorExpiry}
}

func killMap(sh read.Shell) map[string]any {
	var since any
	if sh.KillSwitchOn && sh.KillSince != nil {
		since = string(stamp(*sh.KillSince))
	}
	return map[string]any{"on": sh.KillSwitchOn, "since": since, "scoped_brakes": sh.ScopedBrakes}
}

// gate is what every route of this file asks first: a session, a role that has the screen, and none of the member names a closed query refuses. A role that does not have the screen gets the one 404.
func (h *handler) gate(w http.ResponseWriter, r *http.Request, screens ...contracts.ConsoleCommonV1Screen) (access.Role, bool) {
	s, _, ok := h.current(w, r)
	if !ok {
		return "", false
	}
	for _, sc := range screens {
		if hasScreen(s.Role, sc) {
			return s.Role, true
		}
	}
	h.notFound(w)
	return "", false
}

func (h *handler) dashboard(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.gate(w, r, contracts.ConsoleCommonV1ScreenDashboard); !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "This request is not valid.", false)
		return
	}
	now := h.c.Clock.Now()
	bd, _ := metrics.BoundsOf(metrics.Today, now)
	facts, err := h.c.Analytics.Facts(r.Context(), bd.PrevFrom, bd.To, now)
	if err != nil {
		h.c.Log.Warn("the dashboard's facts could not be read", "reason", "facts")
		h.unavailable(w, "dashboard")
		return
	}
	sh, err := h.c.Shell.Shell(r.Context())
	if err != nil {
		h.c.Log.Warn("the shell could not be read", "reason", "shell")
		h.unavailable(w, "dashboard")
		return
	}
	var waiting *int
	if n, err := h.c.Handoffs.HandoffsWaiting(r.Context()); err == nil && n >= 0 {
		waiting = &n
	} else {
		h.c.Log.Warn("the number of handoffs waiting could not be read", "reason", "count")
	}
	ctl, labels := h.control(r.Context())
	body := metrics.Dashboard(metrics.DashboardIn{Facts: facts, Bounds: bd, Names: webNames{labels, h.c.Reasons}, Control: ctl, HandoffsWaiting: waiting, Kill: killMap(sh), AsOf: now})
	h.send(w, http.StatusOK, body, &contracts.ConsoleDashboardV1{})
}

// analyticsQuery reads the closed query of the analytics: the six filters, each at most once and each valid. Anything else is refused before the database is asked.
func analyticsQuery(r *http.Request) (metrics.Period, metrics.Filter, bool) {
	period, f := metrics.Last7, metrics.Filter{}
	for k, v := range r.URL.Query() {
		if len(v) != 1 || v[0] == "" || len(v[0]) > 128 {
			return "", f, false
		}
		val := v[0]
		switch k {
		case "period":
			if !slices.Contains([]string{"TODAY", "LAST_7_DAYS", "LAST_30_DAYS"}, val) {
				return "", f, false
			}
			period = metrics.Period(val)
		case "capability":
			if !capabilityRe.MatchString(val) {
				return "", f, false
			}
			f.Capability = val
		case "mode":
			if !slices.Contains(modeOrder, val) {
				return "", f, false
			}
			f.Mode = val
		case "channel":
			if !slices.Contains([]string{"text", "voice", "proposal"}, val) {
				return "", f, false
			}
			f.Channel = val
		case "reason":
			if !reasonKeyRe.MatchString(val) {
				return "", f, false
			}
			f.Reason = val
		case "pack_version":
			if !packVersion.MatchString(val) || digitRun.MatchString(val) || !utf8.ValidString(val) {
				return "", f, false
			}
			f.PackVersion = val
		default:
			return "", f, false
		}
	}
	return period, f, true
}

func (h *handler) analyticsBody(w http.ResponseWriter, r *http.Request) (map[string]any, read.Shell, metrics.Period, metrics.Filter, bool) {
	if _, ok := h.gate(w, r, contracts.ConsoleCommonV1ScreenAnalytics); !ok {
		return nil, read.Shell{}, "", metrics.Filter{}, false
	}
	period, f, ok := analyticsQuery(r)
	if !ok {
		h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "This request is not valid.", false)
		return nil, read.Shell{}, "", metrics.Filter{}, false
	}
	now := h.c.Clock.Now()
	bd, _ := metrics.BoundsOf(period, now)
	facts, err := h.c.Analytics.Facts(r.Context(), bd.PrevFrom, bd.To, now)
	if err != nil {
		h.c.Log.Warn("the analytics' facts could not be read", "reason", "facts")
		h.unavailable(w, "analytics")
		return nil, read.Shell{}, "", metrics.Filter{}, false
	}
	sh, err := h.c.Shell.Shell(r.Context())
	if err != nil {
		h.c.Log.Warn("the shell could not be read", "reason", "shell")
		h.unavailable(w, "analytics")
		return nil, read.Shell{}, "", metrics.Filter{}, false
	}
	_, labels := h.control(r.Context())
	body := metrics.Analytics(metrics.AnalyticsIn{Facts: facts, Bounds: bd, Period: period, Filter: f, Names: webNames{labels, h.c.Reasons}, Kill: killMap(sh), AsOf: now})
	return body, sh, period, f, true
}

func (h *handler) analytics(w http.ResponseWriter, r *http.Request) {
	body, _, _, _, ok := h.analyticsBody(w, r)
	if !ok {
		return
	}
	h.send(w, http.StatusOK, body, &contracts.ConsoleAnalyticsV1{})
}

func (h *handler) definitions(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.gate(w, r, contracts.ConsoleCommonV1ScreenDashboard, contracts.ConsoleCommonV1ScreenAnalytics); !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "This request is not valid.", false)
		return
	}
	body, err := h.c.Definitions.Response()
	if err != nil {
		h.unavailable(w, "definitions")
		return
	}
	h.send(w, http.StatusOK, body, &contracts.ConsoleDefinitionsV1{})
}

// export is the analytics as a CSV: aggregates only, with the definition of each metric in the header block (A1901 item 2). It is made from the same body the page shows, so the numbers are the same; it
// holds no action, target, operator, approver or free text, and a cell a spreadsheet would run as a formula is made inert.
func (h *handler) export(w http.ResponseWriter, r *http.Request) {
	body, sh, period, f, ok := h.analyticsBody(w, r)
	if !ok {
		return
	}
	var out bytes.Buffer
	line := func(cells ...string) {
		cw := csv.NewWriter(&out)
		_ = cw.Write(cells)
		cw.Flush()
	}
	comment := func(cells ...string) {
		var b bytes.Buffer
		cw := csv.NewWriter(&b)
		_ = cw.Write(cells)
		cw.Flush()
		out.WriteString("# " + strings.TrimRight(b.String(), "\n") + "\n")
	}
	out.WriteString("# Decurrent console analytics export\n")
	out.WriteString("# aggregates only: no action, target, operator, approver or free text\n")
	if sh.Synthetic {
		out.WriteString("# SYNTHETIC: this tenant is a bench tenant, and its figures are never real results\n")
	}
	out.WriteString("# as of: " + body["as_of"].(string) + "\n")
	if p, ok := body["period"].(map[string]any); ok {
		out.WriteString("# period: " + p["label"].(string) + ", from " + p["from"].(string) + " to " + p["to"].(string) + " (the end is not included); compared with " + p["previous_from"].(string) + " to " + p["previous_to"].(string) + "\n")
	}
	parts := []string{"period=" + string(period)}
	for _, kv := range [][2]string{{"capability", f.Capability}, {"mode", f.Mode}, {"channel", f.Channel}, {"reason", "set"}, {"pack_version", f.PackVersion}} {
		if kv[0] == "reason" {
			if f.Reason != "" {
				parts = append(parts, "reason=set")
			}
			continue
		}
		if kv[1] != "" {
			parts = append(parts, kv[0]+"="+kv[1])
		}
	}
	out.WriteString("# filters: " + strings.Join(parts, ", ") + "\n")
	figs := exportFigures(body)
	seen := map[string]bool{}
	var ids []string
	for _, fg := range figs {
		if !seen[fg.metric] {
			seen[fg.metric] = true
			ids = append(ids, fg.metric)
		}
	}
	sort.Strings(ids)
	comment("metric_id", "name", "definition", "numerator", "denominator")
	for _, id := range ids {
		it, ok := h.c.Definitions.Get(id)
		if !ok {
			h.unavailable(w, "definitions") // a figure with no definition is never exported
			return
		}
		num, den := "", ""
		if it.Numerator != nil {
			num = *it.Numerator
		}
		if it.Denominator != nil {
			den = *it.Denominator
		}
		comment(inert(it.MetricID), inert(it.Name), inert(it.Definition), inert(num), inert(den))
	}
	line("metric_id", "name", "scope", "row", "value", "numerator", "denominator", "text")
	for _, fg := range figs {
		line(inert(fg.metric), inert(fg.name), inert(fg.scope), inert(fg.row), inert(fg.value), inert(fg.num), inert(fg.den), inert(fg.text))
	}
	hd := w.Header()
	hd.Set("Content-Type", "text/csv; charset=utf-8")
	hd.Set("Content-Disposition", `attachment; filename="decurrent-analytics.csv"`)
	_, _ = w.Write(out.Bytes())
}

// inert makes a cell that begins like a formula plain text: a leading apostrophe, which a spreadsheet shows as text.
func inert(s string) string {
	if s != "" && strings.ContainsAny(s[:1], "=+-@\t\r") {
		return "'" + s
	}
	return s
}
