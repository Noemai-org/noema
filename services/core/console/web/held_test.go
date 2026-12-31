package web_test

// UI-08, the control on a held action (REQ-UI-003, REQ-TRU-017, REQ-TRU-007; INV-03, INV-04, INV-07, INV-12, INV-17, AGENT-08, AGENT-13, AGENT-16; the Steward's O9 of docs#485; A2381). The core's account of a
// hold and its answer to a decision are fakes here (the core's own route is a separate pull request); what is tested is what the console does with them: it computes no permission of the page's, offers no
// override on an action whose result is unknown, takes the person only from the session, refuses a reason that is empty, too long or holds a digit run, binds the decision to the version the person was shown,
// sends one decision once, and says only what the core said. All values are SYNTHETIC.

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
	"github.com/Noemai-org/noema/services/core/console/web"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const heldMap = `{"groups":{"noema-ops":"ops","noema-holders":"ops","noema-deciders":"ops","noema-approvers":"approver","noema-audit":"audit"},` +
	`"permissions":{"noema-holders":["held.override","held.decide"],"noema-deciders":["held.decide"]}}`

const heldVersion = "hv_0123456789abcdefABCDEF"

type fakeHeld struct {
	mu    sync.Mutex
	facts map[string]web.HeldFacts
	err   error
	seen  []string

	decisions []web.HeldDecision
	answer    web.HeldAnswer
	decideErr error
	block     chan struct{}
	entered   chan struct{}
}

func (f *fakeHeld) Held(_ context.Context, ref string) (web.HeldFacts, time.Time, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, ref)
	if f.err != nil {
		return web.HeldFacts{}, time.Time{}, false, f.err
	}
	h, ok := f.facts[ref]
	return h, t0, ok, nil
}

func (f *fakeHeld) Decide(_ context.Context, d web.HeldDecision) (web.HeldAnswer, error) {
	f.mu.Lock()
	f.decisions = append(f.decisions, d)
	block, entered, answer, err := f.block, f.entered, f.answer, f.decideErr
	f.mu.Unlock()
	if entered != nil {
		entered <- struct{}{}
	}
	if block != nil {
		<-block
	}
	return answer, err
}

func (f *fakeHeld) calls() []web.HeldDecision {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]web.HeldDecision(nil), f.decisions...)
}

func overridable() web.HeldFacts {
	return web.HeldFacts{Ref: "inv_hold1", Version: heldVersion, State: "NOT_SENT", ActionText: "Move a bounded amount between two of the enterprise's own accounts", Target: "••••1234",
		HoldReason: "The balance read is older than the freshness limit.", Evidence: []web.HeldEvidence{{Label: "Latest balance read", Value: "••••1234"}},
		Controls: []web.HeldControl{{Kind: "OVERRIDE", Enabled: true}, {Kind: "REFUSE", Enabled: true}}}
}

func unknownHold() web.HeldFacts {
	h := overridable()
	h.Ref, h.State, h.HoldReason, h.Advice = "inv_hold2", "SENT_RESULT_UNKNOWN", "The write may have reached the target and the answer was not read.", "Do not send this action again until its result is known."
	h.Controls = []web.HeldControl{{Kind: "RECHECK", Enabled: true}, {Kind: "RECORD_OUTCOME", Enabled: true}}
	return h
}

func heldRig(t *testing.T, f *fakeHeld, max int) *rig {
	t.Helper()
	ac := &fakeAC{}
	r := newRigWith(t, rigOpts{mutate: func(c *web.Config) {
		am, err := access.Load(strings.NewReader(heldMap))
		if err != nil {
			t.Fatal(err)
		}
		c.Access = am
		c.Approvals, c.ActionItems, c.Labels, c.ActionScanMax = ac, ac, packetLabels, 100
		c.Held, c.HeldDecider, c.HeldReasonMax = f, f, max
	}})
	for name, p := range map[string]idptest.Person{
		"holder":   {Subject: "usr_holdr1", Groups: []string{"noema-holders"}},
		"decider":  {Subject: "usr_decid1", Groups: []string{"noema-deciders"}},
		"plain":    {Subject: "usr_plain1", Groups: []string{"noema-ops"}},
		"approver": {Subject: "usr_appr01", Groups: []string{"noema-approvers"}},
		"auditor":  {Subject: "usr_audit1", Groups: []string{"noema-audit"}},
	} {
		p.AuthAgo, p.AMR = 30*time.Second, []string{"pwd", "hwk"}
		r.idp.AddPerson(name, p)
	}
	return r
}

