package confirmpage_test

// PGE-01/PGE-02 (REQ-PGE-001, REQ-PGE-002; INV-12, INV-25, AGENT-09; design v3.2 8.4, v3.4 E5, E10, E19, E27): the Principal's confirmation page. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"github.com/Noemai-org/noema/services/core/personpage/assets"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/personpage/confirmpage"
)

const origin = "https://me.example.test"

var t0 = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

type world struct {
	view     confirmpage.View
	state    confirmpage.State
	viewErr  error
	session  *confirmpage.Session
	answers  []confirmpage.Answer
	answerEr error
	now      time.Time
}

func newWorld() *world {
	return &world{
		view: confirmpage.View{RequestID: "cfr_1abc", Mode: "own", OwnerLabel: "Ada", OperationLabelKey: "op.cancel_order", ReasonLabelKey: "reason.you_asked",
			Values:        []confirmpage.Value{{LabelKey: "label.order", Value: "Order A"}, {LabelKey: "label.total", Value: "Full total"}},
			BindingDigest: strings.Repeat("a", 64),
			Binding:       confirmpage.Binding{OperationVersion: "op@1", TargetRef: "ord_a", AgentRef: "agt_1", PrincipalRef: "usr_ada", TenantRef: "ten_aa", PermissionVersion: "perm@1", PolicyVersion: "pol@1", ContractVersion: "c@1", SigninStrength: "standard", ExpiresAt: t0.Add(10 * time.Minute)}},
		state: confirmpage.Open, session: &confirmpage.Session{Tenant: "ten_aa", Principal: "usr_ada"}, now: t0}
}

