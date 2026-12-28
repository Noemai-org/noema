package main

// A786 (REQ-API-001, REQ-AMB-001, REQ-AMB-004; INV-02, INV-12; AGENT-09): POST /v1/conversations/{conversation_ref}/messages takes the answer to a SLOT question: a message with a
// clarification_id and the customer's own words in `text`. The session gives the tenant and the principal; the body names none. The text goes to the handler as untrusted text and nowhere else.

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/understanding"
)

type msgAnswerer struct {
	err   error
	calls []msgCall
	noDL  bool
}

type msgCall struct {
	s            understanding.Session
	clarID, text string
}

func (m *msgAnswerer) Answer(ctx context.Context, s understanding.Session, clarID, text string) (slotanswer.Result, error) {
	if _, ok := ctx.Deadline(); !ok {
		m.noDL = true
	}
	m.calls = append(m.calls, msgCall{s, clarID, text})
	return slotanswer.Result{IntentRef: "int_1", Outcome: "ALLOW"}, m.err
}

const msgPath = "/v1/conversations/inv_01ARZ3NDEKTSV4RRFFQ69G5FAV/messages"

func msgAPI(t *testing.T, a SlotAnswerer) (http.Handler, *edgetest.Issuer) {
	t.Helper()
	iss := edgetest.NewIssuer(t)
	clk := clock.NewManual(apiEpoch)
	e := sessionEnv(t, iss)
	e[edge.EnvTenants] = confTenant
	h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{messagesRoute(messagesRouteConfig{Answers: a, Clock: clk, Timeout: time.Second})})
	if err != nil || h == nil {
		t.Fatalf("edge: %v, %v", h, err)
	}
	return h, iss
}

func TestASlotAnswerGoesToTheHandlerAsTheSessionsTenantAndPrincipal(t *testing.T) {
	a := &msgAnswerer{}
	h, iss := msgAPI(t, a)
	rec := confPost(h, confToken(iss, session.RoleEndUser, "usr_77"), msgPath, `{"request_id":"3b1f2c9e-0d4a-4c8e-9b7a-1e2d3c4b5a69","clarification_id":"clr_ABC123","text":"last Tuesday"}`)
	if rec.Code != http.StatusAccepted || len(a.calls) != 1 || a.noDL {
		t.Fatalf("status %d, calls %d, no deadline %v; body %s", rec.Code, len(a.calls), a.noDL, rec.Body.String())
	}
	c := a.calls[0]
	if c.s.TenantID != confTenant || c.s.PrincipalID != "usr_77" || c.clarID != "clr_ABC123" || c.text != "last Tuesday" || c.s.AuthnRef == "" {
		t.Fatalf("call %+v", c)
	}
}

func TestAMessageThatIsNotASlotAnswerIsRefusedAndCallsNothing(t *testing.T) {
	for name, body := range map[string]string{
		"text with no clarification":   `{"request_id":"3b1f2c9e-0d4a-4c8e-9b7a-1e2d3c4b5a69","text":"hello"}`,
		"a clarification with no text": `{"request_id":"3b1f2c9e-0d4a-4c8e-9b7a-1e2d3c4b5a69","clarification_id":"clr_ABC123"}`,
		"an option answer":             `{"request_id":"3b1f2c9e-0d4a-4c8e-9b7a-1e2d3c4b5a69","clarification_id":"clr_ABC123","option_id":"opt_a"}`,
		"a person in the body":         `{"request_id":"3b1f2c9e-0d4a-4c8e-9b7a-1e2d3c4b5a69","clarification_id":"clr_ABC123","text":"x","principal_ref":"usr_other"}`,
		"not json":                     `clarify`,
	} {
		a := &msgAnswerer{}
		h, iss := msgAPI(t, a)
		if rec := confPost(h, confToken(iss, session.RoleEndUser, "usr_77"), msgPath, body); rec.Code < 400 || rec.Code >= 500 || len(a.calls) != 0 {
			t.Errorf("%s: status %d, calls %d; want a 4xx and no call", name, rec.Code, len(a.calls))
		}
	}
}

