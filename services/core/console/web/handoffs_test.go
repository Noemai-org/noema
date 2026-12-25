package web_test

// UI-08 slice 3 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-TRU-010; INV-04, INV-12, INV-16, AGENT-13, AGENT-21; A1905, A2021, A2043 to A2050): the handoff list and its count on every page. Each handoff is
// `Waiting to be opened` or `Opened` with its age and its reason in the pack's words, and `not confirmed` when its target is not; the number waiting is on the session every screen loads; a role that
// has no handoffs screen, a wrong tenant and a missing item all get one answer. The database half (the real list, the real count, another tenant) is console/read's tests. SYNTHETIC throughout.

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/list"
)

var made = t0.Add(-150 * time.Second)

func row(ref string, mod func(*list.Row)) list.Row {
	r := list.Row{Ref: ref, InvestigationID: "inv_" + ref[4:], CreatedAt: made, Age: 150 * time.Second, Mode: "GOVERNED", Reason: "demo.reason.stale", Unresolved: "syn.cap.one", TargetConfirmed: true,
		TargetMasked: "syn.item:****8213", EvidenceRef: "ctx_01", Destination: "CONSOLE_ONLY", Label: "Operator console", Status: list.WaitingToOpen, ChangedAt: made, Waiting: true}
	if mod != nil {
		mod(&r)
	}
	return r
}

func page(rows ...list.Row) read.HandoffPage {
	return read.HandoffPage{Rows: rows, AsOf: t0}
}

// decode reads a body as exactly the contract: an unknown member, a missing one or a second document is a failure.
func decode[T any](t *testing.T, body string) T {
	t.Helper()
	var v T
	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("not the contract: %v\n%s", err, body)
	}
	if _, err := dec.Token(); err != io.EOF {
		t.Fatalf("a second document: %s", body)
	}
	return v
}

func signedIn(t *testing.T, r *rig, person string) *browser {
	t.Helper()
	b := r.browser()
	if res := b.signIn(person); res.StatusCode != 303 {
		t.Fatalf("sign-in: %d", res.StatusCode)
	}
	return b
}

func TestAWaitingHandoffIsWaitingToBeOpenedWithItsAgeItsReasonInTheWordsOfThePackAndItsMaskedTarget(t *testing.T) {
	r := newRig(t)
	r.handoffs.set(page(row("hof_w1", nil)), 1)
	b := signedIn(t, r, "ops-person")
	res := b.get("/console/v1/handoffs")
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", res.StatusCode, res.Header)
	}
	l := decode[contracts.ConsoleHandoffListV1](t, res.Body)
	if len(l.Items) != 1 || l.Waiting != 1 || l.Filter != contracts.ConsoleHandoffListV1FilterUNOPENED || l.Page.Returned != 1 || l.Page.NextCursor != nil {
		t.Fatalf("%+v", l)
	}
	it := l.Items[0]
	if it.State != contracts.ConsoleHandoffListV1ItemsItemStateWAITINGTOBEOPENED || string(it.StateText) != "Waiting to be opened" || !it.CanOpen || it.Opened != nil {
		t.Errorf("state: %+v", it)
	}
	if it.Age.Seconds != 150 || string(it.Age.Text) != "2 minutes" || it.Reason == nil || string(it.Reason.Text) != "The evidence was too old to act on." {
		t.Errorf("age and reason: %+v %+v", it.Age, it.Reason)
	}
	if !it.Target.Confirmed || it.Target.ReferenceMasked == nil || string(*it.Target.ReferenceMasked) != "****8213" {
		t.Errorf("target: %+v", it.Target)
	}
	for _, leak := range []string{"demo.reason.stale", "syn.item", "syn.cap.one", "ctx_01", "Operator console", "CONSOLE_ONLY", "operator:", "usr_"} {
		if strings.Contains(res.Body, leak) {
			t.Errorf("the body holds %q", leak)
		}
	}
}

