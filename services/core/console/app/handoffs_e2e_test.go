package app

// UI-08 slice 3 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-TRU-010; INV-03, INV-04, INV-12, INV-17, AGENT-21; A1891, A1905, A2021, A2024, A2043 to A2050): a person opens a handoff in the console, end to end, by
// the ONE mechanism of slice 2. The list is read through the real console_read login; the person's own sign-in token is bound to that exact action and a one-time ID; the control plane's real listener
// verifies it (operator.Standard) and spends the ID in the transaction of HO's once-only store. The tests count what the database holds, because a page that says "Opened" proves nothing (AGENT-21). SYNTHETIC.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
)

type e2e struct {
	stop func()
	t    *testing.T
	w    *world
	seed *seeds
	ops  *opsStack
}

func newE2E(t *testing.T) *e2e {
	t.Helper()
	w := newWorld(t)
	e := &e2e{t: t, w: w, seed: w.seeds(t)}
	e.ops = w.startOps(t)
	e.startConsole()
	return e
}

func openBody(ref string) string { return `{"kind":"handoff.open","handoff_ref":"` + ref + `"}` }

// open walks the whole way a principal's page does and returns the confirmation's answer.
func (b *consoleBrowser) open(ref, person string) (int, contracts.ConsoleActionResultV1, string) {
	b.t.Helper()
	_, cb, status, raw := b.through(openBody(ref), person, true)
	if !strings.HasPrefix(cb, "/handoffs?action=ready&kind=handoff.open") {
		b.t.Fatalf("the callback sent the browser to %q", cb)
	}
	var out contracts.ConsoleActionResultV1
	_ = json.Unmarshal([]byte(raw), &out)
	return status, out, raw
}

func (b *consoleBrowser) get(path string) (int, string) {
	res, body := get(b.t, b.c, b.base+path)
	return res.StatusCode, body
}

func (b *consoleBrowser) list(filter string) contracts.ConsoleHandoffListV1 {
	b.t.Helper()
	status, body := b.get("/console/v1/handoffs?filter=" + filter)
	if status != 200 {
		b.t.Fatalf("list: %d %s", status, body)
	}
	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	var out contracts.ConsoleHandoffListV1
	if err := dec.Decode(&out); err != nil {
		b.t.Fatalf("%v: %s", err, body)
	}
	return out
}

func (b *consoleBrowser) waiting() *int64 {
	b.t.Helper()
	_, body := b.get("/console/v1/session")
	var out contracts.ConsoleSessionV1
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		b.t.Fatal(err)
	}
	return out.HandoffsWaiting
}

func (e *e2e) counts(tenant string) (events, rows, spent int) {
	e.t.Helper()
	return e.w.recorded(e.t, tenant)
}

func applied(t *testing.T, status int, out contracts.ConsoleActionResultV1, raw string) {
	t.Helper()
	if status != 200 || out.Result != contracts.ConsoleActionResultV1ResultAPPLIED || out.Refused != nil {
		t.Fatalf("%d %s", status, raw)
	}
}

func refusedWith(t *testing.T, status int, out contracts.ConsoleActionResultV1, raw string, code contracts.ConsoleActionResultV1RefusedCode) {
	t.Helper()
	if status != 200 || out.Result != contracts.ConsoleActionResultV1ResultREFUSED || out.Refused == nil || out.Refused.Code != code {
		t.Errorf("want a refusal %s, got %d %s", code, status, raw)
	}
}

