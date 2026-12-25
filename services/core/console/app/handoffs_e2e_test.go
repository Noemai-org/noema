package app

// UI-08 slice 3 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-TRU-010; INV-03, INV-04, INV-12, INV-17, AGENT-21; A1891, A1905, A2021, A2024, A2043 to A2050): a person opens a handoff in the console, end to end. The list
// is read through the real console_read login; the token is issued by the SYNTHETIC provider for that one handoff; the opening is made by the control plane's real listener, with its real verifier and the
// handoff builder's once-only store, in one transaction with the spending of the token. The tests count what the database holds, because a page that says "Opened" proves nothing (AGENT-21). SYNTHETIC.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

type e2e struct {
	stop func()
	t    *testing.T
	w    *world
	seed *seeds
	ops  *ops
	base string
}

func newE2E(t *testing.T) *e2e {
	t.Helper()
	w := newWorld(t)
	e := &e2e{t: t, w: w, seed: w.seeds(t), base: "https://127.0.0.1:" + strconv.Itoa(w.port)}
	e.ops = w.startOps(t)
	e.startConsole()
	return e
}

type person struct {
	e    *e2e
	c    *http.Client
	csrf string
}

func (e *e2e) signedIn(name string) *person {
	e.t.Helper()
	c := e.w.browser(e.t)
	if res := e.w.signIn(e.t, c, name); res.StatusCode != 303 {
		e.t.Fatalf("sign-in of %s: %d", name, res.StatusCode)
	}
	s := &person{e: e, c: c}
	res, _ := get(e.t, c, e.base+"/console/v1/session")
	s.csrf = res.Header.Get("X-Noema-CSRF")
	if s.csrf == "" {
		e.t.Fatal("no CSRF value")
	}
	return s
}

func (s *person) post(path, body string) (int, string) {
	s.e.t.Helper()
	req, _ := http.NewRequest("POST", s.e.base+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Noema-CSRF", s.csrf)
	req.Header.Set("Origin", s.e.base)
	res, err := s.c.Do(req)
	if err != nil {
		s.e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, string(b)
}

func (s *person) get(path string) (int, string) {
	s.e.t.Helper()
	res, b := get(s.e.t, s.c, s.e.base+path)
	return res.StatusCode, b
}

// open walks the whole way a person's page does: start, the silent request to the provider, the return, and the completion.
func (s *person) open(ref string) contracts.ConsoleActionResultV1 {
	s.e.t.Helper()
	status, body := s.post("/console/v1/actions", `{"schema_version":"1.0","kind":"handoff.open","handoff_ref":"`+ref+`"}`)
	if status != 200 {
		s.e.t.Fatalf("start: %d %s", status, body)
	}
	var begin contracts.ConsoleActionBeginV1
	if err := json.Unmarshal([]byte(body), &begin); err != nil {
		s.e.t.Fatal(err)
	}
	res, err := s.c.Get(begin.AuthorizeUrl)
	if err != nil {
		s.e.t.Fatal(err)
	}
	res.Body.Close()
	back, err := url.Parse(res.Header.Get("Location"))
	if err != nil || res.StatusCode != 302 {
		s.e.t.Fatalf("the provider answered %d", res.StatusCode)
	}
	q := back.Query()
	status, body = s.post("/console/v1/actions/complete", `{"schema_version":"1.0","state":"`+q.Get("state")+`","code":"`+q.Get("code")+`"}`)
	if status != 200 {
		s.e.t.Fatalf("complete: %d %s", status, body)
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(body)))
	dec.DisallowUnknownFields()
	var out contracts.ConsoleActionResultV1
	if err := dec.Decode(&out); err != nil {
		s.e.t.Fatalf("%v: %s", err, body)
	}
	return out
}

func (s *person) list(filter string) contracts.ConsoleHandoffListV1 {
	s.e.t.Helper()
	status, body := s.get("/console/v1/handoffs?filter=" + filter)
	if status != 200 {
		s.e.t.Fatalf("list: %d %s", status, body)
	}
	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	var out contracts.ConsoleHandoffListV1
	if err := dec.Decode(&out); err != nil {
		s.e.t.Fatalf("%v: %s", err, body)
	}
	return out
}

func (s *person) waiting() *int64 {
	s.e.t.Helper()
	_, body := s.get("/console/v1/session")
	var out contracts.ConsoleSessionV1
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		s.e.t.Fatal(err)
	}
	return out.HandoffsWaiting
}

