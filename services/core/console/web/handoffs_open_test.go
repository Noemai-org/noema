package web_test

// UI-08 slice 3 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-TRU-010; INV-03, INV-12, INV-16, AGENT-13, AGENT-21; A1891, A1905, A2021, A2024, A2043): opening a handoff is one more kind of slice 2's one action
// mechanism: start (the group's permission handoff.open), the person's own sign-in for that exact action, the provider's return, and the confirmation that sends the person's own token once to the
// control plane. The console writes nothing itself. The control plane is a recording fake here; its real route, the real verifier and the real database are exercised end to end in console/app.

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/opsclient"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const openW1 = `{"kind":"handoff.open","handoff_ref":"hof_w1"}`

func resultOf(t *testing.T, res *resp) contracts.ConsoleActionResultV1 {
	t.Helper()
	if res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	var out contracts.ConsoleActionResultV1
	dec := json.NewDecoder(strings.NewReader(res.Body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("%v: %s", err, res.Body)
	}
	return out
}

func TestOpeningAHandoffAsksForAFreshLoginSendsThePersonsOwnTokenOnceAndSaysWhoOpenedIt(t *testing.T) {
	r, ops, _ := opsRig(t)
	ops.handoff = opsclient.HandoffAnswer{Opened: true, Ref: "hof_w1", By: "operator:usr_opsone", At: t0.Add(time.Second), First: true}
	b := r.browser()
	b.signIn("ops-person")
	a, cb := b.act(openW1, "ops-person")
	if !a.Fresh {
		t.Fatal("opening a handoff did not ask for a fresh login (A2138.2)")
	}
	if cb.StatusCode != 303 || cb.Header.Get("Location") != "/handoffs?action=ready&kind=handoff.open" {
		t.Fatalf("the callback answered %d %q", cb.StatusCode, cb.Header.Get("Location"))
	}
	out := resultOf(t, b.post("/console/v1/actions/confirm", ""))
	if out.Kind != "handoff.open" || out.Result != "APPLIED" || string(out.Text) != "You opened this handoff at 09:00 UTC." || out.Refused != nil {
		t.Fatalf("%+v", out)
	}
	if len(ops.openCall) != 1 || ops.openCall[0].scope != "hof_w1" || strings.Count(ops.openCall[0].token, ".") != 2 || !strings.HasPrefix(ops.openCall[0].id, "ota_") {
		t.Fatalf("the control plane was asked %+v", ops.openCall)
	}
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 {
		t.Errorf("a second confirmation: %d", res.StatusCode)
	}
	if len(ops.openCall) != 1 {
		t.Errorf("the control plane was asked %d times", len(ops.openCall))
	}
	for name, text := range map[string]string{"log": r.logs.String(), "body": b.sessionJSON().Body} {
		if strings.Contains(text, ops.openCall[0].token) || strings.Contains(text, ops.openCall[0].id) {
			t.Errorf("the %s holds the token or the one-time ID", name)
		}
	}
}

func TestASecondOpeningIsUnchangedAndSaysWhoOpenedItFirst(t *testing.T) { // A1891: the first opening stands
	r, ops, _ := opsRig(t)
	ops.handoff = opsclient.HandoffAnswer{Opened: true, Ref: "hof_w1", By: "operator:usr_opstwo", At: t0.Add(-time.Hour), First: false}
	b := r.browser()
	b.signIn("ops-person")
	_, cb := b.act(openW1, "ops-person")
	ready(t, cb)
	out := resultOf(t, b.post("/console/v1/actions/confirm", ""))
	if out.Result != "UNCHANGED" || string(out.Text) != "Operator ****stwo opened it at 08:00 UTC. Nothing was changed." || out.Refused != nil {
		t.Fatalf("%+v", out)
	}
}

func TestEachRefusalOfTheControlPlaneIsAClosedCodeAndPlainWordsWithNoneOfItsOwn(t *testing.T) {
	for name, c := range map[string]struct{ code, word string }{
		"HANDOFF_IN_SHADOW":     {"HANDOFF_IN_SHADOW", "made in SHADOW"},
		"HANDOFF_NOT_OPENABLE":  {"HANDOFF_NOT_OPENABLE", "no mode in which a matter is handed off"},
		"NOT_FOUND":             {"NOT_FOUND", "unavailable"},
		"NOT_PERMITTED":         {"NOT_PERMITTED", "may not open"},
		"TOKEN_REPLAYED":        {"TOKEN_REPLAYED", "already used"},
		"TOKEN_NOT_FOR_REQUEST": {"TOKEN_NOT_FOR_REQUEST", "another person or another action"},
		"STEP_UP_REQUIRED":      {"STEP_UP_REQUIRED", "has ended"},
		"a code nobody defined": {"SOMETHING_NEW", "may not open"},
	} {
		r, ops, _ := opsRig(t)
		ops.handoff = opsclient.HandoffAnswer{RefusedCode: c.code}
		b := r.browser()
		b.signIn("ops-person")
		_, cb := b.act(openW1, "ops-person")
		ready(t, cb)
		raw := b.post("/console/v1/actions/confirm", "")
		out := resultOf(t, raw)
		if out.Result != "REFUSED" || out.Refused == nil || !strings.Contains(string(out.Refused.Text), c.word) || strings.Contains(raw.Body, "SOMETHING_NEW") {
			t.Errorf("%s: %s", name, raw.Body)
		}
	}
}

func TestOnlyAnOperatorWhoseGroupsGiveHandoffOpenCanStartOneAndABadRequestStartsNothing(t *testing.T) {
	r, ops, _ := opsRig(t)
	unknown := r.browser().get("/console/v1/nothing-here")
	for _, person := range []string{"audit-person", "approver-person", "stop-person"} { // stop-person's groups give brake.engage only
		b := r.browser()
		b.signIn(person)
		res := b.post("/console/v1/actions", openW1)
		if res.StatusCode != 404 || stripCorrelation(res.Body) != stripCorrelation(unknown.Body) {
			t.Errorf("%s: %d %s", person, res.StatusCode, res.Body)
		}
	}
	b := r.browser()
	b.signIn("ops-person")
	for name, body := range map[string]string{
		"no handoff":          `{"kind":"handoff.open"}`,
		"not a handoff":       `{"kind":"handoff.open","handoff_ref":"inv_w1"}`,
		"a path":              `{"kind":"handoff.open","handoff_ref":"hof_w1/../x"}`,
		"a handoff on a stop": `{"kind":"brake.engage","handoff_ref":"hof_w1"}`,
		"a tenant":            `{"kind":"handoff.open","handoff_ref":"hof_w1","tenant_id":"ten_other1"}`,
		"a one-time ID":       `{"kind":"handoff.open","handoff_ref":"hof_w1","one_time_id":"ota_AAAAAAAAAAAAAAAAAAAAAA"}`,
		"a mode":              `{"kind":"handoff.open","handoff_ref":"hof_w1","mode":"ASSISTED"}`,
	} {
		if res := b.post("/console/v1/actions", body); res.StatusCode != 404 {
			t.Errorf("%s: %d %s", name, res.StatusCode, res.Body)
		}
	}
	if ops.sends() != 0 {
		t.Error("the control plane was asked")
	}
}

func TestTheControlPlaneThatDoesNotAnswerIsNotConfirmedAndTheOpeningIsNeverResent(t *testing.T) {
	r, ops, _ := opsRig(t)
	ops.err = opsclient.ErrUnavailable
	b := r.browser()
	b.signIn("ops-person")
	_, cb := b.act(openW1, "ops-person")
	ready(t, cb)
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 503 {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || len(ops.openCall) != 1 {
		t.Errorf("resent: %d, %d calls", res.StatusCode, len(ops.openCall))
	}
}

func TestAnotherPersonsSignInCannotOpenAHandoffAndNothingIsSent(t *testing.T) {
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	b.signInAtTheProviderOnly("ops-other") // in this browser the provider's own session is now the other person's; the console's session is still the first person's
	_, cb := b.act(openW1, "ops-other")
	failed(t, cb)
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || ops.sends() != 0 {
		t.Errorf("%d, %d sends", res.StatusCode, ops.sends())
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

// AGENT-13, console-common PlainText (the shared digit-run rule): a time in the words is hours and minutes, whatever the seconds are. Hours, minutes and seconds ("23:59:59") are six digits joined by
// colons, a run the contract refuses.
func TestTheTimeInTheWordsOfAnOpeningHasNoSeconds(t *testing.T) {
	r, ops, _ := opsRig(t)
	ops.handoff = opsclient.HandoffAnswer{Opened: true, Ref: "hof_w1", By: "operator:usr_opstwo", At: time.Date(2026, 12, 25, 23, 59, 59, 0, time.UTC), First: false}
	b := r.browser()
	b.signIn("ops-person")
	_, cb := b.act(openW1, "ops-person")
	ready(t, cb)
	out := resultOf(t, b.post("/console/v1/actions/confirm", ""))
	if string(out.Text) != "Operator ****stwo opened it at 23:59 UTC. Nothing was changed." {
		t.Errorf("%q", out.Text)
	}
}
