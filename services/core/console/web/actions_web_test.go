package web_test

// UI-08 slice 2 (REQ-UI-003, REQ-TRU-017, REQ-SEC-001, REQ-SEC-004; INV-12, INV-16, AGENT-13; A2021 to A2025, A1905): the capabilities screen and the first write path. Every case here is a browser against
// the real handler, the real sign-in client and the SYNTHETIC identity provider; the ops process and the database reads are recording fakes (their own packages test the real ones).

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
	"github.com/Noemai-org/noema/services/core/console/opsclient"
	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
)

type fakeOps struct {
	mu       sync.Mutex
	preview  opsview.ModePreview
	pErr     error
	facts    opsview.FactsAnswer
	fErr     error
	modeCall []fmodeCall
	brakeCal []fbrakeCall
	mode     opsclient.ModeAnswer
	brake    opsclient.BrakeAnswer
	handoff  opsclient.HandoffAnswer
	openCall []fbrakeCall
	held     opsclient.HeldAnswer
	heldCall []fheldCall
	err      error
}

type fheldCall struct {
	token string
	req   opsclient.HeldRequest
}

func (f *fakeOps) HeldDecide(_ context.Context, tok string, r opsclient.HeldRequest) (opsclient.HeldAnswer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heldCall = append(f.heldCall, fheldCall{tok, r})
	return f.held, f.err
}

func (f *fakeOps) heldCalls() []fheldCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fheldCall(nil), f.heldCall...)
}

type fmodeCall struct {
	token string
	req   contracts.ModeChangeRequestV1
}
type fbrakeCall struct{ token, kind, scope, key string }

func (f *fakeOps) Preview(_ context.Context, r contracts.ModeChangeRequestV1) (opsview.ModePreview, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.preview, f.pErr
}
func (f *fakeOps) Facts(context.Context) (opsview.FactsAnswer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.facts, f.fErr
}
func (f *fakeOps) ModeChange(_ context.Context, tok string, r contracts.ModeChangeRequestV1) (opsclient.ModeAnswer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.modeCall = append(f.modeCall, fmodeCall{tok, r})
	return f.mode, f.err
}
func (f *fakeOps) Brake(_ context.Context, tok string, k operatoraction.Kind, sk, key string) (opsclient.BrakeAnswer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.brakeCal = append(f.brakeCal, fbrakeCall{tok, string(k), sk, key})
	return f.brake, f.err
}
func (f *fakeOps) OpenHandoff(_ context.Context, tok, ref string) (opsclient.HandoffAnswer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.openCall = append(f.openCall, fbrakeCall{tok, "handoff.open", ref, ""})
	return f.handoff, f.err
}
func (f *fakeOps) sends() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.modeCall) + len(f.brakeCal) + len(f.openCall) + len(f.heldCall)
}

type fakeReads struct {
	mu       sync.Mutex
	versions []read.Version
	pending  read.Pending
	err      error
}

func (f *fakeReads) Settings(context.Context, int) ([]read.Version, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.versions, f.err
}
func (f *fakeReads) Pending(context.Context, string) (read.Pending, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pending, f.err
}

func newOps() *fakeOps {
	return &fakeOps{
		preview: opsview.ModePreview{Seen: 3, Before: "SHADOW", BeforeEffective: "SHADOW", Change: "RAISE", After: "ASSISTED", AfterEffective: "SHADOW", CappedBy: []string{"TIER"}, FreshLoginRequired: true},
		facts: opsview.FactsAnswer{AsOf: "2026-12-24T09:00:00Z", Capabilities: []opsview.Facts{{
			CapabilityID: "tst.cap.example_write", Label: "Example write", Synthetic: true, CapPack: "GOVERNED", CapTier: "ASSISTED", CapPolicy: "GOVERNED", EvidenceMet: true, RealStanding: true,
			ConnectorKnown: true, ConnectorID: "synthetic-conn", ConnectorFound: true, ConnectorTier: "B", ConnectorUntil: "2027-01-01T00:00:00Z", SettingVersion: 3, SettingMode: "SHADOW", ChangedBy: "operator:usr_opsone",
			ChangedAt: "2026-12-23T09:00:00Z", Effective: "SHADOW", CappedBy: []string{}}}},
		mode:  opsclient.ModeAnswer{Applied: true, Version: 4, Change: "RAISE", EffectiveMode: "SHADOW", CappedBy: []string{"TIER"}},
		brake: opsclient.BrakeAnswer{Applied: true},
	}
}