func (e *e2e) counts(tenant string) (events, rows, spent int) {
	e.t.Helper()
	return e.w.recorded(e.t, tenant)
}

func refused(t *testing.T, res contracts.ConsoleActionResultV1, code contracts.ConsoleActionResultV1RefusalCode) {
	t.Helper()
	if res.Result != contracts.ConsoleActionResultV1ResultREFUSED || res.Refusal == nil || res.Refusal.Code != code || res.Opened != nil {
		t.Errorf("want a refusal %s, got %+v", code, res)
	}
}

func TestAPersonOpensAHandoffAndTheRecordHoldsExactlyOneOpening(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	p := e.signedIn("ops-person")
	if n := p.waiting(); n == nil || *n != 1 {
		t.Fatalf("the number waiting on the session: %v", n)
	}
	l := p.list("UNOPENED")
	if len(l.Items) != 1 || l.Waiting != 1 || l.Items[0].State != contracts.ConsoleHandoffListV1ItemsItemStateWAITINGTOBEOPENED || !l.Items[0].CanOpen || l.Items[0].Reason == nil ||
		string(l.Items[0].Reason.Text) != "The evidence was too old to act on." || l.Items[0].CaseRef != nil {
		t.Fatalf("%+v", l)
	}
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Fatalf("before: events %d rows %d spent %d: reading and listing opened something", ev, rows, spent)
	}
	res := p.open(ref)
	if res.Result != contracts.ConsoleActionResultV1ResultOPENED || res.Opened == nil || string(res.Opened.By) != "You" || res.Refusal != nil {
		t.Fatalf("%+v", res)
	}
	if ev, rows, spent := e.counts("ten_aa"); ev != 1 || rows != 1 || spent != 1 {
		t.Errorf("after: events %d rows %d spent %d, want 1, 1, 1", ev, rows, spent)
	}
	var actor string
	if err := e.w.admin.QueryRow(context.Background(), `SELECT actor FROM record_event WHERE tenant_id = 'ten_aa' AND event_type = 'HANDOFF_OPENED'`).Scan(&actor); err != nil || actor != "operator:usr_opsone" {
		t.Errorf("the Record names %q (%v): the person is the token's", actor, err)
	}
	if n := p.waiting(); n == nil || *n != 0 {
		t.Errorf("the number waiting after: %v", n)
	}
	all := p.list("ALL")
	if len(all.Items) != 1 || all.Items[0].State != contracts.ConsoleHandoffListV1ItemsItemStateOPENED || all.Items[0].Opened == nil || string(all.Items[0].Opened.By) != "You" {
		t.Errorf("%+v", all)
	}
	if u := p.list("UNOPENED"); len(u.Items) != 0 || u.Waiting != 0 {
		t.Errorf("an opened handoff is still listed as waiting: %+v", u)
	}
}

// A2024 and A1891: opening twice is a no-op that returns the first opening, never a second record, even for another person.
func TestOpeningTwiceIsANoOpThatReturnsTheFirstOpening(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "ASSISTED", true)
	first := e.signedIn("ops-person").open(ref)
	second := e.signedIn("ops-other").open(ref)
	if first.Result != contracts.ConsoleActionResultV1ResultOPENED || second.Result != contracts.ConsoleActionResultV1ResultALREADYOPENED || second.Opened == nil || first.Opened == nil {
		t.Fatalf("%+v %+v", first, second)
	}
	if second.Opened.At != first.Opened.At || string(second.Opened.By) != "Operator ****sone" {
		t.Errorf("the second person is told %+v of the first opening %+v", second.Opened, first.Opened)
	}
	if ev, rows, _ := e.counts("ten_aa"); ev != 1 || rows != 1 {
		t.Errorf("events %d rows %d: a second record was made", ev, rows)
	}
	var by string
	_ = e.w.admin.QueryRow(context.Background(), `SELECT opened_by FROM handoff_opened`).Scan(&by)
	if by != "operator:usr_opsone" {
		t.Errorf("the opening names %q", by)
	}
}

