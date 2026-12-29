package metrics

import (
	"fmt"
	"sort"
	"time"

	"github.com/Noemai-org/noema/services/core/console/read"
)

// AnalyticsIn is everything the analytics are counted from. Facts holds the window [PrevFrom, To) of the period, read at one instant.
type AnalyticsIn struct {
	Facts  read.Facts
	Bounds Bounds
	Period Period
	Filter Filter
	Names  Names
	Kill   map[string]any
	AsOf   time.Time
}

const whyNoDelivery = "A handoff counts only when its delivery was verified or an operator opened it. No delivery is stored, so the openings alone would be a part of the figure, not the figure."
const whyReasonFilter = "A filter by reason does not apply to this figure, so it is not shown."

var channelWords = map[string]string{"text": "Text", "voice": "Voice", "proposal": "Proposal"}
var verdictWords = map[string]string{"ACHIEVED": "Later verified", "NOT_ACHIEVED": "Not achieved", "PARTIALLY_ACHIEVED": "Partly achieved", "COMPENSATED": "Compensated", "PENDING_EXTERNAL": "Waiting for the target", "UNKNOWN": "Still unknown"}
var failureWords = map[string]string{"REJECTED_BY_TARGET": "Rejected by the target", "REJECTED_STALE_VERSION": "Rejected: out of date", "FAILED_TERMINAL": "Failed"}

func capLabel(n Names, c *string) string {
	if c == nil {
		return "No capability"
	}
	if l := n.Capability(*c); l != "" {
		return l
	}
	return readable(*c)
}

func channelLabel(c *string) string {
	if c == nil {
		return "No channel"
	}
	if w, ok := channelWords[*c]; ok {
		return w
	}
	return "Other channel"
}

// reasonWords gives a reason code in the pack's words; a code the pack does not describe is `Reason not available`, and a decision with none is `No reason recorded`. A code never reaches the page.
func reasonWords(n Names, code string) string {
	if code == "" {
		return "No reason recorded"
	}
	if w, ok := n.Reason(code); ok {
		return short(w, 80)
	}
	return "Reason not available"
}

// short cuts words to the length of a label at the last space, with an ellipsis, so a long sentence of the pack still fits a row.
func short(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	cut := r[:max-1]
	for i := len(cut) - 1; i > max/2; i-- {
		if cut[i] == ' ' {
			cut = cut[:i]
			break
		}
	}
	return string(cut) + "…"
}

