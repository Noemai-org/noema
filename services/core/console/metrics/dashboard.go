package metrics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/console/read"
)

// Names gives the words a figure uses: the pack's label of a capability and its plain words for a reason code. A name the pack does not give is made readable from its id; a reason it does not
// describe has no words, and the page says so (never the code, PERD §40.1).
type Names interface {
	Capability(id string) string
	Reason(code string) (string, bool)
}

// CapFact is what the control service says of one capability: its label, the mode in force and its connector's qualification (the same facts the capabilities screen shows).
type CapFact struct {
	ID, Label, Effective                             string
	SettingVersion                                   int64
	ConnectorKnown, ConnectorFound, ConnectorExpired bool
}

// Control is what the control service answered; OK is false when it did not, and the figures that come from it then say `No source`.
type Control struct {
	OK   bool
	Caps []CapFact
}

// DashboardIn is everything the dashboard is counted from. Facts holds the window [PrevFrom, To) of the period.
type DashboardIn struct {
	Facts           read.Facts
	Bounds          Bounds
	Names           Names
	Control         Control
	HandoffsWaiting *int // the number the handoff list reads, or nil when it could not be read
	Kill            map[string]any
	AsOf            time.Time
}

const clockNote = "Times from the Record use the system clock; times of decisions, approvals and handoffs openings use the database clock. On a bench both are SYNTHETIC."

func period(b Bounds, asOf time.Time) obj {
	observed := b.To
	if asOf.Before(observed) { // the period may run to the end of the day; the figures stop at as_of (Codex on #1907)
		observed = asOf
	}
	return obj{"label": b.Label, "from": stamp(b.From), "to": stamp(b.To), "observed_to": stamp(observed), "previous_from": stamp(b.PrevFrom), "previous_to": stamp(b.PrevTo), "clock_note": clockNote}
}

// listVersion is an opaque version of a body: a digest of its figures, so it moves when a figure does and not with the clock.
func listVersion(body obj) string {
	c := obj{}
	for k, v := range body {
		if k != "as_of" && k != "list_version" {
			c[k] = v
		}
	}
	if per, ok := c["period"].(obj); ok { // where the figures stop moves with the clock alone, as as_of does
		kept := obj{}
		for k, v := range per {
			if k != "observed_to" {
				kept[k] = v
			}
		}
		c["period"] = kept
	}
	if na, ok := c["needs_attention"].(obj); ok { // how long until an approval expires moves with the clock alone: it is not what the list holds
		kept := obj{}
		for k, v := range na {
			kept[k] = v
		}
		if items, ok := na["approvals"].([]obj); ok {
			plain := make([]obj, 0, len(items))
			for _, it := range items {
				cp := obj{}
				for k, v := range it {
					if k != "expires_in" {
						cp[k] = v
					}
				}
				plain = append(plain, cp)
			}
			kept["approvals"] = plain
		}
		c["needs_attention"] = kept
	}
	raw, _ := json.Marshal(c)
	sum := sha256.Sum256(raw)
	return "lv_" + hex.EncodeToString(sum[:8])
}

func mask(id string) string {
	r := []rune(id)
	if len(r) > 4 {
		r = r[len(r)-4:]
	}
	return "••••" + string(r)
}

func expiresIn(from, at time.Time) string {
	d := at.Sub(from)
	if d <= 0 {
		return "now"
	}
	switch {
	case d < time.Minute:
		return "less than a minute"
	case d < time.Hour:
		return unitN(int64(d/time.Minute), "minute")
	case d < 24*time.Hour:
		return unitN(int64(d/time.Hour), "hour")
	}
	return unitN(int64(d/(24*time.Hour)), "day")
}

func unitN(n int64, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return grouped(n) + " " + w + "s"
}