func TestAPersonOpensAHandoffAndTheRecordHoldsExactlyOneOpening(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	p := e.w.consoleBrowser(t, "ops-person")
	if n := p.waiting(); n == nil || *n != 1 {
		t.Fatalf("the number waiting on the session: %v", n)
	}
	l := p.list("UNOPENED")
	if len(l.Items) != 1 || l.Waiting != 1 || l.Items[0].State != contracts.ConsoleHandoffListV1ItemsItemStateWAITINGTOBEOPENED || !l.Items[0].CanOpen || l.Items[0].Reason == nil ||
		string(l.Items[0].Reason.Text) != "The evidence was too old to act on." || l.Items[0].ActionRef != nil {
		t.Fatalf("%+v", l)
	}
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Fatalf("before: events %d rows %d spent %d: reading and listing opened something", ev, rows, spent)
	}
	status, out, raw := p.open(ref, "ops-person")
	applied(t, status, out, raw)
	if string(out.Kind) != "handoff.open" || !strings.HasPrefix(string(out.Text), "You opened this handoff at ") {
		t.Fatalf("%s", raw)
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
	// the synthetic provider holds one login at a time (the last person who signed in), so each person signs in just before opening
	a := e.w.consoleBrowser(t, "ops-person")
	s1, o1, r1 := a.open(ref, "ops-person")
	applied(t, s1, o1, r1)
	b := e.w.consoleBrowser(t, "ops-other")
	s2, o2, r2 := b.open(ref, "ops-other")
	if s2 != 200 || o2.Result != contracts.ConsoleActionResultV1ResultUNCHANGED || o2.Refused != nil || !strings.Contains(string(o2.Text), "Operator ****sone opened it at ") || !strings.HasSuffix(string(o2.Text), "Nothing was changed.") {
		t.Fatalf("%s", r2)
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

// A2024: a SHADOW item is refused with a reason a person can read, and nothing is written, not even the spending of the one-time ID.
func TestOpeningAShadowHandoffIsRefusedAndWritesNothing(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "s1", "SHADOW", true)
	p := e.w.consoleBrowser(t, "ops-person")
	l := p.list("ALL")
	if len(l.Items) != 1 || l.Items[0].State != contracts.ConsoleHandoffListV1ItemsItemStateWOULDHAVESHADOW || l.Items[0].CanOpen || l.Waiting != 0 {
		t.Fatalf("%+v", l)
	}
	status, out, raw := p.open(ref, "ops-person") // a crafted request: the page never offers it
	refusedWith(t, status, out, raw, contracts.ConsoleActionResultV1RefusedCodeHANDOFFINSHADOW)
	if out.Refused != nil && !strings.Contains(string(out.Refused.Text), "SHADOW") {
		t.Errorf("the reason is not plain: %q", out.Refused.Text)
	}
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Errorf("events %d rows %d spent %d: a refused opening wrote something", ev, rows, spent)
	}
}

func TestAHandoffOfNoModeInWhichAMatterIsHandedOffCannotBeOpened(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "r1", "READ", true)
	p := e.w.consoleBrowser(t, "ops-person")
	status, out, raw := p.open(ref, "ops-person")
	refusedWith(t, status, out, raw, contracts.ConsoleActionResultV1RefusedCodeHANDOFFNOTOPENABLE)
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Errorf("events %d rows %d spent %d", ev, rows, spent)
	}
	if l := p.list("ALL"); len(l.Items) != 1 || l.Items[0].State != contracts.ConsoleHandoffListV1ItemsItemStateNOTHANDEDOFF || l.Waiting != 0 {
		t.Errorf("%+v", l)
	}
}