// A2024: a SHADOW item is refused with a reason a person can read, and nothing is written, not even the spending of the token.
func TestOpeningAShadowHandoffIsRefusedAndWritesNothing(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "s1", "SHADOW", true)
	p := e.signedIn("ops-person")
	l := p.list("ALL")
	if len(l.Items) != 1 || l.Items[0].State != contracts.ConsoleHandoffListV1ItemsItemStateWOULDHAVESHADOW || l.Items[0].CanOpen || l.Waiting != 0 {
		t.Fatalf("%+v", l)
	}
	res := p.open(ref) // a crafted request: the page never offers it
	refused(t, res, contracts.ConsoleActionResultV1RefusalCodeINSHADOW)
	if res.Refusal != nil && !strings.Contains(string(res.Refusal.Text), "SHADOW") {
		t.Errorf("the reason is not plain: %q", res.Refusal.Text)
	}
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Errorf("events %d rows %d spent %d: a refused opening wrote something", ev, rows, spent)
	}
}

func TestAHandoffOfNoModeInWhichAMatterIsHandedOffCannotBeOpened(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "r1", "READ", true)
	p := e.signedIn("ops-person")
	refused(t, p.open(ref), contracts.ConsoleActionResultV1RefusalCodeNOTOPENABLE)
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Errorf("events %d rows %d spent %d", ev, rows, spent)
	}
	if l := p.list("ALL"); len(l.Items) != 1 || l.Items[0].State != contracts.ConsoleHandoffListV1ItemsItemStateNOTHANDEDOFF || l.Waiting != 0 {
		t.Errorf("%+v", l)
	}
}

// Wrong role at the enterprise's provider: the groups there give this person no permission to open, so the token says so and the control plane refuses.
func TestAPersonWhoseTokenHoldsNoPermissionToOpenIsRefused(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	res := e.signedIn("ops-no-permission").open(ref)
	refused(t, res, contracts.ConsoleActionResultV1RefusalCodeNOTPERMITTED)
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Errorf("events %d rows %d spent %d", ev, rows, spent)
	}
}

// A token the provider binds to a different action, tenant or time is no token for this one (A2021).
func TestATokenForAnotherActionTenantOrTimeOpensNothing(t *testing.T) {
	cases := map[string]struct {
		mutate func(map[string]any)
		want   contracts.ConsoleActionResultV1RefusalCode
	}{
		"another handoff": {func(c map[string]any) { c["action_hash"] = "sha256:" + strings.Repeat("0", 64) }, contracts.ConsoleActionResultV1RefusalCodeSIGNINNOTFORTHIS},
		"another tenant":  {func(c map[string]any) { c["tenant_id"] = "ten_bb" }, contracts.ConsoleActionResultV1RefusalCodeSIGNINNOTFORTHIS},
		"expired": {func(c map[string]any) {
			c["exp"] = clock.System{}.Now().Add(-time.Hour).Unix()
			c["iat"] = clock.System{}.Now().Add(-2 * time.Hour).Unix()
			c["auth_time"] = clock.System{}.Now().Add(-2 * time.Hour).Unix()
		}, contracts.ConsoleActionResultV1RefusalCodeSIGNINENDED},
		"another audience": {func(c map[string]any) { c["aud"] = "approver" }, contracts.ConsoleActionResultV1RefusalCodeSIGNINENDED},
		"too long a life":  {func(c map[string]any) { c["exp"] = clock.System{}.Now().Add(48 * time.Hour).Unix() }, contracts.ConsoleActionResultV1RefusalCodeSIGNINENDED},
		"no once-only id":  {func(c map[string]any) { c["jti"] = "" }, contracts.ConsoleActionResultV1RefusalCodeSIGNINENDED},
	}
	for name, c := range cases {
		e := newE2E(t)
		ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
		e.w.idp.MutateOperator(c.mutate)
		refused(t, e.signedIn("ops-person").open(ref), c.want)
		if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
			t.Errorf("%s: events %d rows %d spent %d", name, ev, rows, spent)
		}
	}
}