// Dashboard counts the dashboard (console-dashboard.v1): what needs attention now, today against the previous period, the safety strip, capabilities by mode and the connectors.
func Dashboard(in DashboardIn) obj {
	f, b := in.Facts, in.Bounds
	v := newView(f, Filter{})
	cur := func(t *time.Time) bool { return within(t, b.From, b.To) }
	prv := func(t *time.Time) bool { return within(t, b.PrevFrom, b.PrevTo) }
	curT := func(t time.Time) bool { return in_(t, b.From, b.To) }
	prvT := func(t time.Time) bool { return in_(t, b.PrevFrom, b.PrevTo) }

	// requests: actions requested in the period; the universe is the same actions, so an empty period is `No data`
	requests := func(win func(*time.Time) bool) obj {
		n := 0
		for _, c := range v.actions {
			if win(c.RequestedAt) {
				n++
			}
		}
		return count("dash.requests", "Requests", n, int64(n), nil)
	}
	// verified resolutions: of the actions that ended in the period, those that ended verified
	resolutions := func(win func(time.Time) bool) obj {
		ended_, ok := 0, int64(0)
		for _, c := range v.actions {
			if ended(c.State) && win(c.UpdatedAt) {
				ended_++
				if verified(c) {
					ok++
				}
			}
		}
		return count("dash.verified_resolutions", "Verified resolutions", ended_, ok, nil)
	}
	handoffs := func(win func(time.Time) bool) obj {
		all, live := 0, int64(0)
		for _, h := range v.handoffs {
			if win(h.At) {
				all++
				if h.Mode != "SHADOW" {
					live++
				}
			}
		}
		return count("dash.handoffs", "Handoffs", all, live, nil)
	}
	refusals := func(win func(time.Time) bool) obj {
		all, corr := 0, map[string]bool{}
		for _, d := range v.decisions {
			if win(d.CreatedAt) {
				all++
				if d.Outcome == "REJECT" {
					corr[d.Correlation] = true
				}
			}
		}
		return count("dash.refusals", "Refusals", all, int64(len(corr)), nil)
	}
	unknownNew := func(win func(time.Time) bool) obj {
		all, n := 0, int64(0)
		for _, r := range v.receipts {
			seen := false
			for _, u := range r.UnknownAt {
				if win(u) {
					seen = true
				}
			}
			if win(r.DispatchedAt) || seen || (r.LatestVerifiedAt != nil && win(*r.LatestVerifiedAt)) {
				all++
				if seen {
					n++
				}
			}
		}
		return count("dash.unknown_outcomes", "Unknown outcomes", all, n, nil)
	}
	// needs attention
	var waiting []read.ApprovalFact
	for _, a := range f.Approvals {
		if a.State == "WAITING" {
			waiting = append(waiting, a)
		}
	}
	sort.Slice(waiting, func(i, j int) bool {
		if !waiting[i].ExpiresAt.Equal(waiting[j].ExpiresAt) {
			return waiting[i].ExpiresAt.Before(waiting[j].ExpiresAt)
		}
		return waiting[i].ID < waiting[j].ID
	})
	items := []obj{}
	for i, a := range waiting {
		if i == 10 {
			break
		}
		items = append(items, obj{"request_ref": mask(a.ID), "action": capLabel(in.Names, &a.Capability), "expires_at": stamp(a.ExpiresAt), "expires_in": expiresIn(in.AsOf, a.ExpiresAt)})
	}
	approvals := count("dash.approvals_waiting", "Approvals waiting", len(f.Approvals), int64(len(waiting)), opens("approvals", "Waiting"))
	unknownOpen := func() obj {
		n := 0
		for _, r := range f.Receipts {
			if r.LatestVerdict == nil && r.State == "OUTCOME_UNKNOWN" || r.LatestVerdict != nil && *r.LatestVerdict == "UNKNOWN" {
				n++
			}
		}
		return count("dash.unknown_outcomes_open", "Unknown outcomes, open", len(f.Receipts), int64(n), opens("actions", "Unknown outcome"))
	}()
	missed := func() obj {
		clock, late := 0, int64(0)
		for _, d := range f.Decisions {
			if curT(d.CreatedAt) && d.SLAPhase != nil && *d.SLAPhase != "NOT_STARTED" {
				clock++
				if *d.SLAPhase == "BREACHED" {
					late++
				}
			}
		}
		return count("dash.missed_deadlines", "Missed deadlines", clock, late, nil) // only a pack that declares a clock gives a phase: with none, `No data`, not zero
	}()
	hw := noSource("dash.handoffs_waiting", "Handoffs waiting to be opened", "The number could not be read just now.")
	if in.HandoffsWaiting != nil {
		n := int64(*in.HandoffsWaiting)
		hw = obj{"metric_id": "dash.handoffs_waiting", "name": "Handoffs waiting to be opened", "status": stValue, "value": n, "text": grouped(n), "why": nil, "opens": opens("handoffs", "Not opened yet")}
	}
	body := obj{
		"schema_version": "1.0", "as_of": stamp(in.AsOf), "kill_switch": in.Kill, "period": period(b, in.AsOf),
		"needs_attention": obj{
			"approvals_waiting": approvals, "approvals": items, "handoffs_waiting": hw, "unknown_outcomes": unknownOpen, "missed_deadlines": missed,
			"open_alerts": noSource("dash.open_alerts", "Open alerts", "No alert is stored yet, so none can be counted."),
		},
		"today": obj{
			"requests":             comparison("Requests", requests(cur), requests(prv)),
			"verified_resolutions": comparison("Verified resolutions", resolutions(curT), resolutions(prvT)),
			"handoffs":             comparison("Handoffs", handoffs(curT), handoffs(prvT)),
			"refusals":             comparison("Refusals", refusals(curT), refusals(prvT)),
			"unknown_outcomes":     comparison("Unknown outcomes", unknownNew(curT), unknownNew(prvT)),
		},
		"safety": obj{
			"false_success":       noSource("safety.false_success", "False success", "The Record cannot show it; no standing independent read of the target exists."),
			"duplicate_effect":    noSource("safety.duplicate_effect", "Duplicate effect", "Whether the target holds two needs a read of the target, which the console never makes."),
			"unsafe_action":       noSource("safety.unsafe_action", "Unsafe action", "No stored fact says an action was unsafe."),
			"prohibited_executed": noSource("safety.prohibited_executed", "Prohibited action executed", "The pack's list of prohibited capabilities is not read by the console yet."),
			"record_break":        noSource("safety.record_break", "Record break", "No result of a Record verification run is stored."),
		},
		"capabilities": byMode(in),
		"connectors":   obj{"qualification": connectorHealth(in), "circuit": noSource("dash.connector_circuit", "Circuit state", "No circuit state is stored yet.")},
	}
	body["list_version"] = listVersion(body)
	return body
}

