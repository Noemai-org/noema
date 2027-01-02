package pages_test

// PGE-02 (REQ-PGE-003, REQ-PGE-004; design v3.4 sections 8.7 and 8.8; INV-12, INV-25). Activity and receipts, and "This wasn't me". The ports are the caller's; the fakes stand for the enterprise's
// stores. SYNTHETIC data only (AGENT-25).

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/personpage/connection"
	"github.com/Noemai-org/noema/services/core/personpage/pages"
)

type feed struct {
	items   map[string][]pages.ActivityItem
	reports []string
	cards   map[string][]pages.Card
	commit  []string
	fail    bool
}

func (f *feed) Items(_ context.Context, tenant, subject string) ([]pages.ActivityItem, error) {
	if f.fail {
		return nil, errors.New("down")
	}
	return f.items[tenant+"/"+subject], nil
}
func (f *feed) Report(_ context.Context, s pages.Session, ref string) ([]string, error) {
	f.reports = append(f.reports, s.Subject+" "+ref)
	if f.fail {
		return nil, errors.New("down")
	}
	return f.commit, nil
}

func (w *world) withFeed(t *testing.T, f *feed) http.Handler {
	t.Helper()
	flow := w.flowFor()
	h, err := pages.Handler(pages.Config{Origin: origin}, pages.Ports{Flow: flow, Agents: w, Directory: w, Pending: w, Changes: w, Finish: w.Finish, Activity: f, Security: f,
		Session: func(*http.Request) (pages.Session, bool) { s := w.session; return derefOr(s), s != nil },
		SignIn:  func(tenant, back string) string { return "https://signin.example.test/?back=" + url.QueryEscape(back) },
		Now:     func() time.Time { return t0 }})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func sampleFeed() *feed {
	return &feed{items: map[string][]pages.ActivityItem{
		"ten_1/sub_a": {
			{Line: "Change your delivery date", State: pages.StateWaiting},
			{Line: "Update your address", State: pages.StateInProgress, Detail: "sent_checking", Age: "4 minutes", Who: "our team"},
			{Line: "Close your old order", State: pages.StateDone},
			{Line: "Close your second order", State: pages.StateDone},
			{Line: "Refund a fee", State: pages.StateNotDone, Detail: "refused"},
		},
		"ten_1/sub_b": {{Line: "SECRET OF ANOTHER PERSON", State: pages.StateDone}},
	}}
}

// 8.7: four plain states, newest first inside each, a summary, and only this person's records (INV-12).
func TestE7ActivityShowsTheFourStatesASummaryAndOnlyThisPersonsRecords(t *testing.T) {
	w := newWorld()
	rec := get(w.withFeed(t, sampleFeed()), "/me/activity")
	if rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "ANOTHER PERSON") {
		t.Fatal("another person's record is shown")
	}
	last := -1
	for _, h := range []string{"Waiting for you", "In progress", "Done", "Not done"} {
		i := strings.Index(body, h)
		if i < 0 || i < last {
			t.Fatalf("state %q missing or out of order in %s", h, body)
		}
		last = i
	}
	for _, want := range []string{"Change your delivery date", "Sent, checking", "4 minutes", "Close your old order", "Refused"} {
		if !strings.Contains(body, want) {
			t.Errorf("%q missing", want)
		}
	}
	if !strings.Contains(body, "Finished: 2") || !strings.Contains(body, "Still being checked: 1") || !strings.Contains(body, "Asked: 5") {
		t.Errorf("summary wrong: %s", body)
	}
	for _, h := range []string{"Content-Security-Policy", "X-Frame-Options", "Cache-Control"} {
		if rec.Header().Get(h) == "" {
			t.Errorf("no %s", h)
		}
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Error("the page can be framed")
	}
}

func TestE7ActivityNeedsASessionAndAState(t *testing.T) {
	w := newWorld()
	f := sampleFeed()
	h := w.withFeed(t, f)
	w.session = nil
	if rec := get(h, "/me/activity"); rec.Code != http.StatusSeeOther || strings.Contains(rec.Body.String(), "Close your") {
		t.Fatalf("no session: %d", rec.Code)
	}
	w.session = &pages.Session{Tenant: "ten_1", Subject: "sub_a"}
	f.items["ten_1/sub_a"] = append(f.items["ten_1/sub_a"], pages.ActivityItem{Line: "x", State: "other"})
	if rec := get(h, "/me/activity"); strings.Contains(rec.Body.String(), ">x<") || rec.Code != 200 {
		t.Fatalf("an unknown state was shown: %d", rec.Code)
	}
	f.fail = true
	rec := get(h, "/me/activity")
	if strings.Contains(rec.Body.String(), "Finished: 0") {
		t.Fatal("a failed read was shown as an empty activity")
	}
}