func newReads() *fakeReads {
	return &fakeReads{versions: []read.Version{
		{Capability: "tst.cap.example_write", Version: 3, ReadEnabled: true, WriteMode: "SHADOW", ChangedBy: "operator:usr_opsone", ChangedAt: t0.Add(-time.Hour)},
		{Capability: "tst.cap.example_write", Version: 2, ReadEnabled: true, WriteMode: "OFF", ChangedBy: "operator:usr_other1", ChangedAt: t0.Add(-2 * time.Hour)},
		{Capability: "tst.cap.example_write", Version: 1, ReadEnabled: false, WriteMode: "OFF", ChangedBy: "operator:usr_opsone", ChangedAt: t0.Add(-3 * time.Hour)},
	}, pending: read.Pending{Approvals: 2, Grants: 1}}
}

func (b *browser) csrf() string {
	b.t.Helper()
	s := b.sessionJSON()
	if s.StatusCode != 200 {
		b.t.Fatalf("session %d", s.StatusCode)
	}
	return s.Header.Get("X-Noema-CSRF")
}

func (b *browser) post(path, body string) *resp {
	b.t.Helper()
	return b.do("POST", path, map[string]string{"X-Noema-CSRF": b.csrf(), "Origin": b.r.srv.URL, "Content-Type": "application/json", "Sec-Fetch-Site": "same-origin"}, body)
}

func (b *browser) postNoCSRF(path, body string) *resp {
	return b.do("POST", path, map[string]string{"Origin": b.r.srv.URL, "Content-Type": "application/json", "Sec-Fetch-Site": "same-origin"}, body)
}

// idp plays the provider for one action: a quiet sign-in answers from the login it holds, a fresh one shows the picker. It returns the address the provider sends the browser back to.
func (b *browser) idp(authURL, person string) string {
	b.t.Helper()
	page := b.get(authURL)
	if page.StatusCode == 302 {
		return page.Header.Get("Location")
	}
	m := pickRe.FindStringSubmatch(page.Body)
	if m == nil {
		b.t.Fatalf("no picker and no redirect: %d %s", page.StatusCode, page.Body)
	}
	pu, _ := url.Parse(strings.ReplaceAll(m[1], "&amp;", "&"))
	q := pu.Query()
	q.Set("person", person)
	pick := b.get(b.r.idp.Server.URL + pu.Path + "?" + q.Encode())
	if pick.StatusCode != 302 {
		b.t.Fatalf("the provider answered %d", pick.StatusCode)
	}
	return pick.Header.Get("Location")
}

type startAnswer struct {
	Result     string  `json:"result"`
	RedirectTo *string `json:"redirect_to"`
	Fresh      bool    `json:"fresh_login"`
	Refused    *struct {
		Code string `json:"code"`
		Text string `json:"text"`
	} `json:"refused"`
}

func (b *browser) start(body string) (*resp, startAnswer) {
	b.t.Helper()
	r := b.post("/console/v1/actions", body)
	var a startAnswer
	if r.StatusCode == 200 {
		if err := json.Unmarshal([]byte(r.Body), &a); err != nil {
			b.t.Fatalf("start answer: %v %s", err, r.Body)
		}
		var typed contracts.ConsoleActionStartV1
		if err := json.Unmarshal([]byte(r.Body), &typed); err != nil {
			b.t.Fatalf("the start answer is not console-action-start.v1: %v", err)
		}
	}
	return r, a
}