// Analytics counts the analytics (console-analytics.v1) of one period, with one filter, against the same part of the previous period.
func Analytics(in AnalyticsIn) obj {
	f, b, flt := in.Facts, in.Bounds, in.Filter
	v := newView(f, flt)
	curT := func(t time.Time) bool { return in_(t, b.From, b.To) }
	prvT := func(t time.Time) bool { return in_(t, b.PrevFrom, b.PrevTo) }
	curP := func(t *time.Time) bool { return within(t, b.From, b.To) }
	prvP := func(t *time.Time) bool { return within(t, b.PrevFrom, b.PrevTo) }
	noPart := func(id, name string) obj { return noSource(id, name, whyReasonFilter) }

	requested := func(win func(*time.Time) bool) []read.ActionFact {
		var out []read.ActionFact
		for _, c := range v.actions {
			if win(c.RequestedAt) {
				out = append(out, c)
			}
		}
		return out
	}
	endedIn := func(win func(time.Time) bool) []read.ActionFact {
		var out []read.ActionFact
		for _, c := range v.actions {
			if ended(c.State) && win(c.UpdatedAt) {
				out = append(out, c)
			}
		}
		return out
	}
	requestsOf := func(win func(*time.Time) bool) obj {
		n := len(requested(win))
		return count("dash.requests", "Requests", n, int64(n), nil)
	}
	actions := requested(curP)

	// volume
	var byCapChan, how []row
	for _, c := range actions {
		byCapChan = append(byCapChan, row{capLabel(in.Names, c.Capability) + ", " + channelLabel(c.Channel), 1})
		how = append(how, row{outcome(c), 1})
	}
	dayOf := func(t time.Time) int { return int(midnight(t).Sub(b.From) / (24 * time.Hour)) }
	days := make([]int64, b.Days)
	trend := func(id, name, unit string, pts []int64, hasData bool) obj {
		if !hasData {
			return obj{"metric_id": id, "name": name, "status": stNoData, "unit": unit, "points": []obj{}, "markers": []obj{}, "text": wordsNoData, "why": nil}
		}
		out := make([]obj, 0, len(pts))
		var total int64
		for i, n := range pts {
			out = append(out, obj{"start": stamp(b.From.AddDate(0, 0, i)), "count": n})
			total += n
		}
		return obj{"metric_id": id, "name": name, "status": stValue, "unit": unit, "points": out, "markers": markers(in, v.f), "text": grouped(total) + " " + unit, "why": nil}
	}
	for _, c := range actions {
		if i := dayOf(*c.RequestedAt); i >= 0 && i < len(days) {
			days[i]++
		}
	}
	volume := obj{
		"requests":                  comparison("Requests", requestsOf(curP), requestsOf(prvP)),
		"by_capability_and_channel": breakdown("ana.requests_by_capability_channel", "Requests by capability and channel", "requests", byCapChan, nil),
		"how_ended":                 breakdown("ana.how_ended", "How requests ended", "requests", how, nil),
		"per_day":                   trend("ana.requests_per_day", "Requests per day", "requests", days, len(actions) > 0),
	}

	// resolution: the two rates and the three that share their denominator need the per-action fact "an action was required", which no stored record keeps
	var noAction, handedOff int64
	for _, c := range endedIn(curT) {
		if answeredWithoutAction(c) {
			noAction++
		}
	}
	corr := map[string]bool{}
	nDec := 0
	for _, d := range v.decisions {
		if curT(d.CreatedAt) {
			nDec++
			if d.Outcome == read.HandoffOutcome {
				corr[d.Correlation] = true
			}
		}
	}
	handedOff = int64(len(corr))
	handedOffAction := corr // an action with a handoff decision is no autonomous one, whatever else it ended as
	// the rates count the ended actions that needed a write, as the Record's DECISION_MADE says (migration 0242): an action whose requirement is not stored is in no denominator, an action that no verdict
	// reached or whose verdicts disagree on which is the latest is never achieved (AGENT-21, INV-04), and open actions are in neither part
	needed := func(c read.ActionFact) bool { return isTrue(c.NeedsWrite) }
	var denR, numVer, numRef, numUnk int64
	for _, c := range endedIn(curT) {
		if !needed(c) {
			continue
		}
		denR++
		if achieved(c) {
			numVer++
		}
		if c.State == "REJECTED" {
			numRef++
		}
		if isTrue(c.LatestUnknown) {
			numUnk++
		}
	}
	resolution := obj{
		"verified_resolution_rate": rate("ana.verified_resolution_rate", "Verified resolution rate", numVer, denR),
		"handoff_rate":             rateNoSource("ana.handoff_rate", "Handoff rate", whyNoDelivery),
		"refusal_rate":             rate("ana.refusal_rate", "Refusal rate", numRef, denR),
		"unknown_rate":             rate("ana.unknown_rate", "Unknown-outcome rate", numUnk, denR),
		"answered_without_action":  count("ana.answered_no_action", "Answered without an action", len(endedIn(curT)), noAction, nil),
		"handoff_decisions":        count("ana.handoff_decisions", "Handoff decisions", nDec, handedOff, nil),
	}

	// autonomy
	without := func(win func(time.Time) bool) obj {
		cs := endedIn(win)
		var n int64
		for _, c := range cs {
			if withoutPerson(c) {
				n++
			}
		}
		return count("ana.completed_without_person", "Completed without a person", len(cs), n, nil)
	}
	var withAppr int64
	var byCapAut []row
	adays := make([]int64, b.Days)
	endedCur := endedIn(curT)
	for _, c := range endedCur {
		if withApproval(c) {
			withAppr++
		}
		if withoutPerson(c) {
			byCapAut = append(byCapAut, row{capLabel(in.Names, c.Capability), 1})
			if i := dayOf(c.UpdatedAt); i >= 0 && i < len(adays) {
				adays[i]++
			}
		}
	}
	liveHandoffs := func(win func(time.Time) bool) (all int, live int64) {
		for _, h := range v.handoffs {
			if win(h.At) {
				all++
				if h.Mode != "SHADOW" {
					live++
				}
			}
		}
		return
	}
	allH, liveH := liveHandoffs(curT)
	var denA, numA int64
	for _, c := range endedCur {
		if needed(c) && recordedGoverned(c) {
			denA++
			if achieved(c) && withoutPerson(c) && !handedOffAction[c.Correlation] {
				numA++
			}
		}
	}
	autonomy := obj{
		"autonomy_rate":            rate("ana.autonomy_rate", "Autonomy rate", numA, denA),
		"completed_without_person": comparison("Completed without a person", without(curT), without(prvT)),
		"completed_with_approval":  count("ana.completed_with_approval", "Completed with approval", len(endedCur), withAppr, nil),
		"handed_off":               count("ana.handed_off", "Handed off", allH, liveH, nil),
		"per_day":                  trend("ana.completed_without_person_per_day", "Completed without a person per day", "actions", adays, len(endedCur) > 0),
		"by_capability":            breakdown("ana.autonomy_by_capability", "Completed without a person, by capability", "actions", byCapAut, nil),
	}
	if v.reasonOn {
		autonomy["handed_off"] = noPart("ana.handed_off", "Handed off")
	}

	// speed
	speed := speedOf(in, v, curT, curP)

	// why Noema stopped
	why := func(outcome, id, name string) obj {
		var rows []row
		for _, d := range v.decisions {
			if d.Outcome == outcome && curT(d.CreatedAt) {
				rows = append(rows, row{reasonWords(in.Names, primaryReason(d)), 1})
			}
		}
		return breakdown(id, name, "decisions", rows, nil)
	}
	whyStopped := obj{
		"handoff":       why(read.HandoffOutcome, "ana.why_stopped.handoff", "Why Noema stopped: handoff"),
		"refusal":       why("REJECT", "ana.why_stopped.refusal", "Why Noema stopped: refusal"),
		"clarification": why("CLARIFY", "ana.why_stopped.clarification", "Why Noema stopped: clarification"),
	}

	// approvals
	approvals := obj{}
	if v.reasonOn {
		for _, k := range []string{"approved", "declined", "expired"} {
			approvals[k] = rateNoSource("ana.approvals_"+k, "Approvals "+k, whyReasonFilter)
		}
	} else {
		var den, ok, no, ex int64
		for _, a := range v.approvals {
			switch a.State {
			case "ACCEPT", "DECLINE":
				if curP(a.AnsweredAt) {
					den++
					if a.State == "ACCEPT" {
						ok++
					} else {
						no++
					}
				}
			case "EXPIRED":
				if curT(a.ExpiresAt) {
					den++
					ex++
				}
			}
		}
		approvals["approved"] = rate("ana.approvals_approved", "Approvals approved", ok, den)
		approvals["declined"] = rate("ana.approvals_declined", "Approvals declined", no, den)
		approvals["expired"] = rate("ana.approvals_expired", "Approvals expired", ex, den)
	}

	// reliability
	rel := obj{}
	if v.reasonOn {
		rel["unknown_resolution"] = breakdownNoSource("ana.reliability.unknown_resolution", "Unknown outcomes and how they later resolved", "receipts", whyReasonFilter)
		rel["connector_failures"] = breakdownNoSource("ana.reliability.connector_failures", "Connector failures", "receipts", whyReasonFilter)
	} else {
		var unk, fails []row
		var inWin, nFail int64
		for _, r := range v.receipts {
			seen := false
			for _, u := range r.UnknownAt {
				if curT(u) {
					seen = true
				}
			}
			if seen {
				w := "Still unknown"
				if r.LatestVerdict != nil {
					w = verdictWords[*r.LatestVerdict]
				}
				if w == "" {
					w = "Still unknown"
				}
				unk = append(unk, row{w, 1})
			}
			if curT(r.DispatchedAt) {
				inWin++
				if w, bad := failureWords[r.State]; bad {
					fails = append(fails, row{w, 1})
					nFail++
				}
			}
		}
		rel["unknown_resolution"] = breakdown("ana.reliability.unknown_resolution", "Unknown outcomes and how they later resolved", "receipts", unk, nil)
		cf := breakdown("ana.reliability.connector_failures", "Connector failures", "receipts", fails, nil)
		if cf["status"] == stValue {
			cf["text"] = fmt.Sprintf("%s of %s receipts", grouped(nFail), grouped(inWin)) // the rows are the failures; the text says out of how many receipts
		}
		rel["connector_failures"] = cf
	}
	var stale, allDec int64
	for _, d := range v.decisions {
		if !curT(d.CreatedAt) {
			continue
		}
		allDec++
		for _, r := range d.Reasons {
			if r == "STALE_EVIDENCE" {
				stale++
				break
			}
		}
	}
	rel["stale_evidence"] = rate("ana.reliability.stale_evidence", "Stale evidence", stale, allDec)
	rel["provider_failover"] = noSource("ana.reliability.provider_failover", "AI provider failovers", "The Record view that shows event types without their contents is not built yet.")

	body := obj{
		"schema_version": "1.0", "as_of": stamp(in.AsOf), "kill_switch": in.Kill, "period": period(b, in.AsOf),
		"comparison": obj{"basis": "Compared with the same part of the previous period", "from": stamp(b.PrevFrom), "to": stamp(b.PrevTo)},
		"filters":    filtersEcho(in), "available": available(in),
		"volume": volume, "resolution": resolution, "autonomy": autonomy, "speed": speed, "why_stopped": whyStopped, "approvals": approvals, "reliability": rel,
		"value":    valueOf(in, v),
		"shadow":   obj{"would_have": noSource("ana.shadow.would_have", "SHADOW: what Noema would have done", "No SHADOW decision is stored yet."), "agreement_with_staff": noSourceWords("ana.shadow.agreement_with_staff", "SHADOW: agreement with staff", "The enterprise has not supplied the real outcomes to compare with.", "No comparison source")},
		"versions": versionsOf(in, v),
	}
	body["list_version"] = listVersion(body)
	return body
}