// Replay: a token's once-only id is spent in the transaction that opens the handoff, so a second request with the same token is refused, and a handoff is not opened twice by it.
func TestAReplayedTokenIsRefusedAndOpensNothingMore(t *testing.T) {
	e := newE2E(t)
	a := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	b := e.seed.escalated("ten_aa", "w2", "GOVERNED", true)
	e.w.idp.MutateOperator(func(c map[string]any) { c["jti"] = "jti_fixed_for_the_replay_test" })
	p := e.signedIn("ops-person")
	if res := p.open(a); res.Result != contracts.ConsoleActionResultV1ResultOPENED {
		t.Fatalf("%+v", res)
	}
	refused(t, p.open(b), contracts.ConsoleActionResultV1RefusalCodeSIGNINUSED)
	if ev, rows, spent := e.counts("ten_aa"); ev != 1 || rows != 1 || spent != 1 {
		t.Errorf("events %d rows %d spent %d, want 1, 1, 1", ev, rows, spent)
	}
}

// REQ-SEC-004: another tenant's handoff, a handoff that does not exist and a role that has no action all fail without telling which.
func TestAnotherTenantsHandoffAndAMissingOneAreOneAnswerAndNothingIsWritten(t *testing.T) {
	e := newE2E(t)
	e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	other := e.seed.escalated("ten_bb", "x1", "GOVERNED", true)
	p := e.signedIn("ops-person")
	foreign := p.open(other)
	missing := p.open("hof_nothere")
	refused(t, foreign, contracts.ConsoleActionResultV1RefusalCodeNOTAVAILABLE)
	refused(t, missing, contracts.ConsoleActionResultV1RefusalCodeNOTAVAILABLE)
	if foreign.Refusal.Text != missing.Refusal.Text {
		t.Error("a foreign handoff and a missing one are told apart")
	}
	for _, tenant := range []string{"ten_aa", "ten_bb"} {
		if ev, rows, _ := e.counts(tenant); ev != 0 || rows != 0 {
			t.Errorf("%s: events %d rows %d", tenant, ev, rows)
		}
	}
	if l := p.list("ALL"); len(l.Items) != 1 {
		t.Errorf("the list holds %d handoffs: another tenant's is visible", len(l.Items))
	}
}

func TestAnAuditorSeesTheListAndCannotStartAnAction(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	a := e.signedIn("audit-person")
	if l := a.list("UNOPENED"); len(l.Items) != 1 || l.Items[0].CanOpen {
		t.Errorf("%+v", l)
	}
	if status, _ := a.post("/console/v1/actions", `{"schema_version":"1.0","kind":"handoff.open","handoff_ref":"`+ref+`"}`); status != 404 {
		t.Errorf("an auditor started an action: %d", status)
	}
	if ev, _, spent := e.counts("ten_aa"); ev != 0 || spent != 0 {
		t.Error("something was written")
	}
	if n := a.waiting(); n == nil || *n != 1 {
		t.Errorf("the auditor's count: %v", n)
	}
}

// Crash at each step: the control plane is down; nothing is recorded, the person is told to try again, and when it is back the same handoff opens once.
func TestAControlPlaneThatIsDownOpensNothingAndTheNextTryOpensItOnce(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	p := e.signedIn("ops-person")
	e.ops.stop()
	res := p.open(ref)
	refused(t, res, contracts.ConsoleActionResultV1RefusalCodeTRYAGAIN)
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Fatalf("events %d rows %d spent %d while the control plane was down", ev, rows, spent)
	}
	e.w.startOps(t)
	if res := p.open(ref); res.Result != contracts.ConsoleActionResultV1ResultOPENED {
		t.Errorf("after: %+v", res)
	}
	if ev, rows, _ := e.counts("ten_aa"); ev != 1 || rows != 1 {
		t.Errorf("events %d rows %d", ev, rows)
	}
}