// act runs a whole action as the signed-in person of this browser: start, the provider, the callback, and returns the callback's answer.
func (b *browser) act(body, person string) (startAnswer, *resp) {
	b.t.Helper()
	r, a := b.start(body)
	if r.StatusCode != 200 || a.RedirectTo == nil {
		b.t.Fatalf("start: %d %s", r.StatusCode, r.Body)
	}
	cb := b.idp(*a.RedirectTo, person)
	return a, b.get(cb)
}

func ready(t *testing.T, r *resp) {
	t.Helper()
	if r.StatusCode != 303 || !strings.Contains(r.Header.Get("Location"), "action=ready") {
		t.Fatalf("the callback answered %d %q, want a redirect with action=ready", r.StatusCode, r.Header.Get("Location"))
	}
}

func failed(t *testing.T, r *resp) {
	t.Helper()
	if r.StatusCode != 303 || !strings.Contains(r.Header.Get("Location"), "action=failed") {
		t.Fatalf("the callback answered %d %q, want a redirect with action=failed", r.StatusCode, r.Header.Get("Location"))
	}
	if strings.Contains(r.Header.Get("Location"), "token") || strings.Contains(r.Header.Get("Location"), "code=") {
		t.Fatal("the failure names a cause")
	}
}

const stop = `{"kind":"brake.engage"}`
const release = `{"kind":"brake.clear"}`
const raise = `{"kind":"mode.change","capability_id":"tst.cap.example_write","mode":"ASSISTED"}`
const lower = `{"kind":"mode.change","capability_id":"tst.cap.example_write","mode":"OFF"}`

func opsRig(t *testing.T) (*rig, *fakeOps, *fakeReads) {
	t.Helper()
	ops, rd := newOps(), newReads()
	return newRigWith(t, rigOpts{actions: true, ops: ops, reads: rd}), ops, rd
}

func TestTheCapabilitiesScreenIsTheCoresFactsAndTheDatabasesVersionsInPlainWords(t *testing.T) { // A2025, REQ-UI-003
	r, _, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	res := b.get("/console/v1/capabilities")
	if res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	var c contracts.ConsoleCapabilitiesV1
	if err := json.Unmarshal([]byte(res.Body), &c); err != nil {
		t.Fatalf("not console-capabilities.v1: %v", err)
	}
	if len(c.Items) != 1 {
		t.Fatalf("%d items", len(c.Items))
	}
	it := c.Items[0]
	if string(it.CapabilityId) != "tst.cap.example_write" || string(it.Label) != "Example write" || it.Setting.ConfigVersion != 3 || string(it.Setting.Mode) != "SHADOW" || string(it.EffectiveMode) != "SHADOW" {
		t.Fatalf("%+v", it)
	}
	if len(it.History) != 2 || it.History[0].ConfigVersion != 2 || it.History[1].ConfigVersion != 1 {
		t.Fatalf("history newest first, without the current version: %+v", it.History)
	}
	if !strings.Contains(res.Body, `"changed_by":"You"`) || strings.Contains(res.Body, "usr_opsone") || strings.Contains(res.Body, "usr_other1") {
		t.Fatalf("who changed it is You or a masked reference, never the subject: %s", res.Body)
	}
	if string(it.HighestAllowed.Mode) != "ASSISTED" || len(it.HighestAllowed.LimitedBy) != 1 || it.HighestAllowed.LimitedBy[0].Source != "TIER" {
		t.Fatalf("highest allowed %+v", it.HighestAllowed)
	}
	if it.Evidence.Status != "NOT_NEEDED" || it.Connector.Qualification != "QUALIFIED" {
		t.Fatalf("evidence %+v connector %+v", it.Evidence, it.Connector)
	}
	if run := regexp.MustCompile(`[0-9]{5,}`).FindString(timestamps.ReplaceAllString(res.Body, "")); run != "" {
		t.Fatalf("a run of five digits reaches the page: %q", run)
	}
}