func noSourceWords(id, name, why, text string) obj {
	m := noSource(id, name, why)
	m["text"] = text
	return m
}

func filtersEcho(in AnalyticsIn) obj {
	nz := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	return obj{"period": string(in.Period), "capability": nz(in.Filter.Capability), "mode": nz(in.Filter.Mode), "channel": nz(in.Filter.Channel), "reason": nz(in.Filter.Reason), "pack_version": nz(in.Filter.PackVersion)}
}

// available is what each filter may be set to, from the facts of the window and of the control service; nothing is invented.
func available(in AnalyticsIn) obj {
	caps := map[string]bool{}
	packs := map[string]bool{}
	reasons := map[string]string{}
	for _, c := range in.Facts.Actions {
		if c.Capability != nil {
			caps[*c.Capability] = true
		}
		if c.PackVersion != nil {
			packs[*c.PackVersion] = true
		}
	}
	for _, d := range in.Facts.Decisions {
		if d.Capability != nil {
			caps[*d.Capability] = true
		}
		if d.PackVersion != nil {
			packs[*d.PackVersion] = true
		}
		if code := primaryReason(d); code != "" {
			if w, ok := in.Names.Reason(code); ok {
				reasons[ReasonKey(code)] = w
			}
		}
	}
	var capList []obj
	for id := range caps {
		capList = append(capList, obj{"capability_id": id, "label": capLabel(in.Names, &id)})
	}
	sort.Slice(capList, func(i, j int) bool {
		return capList[i]["capability_id"].(string) < capList[j]["capability_id"].(string)
	})
	if capList == nil {
		capList = []obj{}
	}
	var rs []obj
	for k, w := range reasons {
		rs = append(rs, obj{"key": k, "label": w})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i]["label"].(string) < rs[j]["label"].(string) })
	if rs == nil {
		rs = []obj{}
	}
	pv := []string{}
	for p := range packs {
		pv = append(pv, p)
	}
	sort.Strings(pv)
	return obj{
		"periods":       []obj{{"value": "TODAY", "label": "Today"}, {"value": "LAST_7_DAYS", "label": "Last 7 days"}, {"value": "LAST_30_DAYS", "label": "Last 30 days"}},
		"capabilities":  capList,
		"channels":      []obj{{"value": "text", "label": "Text"}, {"value": "voice", "label": "Voice"}, {"value": "proposal", "label": "Proposal"}},
		"reasons":       rs,
		"pack_versions": pv,
	}
}