// Concurrency: two people open the same handoff at the same moment; the Record holds one opening and both are told the same facts.
func TestTwoPeopleOpeningTheSameHandoffAtOnceMakeOneOpening(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	people := []*person{e.signedIn("ops-person"), e.signedIn("ops-other"), e.signedIn("ops-person"), e.signedIn("ops-other")}
	var wg sync.WaitGroup
	out := make([]contracts.ConsoleActionResultV1, len(people))
	for i, p := range people {
		wg.Add(1)
		go func() { defer wg.Done(); out[i] = p.open(ref) }()
	}
	wg.Wait()
	opened := 0
	for _, r := range out {
		switch r.Result {
		case contracts.ConsoleActionResultV1ResultOPENED:
			opened++
		case contracts.ConsoleActionResultV1ResultALREADYOPENED:
		default:
			t.Errorf("%+v", r)
		}
	}
	if opened != 1 {
		t.Errorf("%d people were told they opened it", opened)
	}
	if ev, rows, _ := e.counts("ten_aa"); ev != 1 || rows != 1 {
		t.Errorf("events %d rows %d, want 1, 1", ev, rows)
	}
	times := map[string]bool{}
	for _, r := range out {
		if r.Opened != nil {
			times[string(r.Opened.At)] = true
		}
	}
	if len(times) != 1 {
		t.Errorf("the people were told %d different times", len(times))
	}
}

// The kill switch stops writes to a target; a person may always take a matter over, so opening a handoff still works with it on (HO's route does not read it), and the list says so.
func TestOpeningStillWorksWithTheKillSwitchOn(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	if _, err := e.w.admin.Exec(context.Background(), `UPDATE tenant SET kill_switch = true WHERE tenant_id = 'ten_aa'`); err != nil {
		t.Fatal(err)
	}
	p := e.signedIn("ops-person")
	if l := p.list("UNOPENED"); !l.KillSwitch.On || len(l.Items) != 1 {
		t.Errorf("%+v", l)
	}
	if res := p.open(ref); res.Result != contracts.ConsoleActionResultV1ResultOPENED {
		t.Errorf("%+v", res)
	}
}

// The restart of the console between the start and the completion ends the pending action with the session: the person signs in again, and the token that was never forwarded opens nothing.
func TestARestartOfTheConsoleBetweenStartAndCompleteOpensNothing(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	p := e.signedIn("ops-person")
	status, body := p.post("/console/v1/actions", `{"schema_version":"1.0","kind":"handoff.open","handoff_ref":"`+ref+`"}`)
	if status != 200 {
		t.Fatal(body)
	}
	var begin contracts.ConsoleActionBeginV1
	_ = json.Unmarshal([]byte(body), &begin)
	res, _ := p.c.Get(begin.AuthorizeUrl)
	res.Body.Close()
	back, _ := url.Parse(res.Header.Get("Location"))
	// a second console process on the same port replaces the first
	e.stopConsole()
	e.startConsole()
	status, _ = p.post("/console/v1/actions/complete", `{"schema_version":"1.0","state":"`+back.Query().Get("state")+`","code":"`+back.Query().Get("code")+`"}`)
	if status != 401 && status != 404 {
		t.Errorf("a completion after a restart: %d", status)
	}
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Errorf("events %d rows %d spent %d", ev, rows, spent)
	}
}

// stopConsole stops the console the test started; startConsole starts another on the same address, with no session in it.
func (e *e2e) stopConsole() { e.stop() }

func (e *e2e) startConsole() {
	e.t.Helper()
	a, err := Build(context.Background(), e.w.getenv, clock.System{}, e.w.idp.HTTPClient())
	if err != nil {
		e.t.Fatalf("build: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Serve(ctx) }()
	var once sync.Once
	e.stop = func() { once.Do(func() { cancel(); <-done; a.Close() }) }
	e.t.Cleanup(e.stop)
}