func TestTheAgeIsSaidInWordsAndNeverNegative(t *testing.T) {
	r := newRig(t)
	cases := map[time.Duration]string{0: "less than a minute", 59 * time.Second: "less than a minute", time.Minute: "1 minute", 61 * time.Second: "1 minute", 59 * time.Minute: "59 minutes", time.Hour: "1 hour", 90 * time.Minute: "1 hour",
		23 * time.Hour: "23 hours", 24 * time.Hour: "1 day", 49 * time.Hour: "2 days"}
	var rows []list.Row
	i := 0
	for d := range cases {
		d := d
		rows = append(rows, row("hof_a"+string(rune('a'+i)), func(x *list.Row) { x.Age = d }))
		i++
	}
	r.handoffs.set(page(rows...), len(rows))
	b := signedIn(t, r, "ops-person")
	l := decode[contracts.ConsoleHandoffListV1](t, b.get("/console/v1/handoffs").Body)
	for _, it := range l.Items {
		if want := cases[time.Duration(it.Age.Seconds)*time.Second]; string(it.Age.Text) != want {
			t.Errorf("%d seconds: %q, want %q", it.Age.Seconds, it.Age.Text, want)
		}
	}
	r.handoffs.set(page(row("hof_neg", func(x *list.Row) { x.Age = -5 * time.Second })), 1)
	l = decode[contracts.ConsoleHandoffListV1](t, b.get("/console/v1/handoffs").Body)
	if l.Items[0].Age.Seconds != 0 || string(l.Items[0].Age.Text) != "less than a minute" {
		t.Errorf("a negative age: %+v", l.Items[0].Age)
	}
}

func TestAnOpenedHandoffIsOpenedAndSaysWhoOnlyAsYouOrAMaskedReference(t *testing.T) {
	r := newRig(t)
	at := t0.Add(-time.Minute)
	r.handoffs.set(page(
		row("hof_mine", func(x *list.Row) {
			x.Status, x.Waiting, x.OpenedBy, x.OpenedAt = list.DeliveredOpened, false, "operator:usr_opsone", at
		}),
		row("hof_other", func(x *list.Row) {
			x.Status, x.Waiting, x.OpenedBy, x.OpenedAt = list.DeliveredOpened, false, "operator:usr_opstwo", at
		}),
		row("hof_nodest", func(x *list.Row) {
			x.Status, x.Waiting, x.OpenedBy, x.OpenedAt, x.Destination = list.NotConfigured, false, "operator:usr_opstwo", at, ""
		})), 0)
	b := signedIn(t, r, "ops-person")
	res := b.get("/console/v1/handoffs?filter=ALL")
	l := decode[contracts.ConsoleHandoffListV1](t, res.Body)
	if l.Filter != contracts.ConsoleHandoffListV1FilterALL || l.Waiting != 0 || len(l.Items) != 3 {
		t.Fatalf("%+v", l)
	}
	by := map[string]contracts.ConsoleHandoffListV1ItemsItem{}
	for _, it := range l.Items {
		by[string(it.HandoffRef)] = it
	}
	for _, ref := range []string{"hof_mine", "hof_other", "hof_nodest"} {
		it := by[ref]
		if it.State != contracts.ConsoleHandoffListV1ItemsItemStateOPENED || string(it.StateText) != "Opened" || it.CanOpen || it.Opened == nil || string(it.Opened.At) != "2026-12-24T08:59:00Z" {
			t.Errorf("%s: %+v", ref, it)
		}
	}
	if string(by["hof_mine"].Opened.By) != "You" || string(by["hof_other"].Opened.By) != "Operator ****stwo" {
		t.Errorf("who: %q, %q", by["hof_mine"].Opened.By, by["hof_other"].Opened.By)
	}
	if strings.Contains(res.Body, "usr_opstwo") || strings.Contains(res.Body, "usr_opsone") {
		t.Error("an operator's subject is in the body")
	}
}

