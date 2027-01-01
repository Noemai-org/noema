package app

// UI-08, the control on a held action, end to end (REQ-UI-003, REQ-TRU-017, REQ-SEC-001, REQ-SEC-004, REQ-AUD-001; INV-03, INV-04, INV-07, INV-12, INV-17; AGENT-08, AGENT-13; O9 of docs#485; A2305, A2381).
// A hold is stored by Trust's own login (heldstore); the person reads it through the console's real read login; the person's own sign-in token is bound to that exact decision; the control plane's real
// listener verifies it (operator.Verifier) and the decision is recorded on the Record first, with the token spent in the same transaction (decidestore). The tests count what the database holds, because a page
// that says "recorded" proves nothing (AGENT-21). The step-up policy is the bench's SYNTHETIC one; the bound of the words is a SYNTHETIC 300. SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
	"github.com/Noemai-org/noema/services/core/console/settings"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/held/decidestore"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/redaction"
	"github.com/Noemai-org/noema/services/core/trust/held"
	"github.com/Noemai-org/noema/services/core/trust/held/heldstore"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const heldReasonMax = 300 // SYNTHETIC: the bench's own bound, never a recommendation

// heldRoute is the decision route of the ops process as cmd/ops composes it (cmd/ops/held.go): Trust's operator.Verifier reads the token for this tenant and this exact decision, the permission and the
// step-up are checked, and the token is spent in the transaction that records the decision. It is written out here because that composition is in package main.
type heldRoute struct {
	verifier *operator.Verifier
	logins   msLogins
	store    *decidestore.Store
	clock    clock.Clock
}

func (w *world) heldRoute(t *testing.T, ver *operator.Verifier) *heldRoute {
	t.Helper()
	return &heldRoute{verifier: ver, logins: msLogins{"ten_aa": w.adminLogin(t, "ten_aa")}, store: &decidestore.Store{Appender: w.appender(t), Clock: clock.System{}, ReasonMax: heldReasonMax, Mask: redaction.New().MaskIdentifiers}, clock: clock.System{}}
}