func markers(in AnalyticsIn, f Filter) []obj {
	out := []obj{}
	for _, m := range in.Facts.Versions {
		if !in_(m.At, in.Bounds.From, in.Bounds.To) {
			continue
		}
		var text string
		switch m.Kind {
		case "POLICY":
			text = "Policy version changed"
		case "PACK":
			text = "Pack version changed"
		case "MODE":
			if m.Capability == nil || m.ModeWord == nil {
				continue
			}
			if f.Capability != "" && f.Capability != *m.Capability {
				continue
			}
			w := modeWords[*m.ModeWord]
			if w == "" {
				continue
			}
			text = capLabel(in.Names, m.Capability) + ": mode changed to " + w
		default:
			continue
		}
		if len([]rune(text)) > 80 {
			text = string([]rune(text)[:80])
		}
		out = append(out, obj{"at": stamp(m.At), "kind": m.Kind, "text": text})
	}
	return out
}

func versionsOf(in AnalyticsIn, v view) obj {
	ms := markers(in, v.f)
	if len(ms) == 0 {
		return obj{"metric_id": "ana.version_changes", "status": stNoData, "markers": []obj{}, "text": wordsNoData, "why": nil}
	}
	return obj{"metric_id": "ana.version_changes", "status": stValue, "markers": ms, "text": unitN(int64(len(ms)), "change"), "why": nil}
}