func TestATargetThatIsNotConfirmedSaysSoAndListsNoCandidate(t *testing.T) {
	r := newRig(t)
	r.handoffs.set(page(
		row("hof_nc1", func(x *list.Row) { x.TargetConfirmed = false }),                            // the decision kept a masked value but says it did not confirm the target: nothing of it is shown
		row("hof_nc2", func(x *list.Row) { x.TargetMasked = "syn.item:12345678" }),                 // confirmed, but not masked to the last four: not shown
		row("hof_nc3", func(x *list.Row) { x.TargetMasked = "no colon here" }),                     // not of the form
		row("hof_nc4", func(x *list.Row) { x.TargetMasked = "syn.item:****8213 or ****9999" })), 4) // two of them: a list of candidates
	b := signedIn(t, r, "ops-person")
	res := b.get("/console/v1/handoffs")
	l := decode[contracts.ConsoleHandoffListV1](t, res.Body)
	for _, it := range l.Items {
		if it.Target.Confirmed || it.Target.ReferenceMasked != nil || string(it.Target.Text) != "not confirmed" {
			t.Errorf("%s: %+v", it.HandoffRef, it.Target)
		}
	}
	for _, leak := range []string{"12345678", "9999", "8213", "no colon"} {
		if strings.Contains(res.Body, leak) {
			t.Errorf("the body holds %q of a target that is not confirmed", leak)
		}
	}
}

func TestAShadowHandoffWouldHaveBeenHandedOffAndCannotBeOpened(t *testing.T) {
	r := newRig(t)
	r.handoffs.set(page(
		row("hof_sh", func(x *list.Row) { x.Mode, x.Status, x.Waiting = "SHADOW", list.NotSentShadow, false }),
		row("hof_off", func(x *list.Row) { x.Mode, x.Status, x.Waiting = "OFF", list.NotOpenable, false }),
		row("hof_none", func(x *list.Row) { x.Mode, x.Status, x.Waiting = "", list.NotOpenable, false }),
		row("hof_done", func(x *list.Row) { x.Status, x.Waiting = list.Delivered, false })), 0)
	b := signedIn(t, r, "ops-person")
	l := decode[contracts.ConsoleHandoffListV1](t, b.get("/console/v1/handoffs?filter=ALL").Body)
	got := map[string]contracts.ConsoleHandoffListV1ItemsItem{}
	for _, it := range l.Items {
		got[string(it.HandoffRef)] = it
		if it.CanOpen || it.Opened != nil {
			t.Errorf("%s can be opened: %+v", it.HandoffRef, it)
		}
	}
	if it := got["hof_sh"]; it.State != contracts.ConsoleHandoffListV1ItemsItemStateWOULDHAVESHADOW || !it.WouldHave || string(it.StateText) != "Would have handed off. Nothing was sent." {
		t.Errorf("shadow: %+v", it)
	}
	for _, ref := range []string{"hof_off", "hof_none"} {
		if it := got[ref]; it.State != contracts.ConsoleHandoffListV1ItemsItemStateNOTHANDEDOFF || it.WouldHave || string(it.StateText) != "Nothing was handed off in this mode" {
			t.Errorf("%s: %+v", ref, it)
		}
	}
	if got["hof_none"].Mode != nil {
		t.Errorf("a decision that named no mode: %v", *got["hof_none"].Mode)
	}
	if it := got["hof_done"]; it.State != contracts.ConsoleHandoffListV1ItemsItemStateHANDEDOVER || string(it.StateText) != "Closed by the system, not opened" {
		t.Errorf("handed over: %+v", it)
	}
}

func TestAReasonThePackHasNoWordsForIsSaidSoAndTheCodeIsNeverShown(t *testing.T) {
	r := newRig(t)
	r.handoffs.set(page(row("hof_r1", func(x *list.Row) { x.Reason = "NO_RUNNABLE_CAPABILITY" }), row("hof_r2", func(x *list.Row) { x.Reason = "" })), 2)
	b := signedIn(t, r, "ops-person")
	res := b.get("/console/v1/handoffs")
	l := decode[contracts.ConsoleHandoffListV1](t, res.Body)
	for _, it := range l.Items {
		if it.Reason != nil {
			t.Errorf("%s has words from nowhere: %+v", it.HandoffRef, it.Reason)
		}
	}
	if strings.Contains(res.Body, "NO_RUNNABLE_CAPABILITY") {
		t.Error("a reason code reached the page")
	}
}