func (h *heldRoute) Decide(ctx context.Context, tenantID, bearerToken string, d opslistener.HeldDecision) (opslistener.HeldDecided, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	sum := sha256.Sum256([]byte(d.Reason))
	v, err := h.verifier.VerifyHeld(bearerToken, tenantID, operator.HeldAction{Ref: d.Ref, Version: d.Version, Decision: d.Decision, ReasonHash: "sha256:" + hex.EncodeToString(sum[:]), Observed: d.Observed})
	if err != nil {
		return opslistener.HeldDecided{}, err
	}
	perm, _ := operator.HeldPermission(d.Decision)
	if !slices.Contains(v.Operator.Permissions, perm) {
		return opslistener.HeldDecided{}, &modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the operator may not take this decision"}
	}
	if d.Decision != string(held.Recheck) && v.Operator.Assurance != modes.AssuranceStepUp {
		return opslistener.HeldDecided{}, &modes.Refusal{Code: modes.CodeStepUpRequired, Reason: "this decision needs a fresh sign-in"}
	}
	login, err := h.logins.For(tenantID)
	if err != nil {
		return opslistener.HeldDecided{}, err
	}
	tx, err := login.Begin(ctx)
	if err != nil {
		return opslistener.HeldDecided{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := modestore.SpendToken(ctx, tx, v.Operator, h.clock.Now().UTC()); err != nil {
		return opslistener.HeldDecided{}, err
	}
	res, err := h.store.Decide(ctx, tx, v.Operator.TenantID, v.Operator.PrincipalID, d.Ref, held.Request{Kind: held.Kind(d.Decision), Version: d.Version, Reason: d.Reason, Observed: held.Observed(d.Observed)})
	switch {
	case errors.Is(err, decidestore.ErrNotFound):
		return opslistener.HeldDecided{}, opslistener.ErrHeldNotFound
	case err != nil:
		return opslistener.HeldDecided{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return opslistener.HeldDecided{}, err
	}
	return opslistener.HeldDecided{HoldRef: res.HoldRef, Decision: string(res.Kind), EventID: res.EventID, DecidedAt: res.DecidedAt, FreshDecision: res.NeedsFreshDecision}, nil
}

// heldWorld is a world whose group map gives the ops group the two permissions of the control, and whose provider knows the people of the tests. withBound says whether the console is given the
// enterprise's bound for the operator's words: without it the console serves no hold route.
func heldWorld(t *testing.T, withBound bool) *e2e {
	t.Helper()
	w := newWorld(t)
	groups := filepath.Join(w.dir, "groups_held.json")
	if err := os.WriteFile(groups, []byte(`{"groups":{"noema-ops":"ops","noema-approvers":"approver","noema-audit":"audit"},"permissions":{"noema-ops":["mode.change","brake.engage","brake.clear","handoff.open","held.override","held.decide"]}}`), 0o444); err != nil {
		t.Fatal(err)
	}
	w.env[settings.EnvOIDCGroupMapFile] = groups
	if withBound {
		w.env[settings.EnvHeldReasonMax] = strconv.Itoa(heldReasonMax)
	}
	both := []string{"held.override", "held.decide"}
	for name, p := range map[string]idptest.Person{
		"holder":        {Subject: "usr_holdr1", Groups: []string{"noema-ops"}, Permissions: both},
		"decider":       {Subject: "usr_decid1", Groups: []string{"noema-ops"}, Permissions: []string{"held.decide"}},
		"requester":     {Subject: "usr_requester", Groups: []string{"noema-ops"}, Permissions: both},
		"no-token-perm": {Subject: "usr_notokn", Groups: []string{"noema-ops"}},
		"stale-holder":  {Subject: "usr_staleh", Groups: []string{"noema-ops"}, IgnoresFresh: true, Permissions: both},
	} {
		p.AuthAgo, p.AMR = 20*time.Second, []string{"pwd", "hwk"}
		if name == "stale-holder" {
			p.AuthAgo = 20 * time.Minute
		}
		w.idp.AddPerson(name, p)
	}
	e := &e2e{t: t, w: w}
	e.ops = w.startOps(t)
	e.startConsole()
	return e
}

// seedHold stores a hold of ten_aa through Trust's own login and returns its version. The requester is usr_requester.
func (w *world) seedHold(t *testing.T, ref, inv string, state held.State) string {
	t.Helper()
	p := testpg.TenantLogin(t, w.admin, w.baseDSN, "trust_rw", "ten_aa")
	now := clock.System{}.Now()
	h := held.Hold{Ref: ref, InvestigationID: inv, CorrelationID: "corr_held01", DecisionID: "dec_" + strings.TrimPrefix(ref, "hld_"), IntentHash: "sha256:" + strings.Repeat("ab", 32), RequestedBy: "usr_requester", State: state,
		ReasonCode: "identity_unreachable", Reason: "The identity source could not be reached.", ReleaseCondition: "The identity source answers again.", ActionText: "Change the delivery address",
		TargetMasked: "Account ending ****", Evidence: []held.Fact{{Label: "Source", Value: "identity"}}, PolicyVersion: "synth_policy@1.0", CreatedAt: now, NotAfter: now.Add(24 * time.Hour)}
	if state == held.SentResultUnknown {
		h.Advice = held.AdviceDoNotResend
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a commit makes it a no-op
	v, err := (&heldstore.Store{}).Open(ctx, tx, "ten_aa", h)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return v
}

// heldCounts is what the database holds of the decisions: the Record's HOLD_DECISION_RECORDED events, the held_decision rows and the once-only token ids spent.
func (w *world) heldCounts(t *testing.T) (events, rows, spent int) {
	t.Helper()
	return w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = 'ten_aa' AND event_type = 'HOLD_DECISION_RECORDED'`),
		w.count(t, `SELECT count(*) FROM held_decision WHERE tenant_id = 'ten_aa'`),
		w.count(t, `SELECT count(*) FROM operator_token_spent`)
}

func heldDecisionBody(version, decision, reason, observed string) string {
	m := map[string]any{"schema_version": "1.0", "hold_version": version, "decision": decision, "reason": nil, "observed": nil}
	if reason != "" {
		m["reason"] = reason
	}
	if observed != "" {
		m["observed"] = observed
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// heldThrough runs one decision as this person: the start, the provider, the callback and the confirmation. It returns the start's answer, the callback's address and the confirmation (status and body).
func (b *consoleBrowser) heldThrough(ref, body, person string) (start contracts.ConsoleHeldStartV1, callback string, status int, confirm string) {
	b.t.Helper()
	code, out := b.post("/console/v1/actions/"+ref+"/hold/start", body)
	if code != 200 {
		b.t.Fatalf("start: %d %s", code, out)
	}
	if err := json.Unmarshal([]byte(out), &start); err != nil {
		b.t.Fatal(err)
	}
	if start.RedirectTo == nil {
		return start, "", 0, ""
	}
	res, page := get(b.t, b.c, *start.RedirectTo)
	loc := res.Header.Get("Location")
	if res.StatusCode != 302 { // the picker: a fresh login
		m := pick.FindStringSubmatch(page)
		if m == nil {
			b.t.Fatalf("no picker: %d", res.StatusCode)
		}
		pu, _ := url.Parse(strings.ReplaceAll(m[1], "&amp;", "&"))
		q := pu.Query()
		q.Set("person", person)
		r2, _ := get(b.t, b.c, b.w.idp.Server.URL+pu.Path+"?"+q.Encode())
		loc = r2.Header.Get("Location")
	}
	cb, _ := get(b.t, b.c, loc)
	callback = cb.Header.Get("Location")
	if !strings.Contains(callback, "action=ready") {
		return start, callback, 0, ""
	}
	status, confirm = b.post("/console/v1/actions/confirm", "")
	return
}

func heldResultOf(t *testing.T, status int, raw string) contracts.ConsoleHeldResultV2 {
	t.Helper()
	var out contracts.ConsoleHeldResultV2
	if status != 200 || json.Unmarshal([]byte(raw), &out) != nil {
		t.Fatalf("%d %s", status, raw)
	}
	return out
}

func TestWithoutTheEnterprisesBoundTheConsoleServesNoHoldRoute(t *testing.T) { // AGENT-16: nothing is guessed; the console still starts
	e := heldWorld(t, false)
	e.w.seedHold(t, "hld_one", "inv_one", held.NotSent)
	b := e.w.consoleBrowser(t, "holder")
	if status, body := b.get("/console/v1/actions/inv_one/hold"); status != 404 {
		t.Errorf("the hold route answered %d %s with no bound set", status, body)
	}
	if status, _ := b.post("/console/v1/actions/inv_one/hold/start", heldDecisionBody("h"+strings.Repeat("a", 64), "REFUSE", "No.", "")); status != 404 {
		t.Errorf("the start route answered %d with no bound set", status)
	}
}

func TestAnOperatorOverridesAHeldActionThroughTheWholePathAndTheRecordHoldsExactlyOneDecision(t *testing.T) { // O9, A2305, INV-03, INV-12, EC-E16
	e := heldWorld(t, true)
	version := e.w.seedHold(t, "hld_one", "inv_one", held.NotSent)
	b := e.w.consoleBrowser(t, "holder")
	status, body := b.get("/console/v1/actions/inv_one/hold")
	var view contracts.ConsoleHeldActionV1
	if status != 200 || json.Unmarshal([]byte(body), &view) != nil || view.HoldVersion != version || len(view.Controls) != 2 || !view.Controls[0].Enabled || !view.Controls[1].Enabled {
		t.Fatalf("the hold: %d %s", status, body)
	}
	if ev, rows, spent := e.w.heldCounts(t); ev != 0 || rows != 0 || spent != 0 {
		t.Fatalf("before: events %d rows %d spent %d: reading opened something", ev, rows, spent)
	}
	words := "I read the identity record by hand and it matches the request."
	start, cb, status, raw := b.heldThrough("inv_one", heldDecisionBody(version, "OVERRIDE", words, ""), "holder")
	if !start.FreshLogin || !strings.HasPrefix(cb, "/actions?action=ready&kind=held.override") {
		t.Fatalf("the start %+v, the callback %q", start, cb)
	}
	out := heldResultOf(t, 200, raw)
	if out.Result != contracts.ConsoleHeldResultV2ResultRECORDED || !strings.Contains(string(out.Text), "sent nothing") {
		t.Fatalf("%s", raw)
	}
	if ev, rows, spent := e.w.heldCounts(t); ev != 1 || rows != 1 || spent != 1 {
		t.Errorf("after: events %d rows %d spent %d, want 1, 1, 1", ev, rows, spent)
	}
	var actor, payload, reason string
	if err := e.w.admin.QueryRow(context.Background(), `SELECT actor, payload::text FROM record_event WHERE tenant_id = 'ten_aa' AND event_type = 'HOLD_DECISION_RECORDED'`).Scan(&actor, &payload); err != nil || actor != "operator:usr_holdr1" {
		t.Errorf("the Record names %q (%v): the person is the token's", actor, err)
	}
	// O9 (31 Dec 2026): the Record carries the operator's words masked (these have no digits, so as typed) beside the hash of the words as typed, so the Record alone proves who gave what reason
	sum := sha256.Sum256([]byte(words))
	if !strings.Contains(payload, `"reason_masked": "`+words+`"`) || !strings.Contains(payload, "sha256:"+hex.EncodeToString(sum[:])) {
		t.Errorf("the Record lacks the masked words or the hash of the typed ones: %s", payload)
	}
	if err := e.w.admin.QueryRow(context.Background(), `SELECT reason FROM held_decision WHERE tenant_id = 'ten_aa'`).Scan(&reason); err != nil || reason != words {
		t.Errorf("the decision row holds %q (%v)", reason, err)
	}
	if n := e.w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = 'ten_aa' AND event_type IN ('GRANT_ISSUED','ACTION_DISPATCHED','OUTCOME_VERDICT')`); n != 0 {
		t.Errorf("an override issued a grant, sent something or made a verdict: %d events", n)
	}
	// the console reads the decision already taken, so a second one is refused before any sign-in is asked for, and nothing is written
	st2, cb2, _, _ := b.heldThrough("inv_one", heldDecisionBody(version, "REFUSE", "Changed my mind.", ""), "holder")
	if st2.Result != contracts.ConsoleHeldStartV1ResultREFUSED || st2.Refused == nil || cb2 != "" {
		t.Errorf("a second decision started: %+v %q", st2, cb2)
	}
	if ev, rows, spent := e.w.heldCounts(t); ev != 1 || rows != 1 || spent != 1 {
		t.Errorf("a second decision wrote: events %d rows %d spent %d", ev, rows, spent)
	}
	var again contracts.ConsoleHeldActionV1
	if status, body := b.get("/console/v1/actions/inv_one/hold"); status != 200 || json.Unmarshal([]byte(body), &again) != nil || len(again.Controls) != 0 && again.Controls[0].Enabled {
		t.Errorf("the controls are still open after a decision: %d %s", status, body)
	}
}

func TestTheRequesterAnAbsentTokenPermissionAndAStaleLoginDecideNothing(t *testing.T) { // maker-checker, A2305, A2138.2
	e := heldWorld(t, true)
	version := e.w.seedHold(t, "hld_one", "inv_one", held.NotSent)
	for person, want := range map[string]contracts.ConsoleHeldResultV2Code{"requester": contracts.ConsoleHeldResultV2CodeNOTPERMITTED, "no-token-perm": contracts.ConsoleHeldResultV2CodeNOTPERMITTED} {
		b := e.w.consoleBrowser(t, person)
		_, _, status, raw := b.heldThrough("inv_one", heldDecisionBody(version, "REFUSE", "No, thank you.", ""), person)
		out := heldResultOf(t, status, raw)
		if out.Result != contracts.ConsoleHeldResultV2ResultREFUSED || out.Code == nil || *out.Code != want {
			t.Errorf("%s: %s", person, raw)
		}
		if ev, rows, spent := e.w.heldCounts(t); ev != 0 || rows != 0 || spent != 0 {
			t.Errorf("%s: events %d rows %d spent %d: a refused decision wrote or burned a token", person, ev, rows, spent)
		}
	}
	b := e.w.consoleBrowser(t, "stale-holder") // a provider that keeps the old login time: the console stops it before anything is sent
	_, cb, _, _ := b.heldThrough("inv_one", heldDecisionBody(version, "REFUSE", "No, thank you.", ""), "stale-holder")
	if !strings.HasPrefix(cb, "/?action=failed") {
		t.Errorf("a stale login got to %q", cb)
	}
	if status, _ := b.post("/console/v1/actions/confirm", ""); status != 404 {
		t.Errorf("a stale login left a decision ready: %d", status)
	}
	if ev, rows, spent := e.w.heldCounts(t); ev != 0 || rows != 0 || spent != 0 {
		t.Errorf("events %d rows %d spent %d", ev, rows, spent)
	}
}

func TestAnUnknownResultTakesARecheckAndARecordedOutcomeAndNeverAnOverride(t *testing.T) { // O9, INV-07, INV-04
	e := heldWorld(t, true)
	version := e.w.seedHold(t, "hld_two", "inv_two", held.SentResultUnknown)
	b := e.w.consoleBrowser(t, "holder")
	if status, raw := b.post("/console/v1/actions/inv_two/hold/start", heldDecisionBody(version, "OVERRIDE", "Go ahead.", "")); status != 200 || !strings.Contains(raw, `"NOT_ALLOWED"`) {
		t.Errorf("an override of an unknown result: %d %s", status, raw)
	}
	_, _, status, raw := b.heldThrough("inv_two", heldDecisionBody(version, "RECHECK", "", ""), "holder")
	if out := heldResultOf(t, status, raw); out.Result != contracts.ConsoleHeldResultV2ResultRECORDED {
		t.Fatalf("a re-check: %s", raw)
	}
	_, _, status, raw = b.heldThrough("inv_two", heldDecisionBody(version, "RECORD_OUTCOME", "The target's own statement shows the change.", "HAPPENED"), "holder")
	if out := heldResultOf(t, status, raw); out.Result != contracts.ConsoleHeldResultV2ResultRECORDED || strings.Contains(strings.ToLower(string(out.Text)), "verified") {
		t.Fatalf("a recorded outcome: %s", raw)
	}
	if ev, rows, _ := e.w.heldCounts(t); ev != 2 || rows != 2 {
		t.Errorf("events %d rows %d, want 2 and 2", ev, rows)
	}
	var observed *string
	if err := e.w.admin.QueryRow(context.Background(), `SELECT observed FROM held_decision WHERE tenant_id = 'ten_aa' AND decision = 'RECORD_OUTCOME'`).Scan(&observed); err != nil || observed == nil || *observed != "HAPPENED" {
		t.Errorf("the attestation: %v %v", observed, err)
	}
	if n := e.w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = 'ten_aa' AND event_type IN ('OUTCOME_VERDICT','ACTION_DISPATCHED','GRANT_ISSUED')`); n != 0 {
		t.Errorf("a re-check or a recorded outcome made a verdict, a grant or a send: %d events", n)
	}
}
