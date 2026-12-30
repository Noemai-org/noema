package main

// EDG-01 / noema#601, ruling A243 (interim, relayed, not yet committed): GET /v1/investigations/{id} answers the current public stage of the caller's own investigation:
// {schema_version, state}, state one of the six public stages (A187), never an internal state name. The reader (a read-only store method, A243) is a port here; it returns the
// internal state of an investigation that belongs to this tenant AND this principal, and found=false otherwise. Absent, another principal's, another tenant's and a malformed
// ID are all the one not-found shape of errors.v3 (the same bytes as a route that does not exist). REQ-API-001, REQ-UI-001, INV-12. Fakes below are SYNTHETIC.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

// invTenant is a tenant in the Record's form (ten_...); the edge's own test tenant is not one.
const invTenant = "ten_aa"

const invID = "inv_01ARZ3NDEKTSV4RRFFQ69G5FAV"

type fakeReader struct {
	state             orchestrator.State
	found             bool
	err               error
	calls             int
	tenant, principal string
	id                string
}

func (f *fakeReader) Read(_ context.Context, tenant, principal, id string) (orchestrator.State, bool, error) {
	f.calls++
	f.tenant, f.principal, f.id = tenant, principal, id
	return f.state, f.found, f.err
}

func invAPI(t *testing.T, iss *edgetest.Issuer, r InvestigationReader) http.Handler {
	t.Helper()
	clk := clock.NewManual(apiEpoch)
	e := sessionEnv(t, iss)
	e[edge.EnvTenants] = invTenant
	h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{investigationRoute(r)})
	if err != nil || h == nil {
		t.Fatalf("edge: %v, %v", h, err)
	}
	return h
}