var timestamps = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z`)

func TestTheCapabilitiesScreenIsForOpsAndAuditAndEveryoneElseGetsTheOneAnswer(t *testing.T) { // design note 7.3
	r, _, _ := opsRig(t)
	ref := r.browser().get("/console/v1/nothing-here").Body
	for person, want := range map[string]int{"ops-person": 200, "audit-person": 200, "approver-person": 404} {
		b := r.browser()
		b.signIn(person)
		res := b.get("/console/v1/capabilities")
		if res.StatusCode != want || (want == 404 && norm(res.Body) != norm(ref)) {
			t.Errorf("%s: %d %s", person, res.StatusCode, res.Body)
		}
	}
	if res := r.browser().get("/console/v1/capabilities"); res.StatusCode != 401 {
		t.Errorf("no session: %d", res.StatusCode)
	}
}

func TestTheScreenSaysSoWhenTheCoreOrTheDatabaseDoesNotAnswerAndShowsNoGuess(t *testing.T) { // A1903
	r, ops, rd := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	ops.fErr = errors.New("x")
	if res := b.get("/console/v1/capabilities"); res.StatusCode != 503 || !strings.Contains(res.Body, "DEPENDENCY_UNAVAILABLE") || strings.Contains(res.Body, "tst.cap.example_write") {
		t.Errorf("ops down: %d %s", res.StatusCode, res.Body)
	}
	ops.fErr, rd.err = nil, errors.New("x")
	if res := b.get("/console/v1/capabilities"); res.StatusCode != 503 {
		t.Errorf("database down: %d %s", res.StatusCode, res.Body)
	}
}

func TestThePreviewIsTheCoresAnswerWithTheWorkItWouldTouch(t *testing.T) { // A2025
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	res := b.get("/console/v1/capabilities/tst.cap.example_write/preview?mode=ASSISTED")
	if res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	var p contracts.ConsoleModePreviewV1
	if err := json.Unmarshal([]byte(res.Body), &p); err != nil {
		t.Fatal(err)
	}
	if p.ConfigVersionSeen != 3 || string(p.Change) != "RAISE" || !p.FreshLoginRequired || string(p.Before.Mode) != "SHADOW" || string(p.After.Mode) != "ASSISTED" || string(p.After.EffectiveMode) != "SHADOW" || p.PendingWork.ApprovalsWaiting != 2 || p.PendingWork.GrantsUnspent != 1 || p.Refusal != nil {
		t.Fatalf("%+v", p)
	}
	ops.preview.Refusal = &opsview.Refusal{Code: "KILL_SWITCH_ON"}
	res = b.get("/console/v1/capabilities/tst.cap.example_write/preview?mode=ASSISTED")
	if res.StatusCode != 200 || !strings.Contains(res.Body, `"code":"KILL_SWITCH_ON"`) || !strings.Contains(res.Body, "kill switch is on") {
		t.Fatalf("a refusal in plain words: %d %s", res.StatusCode, res.Body)
	}
	for _, bad := range []string{"/console/v1/capabilities/tst.cap.example_write/preview", "/console/v1/capabilities/tst.cap.example_write/preview?mode=TURBO", "/console/v1/capabilities/NOT%20A%20CAP/preview?mode=OFF",
		"/console/v1/capabilities/tst.cap.example_write/preview?mode=OFF&mode=READ", "/console/v1/capabilities/tst.cap.example_write/preview?mode=OFF&tenant=ten_x"} {
		if res := b.get(bad); res.StatusCode != 404 && res.StatusCode != 400 {
			t.Errorf("%s: %d", bad, res.StatusCode)
		}
	}
	for _, person := range []string{"audit-person", "approver-person"} {
		o := r.browser()
		o.signIn(person)
		if res := o.get("/console/v1/capabilities/tst.cap.example_write/preview?mode=OFF"); res.StatusCode != 404 {
			t.Errorf("%s may preview: %d", person, res.StatusCode)
		}
	}
}

func TestAStopNeedsNoFreshLoginAndSendsTheStopWithNoTokenOnce(t *testing.T) { // A2021, A1905
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	a, cb := b.act(stop, "ops-person")
	if a.Fresh {
		t.Fatal("a stop asked for a fresh login")
	}
	ready(t, cb)
	res := b.post("/console/v1/actions/confirm", "")
	if res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	var out contracts.ConsoleActionResultV1
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil || string(out.Kind) != "brake.engage" || string(out.Result) != "APPLIED" {
		t.Fatalf("%v %s", err, res.Body)
	}
	if len(ops.brakeCal) != 1 || ops.brakeCal[0].kind != "brake.engage" || ops.brakeCal[0].scope != "tenant" || ops.brakeCal[0].token != "" { // a stop is the certificate's: no token goes with it (A2165)
		t.Fatalf("%+v", ops.brakeCal)
	}
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || ops.sends() != 1 {
		t.Fatalf("a second confirmation: %d, sends %d", res.StatusCode, ops.sends())
	}
}

func TestAReleaseAsksForAFreshLoginAndAStaleOneIsStoppedAndNothingIsSent(t *testing.T) { // A2021, A2023
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	a, cb := b.act(release, "ops-person")
	if !a.Fresh {
		t.Fatal("a release did not ask for a fresh login")
	}
	ready(t, cb)
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 200 || ops.brakeCal[0].kind != "brake.clear" {
		t.Fatalf("%d %s %+v", res.StatusCode, res.Body, ops.brakeCal)
	}
	// a provider that does not log in again: the login time it signs is the old one, and only that counts
	r.idp.IgnoreFreshLogin(true)
	r.idp.AddPerson("ops-person", idptest.Person{Subject: "usr_opsone", Groups: []string{"noema-ops"}, AuthAgo: 20 * time.Minute, AMR: []string{"pwd", "hwk"}})
	_, cb = b.act(release, "ops-person")
	failed(t, cb)
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || ops.sends() != 1 {
		t.Fatalf("after a stale sign-in: %d, sends %d", res.StatusCode, ops.sends())
	}
}

func mustURL(s string) *url.URL { u, _ := url.Parse(s); return u }

func TestAModeRaiseIsFreshAndALoweringIsQuietAndEachIsBoundToItsPreview(t *testing.T) { // A1905, A2025
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	a, cb := b.act(raise, "ops-person")
	if !a.Fresh {
		t.Fatal("a raise did not ask for a fresh login")
	}
	ready(t, cb)
	res := b.post("/console/v1/actions/confirm", "")
	var m contracts.ConsoleModeChangeResultV1
	if res.StatusCode != 200 || json.Unmarshal([]byte(res.Body), &m) != nil || string(m.Result) != "APPLIED" || m.Applied == nil || m.Applied.ConfigVersion != 4 {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	if len(ops.modeCall) != 1 || ops.modeCall[0].req.ExpectedVersion != 3 || string(ops.modeCall[0].req.WriteMode) != "ASSISTED" {
		t.Fatalf("%+v", ops.modeCall)
	}
	ops.preview.Change, ops.preview.FreshLoginRequired = "LOWER", false
	a, cb = b.act(lower, "ops-person")
	if a.Fresh {
		t.Fatal("a lowering asked for a fresh login")
	}
	ready(t, cb)
}

func TestAnActionTheCoreWouldRefuseIsRefusedBeforeTheProviderIsAsked(t *testing.T) { // A2025
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	ops.preview.Refusal = &opsview.Refusal{Code: "GOVERNED_EVIDENCE_REQUIRED"}
	res, a := b.start(raise)
	if res.StatusCode != 200 || a.Result != "REFUSED" || a.RedirectTo != nil || a.Refused == nil || a.Refused.Code != "GOVERNED_EVIDENCE_REQUIRED" || strings.Contains(a.Refused.Text, "GOVERNED_EVIDENCE") {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	if ops.sends() != 0 {
		t.Fatal("something was sent")
	}
}

func TestAWrongRoleAWrongPermissionAndABadBodyStartNothing(t *testing.T) { // A2022, design note 7.3
	r, ops, _ := opsRig(t)
	for person, body := range map[string]string{"audit-person": stop, "approver-person": stop, "stop-person": release} {
		b := r.browser()
		b.signIn(person)
		if res := b.post("/console/v1/actions", body); res.StatusCode != 404 {
			t.Errorf("%s: %d %s", person, res.StatusCode, res.Body)
		}
	}
	b := r.browser()
	b.signIn("stop-person") // may stop, may not raise a mode
	if res := b.post("/console/v1/actions", raise); res.StatusCode != 404 {
		t.Errorf("a person who may only stop started a mode change: %d", res.StatusCode)
	}
	if res, a := b.start(stop); res.StatusCode != 200 || a.RedirectTo == nil {
		t.Errorf("a person who may stop was refused: %d %s", res.StatusCode, res.Body)
	}
	b = r.browser()
	b.signIn("ops-person")
	for name, body := range map[string]string{
		"unknown member": `{"kind":"brake.engage","tenant_id":"ten_other1"}`, "a person": `{"kind":"brake.engage","principal":"usr_boss"}`, "unknown kind": `{"kind":"handoff.open"}`,
		"approval kind": `{"kind":"approval.answer"}`, "mode without capability": `{"kind":"mode.change","mode":"OFF"}`, "bad mode": `{"kind":"mode.change","capability_id":"tst.cap.example_write","mode":"TURBO"}`,
		"two objects": stop + stop, "empty": ``, "not json": `kind=brake.engage`, "scope smuggled": `{"kind":"brake.engage","scope_kind":"capability","scope_key":"x"}`,
	} {
		if res := b.post("/console/v1/actions", body); res.StatusCode == 200 {
			t.Errorf("%s: accepted: %s", name, res.Body)
		}
	}
	if ops.sends() != 0 {
		t.Fatal("something was sent")
	}
}

func TestAWriteWithoutTheCSRFValueTheOriginOrTheSessionIsRefused(t *testing.T) { // design note 5.3
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	if res := b.postNoCSRF("/console/v1/actions", stop); res.StatusCode != 403 {
		t.Errorf("no CSRF: %d", res.StatusCode)
	}
	if res := b.do("POST", "/console/v1/actions", map[string]string{"X-Noema-CSRF": b.csrf(), "Origin": "https://evil.example.invalid", "Content-Type": "application/json"}, stop); res.StatusCode != 403 {
		t.Errorf("another origin: %d", res.StatusCode)
	}
	if res := b.do("POST", "/console/v1/actions/confirm", map[string]string{"Origin": b.r.srv.URL, "Content-Type": "application/json"}, ""); res.StatusCode != 403 {
		t.Errorf("a confirmation with no CSRF value: %d", res.StatusCode)
	}
	if res := r.browser().do("POST", "/console/v1/actions", map[string]string{"Origin": r.srv.URL, "Content-Type": "application/json"}, stop); res.StatusCode != 401 {
		t.Errorf("no session: %d", res.StatusCode)
	}
	if ops.sends() != 0 {
		t.Fatal("something was sent")
	}
}

func TestACallbackWithNoCookieAnotherBrowserAReplayOrAnErrorFromTheProviderMakesNothing(t *testing.T) { // A2021, login CSRF
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	_, a := b.start(raise)
	loc := b.idp(*a.RedirectTo, "ops-person")
	if res := r.browser().get(loc); res.StatusCode != 303 || !strings.Contains(res.Header.Get("Location"), "action=failed") { // another browser, with no cookie
		t.Fatalf("another browser: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	// the sign-in was spent by nobody: the owner's callback is still good, and only once
	ready(t, b.get(loc))
	failed(t, b.get(loc))
	if res := b.get("/console/v1/actions/callback?error=login_required&state=x"); res.StatusCode != 303 || !strings.Contains(res.Header.Get("Location"), "action=failed") {
		t.Fatalf("an error from the provider: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	if res := b.get("/console/v1/actions/callback"); res.StatusCode != 303 {
		t.Fatalf("a callback with nothing: %d", res.StatusCode)
	}
	if ops.sends() != 0 {
		t.Fatal("a callback sent something: only a confirmation does")
	}
}

func TestAnActionOfAnotherPersonAndAnExpiredOneAreNotConfirmed(t *testing.T) { // INV-12, INV-21
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	_, cb := b.act(release, "stop-person") // a fresh sign-in: the session's person is not the person who signed in at the provider
	failed(t, cb)
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 {
		t.Fatalf("%d", res.StatusCode)
	}
	_, a := b.start(stop)
	loc := b.idp(*a.RedirectTo, "ops-person")
	r.clk.Add(6 * time.Minute) // past the life of a begun action (and past the life of the session's idle length: sign in again)
	b2 := r.browser()
	b2.signIn("ops-person")
	if res := b2.get(loc); res.StatusCode != 303 || strings.Contains(res.Header.Get("Location"), "ready") {
		t.Fatalf("an expired action: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	if ops.sends() != 0 {
		t.Fatal("something was sent")
	}
}

func TestWhenTheOpsProcessIsUnreachableTheAnswerIsNotConfirmedAndNothingIsSentAgain(t *testing.T) { // A2021
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	ops.err = opsclient.ErrUnavailable
	_, cb := b.act(stop, "ops-person")
	ready(t, cb)
	res := b.post("/console/v1/actions/confirm", "")
	if res.StatusCode != 503 || !strings.Contains(res.Body, "DEPENDENCY_UNAVAILABLE") || !strings.Contains(res.Body, "could not confirm") {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	ops.err = nil
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || ops.sends() != 1 {
		t.Fatalf("after: %d, sends %d", res.StatusCode, ops.sends())
	}
}

func TestARefusalOfTheOpsProcessIsPlainWordsAndTheReplayOfATokenIsNamedAsSuch(t *testing.T) { // A2021, A2023
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	ops.brake = opsclient.BrakeAnswer{RefusedCode: "TOKEN_REPLAYED"}
	_, cb := b.act(stop, "ops-person")
	ready(t, cb)
	res := b.post("/console/v1/actions/confirm", "")
	var out contracts.ConsoleActionResultV1
	if res.StatusCode != 200 || json.Unmarshal([]byte(res.Body), &out) != nil || string(out.Result) != "REFUSED" || out.Refused == nil || string(out.Refused.Code) != "TOKEN_REPLAYED" || !strings.Contains(string(out.Refused.Text), "already used") {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	ops.mode = opsclient.ModeAnswer{RefusedCode: "STALE_VERSION"}
	_, cb = b.act(raise, "ops-person")
	ready(t, cb)
	res = b.post("/console/v1/actions/confirm", "")
	var m contracts.ConsoleModeChangeResultV1
	if res.StatusCode != 200 || json.Unmarshal([]byte(res.Body), &m) != nil || string(m.Result) != "REFUSED" || m.Refused == nil || string(m.Refused.Code) != "STALE_VERSION" || strings.Contains(string(m.Refused.Text), "STALE_VERSION") {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
}

func TestNoTokenNoOneTimeIDAndNoSubjectReachesAPageACookieValueOrALog(t *testing.T) { // INV-12, AGENT-13
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	var all strings.Builder
	st, a := b.start(raise)
	all.WriteString(st.Body)
	loc := b.idp(*a.RedirectTo, "ops-person")
	cb := b.get(loc)
	all.WriteString(cb.Header.Get("Location"))
	conf := b.post("/console/v1/actions/confirm", "")
	all.WriteString(conf.Body)
	all.WriteString(b.get("/console/v1/capabilities").Body)
	all.WriteString(b.sessionJSON().Body)
	all.WriteString(r.logs.String())
	if len(ops.modeCall) != 1 {
		t.Fatalf("sends %d", len(ops.modeCall))
	}
	for _, leak := range []string{ops.modeCall[0].token, "ota_", "usr_opsone", "usr_other1", "sha256:"} {
		if strings.Contains(all.String(), leak) {
			t.Errorf("a page or a log holds %q", leak)
		}
	}
	for _, c := range b.jr.Cookies(mustURL(r.srv.URL)) {
		if strings.Contains(c.Value, ops.modeCall[0].token) || strings.Contains(c.Value, "ota_") {
			t.Errorf("cookie %s holds a token or an ID", c.Name)
		}
	}
}

func TestTheActionCookieIsHostPrefixedHttpOnlyAndLaxAndTheSessionIsStillStrict(t *testing.T) { // design note 5.2
	r, _, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	res, _ := b.start(stop)
	found := false
	for _, c := range res.Cookies() {
		if c.Name == "__Host-noema_action" {
			found = true
			if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" || c.MaxAge <= 0 {
				t.Errorf("%+v", c)
			}
		}
	}
	if !found {
		t.Fatal("no action cookie")
	}
}

func TestTheSessionOffersOnlyTheActionsTheGroupsPermit(t *testing.T) { // A2022
	r, _, _ := opsRig(t)
	for person, want := range map[string]string{"ops-person": "mode.change,brake.engage,brake.clear,handoff.open", "stop-person": "brake.engage", "audit-person": "", "approver-person": "approval.answer"} {
		b := r.browser()
		b.signIn(person)
		var s contracts.ConsoleSessionV1
		if err := json.Unmarshal([]byte(b.sessionJSON().Body), &s); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, a := range s.Actions {
			got = append(got, string(a))
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%s: %v, want %s", person, got, want)
		}
	}
}

func TestWithNoActionsComposedTheRoutesAreTheOneNotFound(t *testing.T) { // AGENT-16
	r := newRig(t)
	b := r.browser()
	b.signIn("ops-person")
	ref := b.get("/console/v1/nothing-here")
	for _, c := range []struct{ m, p string }{{"GET", "/console/v1/capabilities"}, {"GET", "/console/v1/capabilities/tst.cap.example_write/preview?mode=OFF"}, {"GET", "/console/v1/actions/callback"}} {
		if res := b.do(c.m, c.p, nil, ""); res.StatusCode != 404 || norm(res.Body) != norm(ref.Body) {
			t.Errorf("%s %s: %d", c.m, c.p, res.StatusCode)
		}
	}
	if res := b.post("/console/v1/actions", stop); res.StatusCode != 404 {
		t.Errorf("%d", res.StatusCode)
	}
}

func TestAFreshnessTheBrowserSuppliesIsNeverRead(t *testing.T) { // A2138.2, A2021: only the signed auth_time counts
	r, ops, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	for _, body := range []string{`{"kind":"brake.clear","auth_time":9999999999}`, `{"kind":"brake.clear","fresh":true}`, `{"kind":"brake.clear","amr":["hwk"]}`} {
		if res := b.post("/console/v1/actions", body); res.StatusCode == 200 {
			t.Errorf("%s: accepted", body)
		}
	}
	// a stale provider token, whatever the callback's address says
	r.idp.IgnoreFreshLogin(true)
	r.idp.AddPerson("ops-person", idptest.Person{Subject: "usr_opsone", Groups: []string{"noema-ops"}, AuthAgo: 20 * time.Minute, AMR: []string{"pwd", "hwk"}})
	_, a := b.start(release)
	loc := b.idp(*a.RedirectTo, "ops-person")
	failed(t, b.get(loc+"&auth_time=9999999999&amr=hwk&fresh=true"))
	if ops.sends() != 0 {
		t.Fatal("something was sent")
	}
}

func TestOnlyTheExactCallbackPathIsServed(t *testing.T) { // A2138.3: no prefix, no trailing slash, no case folding
	r, _, _ := opsRig(t)
	b := r.browser()
	ref := b.get("/console/v1/nothing-here")
	for _, p := range []string{"/console/v1/actions/callback/", "/Console/v1/actions/callback", "/console/v1/actions/callback/x", "/console/v1/actions/callbac", "//console/v1/actions/callback", "/console/v1/actions/./callback", "/console/v1/actions/callback%2F"} {
		if res := b.get(p); res.StatusCode != 404 || norm(res.Body) != norm(ref.Body) {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
}