func newHeld() *fakeHeld {
	return &fakeHeld{facts: map[string]web.HeldFacts{"inv_hold1": overridable(), "inv_hold2": unknownHold()}, answer: web.HeldAnswer{Recorded: true, Text: "Your decision is recorded."}}
}

func holdOf(t *testing.T, b *browser, ref string) contracts.ConsoleHeldActionV1 {
	t.Helper()
	res := b.get("/console/v1/actions/" + ref + "/hold")
	if res.StatusCode != 200 {
		t.Fatalf("the hold answered %d %s", res.StatusCode, res.Body)
	}
	var v contracts.ConsoleHeldActionV1
	if err := json.Unmarshal([]byte(res.Body), &v); err != nil {
		t.Fatalf("not console-held-action.v1: %v\n%s", err, res.Body)
	}
	return v
}

func decide(b *browser, ref, body string) *resp {
	return b.post("/console/v1/actions/"+ref+"/hold", body)
}

func body(kind, reason string) string {
	b, _ := json.Marshal(map[string]any{"schema_version": "1.0", "hold_version": heldVersion, "decision": kind, "reason": nilIfEmpty(reason), "observed": nil})
	return string(b)
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func TestTheHeldViewIsTheCoresAccountWithTheControlsItOffers(t *testing.T) { // O9: Override and Refuse on every held action
	r := heldRig(t, newHeld(), 300)
	b := r.browser()
	b.signIn("holder")
	v := holdOf(t, b, "inv_hold1")
	if v.ExecutionState != contracts.ConsoleHeldActionV1ExecutionStateNOTSENT || v.HoldVersion != heldVersion || v.ActionText == "" || v.HoldReason == nil || len(v.Evidence) != 1 || v.TargetMasked == nil {
		t.Fatalf("the view: %+v", v)
	}
	if len(v.Controls) != 2 || v.Controls[0].Kind != contracts.ConsoleHeldActionV1ControlsItemKindOVERRIDE || !v.Controls[0].Enabled || v.Controls[1].Kind != contracts.ConsoleHeldActionV1ControlsItemKindREFUSE || !v.Controls[1].Enabled {
		t.Errorf("the controls: %+v", v.Controls)
	}
}

func TestAnOverrideThePersonMayNotMakeIsShownDisabledWithTheReasonTheBackendGives(t *testing.T) { // O9: disabled with the reason; A2022 permission
	r := heldRig(t, newHeld(), 300)
	for person, want := range map[string]struct{ override, refuse bool }{"decider": {false, true}, "plain": {false, false}} {
		b := r.browser()
		b.signIn(person)
		v := holdOf(t, b, "inv_hold1")
		got := map[contracts.ConsoleHeldActionV1ControlsItemKind]contracts.ConsoleHeldActionV1ControlsItem{}
		for _, c := range v.Controls {
			got[c.Kind] = c
			if !c.Enabled && (c.DisabledReason == nil || *c.DisabledReason == "") {
				t.Errorf("%s: a disabled control with no reason: %+v", person, c)
			}
		}
		if got[contracts.ConsoleHeldActionV1ControlsItemKindOVERRIDE].Enabled != want.override || got[contracts.ConsoleHeldActionV1ControlsItemKindREFUSE].Enabled != want.refuse {
			t.Errorf("%s: %+v", person, v.Controls)
		}
	}
}

func TestACoreThatSaysOverrideIsNotAllowedIsShownDisabledWithItsReason(t *testing.T) {
	f := newHeld()
	h := overridable()
	h.Controls = []web.HeldControl{{Kind: "OVERRIDE", Enabled: false, DisabledReason: "This action is prohibited, so an override is not available."}, {Kind: "REFUSE", Enabled: true}}
	f.facts["inv_hold1"] = h
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	v := holdOf(t, b, "inv_hold1")
	if v.Controls[0].Enabled || v.Controls[0].DisabledReason == nil || *v.Controls[0].DisabledReason != "This action is prohibited, so an override is not available." {
		t.Errorf("%+v", v.Controls[0])
	}
}

func TestAnUnknownResultOffersARecheckAndARecordedOutcomeAndNeverAnOverrideEvenIfTheCoreSaysSo(t *testing.T) { // O9, INV-07: no execute path
	f := newHeld()
	h := unknownHold()
	h.Controls = []web.HeldControl{{Kind: "OVERRIDE", Enabled: true}, {Kind: "REFUSE", Enabled: true}, {Kind: "RECHECK", Enabled: true}, {Kind: "RECORD_OUTCOME", Enabled: true}}
	f.facts["inv_hold2"] = h
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	v := holdOf(t, b, "inv_hold2")
	if len(v.Controls) != 2 || v.Controls[0].Kind != contracts.ConsoleHeldActionV1ControlsItemKindRECHECK || v.Controls[1].Kind != contracts.ConsoleHeldActionV1ControlsItemKindRECORDOUTCOME {
		t.Fatalf("%+v", v.Controls)
	}
	if v.Advice == nil || !strings.Contains(string(*v.Advice), "Do not send") {
		t.Errorf("advice: %v", v.Advice)
	}
	if res := decide(b, "inv_hold2", body("OVERRIDE", "Go ahead.")); !strings.Contains(res.Body, `"NOT_ALLOWED"`) || len(f.calls()) != 0 {
		t.Errorf("an override of an unknown result reached the core: %d %s", res.StatusCode, res.Body)
	}
	if res := decide(b, "inv_hold2", body("REFUSE", "No.")); !strings.Contains(res.Body, `"NOT_ALLOWED"`) || len(f.calls()) != 0 {
		t.Errorf("a refusal of an unknown result reached the core: %s", res.Body)
	}
}

func TestAHoldIsSeenOnlyByAnOperatorOfTheTenantAndEveryOtherAnswerIsOne(t *testing.T) {
	f := newHeld()
	r := heldRig(t, f, 300)
	for _, person := range []string{"approver", "auditor"} {
		b := r.browser()
		b.signIn(person)
		if res := b.get("/console/v1/actions/inv_hold1/hold"); res.StatusCode != 404 {
			t.Errorf("%s: %d", person, res.StatusCode)
		}
		if res := decide(b, "inv_hold1", body("REFUSE", "No.")); res.StatusCode != 404 || len(f.calls()) != 0 {
			t.Errorf("%s: %d", person, res.StatusCode)
		}
	}
	b := r.browser()
	if res := b.get("/console/v1/actions/inv_hold1/hold"); res.StatusCode != 401 {
		t.Errorf("no session: %d", res.StatusCode)
	}
	b.signIn("holder")
	for _, ref := range []string{"inv_nothing", "inv_a/../b", "x"} {
		if res := b.get("/console/v1/actions/" + ref + "/hold"); res.StatusCode != 404 {
			t.Errorf("%s: %d", ref, res.StatusCode)
		}
	}
}

func TestWithoutTheHeldSourceTheRoutesAreTheOneNotFound(t *testing.T) { // AGENT-16: nothing is guessed
	ac := &fakeAC{}
	r := newRigWith(t, rigOpts{mutate: func(c *web.Config) { c.Approvals, c.ActionItems, c.Labels, c.ActionScanMax = ac, ac, packetLabels, 100 }})
	b := r.browser()
	b.signIn("ops-person")
	if res := b.get("/console/v1/actions/inv_hold1/hold"); res.StatusCode != 404 {
		t.Errorf("%d", res.StatusCode)
	}
	if res := decide(b, "inv_hold1", body("REFUSE", "No.")); res.StatusCode != 404 {
		t.Errorf("%d", res.StatusCode)
	}
}

func TestTheConfigurationRefusesAHeldSourceWithoutADeciderAndABoundThatIsNotSet(t *testing.T) { // AGENT-16: no default
	f := newHeld()
	for name, mut := range map[string]func(*web.Config){
		"no decider":     func(c *web.Config) { c.HeldDecider = nil },
		"bound unset":    func(c *web.Config) { c.HeldReasonMax = 0 },
		"bound negative": func(c *web.Config) { c.HeldReasonMax = -1 },
		"decider only":   func(c *web.Config) { c.Held = nil },
	} {
		ac := &fakeAC{}
		var got error
		newRigWith(t, rigOpts{newErr: &got, mutate: func(c *web.Config) {
			c.Approvals, c.ActionItems, c.Labels, c.ActionScanMax = ac, ac, packetLabels, 100
			c.Held, c.HeldDecider, c.HeldReasonMax = f, f, 300
			mut(c)
		}})
		if got == nil {
			t.Errorf("%s: the console started", name)
		}
	}
}

func TestADecisionIsSentOnceWithThePersonFromTheSessionAndTheVersionTheyWereShown(t *testing.T) { // INV-12, INV-17, O9 exact-bound
	f := newHeld()
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	res := decide(b, "inv_hold1", body("OVERRIDE", "I read the balance by hand and it is current."))
	if res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	var out contracts.ConsoleHeldResultV1
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil || out.Result != contracts.ConsoleHeldResultV1ResultRECORDED || out.Code != nil || out.Text != "Your decision is recorded." {
		t.Fatalf("%v %s", err, res.Body)
	}
	c := f.calls()
	if len(c) != 1 || c[0].Ref != "inv_hold1" || c[0].Version != heldVersion || c[0].Kind != "OVERRIDE" || c[0].Reason != "I read the balance by hand and it is current." || c[0].Subject != "usr_holdr1" {
		t.Errorf("the core was sent %+v", c)
	}
}

func TestADecisionThatNamesATenantAPersonOrAnAllowedFlagIsRefusedBeforeTheCore(t *testing.T) { // INV-12: a claim in a request is nothing
	f := newHeld()
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	for _, extra := range []string{`"allowed":true`, `"tenant_id":"ten_other1"`, `"operator":"usr_x"`, `"override_allowed":true`} {
		raw := strings.TrimSuffix(body("OVERRIDE", "Checked."), "}") + "," + extra + "}"
		if res := decide(b, "inv_hold1", raw); res.StatusCode == 200 {
			t.Errorf("%s was accepted: %s", extra, res.Body)
		}
	}
	for _, raw := range []string{"", "{}", "[]", `{"schema_version":"2.0","hold_version":"` + heldVersion + `","decision":"OVERRIDE","reason":"x","observed":null}`, `{"schema_version":"1.0","hold_version":"short","decision":"OVERRIDE","reason":"x","observed":null}`,
		strings.Replace(body("OVERRIDE", "x"), "OVERRIDE", "RELEASE", 1)} {
		if res := decide(b, "inv_hold1", raw); res.StatusCode == 200 {
			t.Errorf("%q was accepted", raw)
		}
	}
	if len(f.calls()) != 0 {
		t.Errorf("the core was reached: %+v", f.calls())
	}
}

func TestAReasonThatIsEmptyTooLongOrHoldsADigitRunIsRefusedBeforeTheCore(t *testing.T) { // O9 mandatory reason; AGENT-13; AGENT-16
	f := newHeld()
	r := heldRig(t, f, 40)
	b := r.browser()
	b.signIn("holder")
	for name, reason := range map[string]string{"blank": "   \t ", "too long": strings.Repeat("a", 41), "control": "bad\x00text"} {
		raw := `{"schema_version":"1.0","hold_version":"` + heldVersion + `","decision":"REFUSE","reason":` + jsonString(reason) + `,"observed":null}`
		res := decide(b, "inv_hold1", raw)
		if res.StatusCode != 200 || !strings.Contains(res.Body, `"REASON_REFUSED"`) {
			t.Errorf("%s: %d %s", name, res.StatusCode, res.Body)
		}
	}
	// O9 (31 Dec 2026): a run of digits in the operator's words is no longer refused by the page: the ops store masks it before the words reach the Record, and the hash is of the words as typed
	for name, reason := range map[string]string{"digits": "Account 1234 5678 9 is current.", "newline run": "12\n34\n56\n78\n9"} {
		if res := decide(b, "inv_hold1", body("REFUSE", reason)); !strings.Contains(res.Body, `"RECORDED"`) {
			t.Errorf("%s: %d %s", name, res.StatusCode, res.Body)
		}
		calls := f.calls()
		if got := calls[len(calls)-1].Reason; got != reason {
			t.Errorf("%s: the words reached the decider as %q, want the words as typed", name, got)
		}
	}
	if res := decide(b, "inv_hold1", `{"schema_version":"1.0","hold_version":"`+heldVersion+`","decision":"REFUSE","reason":null,"observed":null}`); res.StatusCode == 200 {
		t.Errorf("a missing reason: %s", res.Body)
	}
	if res := decide(b, "inv_hold1", body("REFUSE", strings.Repeat("a", 40))); !strings.Contains(res.Body, `"RECORDED"`) {
		t.Errorf("a reason at the bound: %s", res.Body)
	}
	if len(f.calls()) != 1 {
		t.Errorf("the core was reached %d times", len(f.calls()))
	}
}

func jsonString(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestADecisionForAVersionThatIsNotTheCurrentOneIsVoid(t *testing.T) { // O4, O9: void if the state changed
	f := newHeld()
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	raw := strings.Replace(body("OVERRIDE", "Checked."), heldVersion, "hv_ffffffffffffffffffff", 1)
	if res := decide(b, "inv_hold1", raw); !strings.Contains(res.Body, `"STATE_CHANGED"`) || len(f.calls()) != 0 {
		t.Errorf("%s", res.Body)
	}
}

func TestADecisionTheControlsDoNotOfferOrThePersonMayNotMakeIsRefusedBeforeTheCore(t *testing.T) {
	f := newHeld()
	h := overridable()
	h.Controls = []web.HeldControl{{Kind: "OVERRIDE", Enabled: false, DisabledReason: "This action is prohibited."}, {Kind: "REFUSE", Enabled: true}}
	f.facts["inv_hold1"] = h
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	if res := decide(b, "inv_hold1", body("OVERRIDE", "Checked.")); !strings.Contains(res.Body, `"NOT_ALLOWED"`) || !strings.Contains(res.Body, "This action is prohibited.") {
		t.Errorf("a disabled override: %s", res.Body)
	}
	if res := decide(b, "inv_hold1", `{"schema_version":"1.0","hold_version":"`+heldVersion+`","decision":"RECHECK","reason":null,"observed":null}`); !strings.Contains(res.Body, `"NOT_ALLOWED"`) {
		t.Errorf("a re-check of a hold whose result is known: %s", res.Body)
	}
	b2 := r.browser()
	b2.signIn("plain")
	if res := decide(b2, "inv_hold1", body("REFUSE", "No.")); !strings.Contains(res.Body, `"NOT_PERMITTED"`) {
		t.Errorf("a person with no permission: %s", res.Body)
	}
	b3 := r.browser()
	b3.signIn("decider")
	f.facts["inv_hold1"] = overridable()
	if res := decide(b3, "inv_hold1", body("OVERRIDE", "Checked.")); !strings.Contains(res.Body, `"NOT_PERMITTED"`) {
		t.Errorf("an override by a person without the override permission: %s", res.Body)
	}
	if len(f.calls()) != 0 {
		t.Errorf("the core was reached: %+v", f.calls())
	}
}

func TestAnUnknownResultTakesARecheckWithNoReasonAndARecordedOutcomeWithWhatWasSeen(t *testing.T) { // O9, INV-04: an operator note is evidence, not a verdict
	f := newHeld()
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	if res := decide(b, "inv_hold2", `{"schema_version":"1.0","hold_version":"`+heldVersion+`","decision":"RECHECK","reason":null,"observed":null}`); !strings.Contains(res.Body, `"RECORDED"`) {
		t.Fatalf("%s", res.Body)
	}
	if res := decide(b, "inv_hold2", `{"schema_version":"1.0","hold_version":"`+heldVersion+`","decision":"RECHECK","reason":"Look again.","observed":null}`); res.StatusCode == 200 {
		t.Errorf("a re-check with a reason: %s", res.Body)
	}
	if res := decide(b, "inv_hold2", body("RECORD_OUTCOME", "The target's statement shows the change.")); res.StatusCode == 200 {
		t.Errorf("a recorded outcome that says nothing was seen: %s", res.Body)
	}
	raw := `{"schema_version":"1.0","hold_version":"` + heldVersion + `","decision":"RECORD_OUTCOME","reason":"The target's statement shows the change.","observed":"HAPPENED"}`
	if res := decide(b, "inv_hold2", raw); !strings.Contains(res.Body, `"RECORDED"`) {
		t.Fatalf("%s", res.Body)
	}
	c := f.calls()
	if len(c) != 2 || c[0].Kind != "RECHECK" || c[0].Reason != "" || c[1].Kind != "RECORD_OUTCOME" || c[1].Observed != "HAPPENED" {
		t.Errorf("%+v", c)
	}
}

func TestTwoSubmissionsAtOnceReachTheCoreOnce(t *testing.T) { // double-click: once only (INV-17, AGENT-08)
	f := newHeld()
	f.block, f.entered = make(chan struct{}), make(chan struct{}, 4)
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	csrf := b.csrf()
	post := func() *resp {
		return b.do("POST", "/console/v1/actions/inv_hold1/hold", map[string]string{"X-Noema-CSRF": csrf, "Origin": r.srv.URL, "Content-Type": "application/json", "Sec-Fetch-Site": "same-origin"}, body("OVERRIDE", "Checked."))
	}
	first := make(chan *resp, 1)
	go func() { first <- post() }()
	<-f.entered
	second := post()
	if !strings.Contains(second.Body, `"ALREADY_DECIDED"`) {
		t.Errorf("the second: %s", second.Body)
	}
	close(f.block)
	if res := <-first; !strings.Contains(res.Body, `"RECORDED"`) {
		t.Errorf("the first: %s", res.Body)
	}
	if n := len(f.calls()); n != 1 {
		t.Errorf("the core was sent %d decisions", n)
	}
}

func TestACoreThatCannotBeReadIsNeverAskedAgainAndSaysItCouldNotConfirm(t *testing.T) { // INV-07, AGENT-07, AGENT-08
	f := newHeld()
	f.decideErr = context.DeadlineExceeded
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	if res := decide(b, "inv_hold1", body("OVERRIDE", "Checked.")); res.StatusCode != 503 || strings.Contains(res.Body, "RECORDED") {
		t.Errorf("%d %s", res.StatusCode, res.Body)
	}
	if n := len(f.calls()); n != 1 {
		t.Errorf("the core was sent %d decisions", n)
	}
}

func TestTheCoresOwnRefusalIsShownInItsWordsAndNeverAsRecorded(t *testing.T) {
	f := newHeld()
	f.answer = web.HeldAnswer{Recorded: false, Code: "HOLD_EXPIRED", Text: "The hold ran out before your decision arrived."}
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	res := decide(b, "inv_hold1", body("OVERRIDE", "Checked."))
	var out contracts.ConsoleHeldResultV1
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil || out.Result != contracts.ConsoleHeldResultV1ResultREFUSED || out.Code == nil || *out.Code != contracts.ConsoleHeldResultV1CodeHOLDEXPIRED || out.Text != "The hold ran out before your decision arrived." {
		t.Errorf("%v %s", err, res.Body)
	}
	f.answer = web.HeldAnswer{Recorded: false, Code: "SOMETHING_NEW", Text: "x"} // a code no one defined is not passed on
	if res := decide(b, "inv_hold1", body("REFUSE", "No.")); res.StatusCode == 200 && !strings.Contains(res.Body, `"UNAVAILABLE"`) {
		t.Errorf("%s", res.Body)
	}
}

func TestAWriteWithoutTheCSRFValueOrTheOriginNeverReachesTheCore(t *testing.T) {
	f := newHeld()
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	if res := b.postNoCSRF("/console/v1/actions/inv_hold1/hold", body("REFUSE", "No.")); res.StatusCode != 403 {
		t.Errorf("no CSRF: %d", res.StatusCode)
	}
	if res := b.do("POST", "/console/v1/actions/inv_hold1/hold", map[string]string{"X-Noema-CSRF": b.csrf(), "Origin": "https://evil.example.invalid", "Content-Type": "application/json"}, body("REFUSE", "No.")); res.StatusCode != 403 {
		t.Errorf("a foreign origin: %d", res.StatusCode)
	}
	if len(f.calls()) != 0 {
		t.Error("the core was reached")
	}
}

func TestWhatTheCoreSaysIsShownAsDataAndAWordWithADigitRunIsNeverShown(t *testing.T) { // AGENT-09, AGENT-13: XSS and a leak
	f := newHeld()
	h := overridable()
	h.HoldReason = `<img src=x onerror=alert(1)> and "quotes"`
	f.facts["inv_hold1"] = h
	d := overridable()
	d.Ref, d.HoldReason = "inv_hold3", "The account 1234567890123 is held."
	f.facts["inv_hold3"] = d
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	v := holdOf(t, b, "inv_hold1")
	if v.HoldReason == nil || string(*v.HoldReason) != h.HoldReason {
		t.Errorf("the reason is changed on its way: %v", v.HoldReason)
	}
	if res := b.get("/console/v1/actions/inv_hold3/hold"); res.StatusCode == 200 || strings.Contains(res.Body, "1234567890123") {
		t.Errorf("a digit run reached the page: %d %s", res.StatusCode, res.Body)
	}
}

func TestACoreThatFailsGivesTheOneUnavailable(t *testing.T) {
	f := newHeld()
	f.err = context.Canceled
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	if res := b.get("/console/v1/actions/inv_hold1/hold"); res.StatusCode != 503 {
		t.Errorf("%d", res.StatusCode)
	}
	if res := decide(b, "inv_hold1", body("REFUSE", "No.")); res.StatusCode != 503 || len(f.calls()) != 0 {
		t.Errorf("%d", res.StatusCode)
	}
}

func TestAStaleOrEndedSessionNeverReachesTheCore(t *testing.T) { // INV-12: identity only from a live authenticated session
	f := newHeld()
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	csrf := b.csrf()
	hdr := map[string]string{"X-Noema-CSRF": csrf, "Origin": r.srv.URL, "Content-Type": "application/json", "Sec-Fetch-Site": "same-origin"}
	r.clk.Add(2 * time.Hour) // past the session's absolute end
	if res := b.do("POST", "/console/v1/actions/inv_hold1/hold", hdr, body("OVERRIDE", "Checked.")); res.StatusCode != 401 {
		t.Errorf("an expired session: %d", res.StatusCode)
	}
	if res := b.get("/console/v1/actions/inv_hold1/hold"); res.StatusCode != 401 {
		t.Errorf("an expired session read: %d", res.StatusCode)
	}
	if len(f.calls()) != 0 {
		t.Errorf("the core was reached: %+v", f.calls())
	}
}

func TestADecisionAlreadyRecordedIsNotSentAgainEvenWithAFreshClick(t *testing.T) { // AGENT-08: once only per hold version
	f := newHeld()
	r := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	if res := decide(b, "inv_hold1", body("REFUSE", "No.")); !strings.Contains(res.Body, `"RECORDED"`) {
		t.Fatalf("%s", res.Body)
	}
	if res := decide(b, "inv_hold1", body("REFUSE", "No.")); !strings.Contains(res.Body, `"ALREADY_DECIDED"`) {
		t.Errorf("a replay: %s", res.Body)
	}
	if n := len(f.calls()); n != 1 {
		t.Errorf("the core was sent %d decisions", n)
	}
}
