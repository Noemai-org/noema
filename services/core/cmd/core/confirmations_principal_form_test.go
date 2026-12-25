package main

// TRU-25 (A1836; REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; A761, A1789; SYNTHETIC): a principal id with a colon cannot be recorded as an actor (<kind>:<id>), so the route refuses it explicitly: 403
// APPROVER_NOT_ELIGIBLE with its own fixed log line and its own counted outcome, never a 503 that reads as an outage and never a refusal that is dropped without a trace. A refusal of such a principal that
// cannot be noted is logged and counted as not recorded, with the reason.

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

type countedMetric struct {
	mu  sync.Mutex
	got []string // outcome + "/" + recorded
}

func (m *countedMetric) ConfirmationRefused(outcome string, recorded bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := "not_recorded"
	if recorded {
		r = "recorded"
	}
	m.got = append(m.got, outcome+"/"+r)
}

func formRig(t *testing.T, src confirm.StandingSource, sink ConfirmationRefusals, m RefusalMetrics, buf *bytes.Buffer) *stRig {
	t.Helper()
	r := &stRig{iss: edgetest.NewIssuer(t), rq: confRequest("MAKER_CHECKER"), rc: &confAnswers{}}
	clk := clock.NewManual(apiEpoch)
	e := sessionEnv(t, r.iss)
	e[edge.EnvTenants] = confTenant
	cfg := confirmationRouteConfig{Requests: r.rq, Answers: r.rc, Clock: clk, Timeout: time.Second, Evidence: confGate(r.rq), Standing: src, Refusals: sink, Metrics: m,
		Logger: slog.New(slog.NewJSONHandler(buf, nil)), Continue: func(_, requestID string) { r.continued = append(r.continued, requestID) }}
	h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{confirmationRoute(cfg)})
	if err != nil || h == nil {
		t.Fatalf("edge: %v, %v", h, err)
	}
	r.h = h
	return r
}

type colonSink struct {
	mu    sync.Mutex
	calls int
}

func (s *colonSink) NoteRefusal(context.Context, ConfirmationRefusal) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return false, ErrConfirmationPrincipalForm
}

// A2135: a principal id with a colon cannot sign in, so it never reaches the route (the first line is the edge's, session.WithPrincipalRefusals and ValidatePrincipal). The route's own refusal, below, stays as
// the second line for an id outside the one format that the edge lets through (here an `@`, which the store's principal format refuses); the tests of it use such an id.
func TestAColonPrincipalNeverReachesTheRouteAndNothingIsRecordedByIt(t *testing.T) {
	var buf bytes.Buffer
	met := &countedMetric{}
	sink := &refusalSink{}
	r := formRig(t, activeFor("prn:apr"), sink, met, &buf)
	code, body := r.answer(session.RoleApprover, "prn:apr", "ACCEPT")
	if e, _ := errBodyOf(t, body); code != http.StatusUnauthorized || e != "SESSION_INVALID" {
		t.Fatalf("%d %s, want 401 SESSION_INVALID", code, body)
	}
	if r.rc.calls != 0 || len(r.continued) != 0 || sink.calls != 0 || len(met.got) != 0 {
		t.Errorf("the route was reached: %d answers, %d continuations, %d notes, metric %v", r.rc.calls, len(r.continued), sink.calls, met.got)
	}
}

// The store refuses the answer of a principal whose id is outside the one format: the route says so, it is not a 503.
func TestAnAnswerByAPrincipalWithAColonIsRefusedNotUnavailable(t *testing.T) {
	var buf bytes.Buffer
	met := &countedMetric{}
	sink := &refusalSink{}
	r := formRig(t, activeFor("prn@apr"), sink, met, &buf)
	r.rc.err = ErrConfirmationPrincipalForm
	code, body := r.answer(session.RoleApprover, "prn@apr", "ACCEPT")
	if e, _ := errBodyOf(t, body); code != http.StatusForbidden || e != "APPROVER_NOT_ELIGIBLE" {
		t.Fatalf("%d %s, want 403 APPROVER_NOT_ELIGIBLE", code, body)
	}
	if !strings.Contains(buf.String(), `"msg":"confirmation answer refused: principal id form"`) || !strings.Contains(buf.String(), `"outcome":"principal_form"`) {
		t.Errorf("log %q, want the fixed principal-form line", buf.String())
	}
	if len(met.got) != 1 || met.got[0] != "principal_form/not_recorded" {
		t.Errorf("metric %v, want one principal_form/not_recorded", met.got)
	}
	if len(r.continued) != 0 || sink.calls != 0 {
		t.Errorf("%d continuations and %d notes after a refusal that cannot be recorded", len(r.continued), sink.calls)
	}
}