// REQ-SEC-004: another tenant's handoff and a missing one are one answer, and nothing is written for either tenant.
func TestAnotherTenantsHandoffAndAMissingOneAreOneAnswerAndNothingIsWritten(t *testing.T) {
	e := newE2E(t)
	e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	other := e.seed.escalated("ten_bb", "x1", "GOVERNED", true)
	p := e.w.consoleBrowser(t, "ops-person")
	s1, foreign, r1 := p.open(other, "ops-person")
	s2, missing, r2 := p.open("hof_nothere", "ops-person")
	refusedWith(t, s1, foreign, r1, contracts.ConsoleActionResultV1RefusedCodeNOTFOUND)
	refusedWith(t, s2, missing, r2, contracts.ConsoleActionResultV1RefusedCodeNOTFOUND)
	if foreign.Refused != nil && missing.Refused != nil && foreign.Refused.Text != missing.Refused.Text {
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
	a := e.w.consoleBrowser(t, "audit-person")
	if l := a.list("UNOPENED"); len(l.Items) != 1 || l.Items[0].CanOpen {
		t.Errorf("%+v", l)
	}
	if status, _ := a.post("/console/v1/actions", openBody(ref)); status != 404 {
		t.Errorf("an auditor started an action: %d", status)
	}
	if ev, _, spent := e.counts("ten_aa"); ev != 0 || spent != 0 {
		t.Error("something was written")
	}
	if n := a.waiting(); n == nil || *n != 1 {
		t.Errorf("the auditor's count: %v", n)
	}
}

// handoffToken is the operator token the provider signs for one person and one handoff, as a sign-in at the provider would give it: the hash is the one trust/operator.OpenActionHash recomputes. mutate
// changes the claims before they are signed.
func (w *world) handoffToken(t *testing.T, person, tenant, ref string, mutate func(map[string]any)) string {
	t.Helper()
	id, err := operatoraction.NewOneTimeID(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a, err := operatoraction.New(operatoraction.HandoffOpen, tenant, id, operatoraction.HandoffOpenParams(ref))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := w.idp.Person(person)
	if !ok {
		t.Fatalf("no person %s", person)
	}
	w.idp.MutateOperator(mutate)
	defer w.idp.MutateOperator(nil)
	return w.idp.OperatorTokenFor(p, a.Hash())
}

func (s *opsStack) openDirect(tenant, ref, token string) (int, string) {
	return s.direct("POST", "/v1/ops/tenants/"+tenant+"/handoffs/"+ref+"/open", "", map[string]string{"Authorization": "Bearer " + token})
}

// What the control plane refuses whatever the console does: a token for another handoff, another tenant, another audience, a time that has gone, a person whose groups give no permission, a replay, and a
// certificate alone. Each writes nothing; a replay writes nothing more.
func TestTheControlPlaneRefusesATokenThatIsNotThisPersonsForThisHandoffAndWritesNothing(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	other := e.seed.escalated("ten_aa", "w2", "GOVERNED", true)
	e.w.idp.AddPerson("stranger2", idptest2("usr_strang", []string{"everyone"}, 5e9))
	for name, c := range map[string]struct {
		person string
		ref    string // the handoff the token is for
		mut    func(map[string]any)
		want   int
		code   string
	}{
		"a token for another handoff": {"ops-person", other, nil, 403, "TOKEN_NOT_FOR_REQUEST"},
		"a person of no mapped group": {"stranger2", ref, nil, 403, "NOT_PERMITTED"},
		"another tenant's token":      {"ops-person", ref, func(c map[string]any) { c["tenant_id"] = "ten_bb" }, 403, "TOKEN_NOT_FOR_REQUEST"},
		"another audience":            {"ops-person", ref, func(c map[string]any) { c["aud"] = "approver" }, 401, "not_authenticated"},
		"a time that has gone":        {"ops-person", ref, func(c map[string]any) { c["exp"] = int64(1) }, 401, "not_authenticated"},
	} {
		tok := e.w.handoffToken(t, c.person, "ten_aa", c.ref, c.mut)
		code, body := e.ops.openDirect("ten_aa", ref, tok)
		if code != c.want || !strings.Contains(body, c.code) {
			t.Errorf("%s: %d %s, want %d %s", name, code, body, c.want, c.code)
		}
	}
	if code, body := e.ops.direct("POST", "/v1/ops/tenants/ten_aa/handoffs/"+ref+"/open", "", nil); code != 401 {
		t.Errorf("a certificate alone: %d %s", code, body)
	}
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Fatalf("after the refusals: events %d rows %d spent %d", ev, rows, spent)
	}
	tok := e.w.handoffToken(t, "ops-person", "ten_aa", ref, nil)
	if code, body := e.ops.openDirect("ten_aa", ref, tok); code != 200 {
		t.Fatalf("the good one: %d %s", code, body)
	}
	code, body := e.ops.openDirect("ten_aa", ref, tok)
	if code != 409 || !strings.Contains(body, "TOKEN_REPLAYED") {
		t.Errorf("the replay: %d %s", code, body)
	}
	if ev, rows, spent := e.counts("ten_aa"); ev != 1 || rows != 1 || spent != 1 {
		t.Errorf("after the replay: events %d rows %d spent %d, want 1, 1, 1", ev, rows, spent)
	}
}

// Crash at each step: the control plane is down at the confirmation; nothing is recorded, the person is told it could not be confirmed, nothing is resent, and a new action opens the handoff once.
func TestAControlPlaneThatIsDownOpensNothingAndANewActionOpensItOnce(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	p := e.w.consoleBrowser(t, "ops-person")
	e.ops.stop()
	_, cb, status, _ := p.through(openBody(ref), "ops-person")
	if !strings.Contains(cb, "action=ready") || status != 503 {
		t.Fatalf("callback %q, confirmation %d", cb, status)
	}
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Fatalf("events %d rows %d spent %d while the control plane was down", ev, rows, spent)
	}
	if status, _ := p.post("/console/v1/actions/confirm", ""); status != 404 {
		t.Errorf("a second confirmation: %d", status)
	}
	e.ops = e.w.startOps(t)
	s, out, raw := p.open(ref, "ops-person")
	applied(t, s, out, raw)
	if ev, rows, _ := e.counts("ten_aa"); ev != 1 || rows != 1 {
		t.Errorf("events %d rows %d", ev, rows)
	}
}

// Concurrency: four people open the same handoff at the same moment; the Record holds one opening and exactly one is told they opened it.
func TestFourPeopleOpeningTheSameHandoffAtOnceMakeOneOpening(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	people := []string{"ops-person", "ops-other", "ops-person", "ops-other"}
	browsers := make([]*consoleBrowser, len(people))
	for i, who := range people {
		browsers[i] = e.w.consoleBrowser(t, who)
		if cb := browsers[i].toTheCallback(openBody(ref), who); !strings.Contains(cb, "action=ready") {
			t.Fatalf("callback %q", cb)
		}
	}
	var wg sync.WaitGroup
	raws := make([]string, len(people))
	for i := range browsers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, raws[i] = browsers[i].post("/console/v1/actions/confirm", "")
		}()
	}
	wg.Wait()
	first, unchanged := 0, 0
	for _, raw := range raws {
		var out contracts.ConsoleActionResultV1
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatalf("%v %s", err, raw)
		}
		switch out.Result {
		case contracts.ConsoleActionResultV1ResultAPPLIED:
			first++
		case contracts.ConsoleActionResultV1ResultUNCHANGED:
			unchanged++
		default:
			t.Errorf("%s", raw)
		}
	}
	if first != 1 || unchanged != len(people)-1 {
		t.Errorf("%d people were told they opened it, %d that it was already open", first, unchanged)
	}
	if ev, rows, _ := e.counts("ten_aa"); ev != 1 || rows != 1 {
		t.Errorf("events %d rows %d, want 1, 1", ev, rows)
	}
}

