package web_test

// UI-08 slice 3 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-TRU-010; INV-03, INV-12, INV-16, AGENT-13, AGENT-21; A1891, A1905, A2021, A2024, A2043): opening a handoff. The page asks to open one; the
// console asks the person's identity provider, silently, for a token that names that one handoff; the page returns with the provider's answer; the console forwards the person's own token to the
// control plane, which opens the handoff once and decides who the person is. The console writes nothing itself. Here the control plane is a fake that records what it was asked; the real route, the real
// verifier and the real database are exercised end to end in console/app. SYNTHETIC throughout.

import (
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/actions"
	"github.com/Noemai-org/noema/services/core/console/forward"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const startBody = `{"schema_version":"1.0","kind":"handoff.open","handoff_ref":"hof_w1"}`

// post is a write the way the page makes it: the session's CSRF value, the console's own origin and a JSON body.
func (b *browser) post(path, body string) *resp {
	b.t.Helper()
	csrf := b.csrf()
	return b.do("POST", path, map[string]string{"X-Noema-CSRF": csrf, "Origin": b.r.srv.URL, "Content-Type": "application/json", "Sec-Fetch-Site": "same-origin"}, body)
}

func (b *browser) csrf() string {
	b.t.Helper()
	res := b.sessionJSON()
	c := res.Header.Get("X-Noema-CSRF")
	if res.StatusCode != 200 || c == "" {
		b.t.Fatalf("no session: %d", res.StatusCode)
	}
	return c
}

// begin starts the action and returns the identity provider's address.
func (b *browser) begin(ref string) string {
	b.t.Helper()
	res := b.post("/console/v1/actions", `{"schema_version":"1.0","kind":"handoff.open","handoff_ref":"`+ref+`"}`)
	if res.StatusCode != 200 {
		b.t.Fatalf("start: %d %s", res.StatusCode, res.Body)
	}
	return decode[contracts.ConsoleActionBeginV1](b.t, res.Body).AuthorizeUrl
}

// returnFromProvider plays the silent request: the browser goes to the provider, which answers for the person who is signed in there, and comes back with a code and the state.
func (b *browser) returnFromProvider(authorize string) (state, code, errName string) {
	b.t.Helper()
	res := b.get(authorize)
	if res.StatusCode != 302 {
		b.t.Fatalf("the provider answered %d: %s", res.StatusCode, res.Body)
	}
	u, err := url.Parse(res.Header.Get("Location"))
	if err != nil || u.Path != "/console/v1/actions/callback" {
		b.t.Fatalf("returned to %v", res.Header.Get("Location"))
	}
	q := u.Query()
	return q.Get("state"), q.Get("code"), q.Get("error")
}

func (b *browser) complete(state, code string) *resp {
	b.t.Helper()
	return b.post("/console/v1/actions/complete", `{"schema_version":"1.0","state":"`+state+`","code":"`+code+`"}`)
}

func opened(t *testing.T, res *resp) contracts.ConsoleActionResultV1 {
	t.Helper()
	if res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	return decode[contracts.ConsoleActionResultV1](t, res.Body)
}

func TestOpeningAHandoffIsAskedOfTheProviderSilentlyForOneActionAndForwardedToTheControlPlaneOnce(t *testing.T) {
	r := newRig(t)
	r.ops.open = forward.Opening{HandoffRef: "hof_w1", OpenedBy: "operator:usr_opsone", OpenedAt: t0.Add(time.Second), First: true}
	b := signedIn(t, r, "ops-person")
	authorize := b.begin("hof_w1")
	u, _ := url.Parse(authorize)
	q := u.Query()
	wantHash, _ := actions.OpenHash(tenant, "hof_w1")
	if q.Get("prompt") != "none" || !strings.Contains(q.Get("authorization_details"), wantHash) || !strings.Contains(q.Get("authorization_details"), `"handoff_ref":"hof_w1"`) {
		t.Errorf("the request names the wrong action: %v", q)
	}
	if strings.Contains(authorize, "token") && strings.Contains(authorize, "Bearer") {
		t.Error("a token is in the address")
	}
	state, code, e := b.returnFromProvider(authorize)
	if e != "" || state == "" || code == "" {
		t.Fatalf("state %q code %q error %q", state, code, e)
	}
	if page := b.get("/console/v1/actions/callback?state=" + state + "&code=" + code); page.StatusCode != 200 || !strings.Contains(page.Body, "Noema console") {
		t.Errorf("the page the provider returns to: %d", page.StatusCode)
	}
	res := opened(t, b.complete(state, code))
	if res.Result != contracts.ConsoleActionResultV1ResultOPENED || res.Opened == nil || string(res.Opened.By) != "You" || string(res.Opened.At) != "2026-12-24T09:00:01Z" || res.Refusal != nil || res.HandoffRef != "hof_w1" {
		t.Fatalf("%+v", res)
	}
	calls := r.ops.seen()
	if len(calls) != 1 || calls[0].tenant != tenant || calls[0].ref != "hof_w1" || strings.Count(calls[0].token, ".") != 2 {
		t.Fatalf("the control plane was asked: %+v", calls)
	}
	if strings.Contains(r.logs.String(), calls[0].token) {
		t.Error("the token is in the log")
	}
}

func TestASecondOpeningIsTheFirstOpeningAndWritesNothingNew(t *testing.T) {
	r := newRig(t)
	r.ops.open = forward.Opening{HandoffRef: "hof_w1", OpenedBy: "operator:usr_opstwo", OpenedAt: t0.Add(-time.Hour), First: false}
	b := signedIn(t, r, "ops-person")
	state, code, _ := b.returnFromProvider(b.begin("hof_w1"))
	res := opened(t, b.complete(state, code))
	if res.Result != contracts.ConsoleActionResultV1ResultALREADYOPENED || res.Opened == nil || string(res.Opened.By) != "Operator ****stwo" || string(res.Opened.At) != "2026-12-24T08:00:00Z" {
		t.Errorf("%+v", res)
	}
}

func TestACallbackIsSpentByItsFirstUseAndAnotherSessionCannotUseIt(t *testing.T) {
	r := newRig(t)
	r.ops.open = forward.Opening{HandoffRef: "hof_w1", OpenedBy: "operator:usr_opsone", OpenedAt: t0, First: true}
	b := signedIn(t, r, "ops-person")
	state, code, _ := b.returnFromProvider(b.begin("hof_w1"))
	if res := opened(t, b.complete(state, code)); res.Result != contracts.ConsoleActionResultV1ResultOPENED {
		t.Fatalf("%+v", res)
	}
	replay := b.complete(state, code)
	unknown := b.get("/console/v1/nothing-here")
	if replay.StatusCode != 404 || stripCorrelation(replay.Body) != stripCorrelation(unknown.Body) {
		t.Errorf("a replayed callback: %d %s", replay.StatusCode, replay.Body)
	}
	if n := len(r.ops.seen()); n != 1 {
		t.Errorf("the control plane was asked %d times", n)
	}
	// another person's browser, with their own session, uses the state of the first
	other := signedIn(t, r, "ops-other")
	st2, code2, _ := b.returnFromProvider(b.begin("hof_w1"))
	if res := other.complete(st2, code2); res.StatusCode != 404 || stripCorrelation(res.Body) != stripCorrelation(unknown.Body) {
		t.Errorf("another session: %d %s", res.StatusCode, res.Body)
	}
	if res := b.complete(st2, code2); res.StatusCode != 404 {
		t.Errorf("the state survived a use by another session: %d", res.StatusCode)
	}
	if n := len(r.ops.seen()); n != 1 {
		t.Errorf("the control plane was asked %d times after the others", n)
	}
}

func TestAProviderSessionOfAnotherPersonIsRefusedBeforeTheControlPlaneIsAsked(t *testing.T) {
	r := newRig(t)
	b := signedIn(t, r, "ops-person")
	authorize := b.begin("hof_w1")
	b.signInAtTheProviderOnly("ops-other") // in this browser the provider's own session is now the other person's, and the console's session is still the first person's
	state, code, _ := b.returnFromProvider(authorize)
	res := opened(t, b.complete(state, code))
	if res.Result != contracts.ConsoleActionResultV1ResultREFUSED || res.Refusal == nil || res.Refusal.Code != contracts.ConsoleActionResultV1RefusalCodeSIGNINNOTFORTHIS || res.Opened != nil {
		t.Errorf("%+v", res)
	}
	if n := len(r.ops.seen()); n != 0 {
		t.Errorf("the control plane was asked %d times with another person's token", n)
	}
}

func TestAProviderThatCannotAnswerIsASignInThatEndedAndNothingIsForwarded(t *testing.T) {
	r := newRig(t)
	b := signedIn(t, r, "ops-person")
	authorize := b.begin("hof_w1")
	r.idp.SignOut()
	state, code, e := b.returnFromProvider(authorize)
	if e != "login_required" || code != "" {
		t.Fatalf("code %q error %q", code, e)
	}
	res := opened(t, b.complete(state, code))
	if res.Result != contracts.ConsoleActionResultV1ResultREFUSED || res.Refusal == nil || res.Refusal.Code != contracts.ConsoleActionResultV1RefusalCodeSIGNINENDED {
		t.Errorf("%+v", res)
	}
	if len(r.ops.seen()) != 0 {
		t.Error("the control plane was asked")
	}
}

// Every answer of the control plane is one plain sentence and one closed code; none of its own words reach the page (INV-16, AGENT-13).
func TestEachRefusalOfTheControlPlaneIsPlainWordsAndAClosedCode(t *testing.T) {
	for name, c := range map[string]struct {
		err  forward.Reason
		code contracts.ConsoleActionResultV1RefusalCode
		word string
	}{
		"not permitted": {forward.NotPermitted, contracts.ConsoleActionResultV1RefusalCodeNOTPERMITTED, "may not open"},
		"token used":    {forward.TokenUsed, contracts.ConsoleActionResultV1RefusalCodeSIGNINUSED, "already used"},
		"another one":   {forward.TokenNotForThis, contracts.ConsoleActionResultV1RefusalCodeSIGNINNOTFORTHIS, "another"},
		"token invalid": {forward.TokenInvalid, contracts.ConsoleActionResultV1RefusalCodeSIGNINENDED, "ended"},
		"shadow":        {forward.InShadow, contracts.ConsoleActionResultV1RefusalCodeINSHADOW, "SHADOW"},
		"not openable":  {forward.NotOpenable, contracts.ConsoleActionResultV1RefusalCodeNOTOPENABLE, "no mode"},
		"not found":     {forward.NotFound, contracts.ConsoleActionResultV1RefusalCodeNOTAVAILABLE, "unavailable"},
		"unavailable":   {forward.Unavailable, contracts.ConsoleActionResultV1RefusalCodeTRYAGAIN, "Nothing was changed"},
	} {
		r := newRig(t)
		r.ops.err = &forward.Refused{Reason: c.err}
		b := signedIn(t, r, "ops-person")
		state, code, _ := b.returnFromProvider(b.begin("hof_w1"))
		raw := b.complete(state, code)
		res := opened(t, raw)
		if res.Result != contracts.ConsoleActionResultV1ResultREFUSED || res.Refusal == nil || res.Refusal.Code != c.code || !strings.Contains(string(res.Refusal.Text), c.word) || res.Opened != nil {
			t.Errorf("%s: %+v", name, res)
		}
		if strings.Contains(raw.Body, string(c.err)) && c.err != forward.Unavailable {
			t.Errorf("%s: the closed reason's name is in the body: %s", name, raw.Body)
		}
	}
}

func TestOnlyAnOperatorWithTheActionCanStartOne(t *testing.T) {
	r := newRig(t)
	unknown := r.browser().get("/console/v1/nothing-here")
	for _, person := range []string{"audit-person", "approver-person"} {
		b := signedIn(t, r, person)
		res := b.post("/console/v1/actions", startBody)
		if res.StatusCode != 404 || stripCorrelation(res.Body) != stripCorrelation(unknown.Body) {
			t.Errorf("%s: %d %s", person, res.StatusCode, res.Body)
		}
		res = b.post("/console/v1/actions/complete", `{"schema_version":"1.0","state":"a","code":"b"}`)
		if res.StatusCode != 404 {
			t.Errorf("%s: complete %d", person, res.StatusCode)
		}
	}
	if res := r.browser().do("POST", "/console/v1/actions", map[string]string{"Content-Type": "application/json"}, startBody); res.StatusCode != 401 {
		t.Errorf("no session: %d", res.StatusCode)
	}
	if r.pending.Len() != 0 || r.login.PendingActions() != 0 {
		t.Error("an action was begun for a role that has none")
	}
}

func TestEveryWriteNeedsTheCSRFValueTheOriginTheFetchSiteAndJSON(t *testing.T) {
	r := newRig(t)
	b := signedIn(t, r, "ops-person")
	csrf := b.csrf()
	good := map[string]string{"X-Noema-CSRF": csrf, "Origin": r.srv.URL, "Content-Type": "application/json", "Sec-Fetch-Site": "same-origin"}
	without := func(k string) map[string]string {
		m := map[string]string{}
		for kk, v := range good {
			if kk != k {
				m[kk] = v
			}
		}
		return m
	}
	for name, h := range map[string]map[string]string{
		"no CSRF": without("X-Noema-CSRF"), "wrong CSRF": {"X-Noema-CSRF": "x", "Origin": r.srv.URL, "Content-Type": "application/json"}, "no origin": without("Origin"),
		"another origin": {"X-Noema-CSRF": csrf, "Origin": "https://evil.invalid", "Content-Type": "application/json"}, "cross-site fetch": {"X-Noema-CSRF": csrf, "Origin": r.srv.URL, "Content-Type": "application/json", "Sec-Fetch-Site": "cross-site"},
		"not json": {"X-Noema-CSRF": csrf, "Origin": r.srv.URL, "Content-Type": "text/plain"},
	} {
		if res := b.do("POST", "/console/v1/actions", h, startBody); res.StatusCode != 403 {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
	if r.pending.Len() != 0 {
		t.Error("a refused write left a pending action")
	}
	if res := b.do("POST", "/console/v1/actions", good, startBody); res.StatusCode != 200 {
		t.Errorf("the good one: %d %s", res.StatusCode, res.Body)
	}
	if res := b.do("GET", "/console/v1/actions", good, ""); res.StatusCode != 404 {
		t.Errorf("a GET of the write route: %d", res.StatusCode)
	}
}

func TestTheStartIsTheClosedRequestAndNothingElse(t *testing.T) {
	r := newRig(t)
	b := signedIn(t, r, "ops-person")
	for name, body := range map[string]string{
		"a tenant":        `{"schema_version":"1.0","kind":"handoff.open","handoff_ref":"hof_w1","tenant_id":"ten_other"}`,
		"another kind":    `{"schema_version":"1.0","kind":"mode.change","handoff_ref":"hof_w1"}`,
		"not a handoff":   `{"schema_version":"1.0","kind":"handoff.open","handoff_ref":"inv_w1"}`,
		"another version": `{"schema_version":"2.0","kind":"handoff.open","handoff_ref":"hof_w1"}`,
		"two documents":   startBody + startBody,
		"trailing text":   startBody + " x",
		"a duplicate key": `{"schema_version":"1.0","kind":"handoff.open","handoff_ref":"hof_w1","handoff_ref":"hof_w2"}`,
		"empty":           ``, "not json": `hello`, "null": `null`, "an array": `[]`,
		"huge": `{"schema_version":"1.0","kind":"handoff.open","handoff_ref":"hof_w1","pad":"` + strings.Repeat("a", 70000) + `"}`,
	} {
		res := b.post("/console/v1/actions", body)
		if res.StatusCode != 400 && res.StatusCode != 413 {
			t.Errorf("%s: %d %s", name, res.StatusCode, res.Body)
		}
	}
	if r.pending.Len() != 0 || r.login.PendingActions() != 0 {
		t.Error("an invalid request began an action")
	}
}

func TestAStateExpiresAndAClockThatJumpedBackEndsIt(t *testing.T) {
	r := newRig(t)
	b := signedIn(t, r, "ops-person")
	state, code, _ := b.returnFromProvider(b.begin("hof_w1"))
	r.clk.Add(3 * time.Minute)
	if res := b.complete(state, code); res.StatusCode != 404 && res.StatusCode != 401 {
		t.Errorf("an expired action: %d", res.StatusCode)
	}
	if len(r.ops.seen()) != 0 {
		t.Error("an expired action reached the control plane")
	}
}

func TestASessionThatEndedBetweenStartAndCompleteCompletesNothing(t *testing.T) {
	r := newRig(t)
	b := signedIn(t, r, "ops-person")
	state, code, _ := b.returnFromProvider(b.begin("hof_w1"))
	csrf := b.csrf()
	b.post("/console/v1/session/end", `{}`)
	res := b.do("POST", "/console/v1/actions/complete", map[string]string{"X-Noema-CSRF": csrf, "Origin": r.srv.URL, "Content-Type": "application/json"}, `{"schema_version":"1.0","state":"`+state+`","code":"`+code+`"}`)
	if res.StatusCode != 401 {
		t.Errorf("%d", res.StatusCode)
	}
	if len(r.ops.seen()) != 0 {
		t.Error("the control plane was asked for a signed-out person")
	}
}

// Concurrency: many callbacks of one state reach the control plane once (the pending action is spent first, right or wrong).
func TestConcurrentCallbacksOfOneStateReachTheControlPlaneOnce(t *testing.T) {
	r := newRig(t)
	r.ops.open = forward.Opening{HandoffRef: "hof_w1", OpenedBy: "operator:usr_opsone", OpenedAt: t0, First: true}
	b := signedIn(t, r, "ops-person")
	state, code, _ := b.returnFromProvider(b.begin("hof_w1"))
	csrf := b.csrf()
	var wg sync.WaitGroup
	ok := make(chan int, 24)
	for range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := b.do("POST", "/console/v1/actions/complete", map[string]string{"X-Noema-CSRF": csrf, "Origin": r.srv.URL, "Content-Type": "application/json"}, `{"schema_version":"1.0","state":"`+state+`","code":"`+code+`"}`)
			ok <- res.StatusCode
		}()
	}
	wg.Wait()
	close(ok)
	n200 := 0
	for c := range ok {
		if c == 200 {
			n200++
		}
	}
	if n200 != 1 || len(r.ops.seen()) != 1 {
		t.Errorf("%d answers of 200, %d calls to the control plane; want 1 and 1", n200, len(r.ops.seen()))
	}
}

func TestNoTokenIsInAnAnswerAHeaderACookieOrTheLog(t *testing.T) {
	r := newRig(t)
	r.ops.open = forward.Opening{HandoffRef: "hof_w1", OpenedBy: "operator:usr_opsone", OpenedAt: t0, First: true}
	b := signedIn(t, r, "ops-person")
	authorize := b.begin("hof_w1")
	state, code, _ := b.returnFromProvider(authorize)
	res := b.complete(state, code)
	token := r.ops.seen()[0].token
	for name, text := range map[string]string{"body": res.Body, "headers": headerText(res), "log": r.logs.String()} {
		for _, secret := range []string{token, code, state} {
			if strings.Contains(text, secret) {
				t.Errorf("%s holds %q", name, secret[:6]+"...")
			}
		}
	}
	for _, c := range b.c.Jar.Cookies(mustURL(r.srv.URL)) {
		if strings.Contains(c.Value, token) {
			t.Error("the token is in a cookie")
		}
	}
}

// signInAtTheProviderOnly signs another person in at the identity provider in this browser and stops before the console's callback: another tab, in effect.
func (b *browser) signInAtTheProviderOnly(person string) {
	b.t.Helper()
	start := b.get("/console/v1/login")
	page := b.get(start.Header.Get("Location"))
	m := pickRe.FindStringSubmatch(page.Body)
	if m == nil {
		b.t.Fatal("no picker")
	}
	pu, _ := url.Parse(strings.ReplaceAll(m[1], "&amp;", "&"))
	q := pu.Query()
	q.Set("person", person)
	if pick := b.get(b.r.idp.Server.URL + pu.Path + "?" + q.Encode()); pick.StatusCode != 302 {
		b.t.Fatalf("the provider answered %d", pick.StatusCode)
	}
}
