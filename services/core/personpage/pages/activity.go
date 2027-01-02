package pages

import (
	"context"
	"net/http"
	"slices"
)

// Activity and receipts (design v3.4 8.7) and "This wasn't me" (8.8). Both are ports of the caller's: the page carries the person's session to them and says what they return, and holds no rule.

// The four states an item of Activity can be in, and no other (8.7).
const (
	StateWaiting    = "waiting"
	StateInProgress = "in_progress"
	StateDone       = "done"
	StateNotDone    = "not_done"
)

// ActivityItem is one thing done for the person, as the caller's receipt says it in plain words. Line, Age and Who are the enterprise's words, never an agent's. Detail is one of confirmed_not_sent and
// sent_checking (in progress), or declined, refused and proven_not (not done); any other is not shown.
type ActivityItem struct {
	Line, State, Detail, Age, Who string
}

// Activity lists what was done for the person, newest first. It is of the signed-in person only: the caller maps the subject to the person's record.
type Activity interface {
	Items(ctx context.Context, tenant, subject string) ([]ActivityItem, error)
}

// Security files a security report for one of the person's connections and returns the actions already committed that may still be sent (8.8). It is no pause: it tells the enterprise's security team,
// voids the person's pending confirmations and sets the security state. The rules are the caller's.
type Security interface {
	Report(ctx context.Context, s Session, ref string) (committed []string, err error)
}

var stateOrder = []string{StateWaiting, StateInProgress, StateDone, StateNotDone}

// The copy key of each state and of each detail a state may carry; a detail of another state, or none of these, is not shown.
var stateKey = map[string]string{StateWaiting: "connect.activity.state.waiting", StateInProgress: "connect.activity.state.in_progress", StateDone: "connect.activity.state.done", StateNotDone: "connect.activity.state.not_done"}

var detailKey = map[string]map[string]string{
	StateInProgress: {"confirmed_not_sent": "connect.activity.detail.confirmed_not_sent", "sent_checking": "connect.activity.detail.sent_checking"},
	StateNotDone:    {"declined": "connect.activity.detail.declined", "refused": "connect.activity.detail.refused", "proven_not": "connect.activity.detail.proven_not"},
}

type activityGroup struct {
	Title string
	Items []activityLine
}

type activityLine struct{ Line, Detail, Age, Who string }

func (s *server) activity(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.session(w, r, "")
	if !ok {
		return
	}
	items, err := s.p.Activity.Items(r.Context(), ss.Tenant, ss.Subject)
	if err != nil {
		s.failure(w, ss, s.t("connect.known.activity_unread"), s.t("connect.next.retry"))
		return
	}
	by := map[string][]activityLine{}
	asked, done, checking := 0, 0, 0
	for _, it := range items {
		if !slices.Contains(stateOrder, it.State) {
			continue
		}
		l := activityLine{Line: it.Line}
		if key, ok := detailKey[it.State][it.Detail]; ok {
			l.Detail = s.t(key)
		}
		if it.Age != "" {
			l.Age = s.t("connect.activity.age", "age", it.Age)
		}
		if it.Who != "" {
			l.Who = s.t("connect.activity.who", "who", it.Who)
		}
		by[it.State] = append(by[it.State], l)
		asked++
		if it.State == StateDone {
			done++
		}
		if it.State == StateInProgress && it.Detail == "sent_checking" {
			checking++
		}
	}
	v := view{Title: s.t("connect.activity.title"), Summary: s.t("connect.activity.summary", "done", itoa(done), "checking", itoa(checking), "asked", itoa(asked))}
	for _, st := range stateOrder {
		if len(by[st]) > 0 {
			v.Groups = append(v.Groups, activityGroup{Title: s.t(stateKey[st]), Items: by[st]})
		}
	}
	s.render(w, http.StatusOK, "activity", v)
}

func (s *server) security(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.session(w, r, "")
	if !ok {
		return
	}
	cards, err := s.p.Directory.Connections(r.Context(), ss.Tenant, ss.Subject)
	if err != nil {
		s.failure(w, ss, s.t("connect.known.agents_unread"), s.t("connect.next.retry"))
		return
	}
	s.render(w, http.StatusOK, "security", view{Title: s.t("connect.security.title"), Message: s.t("connect.security.intro"), Cards: cards})
}

func (s *server) report(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	ss, ok := s.p.Session(r)
	if !ok || ss.Subject == "" || ss.Tenant == "" {
		http.Error(w, "sign in", http.StatusUnauthorized)
		return
	}
	if err := r.ParseForm(); err != nil || r.PostForm.Get("ref") == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ref := r.PostForm.Get("ref")
	cards, err := s.p.Directory.Connections(r.Context(), ss.Tenant, ss.Subject)
	if err != nil {
		s.failure(w, ss, s.t("connect.security.failed"), s.t("connect.next.retry_or_ask"))
		return
	}
	var card *Card
	for i := range cards {
		if cards[i].Ref == ref {
			card = &cards[i]
		}
	}
	if card == nil { // a report is for the person's own connections only (INV-12)
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	committed, err := s.p.Security.Report(r.Context(), ss, ref)
	if err != nil {
		s.failure(w, ss, s.t("connect.security.failed"), s.t("connect.next.retry_or_ask"))
		return
	}
	steps := []string{s.t("connect.security.done.told"), s.t("connect.security.done.voided"), s.t("connect.security.done.not_stopped")}
	if card.Profile == "workforce" {
		steps = append(steps, s.t("connect.security.done.workforce"))
	}
	v := view{Title: s.t("connect.security.done.title"), Message: s.t("connect.security.done.told"), Steps: steps[1:], Committed: committed}
	if len(committed) == 0 {
		v.Steps = append(v.Steps, s.t("connect.security.done.none_committed"))
	}
	s.render(w, http.StatusOK, "reported", v)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

const activityLayout = `{{define "activity"}}{{template "top" .}}<h1 class="ds-page-title">{{.Title}}</h1><p>{{.Summary}}</p>
{{range .Groups}}<h2 class="ds-section-title">{{.Title}}</h2><ul>{{range .Items}}<li>{{.Line}}{{if .Detail}}<br><span class="ds-faded">{{.Detail}}</span>{{end}}{{if .Age}} <span class="ds-faded">{{.Age}}</span>{{end}}{{if .Who}} <span class="ds-faded">{{.Who}}</span>{{end}}</li>{{end}}</ul>{{end}}{{template "bottom" .}}{{end}}
{{define "security"}}{{template "top" .}}<h1 class="ds-page-title">{{.Title}}</h1><p>{{.Message}}</p>
{{range .Cards}}{{template "card" .}}<form method="post" action="/me/security/report"><input type="hidden" name="ref" value="{{.Ref}}"><p><button class="ds-button" type="submit">{{t "connect.security.button"}}</button></p></form>{{else}}<p>{{t "connect.agents.empty"}}</p>{{end}}{{template "bottom" .}}{{end}}
{{define "reported"}}{{template "top" .}}<h1 class="ds-page-title">{{.Title}}</h1><p>{{.Message}}</p><ul>{{range .Steps}}<li>{{.}}</li>{{end}}</ul>
{{if .Committed}}<h2 class="ds-section-title">{{t "connect.security.committed_title"}}</h2><ul>{{range .Committed}}<li>{{.}}</li>{{end}}</ul>{{end}}{{template "bottom" .}}{{end}}`
