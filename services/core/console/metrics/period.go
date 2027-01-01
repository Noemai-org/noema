package metrics

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/console/read"
)

// Period is one of the three periods the analytics can be asked for (console-analytics.v1 filters.period). They are display choices of the console, not safety values: the bounds come from the backend's clock.
type Period string

// The three periods.
const (
	Today  Period = "TODAY"
	Last7  Period = "LAST_7_DAYS"
	Last30 Period = "LAST_30_DAYS"
)

// Bounds is a period as a half-open UTC interval [From, To), and the comparison window [PrevFrom, PrevTo): the same elapsed part of the previous period (A2306). At 09:00 of the 26th, Today is compared with the 25th from 00:00 to 09:00, and the last seven days with the seven days before them up to the same point. The comparison is never the whole of the previous period, which would set a part of a day against a whole one.
type Bounds struct {
	Label                      string
	Days                       int
	From, To, PrevFrom, PrevTo time.Time
}

// BoundsOf gives the period of the UTC day of asOf: today, or the last seven or thirty days ending with today. A period that is not one of the three is refused.
func BoundsOf(p Period, asOf time.Time) (Bounds, bool) {
	days, label := 0, ""
	switch p {
	case Today:
		days, label = 1, "Today"
	case Last7:
		days, label = 7, "Last 7 days"
	case Last30:
		days, label = 30, "Last 30 days"
	default:
		return Bounds{}, false
	}
	to := midnight(asOf).AddDate(0, 0, 1)
	from := to.AddDate(0, 0, -days)
	observed := to
	if asOf.Before(observed) { // the figures stop at as_of; the comparison stops at the same elapsed point
		observed = asOf
	}
	prevFrom := from.AddDate(0, 0, -days)
	return Bounds{Label: label, Days: days, From: from, To: to, PrevFrom: prevFrom, PrevTo: prevFrom.Add(observed.Sub(from))}, true
}

// Filter is the six filters of the analytics; an empty member is not filtered. Reason is the opaque key of a reason, never its code.
type Filter struct {
	Capability, Mode, Channel, PackVersion, Reason string
}

// ReasonKey is the opaque key the page uses for a reason: it stands for a code the page never sees.
func ReasonKey(code string) string {
	sum := sha256.Sum256([]byte("noema.console.reason\n" + code))
	return strings.ToLower(hex.EncodeToString(sum[:6])) // twelve lower-case hex characters
}

func (f Filter) any() bool { return f != Filter{} }

func eq(want string, have *string) bool { return want == "" || (have != nil && *have == want) }

// matches is the action-level part of a filter: the capability, mode, channel and pack version of a row (a row with none of one never matches a filter on it).
func (f Filter) matches(capability, mode, channel, pack *string) bool {
	return eq(f.Capability, capability) && eq(f.Mode, mode) && eq(f.Channel, channel) && eq(f.PackVersion, pack)
}

// primaryReason is the first reason code of a decision: the one that is ranked. A decision with none has no reason recorded.
func primaryReason(d read.DecisionFact) string {
	if len(d.Reasons) == 0 {
		return ""
	}
	return d.Reasons[0]
}

// view is the facts as one filter leaves them, once for each list.
type view struct {
	f         Filter
	actions   []read.ActionFact
	decisions []read.DecisionFact
	receipts  []read.ReceiptFact
	approvals []read.ApprovalFact
	handoffs  []read.HandoffFact
	exposure  []read.ExposureFact
	reasonOn  bool // a reason filter is on: the figures that have no decision to filter by are not shown (they say so)
}

func newView(facts read.Facts, f Filter) view {
	v := view{f: f, reasonOn: f.Reason != ""}
	var reasonCorr map[string]bool
	if v.reasonOn {
		reasonCorr = map[string]bool{}
	}
	for _, d := range facts.Decisions {
		if !f.matches(d.Capability, d.Mode, d.Channel, d.PackVersion) {
			continue
		}
		if v.reasonOn {
			if ReasonKey(primaryReason(d)) != f.Reason {
				continue
			}
			reasonCorr[d.Correlation] = true
		}
		v.decisions = append(v.decisions, d)
	}
	for _, c := range facts.Actions {
		if !f.matches(c.Capability, c.Mode, c.Channel, c.PackVersion) || (v.reasonOn && !reasonCorr[c.Correlation]) {
			continue
		}
		v.actions = append(v.actions, c)
	}
	if v.reasonOn {
		return v
	}
	for _, r := range facts.Receipts {
		if f.matches(r.Capability, r.Mode, r.Channel, r.PackVersion) {
			v.receipts = append(v.receipts, r)
		}
	}
	for _, a := range facts.Approvals {
		cap := a.Capability
		if f.matches(&cap, a.Mode, a.Channel, a.PackVersion) {
			v.approvals = append(v.approvals, a)
		}
	}
	for _, h := range facts.Handoffs {
		mode := h.Mode
		if f.matches(h.Capability, &mode, h.Channel, h.PackVersion) {
			v.handoffs = append(v.handoffs, h)
		}
	}
	for _, e := range facts.Exposure {
		if f.matches(e.Capability, e.Mode, e.Channel, e.Pack) {
			v.exposure = append(v.exposure, e)
		}
	}
	return v
}

func within(t *time.Time, from, to time.Time) bool {
	return t != nil && !t.Before(from) && t.Before(to)
}
func in(t time.Time, from, to time.Time) bool { return !t.Before(from) && t.Before(to) }