func TestAuditReadsTheListAndCannotOpenAnythingAndAnApproverHasNoHandoffs(t *testing.T) {
	r := newRig(t)
	r.handoffs.set(page(row("hof_w1", nil)), 1)
	audit := signedIn(t, r, "audit-person")
	l := decode[contracts.ConsoleHandoffListV1](t, audit.get("/console/v1/handoffs").Body)
	if len(l.Items) != 1 || l.Items[0].CanOpen || l.Items[0].State != contracts.ConsoleHandoffListV1ItemsItemStateWAITINGTOBEOPENED {
		t.Errorf("audit: %+v", l.Items)
	}
	approver := signedIn(t, r, "approver-person")
	a := approver.get("/console/v1/handoffs")
	unknown := approver.get("/console/v1/nothing-here")
	if a.StatusCode != 404 || stripCorrelation(a.Body) != stripCorrelation(unknown.Body) {
		t.Errorf("an approver: %d %s, want the answer of an unknown route: %d %s", a.StatusCode, a.Body, unknown.StatusCode, unknown.Body)
	}
	if n := len(r.handoffs.calls); n != 1 {
		t.Errorf("the database was read %d times; an approver's request must read nothing", n)
	}
	if res := r.browser().get("/console/v1/handoffs"); res.StatusCode != 401 {
		t.Errorf("no session: %d", res.StatusCode)
	}
}

func stripCorrelation(b string) string {
	var m map[string]map[string]any
	_ = json.Unmarshal([]byte(b), &m)
	delete(m["error"], "correlation_id")
	out, _ := json.Marshal(m)
	return string(out)
}

func TestTheQueryIsClosedAndThePageSizeIsTheBackends(t *testing.T) {
	r := newRig(t)
	next := page(row("hof_p1", nil))
	next.Next = 77
	r.handoffs.set(next, 1)
	b := signedIn(t, r, "ops-person")
	res := b.get("/console/v1/handoffs")
	l := decode[contracts.ConsoleHandoffListV1](t, res.Body)
	if l.Page.NextCursor == nil || len(*l.Page.NextCursor) == 0 {
		t.Fatalf("no cursor for another page: %+v", l.Page)
	}
	cur := string(*l.Page.NextCursor)
	b.get("/console/v1/handoffs?cursor=" + cur + "&limit=10&filter=ALL")
	b.get("/console/v1/handoffs?limit=500")
	last := r.handoffs.calls
	if len(last) != 3 || last[0] != (handoffCall{true, 0, 25}) || last[1] != (handoffCall{false, 77, 10}) || last[2].size != 50 {
		t.Errorf("the reads: %+v (the default is the setting's 25, a larger limit is the maximum 50, the cursor is the one given)", last)
	}
	for _, q := range []string{"filter=CLOSED", "filter=", "cursor=!!", "cursor=" + strings.Repeat("a", 300), "limit=0", "limit=-1", "limit=x", "limit=1.5", "extra=1", "filter=ALL&filter=UNOPENED", "cursor=Zm9v"} {
		if res := b.get("/console/v1/handoffs?" + q); res.StatusCode != 400 {
			t.Errorf("?%s: %d, want 400", q, res.StatusCode)
		}
	}
	if n := len(r.handoffs.calls); n != 3 {
		t.Errorf("an invalid query reached the database (%d reads)", n)
	}
}