// valueOf is the money: one row per currency, never added. The verified corrected amount is the reserved amount of a decision whose every receipt was verified ACHIEVED in the period (the metric's caveat:
// the amount moved at the target is not stored); the current exposure is what is still held. A unit that is not a currency is said apart.
func valueOf(in AnalyticsIn, v view) obj {
	ids := obj{"metric_id": "ana.value.verified_corrected_amount", "exposure_metric_id": "ana.value.current_exposure"}
	if v.reasonOn {
		return merge(ids, obj{"status": stNoSource, "rows": []obj{}, "text": wordsNoSource, "why": whyReasonFilter, "other_units": nil})
	}
	type acc struct {
		verified, held int64
		seen           bool
	}
	by := map[string]*acc{}
	get := func(u string) *acc {
		if by[u] == nil {
			by[u] = &acc{}
		}
		return by[u]
	}
	for _, e := range v.exposure {
		a := get(e.Unit)
		a.seen = true
		if within(e.AchievedAt, in.Bounds.From, in.Bounds.To) {
			a.verified += e.Magnitude
		}
		if !e.Released {
			a.held += e.Magnitude
		}
	}
	limits := map[string]int64{}
	for _, l := range in.Facts.Limits {
		limits[l.Unit] = l.Limit
		get(l.Unit).seen = true
	}
	var units []string
	for u := range by {
		units = append(units, u)
	}
	sort.Strings(units)
	rows := []obj{}
	for _, u := range units {
		a := by[u]
		var lim any
		text := u + ": " + grouped(a.verified) + " verified, " + grouped(a.held) + " held"
		if l, ok := limits[u]; ok {
			lim = obj{"amount_minor": l, "currency": u}
			text += ", limit " + grouped(l)
		}
		rows = append(rows, obj{"currency": u, "verified_corrected_minor": a.verified, "current_exposure_minor": a.held, "limit": lim, "text": text})
	}
	var other any
	if in.Facts.OtherUnits > 0 {
		other = "Other units (items, hours) are not money and are not shown here."
	}
	if len(rows) == 0 {
		return merge(ids, obj{"status": stNoData, "rows": rows, "text": wordsNoData, "why": nil, "other_units": other})
	}
	return merge(ids, obj{"status": stValue, "rows": rows, "text": currencies(len(rows)), "why": nil, "other_units": other})
}