func TestTheHandlersRefusalsMapToPublicErrorsWithNoText(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		want int
	}{
		"no such question": {slotanswer.ErrNotFound, http.StatusNotFound}, "not a slot question": {slotanswer.ErrNotSlotQuestion, http.StatusNotFound},
		"expired": {slotanswer.ErrExpired, http.StatusConflict}, "superseded": {slotanswer.ErrSuperseded, http.StatusConflict},
		"rejected": {slotanswer.ErrAnswerRejected, http.StatusBadRequest}, "incomplete": {slotanswer.ErrIncomplete, http.StatusBadRequest},
		"anything else": {errors.New("db password=SECRET"), http.StatusServiceUnavailable},
	} {
		h, iss := msgAPI(t, &msgAnswerer{err: c.err})
		rec := confPost(h, confToken(iss, session.RoleEndUser, "usr_77"), msgPath, `{"request_id":"3b1f2c9e-0d4a-4c8e-9b7a-1e2d3c4b5a69","clarification_id":"clr_ABC123","text":"x"}`)
		if rec.Code != c.want || strings.Contains(rec.Body.String(), "SECRET") || strings.Contains(rec.Body.String(), "clr_ABC123") {
			t.Errorf("%s: status %d body %s; want %d and no cause or id", name, rec.Code, rec.Body.String(), c.want)
		}
	}
}

func TestOnlyACustomerSessionMayAnswer(t *testing.T) {
	a := &msgAnswerer{}
	h, iss := msgAPI(t, a)
	for _, role := range []session.Role{session.RoleApprover, session.RoleAudit} {
		if rec := confPost(h, confToken(iss, role, "usr_77"), msgPath, `{"request_id":"3b1f2c9e-0d4a-4c8e-9b7a-1e2d3c4b5a69","clarification_id":"clr_ABC123","text":"x"}`); rec.Code != http.StatusNotFound { // the edge answers a role it does not allow as not found, the same as not authorised
			t.Errorf("%s: status %d, want 404", role, rec.Code)
		}
	}
	if rec := confPost(h, "", msgPath, `{}`); rec.Code != http.StatusUnauthorized || len(a.calls) != 0 {
		t.Errorf("no session: status %d, calls %d", rec.Code, len(a.calls))
	}
}

// AMB-03 (REQ-AMB-005, REQ-API-001; INV-12): an option_id goes to the option handler as the session's, with the request's own turn; a message with both answers or neither goes nowhere.
func TestAMB03AnOptionAnswerGoesToItsOwnHandler(t *testing.T) {
	const body = `{"request_id":"3b1f2c9e-0d4a-4c8e-9b7a-1e2d3c4b5a69","clarification_id":"clr_ABC123",`
	for name, c := range map[string]struct {
		body  string
		err   error
		calls int
		want  int
		code  string
	}{
		"an option":           {body + `"option_id":"opt_a"}`, nil, 1, http.StatusAccepted, ""},
		"both answers":        {body + `"option_id":"opt_a","text":"x"}`, nil, 0, http.StatusBadRequest, "INPUT_INVALID"},
		"options that lapsed": {body + `"option_id":"opt_a"}`, slotanswer.ErrStaleCandidateSet, 1, http.StatusConflict, "STALE_CANDIDATE_SET"},
		"a question for text": {body + `"option_id":"opt_a"}`, slotanswer.ErrNotOptionQuestion, 1, http.StatusNotFound, "NOT_FOUND_OR_NOT_AUTHORIZED"},
		"a missing fact":      {body + `"option_id":"opt_a"}`, slotanswer.ErrAnswerFacts, 1, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE"},
	} {
		iss := edgetest.NewIssuer(t)
		clk := clock.NewManual(apiEpoch)
		e := sessionEnv(t, iss)
		e[edge.EnvTenants] = confTenant
		slot, opts := &msgAnswerer{}, &msgAnswerer{err: c.err}
		h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{messagesRoute(messagesRouteConfig{Answers: slot, Options: opts, Clock: clk, Timeout: time.Second})})
		if err != nil {
			t.Fatal(err)
		}
		rec := confPost(h, confToken(iss, session.RoleEndUser, "usr_77"), msgPath, c.body)
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), c.code) || len(opts.calls) != c.calls || len(slot.calls) != 0 || opts.noDL {
			t.Errorf("%s: status %d body %s, calls %d and %d", name, rec.Code, rec.Body.String(), len(opts.calls), len(slot.calls))
		}
		if len(opts.calls) == 1 && (opts.calls[0].s.TenantID != confTenant || opts.calls[0].s.PrincipalID != "usr_77" || opts.calls[0].text != "opt_a") {
			t.Errorf("%s: call %+v", name, opts.calls[0])
		}
	}
}