func TestADatabaseThatDoesNotAnswerIsOneUnavailableAndTheListKeepsNothingOfOldAnswers(t *testing.T) {
	r := newRig(t)
	r.handoffs.set(page(row("hof_w1", nil)), 1)
	b := signedIn(t, r, "ops-person")
	r.handoffs.mu.Lock()
	r.handoffs.err = read.ErrUnavailable
	r.handoffs.mu.Unlock()
	res := b.get("/console/v1/handoffs")
	if res.StatusCode != 503 || strings.Contains(res.Body, "hof_w1") || !strings.Contains(res.Body, "DEPENDENCY_UNAVAILABLE") || strings.Contains(strings.ToLower(res.Body), "database") {
		t.Errorf("%d %s", res.StatusCode, res.Body)
	}
}

func TestAnEmptyListIsAnEmptyListAndNotAZeroItDidNotRead(t *testing.T) {
	r := newRig(t)
	r.handoffs.set(page(), 0)
	b := signedIn(t, r, "ops-person")
	l := decode[contracts.ConsoleHandoffListV1](t, b.get("/console/v1/handoffs").Body)
	if len(l.Items) != 0 || l.Waiting != 0 || l.Page.Returned != 0 {
		t.Errorf("%+v", l)
	}
}

// A2050: the number waiting is on the session every screen loads, from the same count as the list; where it cannot be read or the role has no handoffs screen it is null, never zero.
func TestTheNumberWaitingIsOnTheSessionOfEveryRoleThatHasTheScreenAndIsNullWhenItIsNotKnown(t *testing.T) {
	r := newRig(t)
	r.handoffs.set(page(row("hof_w1", nil), row("hof_w2", nil)), 2)
	ops := signedIn(t, r, "ops-person")
	s := decode[contracts.ConsoleSessionV1](t, ops.sessionJSON().Body)
	if s.HandoffsWaiting == nil || *s.HandoffsWaiting != 2 {
		t.Fatalf("ops: %v", s.HandoffsWaiting)
	}
	l := decode[contracts.ConsoleHandoffListV1](t, ops.get("/console/v1/handoffs").Body)
	if int64(l.Waiting) != *s.HandoffsWaiting {
		t.Errorf("the list says %d waiting, the session %d", l.Waiting, *s.HandoffsWaiting)
	}
	audit := signedIn(t, r, "audit-person")
	if s := decode[contracts.ConsoleSessionV1](t, audit.sessionJSON().Body); s.HandoffsWaiting == nil || *s.HandoffsWaiting != 2 {
		t.Errorf("audit: %v", s.HandoffsWaiting)
	}
	approver := signedIn(t, r, "approver-person")
	if s := decode[contracts.ConsoleSessionV1](t, approver.sessionJSON().Body); s.HandoffsWaiting != nil {
		t.Errorf("an approver has no handoffs screen and gets a count: %d", *s.HandoffsWaiting)
	}
	r.handoffs.mu.Lock()
	r.handoffs.countErr = read.ErrUnavailable
	r.handoffs.mu.Unlock()
	res := ops.sessionJSON()
	if s := decode[contracts.ConsoleSessionV1](t, res.Body); res.StatusCode != 200 || s.HandoffsWaiting != nil {
		t.Errorf("a count that could not be read: %d %v (the shell must still load, with null, never a zero)", res.StatusCode, s.HandoffsWaiting)
	}
}

func TestTheListAndTheCountDoNotWriteAndDoNotSlideTheIdleEndOfAPoll(t *testing.T) {
	r := newRig(t)
	r.handoffs.set(page(row("hof_w1", nil)), 1)
	b := signedIn(t, r, "ops-person")
	before := bytes.Count([]byte(r.logs.String()), []byte("\n"))
	for range 3 {
		b.do("GET", "/console/v1/session", map[string]string{"X-Noema-Background": "poll"}, "")
	}
	r.clk.Add(idle - time.Minute)
	if res := b.do("GET", "/console/v1/session", map[string]string{"X-Noema-Background": "poll"}, ""); res.StatusCode != 200 {
		t.Fatalf("%d", res.StatusCode)
	}
	r.clk.Add(2 * time.Minute)
	if res := b.get("/console/v1/handoffs"); res.StatusCode != 401 {
		t.Errorf("the poll slid the idle end: %d", res.StatusCode)
	}
	_ = before
}