func currencies(n int) string {
	if n == 1 {
		return "1 currency"
	}
	return grouped(int64(n)) + " currencies"
}

func merge(a, b obj) obj {
	for k, v := range b {
		a[k] = v
	}
	return a
}

// speedOf is the four durations. Each is the median and the 95th percentile of whole pairs; a pair still open is counted beside, never as zero; a pair whose clocks ran backward is left out and said.
func speedOf(in AnalyticsIn, v view, curT func(time.Time) bool, curP func(*time.Time) bool) obj {
	var r2d, d2v []float64
	var r2dOpen, d2vOpen, r2dBack, d2vBack int
	for _, c := range v.actions {
		if curP(c.RequestedAt) {
			if c.FirstDecisionAt == nil {
				r2dOpen++
			} else if d := c.FirstDecisionAt.Sub(*c.RequestedAt); d < 0 {
				r2dBack++
			} else {
				r2d = append(r2d, d.Seconds())
			}
		}
		if c.AllowIssuedAt != nil && curP(c.AllowIssuedAt) {
			switch {
			case c.FirstAchievedAt == nil:
				d2vOpen++
			case c.FirstAchievedAt.Before(*c.AllowIssuedAt):
				d2vBack++
			default:
				d2v = append(d2v, c.FirstAchievedAt.Sub(*c.AllowIssuedAt).Seconds())
			}
		}
	}
	speed := obj{
		"request_to_decision":  spread("ana.speed.request_to_decision", "Request to decision", r2d, r2dOpen, "Request time is the Record's clock; decision time is the database's clock.", r2dBack),
		"decision_to_verified": spread("ana.speed.decision_to_verified", "Decision to verified outcome", d2v, d2vOpen, "", d2vBack),
	}
	if v.reasonOn {
		speed["approval_wait"] = spreadNoSource("ana.speed.approval_wait", "Approval wait", whyReasonFilter)
		speed["handoff_wait_to_open"] = spreadNoSource("ana.speed.handoff_wait_to_open", "Handoff wait to open", whyReasonFilter)
		return speed
	}
	var aw, hw []float64
	var awOpen, hwOpen int
	for _, a := range v.approvals {
		switch {
		case (a.State == "ACCEPT" || a.State == "DECLINE") && curP(a.AnsweredAt):
			aw = append(aw, a.AnsweredAt.Sub(a.RequestedAt).Seconds())
		case a.State == "WAITING":
			awOpen++
		}
	}
	for _, h := range v.handoffs {
		if h.Mode == "SHADOW" {
			continue
		}
		switch {
		case h.OpenedAt != nil && curP(h.OpenedAt):
			hw = append(hw, h.OpenedAt.Sub(h.At).Seconds())
		case h.OpenedAt == nil:
			hwOpen++
		}
	}
	speed["approval_wait"] = spread("ana.speed.approval_wait", "Approval wait", aw, awOpen, "Both times are the database's clock.", 0)
	speed["handoff_wait_to_open"] = spread("ana.speed.handoff_wait_to_open", "Handoff wait to open", hw, hwOpen, "The handoff is made on the Record's clock and opened on the database's.", 0)
	return speed
}