// The kill switch stops writes to a target; a person may always take a matter over, so opening still works with it on.
func TestOpeningStillWorksWithTheKillSwitchOn(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	if _, err := e.w.admin.Exec(context.Background(), `UPDATE tenant SET kill_switch = true WHERE tenant_id = 'ten_aa'`); err != nil {
		t.Fatal(err)
	}
	p := e.w.consoleBrowser(t, "ops-person")
	if l := p.list("UNOPENED"); !l.KillSwitch.On || len(l.Items) != 1 {
		t.Errorf("%+v", l)
	}
	s, out, raw := p.open(ref, "ops-person")
	applied(t, s, out, raw)
}

// The restart of the console between the provider's return and the confirmation ends the pending action with the session: the person signs in again, and the token that was never sent opens nothing.
func TestARestartOfTheConsoleBetweenTheReturnAndTheConfirmationOpensNothing(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	p := e.w.consoleBrowser(t, "ops-person")
	if cb := p.toTheCallback(openBody(ref), "ops-person"); !strings.Contains(cb, "action=ready") {
		t.Fatalf("callback %q", cb)
	}
	e.stop()
	e.startConsole()
	if status, _ := p.post("/console/v1/actions/confirm", ""); status != 401 && status != 404 {
		t.Errorf("a confirmation after a restart: %d", status)
	}
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Errorf("events %d rows %d spent %d", ev, rows, spent)
	}
}

// startConsole starts the console the test is about; stop stops it.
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

// A2138.2 applies to every action, the opening of a handoff included: the signed login time must be fresh and the token must name only allowed factors with at least one possession factor. A stale
// login, a token with no amr and a wrong factor are each refused; nothing is written (no opening, no HANDOFF_OPENED, the one-time ID not spent); a fresh three-part token opens once.
func TestAnOpeningNeedsAFreshThreePartSignInAndAFailedOneWritesNothing(t *testing.T) {
	e := newE2E(t)
	ref := e.seed.escalated("ten_aa", "w1", "GOVERNED", true)
	for _, who := range []string{"stale-ops", "no-amr-ops", "wrong-amr-ops"} {
		b := e.w.consoleBrowser(t, who)
		_, cb, _, raw := b.through(openBody(ref), who, true)
		if strings.Contains(cb, "action=ready") || raw != "" {
			t.Errorf("%s: the sign-in was accepted for an opening: %q %s", who, cb, raw)
		}
		if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
			t.Errorf("%s: events %d rows %d spent %d after a refused sign-in", who, ev, rows, spent)
		}
	}
	// a freshness the client supplies is no freshness: a body that names one is not a request
	b := e.w.consoleBrowser(t, "stale-ops")
	for _, extra := range []string{`,"fresh":true`, `,"fresh_login":true`, `,"auth_time":1`, `,"amr":["hwk"]`} {
		if code, out := b.post("/console/v1/actions", `{"kind":"handoff.open","handoff_ref":"`+ref+`"`+extra+`}`); code == 200 {
			t.Errorf("%s: a client-supplied freshness was taken: %s", extra, out)
		}
	}
	if ev, rows, spent := e.counts("ten_aa"); ev != 0 || rows != 0 || spent != 0 {
		t.Errorf("events %d rows %d spent %d", ev, rows, spent)
	}
	ok := e.w.consoleBrowser(t, "ops-person")
	status, out, raw := ok.open(ref, "ops-person")
	applied(t, status, out, raw)
	if ev, rows, spent := e.counts("ten_aa"); ev != 1 || rows != 1 || spent != 1 {
		t.Errorf("after the fresh three-part sign-in: events %d rows %d spent %d, want 1, 1, 1", ev, rows, spent)
	}
}

// toTheCallback walks an action as far as the provider's return, signing the person in at the picker when the provider asks for a fresh login, and answers where the callback sent the browser.
func (b *consoleBrowser) toTheCallback(body, person string) string {
	b.t.Helper()
	_, cb, _, _ := b.through(body, person, false)
	return cb
}