func getInv(h http.Handler, authz, id string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/v1/investigations/"+id, nil)
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errBody(t *testing.T, rec *httptest.ResponseRecorder) (code, corr string) {
	t.Helper()
	var env struct {
		Error struct {
			Code          string `json:"code"`
			CorrelationID string `json:"correlation_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return env.Error.Code, env.Error.CorrelationID
}

// The answer is exactly {schema_version, state}, and the reader is asked as the SESSION's tenant and principal and the path's ID (INV-12).
func TestTheStageIsAnsweredToTheOwnersSession(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	fr := &fakeReader{state: "EVALUATING", found: true}
	h := invAPI(t, iss, fr)
	rec := getInv(h, bearer(iss, session.RoleEndUser, invTenant), invID)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["schema_version"] != "1.0" || got["state"] != "working" {
		t.Errorf("body %v; want exactly {schema_version: 1.0, state: working}", got)
	}
	if fr.tenant != invTenant || fr.principal != "prn_1" || fr.id != invID || fr.calls != 1 {
		t.Errorf("reader asked %q %q %q (%d calls); want the session's tenant and principal and the path's ID, once", fr.tenant, fr.principal, fr.id, fr.calls)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("content type %q", ct)
	}
}

// Every internal state is answered as a public stage and its own name never appears in the body (A187).
func TestNoInternalStateNameLeavesTheRoute(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	tbl, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	six := map[string]bool{"understanding": true, "needs_input": true, "needs_confirmation": true, "working": true, "answered": true, "unavailable": true}
	for _, s := range tbl.States() {
		h := invAPI(t, iss, &fakeReader{state: s, found: true})
		rec := getInv(h, bearer(iss, session.RoleEndUser, invTenant), invID)
		var got struct {
			State string `json:"state"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || !six[got.State] || strings.Contains(rec.Body.String(), string(s)) {
			t.Errorf("%s: %d %s", s, rec.Code, rec.Body.String())
		}
	}
}

// Absent, another principal's, another tenant's (all found=false) and malformed IDs are the one not-found shape, the same bytes as a route that does not exist (no oracle).
func TestNotFoundIsOneShapeWhateverTheReason(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	fr := &fakeReader{found: false}
	h := invAPI(t, iss, fr)
	auth := bearer(iss, session.RoleEndUser, invTenant)
	shape := func(rec *httptest.ResponseRecorder) string {
		var env map[string]map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("body %q: %v", rec.Body.String(), err)
		}
		delete(env["error"], "correlation_id")
		b, _ := json.Marshal(env)
		return http.StatusText(rec.Code) + string(b)
	}
	// the edge's own refusal (a role that may not call the route) is the shape every not-found here must have
	unknown := shape(getInv(h, bearer(iss, session.RoleOps, invTenant), invID))
	for name, id := range map[string]string{"absent": invID, "malformed": "inv_!!", "empty prefix": "x_01ARZ3NDEKTSV4RRFFQ69G5FAV", "too long": "inv_" + strings.Repeat("A", 40)} {
		rec := getInv(h, auth, id)
		code, _ := errBody(t, rec)
		if rec.Code != http.StatusNotFound || code != "NOT_FOUND_OR_NOT_AUTHORIZED" || shape(rec) != unknown {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	// the malformed IDs never reached the store
	if fr.calls != 1 {
		t.Errorf("the reader was called %d times; want 1 (the well-formed absent ID only)", fr.calls)
	}
}

// Only a customer: ops, audit and approver get the not-found shape and the reader is never called; no session is 401.
func TestOnlyACustomerReadsAnInvestigation(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	fr := &fakeReader{state: "RECEIVED", found: true}
	h := invAPI(t, iss, fr)
	for _, role := range []session.Role{session.RoleOps, session.RoleAudit, session.RoleApprover} {
		if rec := getInv(h, bearer(iss, role, invTenant), invID); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", role, rec.Code)
		}
	}
	if rec := getInv(h, "", invID); rec.Code != http.StatusUnauthorized {
		t.Errorf("no session: %d", rec.Code)
	}
	if fr.calls != 0 {
		t.Errorf("a refused request called the reader %d times", fr.calls)
	}
}

// A store that fails is 503 DEPENDENCY_UNAVAILABLE with the request's correlation ID in body and header and none of the error's text; a state outside the map is 500
// INTERNAL_SAFETY_BLOCK and its name is not shown (fail closed, never a guess).
func TestFailuresAreSafeAndCarryTheCorrelationID(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	auth := bearer(iss, session.RoleEndUser, invTenant)
	down := getInv(invAPI(t, iss, &fakeReader{err: errors.New("pgx: connection refused to postgres://trust_rw:secret@db")}), auth, invID)
	code, corr := errBody(t, down)
	if down.Code != http.StatusServiceUnavailable || code != "DEPENDENCY_UNAVAILABLE" || corr == "corr_NONE" || corr != down.Header().Get(session.CorrelationHeader) ||
		strings.Contains(down.Body.String(), "pgx") || strings.Contains(down.Body.String(), "secret") {
		t.Errorf("store failure: %d %s (header %q)", down.Code, down.Body.String(), down.Header().Get(session.CorrelationHeader))
	}
	odd := getInv(invAPI(t, iss, &fakeReader{state: "FROZEN", found: true}), auth, invID)
	code, corr = errBody(t, odd)
	if odd.Code != http.StatusInternalServerError || code != "INTERNAL_SAFETY_BLOCK" || corr != odd.Header().Get(session.CorrelationHeader) || strings.Contains(odd.Body.String(), "FROZEN") {
		t.Errorf("unknown state: %d %s", odd.Code, odd.Body.String())
	}
}

// With no reader the route refuses (503), it never answers a default stage.
func TestWithNoReaderTheRouteRefuses(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	rec := getInv(invAPI(t, iss, nil), bearer(iss, session.RoleEndUser, invTenant), invID)
	if code, _ := errBody(t, rec); rec.Code != http.StatusServiceUnavailable || code != "DEPENDENCY_UNAVAILABLE" {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

// Mounted through the real API builder: a customer reads the stage with a reader configured; ops, audit and approver get the not-found shape; with no reader there is no route
// at all (404 for a customer, never a default stage). A246 as relayed: the route was waiting on noema#617's compose change, now merged.
func TestTheInvestigationRouteIsMountedForACustomerAndOnlyWithAReader(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	fr := &fakeReader{state: "AWAITING_CONFIRMATION", found: true}
	with := conversationAPI(t, iss, Components{Investigations: fr})
	rec := getInv(with, bearer(iss, session.RoleEndUser, invTenant), invID)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"needs_confirmation"`) {
		t.Fatalf("customer: %d %s", rec.Code, rec.Body.String())
	}
	for _, role := range []session.Role{session.RoleOps, session.RoleAudit, session.RoleApprover} {
		if r := getInv(with, bearer(iss, role, invTenant), invID); r.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", role, r.Code)
		}
	}
	if r := getInv(with, "", invID); r.Code != http.StatusUnauthorized {
		t.Errorf("no session: %d", r.Code)
	}
	without := conversationAPI(t, iss, Components{Records: &failingDBs{}, AccessLog: discardLog()})
	if r := getInv(without, bearer(iss, session.RoleEndUser, invTenant), invID); r.Code != http.StatusNotFound {
		t.Errorf("no reader: %d, want 404 (no route)", r.Code)
	}
}

// C2's P2 on #646: the body is the contract. Each answer decodes with investigation-response.v1's own strict UnmarshalJSON (closed shape, a stage of the six), so a renamed member
// or a new required one fails here and not at the client.
func TestTheBodyIsInvestigationResponseV1(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	tbl, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range tbl.States() {
		h := invAPI(t, iss, &fakeReader{state: s, found: true})
		rec := getInv(h, bearer(iss, session.RoleEndUser, invTenant), invID)
		var got contracts.InvestigationResponseV1
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.SchemaVersion != "1.0" || got.LastAnswer != nil || got.CaseRefMasked != nil {
			t.Errorf("%s: %d %s does not decode as investigation-response.v1 (or carries an answer it should not yet)", s, rec.Code, rec.Body.String())
		}
	}
}

// C2's P3 on #646: one person's investigation state is never kept by a shared cache or the browser: Cache-Control: no-store on the 200 and on every error this route writes.
func TestEveryAnswerOfTheRouteIsNoStore(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	auth := bearer(iss, session.RoleEndUser, invTenant)
	cases := map[string]*httptest.ResponseRecorder{
		"found":         getInv(invAPI(t, iss, &fakeReader{state: "EVALUATING", found: true}), auth, invID),
		"absent":        getInv(invAPI(t, iss, &fakeReader{found: false}), auth, invID),
		"malformed id":  getInv(invAPI(t, iss, &fakeReader{found: true}), auth, "inv_!!"),
		"store failure": getInv(invAPI(t, iss, &fakeReader{err: errors.New("down")}), auth, invID),
		"unmapped":      getInv(invAPI(t, iss, &fakeReader{state: "FROZEN", found: true}), auth, invID),
		"no reader":     getInv(invAPI(t, iss, nil), auth, invID),
	}
	for name, rec := range cases {
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s (%d): Cache-Control %q, want no-store", name, rec.Code, got)
		}
	}
}

// CON-07 (REQ-API-001, REQ-SEC-003, INV-12, AGENT-13): the response of the explanation route (GET /v1/investigations/{id}; the path and the contract name investigation-response.v1 are kept, a rename is its own change) is checked by the one payload guard before it leaves, whatever member holds the text. A
// recorded answer with a run of more than four digits in any string is not sent: the person gets the safe error shape and nothing of the body. Fakes below are SYNTHETIC.

// answeringFake is a reader that also holds a recorded answer, the optional second face of the route (A1957).
type answeringFake struct {
	fakeReader
	answer *explanation.Answer
}

func (a *answeringFake) LastAnswer(context.Context, string, string) (*explanation.Answer, error) {
	return a.answer, nil
}

func cleanAnswer() *explanation.Answer {
	const body = `{
		"schema_version": "1.0",
		"found": ["The transfer to the account ending 1234 is recorded."],
		"not_known": [{"what": "The bank's reply", "why": "It has not arrived yet."}],
		"done": {"summary": "We checked the transfer.", "verified": true},
		"advice": {"do": ["Keep the receipt."], "do_not": ["Send it again."]},
		"next": {"what": "We will tell you", "when": "by the end of the week"}
	}`
	var a explanation.Answer
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		panic(err)
	}
	return &a
}

// getAnswered reads the explanation route when it holds the given explanation, as the principal.
func getAnswered(t *testing.T, a *explanation.Answer) *httptest.ResponseRecorder {
	t.Helper()
	iss := edgetest.NewIssuer(t)
	fr := &answeringFake{fakeReader: fakeReader{state: "COMPLETED", found: true}, answer: a}
	return getInv(invAPI(t, iss, fr), bearer(iss, session.RoleEndUser, invTenant), invID)
}

// A digit run longer than four, in any string member of the answer, is refused: the safe error shape, no-store, and none of the body (the run, the words around it).
func TestTheExplanationRouteRefusesAnExplanationWithADigitRun(t *testing.T) {
	const run = "4111111111111111"
	members := map[string]func(*explanation.Answer){
		"found":          func(a *explanation.Answer) { a.Found[0] = "The account " + run + " is recorded." },
		"not_known.what": func(a *explanation.Answer) { a.NotKnown[0].What = run },
		"not_known.why":  func(a *explanation.Answer) { a.NotKnown[0].Why = "Reference " + run },
		"done.summary":   func(a *explanation.Answer) { a.Done.Summary = "Checked " + run },
		"advice.do":      func(a *explanation.Answer) { a.Advice.Do[0] = run },
		"advice.do_not":  func(a *explanation.Answer) { a.Advice.DoNot[0] = run },
		"next.what":      func(a *explanation.Answer) { a.Next.What = run },
		"next.when":      func(a *explanation.Answer) { w := run; a.Next.When = &w },
		"spaced run":     func(a *explanation.Answer) { a.Found[0] = "The account 4111 1111 1111 1111 is recorded." },
		"five digits":    func(a *explanation.Answer) { a.Found[0] = "Account 12345 is recorded." },
	}
	for name, mutate := range members {
		a := cleanAnswer()
		mutate(a)
		rec := getAnswered(t, a)
		code, corr := errBody(t, rec)
		if rec.Code != http.StatusInternalServerError || code != "INTERNAL_SAFETY_BLOCK" || corr == "" || rec.Header().Get("Cache-Control") != "no-store" ||
			strings.Contains(rec.Body.String(), "4111") || strings.Contains(rec.Body.String(), "12345") || strings.Contains(rec.Body.String(), "is recorded") {
			t.Errorf("%s: %d %s (cache %q); want the safe 500 shape and nothing of the answer", name, rec.Code, rec.Body.String(), rec.Header().Get("Cache-Control"))
		}
	}
}

// A masked value (at most four digits in a run) passes, and a clean response is sent byte for byte as the canonical form of the contract's own value.
func TestTheExplanationRouteLeavesACleanExplanationUnchanged(t *testing.T) {
	a := cleanAnswer()
	rec := getAnswered(t, a)
	want, err := crypto.CanonicalJSON(contracts.InvestigationResponseV1{SchemaVersion: "1.0", State: "answered", LastAnswer: a})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), want) {
		t.Errorf("%d %s; want 200 and the canonical body %s", rec.Code, rec.Body.String(), want)
	}
	// a run of exactly four digits is the mask's own limit
	b := cleanAnswer()
	b.Found[0] = "Account ending 1234."
	if r := getAnswered(t, b); r.Code != http.StatusOK {
		t.Errorf("four digits: %d %s", r.Code, r.Body.String())
	}
}

// The refusal writes no log line that carries the value or the answer's words (AGENT-13, A1310).
func TestTheRefusalOfAnAnswerLogsNoValue(t *testing.T) {
	var buf bytes.Buffer
	oldLog, oldSlog := log.Writer(), slog.Default()
	log.SetOutput(&buf)
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer func() { log.SetOutput(oldLog); slog.SetDefault(oldSlog) }()
	a := cleanAnswer()
	a.Found[0] = "The account 4111111111111111 is recorded."
	rec := getAnswered(t, a)
	if rec.Code != http.StatusInternalServerError || strings.Contains(buf.String(), "4111") || strings.Contains(buf.String(), "is recorded") {
		t.Errorf("status %d, log %q; want a refusal and no value in any log line", rec.Code, buf.String())
	}
}