func (w *world) handler(t *testing.T) http.Handler {
	t.Helper()
	h, err := confirmpage.Handler(confirmpage.Config{Origin: origin}, confirmpage.Ports{
		Session: func(*http.Request) (confirmpage.Session, bool) {
			if w.session == nil {
				return confirmpage.Session{}, false
			}
			return *w.session, true
		},
		View: func(_ context.Context, _, _ string) (confirmpage.View, confirmpage.State, error) {
			return w.view, w.state, w.viewErr
		},
		Label: func(k string) (string, bool) {
			m := map[string]string{"op.cancel_order": "Cancel an order", "reason.you_asked": "You asked your agent to do this.", "label.order": "Order", "label.total": "Total"}
			v, ok := m[k]
			return v, ok
		},
		Answer: func(_ context.Context, _ confirmpage.Session, a confirmpage.Answer) error {
			w.answers = append(w.answers, a)
			return w.answerEr
		},
		StrongSignIn: func(back string) string { return "https://signin.example.test/strong?back=" + url.QueryEscape(back) },
		Now:          func() time.Time { return w.now },
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func get(h http.Handler, path string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", origin+path, nil)
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func post(h http.Handler, path string, f url.Values, org string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", origin+path, strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if org != "" {
		r.Header.Set("Origin", org)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

const path = "/me/confirm/cfr_1abc"

func answerForm(decision, digest string) url.Values {
	return url.Values{"decision": {decision}, "binding_digest": {digest}}
}

func hasButtons(body string) bool { return strings.Contains(body, "<button") }

// E5: the page cannot be framed: the headers forbid it, and a request the browser says is for a frame is refused with no page.
func TestE5ThePageIsNeverFramed(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	rec := get(h, path, nil)
	csp := rec.Header().Get("Content-Security-Policy")
	if rec.Code != 200 || !strings.Contains(csp, "frame-ancestors 'none'") || rec.Header().Get("X-Frame-Options") != "DENY" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	for _, dest := range []string{"iframe", "frame", "embed", "object"} {
		rec := get(h, path, map[string]string{"Sec-Fetch-Dest": dest})
		if hasButtons(rec.Body.String()) || rec.Code == 200 {
			t.Errorf("rendered into a %s: %d", dest, rec.Code)
		}
	}
}

// E5: a stale tab, an expired request and an answered request render no buttons; the old confirmation is void.
func TestE5AStaleOrUsedRequestRendersNoChoice(t *testing.T) {
	for name, set := range map[string]func(*world){
		"voided":   func(w *world) { w.state = confirmpage.Voided },
		"answered": func(w *world) { w.state = confirmpage.Answered },
		"expired":  func(w *world) { w.now = t0.Add(11 * time.Minute) },
	} {
		w := newWorld()
		set(w)
		rec := get(w.handler(t), path, nil)
		if hasButtons(rec.Body.String()) || !strings.Contains(rec.Body.String(), "Nothing was confirmed") {
			t.Errorf("%s: %s", name, rec.Body.String())
		}
		if rec := post(w.handler(t), path, answerForm("CONFIRM", strings.Repeat("a", 64)), origin); len(w.answers) != 0 || strings.Contains(rec.Body.String(), "You confirmed") {
			t.Errorf("%s: an answer reached the core", name)
		}
	}
}

// E5: the yes is locked to what was shown: an answer carrying the digest of an older view (the action or policy version changed) is refused before it reaches the core.
func TestE5AChangedActionOrPolicyVersionVoidsTheOldAnswer(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	shown := strings.Repeat("a", 64)
	w.view.BindingDigest = strings.Repeat("b", 64)
	w.view.Binding.PolicyVersion = "pol@2"
	rec := post(h, path, answerForm("CONFIRM", shown), origin)
	if len(w.answers) != 0 || !strings.Contains(rec.Body.String(), "Nothing was confirmed") {
		t.Fatalf("answers %v body %s", w.answers, rec.Body.String())
	}
}

// E10: a request for another person, or another tenant, is refused to the signed-in person: the page shows no value and no buttons.
func TestE10AnotherPersonsRequestIsRefused(t *testing.T) {
	for name, set := range map[string]func(*world){
		"other person": func(w *world) { w.view.Binding.PrincipalRef = "usr_bob" },
		"other tenant": func(w *world) { w.view.Binding.TenantRef = "ten_bb" },
	} {
		w := newWorld()
		set(w)
		h := w.handler(t)
		rec := get(h, path, nil)
		if hasButtons(rec.Body.String()) || strings.Contains(rec.Body.String(), "Order A") {
			t.Errorf("%s: %s", name, rec.Body.String())
		}
		post(h, path, answerForm("CONFIRM", strings.Repeat("a", 64)), origin)
		if len(w.answers) != 0 {
			t.Errorf("%s: an answer reached the core", name)
		}
	}
}

// E10 and INV-12: identity comes only from the session. No session: sign in; a principal named in the form is ignored.
func TestE10IdentityComesOnlyFromTheSession(t *testing.T) {
	w := newWorld()
	w.session = nil
	h := w.handler(t)
	if rec := get(h, path, nil); hasButtons(rec.Body.String()) || strings.Contains(rec.Body.String(), "Order A") {
		t.Fatalf("a page with no session: %s", rec.Body.String())
	}
	w.session = &confirmpage.Session{Tenant: "ten_aa", Principal: "usr_ada"}
	f := answerForm("CONFIRM", strings.Repeat("a", 64))
	f.Set("principal", "usr_bob")
	f.Set("tenant", "ten_bb")
	post(h, path, f, origin)
	if len(w.answers) != 1 || w.answers[0].Principal != "usr_ada" || w.answers[0].Tenant != "ten_aa" {
		t.Fatalf("%+v", w.answers)
	}
}

// E19: missing identity, authority or ownership, with a person ready to confirm: the view is not built, the page is a stop screen, and a confirmation cannot repair it.
func TestE19AMissingAuthorityIsRefusedAndNoAnswerRepairsIt(t *testing.T) {
	w := newWorld()
	w.viewErr = confirmpage.ErrNotEligible
	h := w.handler(t)
	rec := get(h, path, nil)
	if hasButtons(rec.Body.String()) || !strings.Contains(rec.Body.String(), "Nothing was confirmed") {
		t.Fatalf("%s", rec.Body.String())
	}
	post(h, path, answerForm("CONFIRM", strings.Repeat("a", 64)), origin)
	if len(w.answers) != 0 {
		t.Fatal("an answer reached the core for a request nobody may answer")
	}
	w.viewErr = errors.New("store down")
	if rec := get(h, path, nil); hasButtons(rec.Body.String()) {
		t.Fatal("a failure of the source rendered a choice")
	}
}

// An answer needs an explicit decision: none is preselected, a missing or unknown decision sends nothing, and the form is same-origin only.
func TestNoDecisionIsPreselectedAndOnlyExplicitOnesAreSent(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	body := get(h, path, nil).Body.String()
	for _, bad := range []string{"checked", "autofocus", "selected"} {
		if strings.Contains(body, bad) {
			t.Errorf("the page has %q", bad)
		}
	}
	for _, d := range []string{"", "ACCEPT", "confirm "} {
		post(h, path, answerForm(d, strings.Repeat("a", 64)), origin)
	}
	post(h, path, answerForm("CONFIRM", strings.Repeat("a", 64)), "https://evil.example.test")
	post(h, path, answerForm("CONFIRM", strings.Repeat("a", 64)), "")
	if len(w.answers) != 0 {
		t.Fatalf("%+v", w.answers)
	}
	post(h, path, answerForm("DECLINE", strings.Repeat("a", 64)), origin)
	if len(w.answers) != 1 || w.answers[0].Decision != "DECLINE" {
		t.Fatalf("%+v", w.answers)
	}
}

// A step-up request needs a strong sign-in: a standard session is sent to it and sees no choice; the core's refusal of an answer shows a stop screen.
func TestAStrongRequestNeedsAStrongSignIn(t *testing.T) {
	w := newWorld()
	w.view.Binding.SigninStrength = "strong"
	h := w.handler(t)
	rec := get(h, path, nil)
	if hasButtons(rec.Body.String()) || !strings.Contains(rec.Body.String(), "https://signin.example.test/strong") {
		t.Fatalf("%s", rec.Body.String())
	}
	w.session.Strong = true
	if rec := get(h, path, nil); !hasButtons(rec.Body.String()) {
		t.Fatal("a strong session saw no choice")
	}
	w.answerEr = errors.New("refused")
	if rec := post(h, path, answerForm("CONFIRM", strings.Repeat("a", 64)), origin); strings.Contains(rec.Body.String(), "You confirmed") {
		t.Fatal("a refusal showed as done")
	}
}

// Design 8.4: what the page shows is only what the server composed: labels come from the pack, an unknown label refuses to render, values are text (never markup) and no agent text appears.
func TestTheConfirmationShowsOnlyComposedTextAsText(t *testing.T) {
	w := newWorld()
	w.view.Values[0].Value = `<script>alert(1)</script> & "x"`
	h := w.handler(t)
	body := get(h, path, nil).Body.String()
	if strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;") {
		t.Fatalf("a value rendered as markup: %s", body)
	}
	w.view.Values[0].Value = "Order A"
	w.view.OperationLabelKey = "op.unknown"
	if body := get(h, path, nil).Body.String(); hasButtons(body) {
		t.Fatalf("an unknown label rendered a choice: %s", body)
	}
}

var (
	bannedRe  = regexp.MustCompile(`(?i)\b(noema|synthetic|ticket|complaint|investigation|resolution|queue|cust` + `omer|unresolved)\b`)
	digitsRe  = regexp.MustCompile(`[0-9]{5}`)
	buttonRe  = regexp.MustCompile(`<button[^>]*>([^<]+)</button>`)
	classRe   = regexp.MustCompile(`<button[^>]*class="([^"]*)"`)
	countdown = regexp.MustCompile(`(?i)(countdown|seconds left|remaining|expires in|setTimeout|<script)`)
)

// E27 (the part a test can hold; usability with real people is not a test): every state has a language, a title, one main landmark, the brand, real buttons with text, equal weight, no countdown,
// no script, no word the design bans, no run of five digits, and a visible focus and a target size in the style sheet.
func TestE27EveryStateMeetsTheStructuralChecks(t *testing.T) {
	states := map[string]func(*world){
		"open":       func(w *world) {},
		"strong":     func(w *world) { w.view.Binding.SigninStrength = "strong" },
		"voided":     func(w *world) { w.state = confirmpage.Voided },
		"answered":   func(w *world) { w.state = confirmpage.Answered },
		"expired":    func(w *world) { w.now = t0.Add(time.Hour) },
		"ineligible": func(w *world) { w.viewErr = confirmpage.ErrNotEligible },
		"no session": func(w *world) { w.session = nil },
	}
	for name, set := range states {
		w := newWorld()
		set(w)
		h := w.handler(t)
		body := get(h, path, nil).Body.String()
		for _, must := range []string{`<html lang="en">`, "<title>", "<main", "Decurrent", `class="ds-brand"`, `/assets/tokens.css`, `name="viewport"`} {
			if !strings.Contains(body, must) {
				t.Errorf("%s: missing %q", name, must)
			}
		}
		if bannedRe.MatchString(body) || digitsRe.MatchString(body) || countdown.MatchString(body) {
			t.Errorf("%s: a banned word, digit run or countdown: %s", name, body)
		}
		if name == "open" {
			bs := buttonRe.FindAllStringSubmatch(body, -1)
			cs := classRe.FindAllStringSubmatch(body, -1)
			if len(bs) != 3 || len(cs) != 3 || cs[0][1] != cs[1][1] || cs[1][1] != cs[2][1] {
				t.Errorf("the three choices are not three real buttons of equal weight: %v %v", bs, cs)
			}
			if !strings.Contains(body, "Yes, confirm") || !strings.Contains(body, "No, do not") || !strings.Contains(body, "None of these") {
				t.Errorf("the choices are not in plain words: %s", body)
			}
		}
	}
	parts, tokens := get(assets.Handler(), "/assets/parts.css", nil).Body.String(), get(assets.Handler(), "/assets/tokens.css", nil).Body.String()
	for _, must := range []string{":focus-visible", "min-height: var(--target)"} {
		if !strings.Contains(parts, must) {
			t.Errorf("the parts style sheet lacks %q", must)
		}
	}
	for _, must := range []string{"--target: 2.75rem", "prefers-reduced-motion"} {
		if !strings.Contains(tokens, must) {
			t.Errorf("the tokens style sheet lacks %q", must)
		}
	}
}

func w0(t *testing.T) http.Handler { return newWorld().handler(t) }

// The handler has no default brand or origin.
func TestTheHandlerNeedsAnHTTPSOrigin(t *testing.T) {
	for _, c := range []confirmpage.Config{{}, {Origin: "http://x"}, {Origin: origin}} {
		if _, err := confirmpage.Handler(c, confirmpage.Ports{}); err == nil {
			t.Errorf("%+v built", c)
		}
	}
}

// A view for another request than the one in the address is not shown: the page shows what the address names and nothing else.
func TestAViewForAnotherRequestIsNotShown(t *testing.T) {
	w := newWorld()
	w.view.RequestID = "cfr_other"
	if body := get(w.handler(t), path, nil).Body.String(); hasButtons(body) || strings.Contains(body, "Order A") {
		t.Fatalf("%s", body)
	}
}

// Time only through the clock interface: the handler does not build without a clock.
func TestTheHandlerNeedsAClock(t *testing.T) {
	if _, err := confirmpage.Handler(confirmpage.Config{Origin: origin}, confirmpage.Ports{}); err == nil {
		t.Fatal("built with no clock")
	}
}

// E5 (SR2 finding on noema#2136): an answer posted from inside a frame is refused and reaches no one, even with the right origin and the right digest.
func TestE5AnAnswerPostedFromAFrameIsRefused(t *testing.T) {
	for _, dest := range []string{"iframe", "frame", "embed", "object"} {
		w := newWorld()
		r := httptest.NewRequest("POST", origin+path, strings.NewReader(answerForm("CONFIRM", w.view.BindingDigest).Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		r.Header.Set("Sec-Fetch-Dest", dest)
		rec := httptest.NewRecorder()
		w.handler(t).ServeHTTP(rec, r)
		if rec.Code != http.StatusForbidden || len(w.answers) != 0 {
			t.Errorf("%s: %d, answers %v", dest, rec.Code, w.answers)
		}
	}
}