func TestE7APageWithNoPortIsNotThere(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	for _, p := range []string{"/me/activity", "/me/security"} {
		if rec := get(h, p); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}

// 8.8: a security report, from the person's own session and origin, never a pause; it says what it does not stop and lists what was already committed.
func TestE9ThisWasntMeReportsOnceForTheSignedInPersonFromTheSameOrigin(t *testing.T) {
	w := newWorld()
	f := sampleFeed()
	f.commit = []string{"Close your old order"}
	w.records = map[string][]string{"sub_a": {"rec_a"}}
	w.conns = []connection.Connection{{Ref: "work.connection:mine", Person: "rec_a", State: "active"}, {Ref: "work.connection:other", Person: "rec_b", State: "active"}}
	h := w.withFeed(t, f)
	form := url.Values{"ref": {"work.connection:mine"}}
	if rec := post(h, "/me/security/report", url.Values{"ref": {"work.connection:other"}}, origin); rec.Code == 200 || len(f.reports) != 0 {
		t.Fatalf("a report was made for another person's connection: %d %v", rec.Code, f.reports)
	}
	if rec := post(h, "/me/security/report", form, "https://evil.example.test"); rec.Code != http.StatusForbidden || len(f.reports) != 0 {
		t.Fatalf("foreign origin: %d %v", rec.Code, f.reports)
	}
	if rec := post(h, "/me/security/report", url.Values{}, origin); rec.Code != http.StatusBadRequest || len(f.reports) != 0 {
		t.Fatalf("no ref: %d", rec.Code)
	}
	rec := post(h, "/me/security/report", form, origin)
	body := rec.Body.String()
	if rec.Code != 200 || len(f.reports) != 1 || f.reports[0] != "sub_a work.connection:mine" {
		t.Fatalf("%d %v", rec.Code, f.reports)
	}
	for _, want := range []string{"security team has been told", "Close your old order", "may still be sent"} {
		if !strings.Contains(body, want) {
			t.Errorf("%q missing from %s", want, body)
		}
	}
	if strings.Contains(body, "pause") {
		t.Error("a security report is not described as a pause")
	}
	w.session = nil
	if rec := post(h, "/me/security/report", form, origin); rec.Code == 200 || len(f.reports) != 1 {
		t.Fatalf("no session: %d", rec.Code)
	}
}

func TestE9AFailedReportClaimsNothingWasStopped(t *testing.T) {
	w := newWorld()
	f := sampleFeed()
	f.fail = true
	w.records = map[string][]string{"sub_a": {"rec_a"}}
	w.conns = []connection.Connection{{Ref: "work.connection:mine", Person: "rec_a", State: "active"}}
	rec := post(w.withFeed(t, f), "/me/security/report", url.Values{"ref": {"work.connection:mine"}}, origin)
	if strings.Contains(rec.Body.String(), "has been told") {
		t.Fatal("a failed report said it was made")
	}
}

func TestE9TheSecurityPageOffersTheReportForEachOfThePersonsAgentsOnly(t *testing.T) {
	w := newWorld()
	w.records = map[string][]string{"sub_a": {"rec_a"}}
	w.conns = []connection.Connection{{Ref: "work.connection:mine", Person: "rec_a", State: "active"}, {Ref: "work.connection:other", Person: "rec_b", State: "active"}}
	f := sampleFeed()
	h := w.withFeed(t, f)
	rec := get(h, "/me/security")
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, "This wasn&#39;t me") && !strings.Contains(body, "This wasn't me") {
		t.Fatalf("%d %s", rec.Code, body)
	}
	if !strings.Contains(body, "work.connection:mine") || strings.Contains(body, "work.connection:other") {
		t.Fatalf("the report is offered for the wrong connections: %s", body)
	}
}