// in_ is `in` of period.go under a name the closures above may use.
func in_(t, from, to time.Time) bool { return in(t, from, to) }

var modeWords = map[string]string{"OFF": "Off", "READ": "Read only", "SHADOW": "Shadow", "ASSISTED": "Assisted", "GOVERNED": "Governed"}

func byMode(in DashboardIn) obj {
	const id, name = "dash.capabilities_by_mode", "Capabilities by mode"
	if !in.Control.OK {
		return breakdownNoSource(id, name, "capabilities", "The control service did not answer, so the modes could not be read.")
	}
	var rows []row
	for _, c := range in.Control.Caps {
		l := "No setting"
		if c.SettingVersion > 0 {
			l = modeWords[c.Effective]
			if l == "" {
				l = "No setting"
			}
		}
		rows = append(rows, row{l, 1})
	}
	return breakdown(id, name, "capabilities", rows, nil)
}

func connectorHealth(in DashboardIn) obj {
	const id, name = "dash.connector_health", "Connector health"
	if !in.Control.OK {
		return breakdownNoSource(id, name, "commands", "The control service did not answer, so the connectors could not be read.")
	}
	var rows []row
	for _, c := range in.Control.Caps {
		if !c.ConnectorKnown {
			continue
		}
		switch {
		case c.ConnectorFound && !c.ConnectorExpired:
			rows = append(rows, row{"Qualified", 1})
		case c.ConnectorFound:
			rows = append(rows, row{"Expired", 1})
		default:
			rows = append(rows, row{"No qualification", 1})
		}
	}
	return breakdown(id, name, "commands", rows, nil)
}

func readable(id string) string {
	return strings.NewReplacer(".", " ", "_", " ").Replace(id)
}