// The normal principal is unchanged: an answer is accepted, with no refusal line and no count.
func TestAPlainPrincipalIsUnchanged(t *testing.T) {
	var buf bytes.Buffer
	met := &countedMetric{}
	r := formRig(t, activeFor("prn_apr"), &refusalSink{}, met, &buf)
	if code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("%d %s", code, body)
	}
	if buf.Len() != 0 || len(met.got) != 0 {
		t.Errorf("log %q, metric %v for an accepted answer", buf.String(), met.got)
	}
}

// A revoked principal with a colon is refused as before; the note of it cannot be written, and that is logged with its reason and counted as not recorded, never dropped.
func TestARefusalThatCannotBeNotedForAColonIsLoggedAndCounted(t *testing.T) {
	var buf bytes.Buffer
	met := &countedMetric{}
	sink := &colonSink{}
	r := formRig(t, &stFake{by: map[string]confirm.Standing{"prn@apr": confirm.StandingRevoked}}, sink, met, &buf)
	code, body := r.answer(session.RoleApprover, "prn@apr", "ACCEPT")
	if e, _ := errBodyOf(t, body); code != http.StatusForbidden || e != "APPROVER_NOT_ELIGIBLE" || sink.calls != 1 {
		t.Fatalf("%d %s (note calls %d)", code, body, sink.calls)
	}
	if !strings.Contains(buf.String(), `"msg":"confirmation refusal could not be recorded: principal id form"`) {
		t.Errorf("log %q, want the line that names the reason", buf.String())
	}
	if len(met.got) != 1 || met.got[0] != "standing/not_recorded" {
		t.Errorf("metric %v, want standing/not_recorded", met.got)
	}
	// any other note failure keeps its own line
	var buf2 bytes.Buffer
	r2 := formRig(t, &stFake{by: map[string]confirm.Standing{}}, &refusalSink{err: errors.New("the Record is down")}, nil, &buf2)
	r2.answer(session.RoleApprover, "prn_apr", "ACCEPT")
	if !strings.Contains(buf2.String(), `"msg":"confirmation refusal could not be recorded"`) || strings.Contains(buf2.String(), "principal id form") {
		t.Errorf("log %q, want the generic line", buf2.String())
	}
}

// The store adapter maps the typed store error to the route's, and only that one.
func TestTheStoreAdapterMapsThePrincipalColonError(t *testing.T) {
	if err := mapConfirmationError(trustpg2.ErrPrincipalColon); !errors.Is(err, ErrConfirmationPrincipalForm) {
		t.Errorf("ErrPrincipalColon -> %v", err)
	}
	if err := mapConfirmationError(trustpg2.ErrRequestForm); errors.Is(err, ErrConfirmationPrincipalForm) {
		t.Error("a plain form error was mapped to the principal-form refusal")
	}
	if _, err := (confirmationStores{}).NoteRefusal(context.Background(), ConfirmationRefusal{TenantID: "ten_zz"}); err == nil {
		t.Error("a tenant with no store noted a refusal")
	}
	// the real store adapter: a principal with a colon is refused before any database call, and the adapter gives the route its own error
	clk := clock.NewManual(apiEpoch)
	stores := confirmationStores{confTenant: trustpg2.Requests{Pool: new(pgxpool.Pool), IDs: ids.New(clk, nil), Events: trustpg2.RecordEvents{}}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ok, err := stores.NoteRefusal(ctx, ConfirmationRefusal{TenantID: confTenant, RequestID: confRequestID, PrincipalID: "prn:apr", PrincipalKind: "approver"})
	if ok || !errors.Is(err, ErrConfirmationPrincipalForm) {
		t.Errorf("NoteRefusal of a principal with a colon: %v %v, want the route's principal-form error", ok, err)
	}
	if _, err := stores.Answer(ctx, ConfirmationAnswerInput{TenantID: confTenant, RequestID: confRequestID, ApproverID: "prn:apr", ApproverKind: "approver", Roles: []string{"approver"}, Response: confirm.Accept}); !errors.Is(err, ErrConfirmationPrincipalForm) {
		t.Errorf("Answer by a principal with a colon: %v, want the route's principal-form error", err)
	}
}
