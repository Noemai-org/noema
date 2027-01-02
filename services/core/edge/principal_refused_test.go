package edge_test

// TRU-RELEASE-2c, A2135 (REQ-API-004, REQ-SEC-001, REQ-AUD-001; INV-12): through the real edge, a valid token for a principal whose id holds a colon is the one 401 and the handler never runs, and the
// refusal reaches the Record's sink once with the request's correlation. A principal with no colon is served. SYNTHETIC.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

type refusalSink struct {
	mu  sync.Mutex
	got []session.PrincipalRefusal
}

func (s *refusalSink) PrincipalRefused(_ context.Context, r session.PrincipalRefusal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = append(s.got, r)
	return nil
}

func TestAColonPrincipalIsRefusedAtTheEdgeAndRecorded(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	clk := clock.NewManual(epoch)
	calls := 0
	sink := &refusalSink{}
	h, err := edge.Protected(edge.Options{Verifier: newVerifier(t, iss, clk), IDs: ids.New(clk, nil), MaxBody: maxBody, Refusals: sink, Clock: clk, Routes: []edge.Route{
		{Pattern: "GET /v1/investigations", Roles: []session.Role{session.RoleEndUser}, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(200) })},
	}})
	if err != nil {
		t.Fatal(err)
	}
	do := func(sub string) *httptest.ResponseRecorder {
		c := edgetest.Good(epoch, session.RoleEndUser)
		c.Sub = sub
		req := httptest.NewRequest("GET", "/v1/investigations", nil)
		req.Header.Set("Authorization", "Bearer "+iss.Token(edgetest.Kid, c))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := do("usr_1"); rec.Code != 200 {
		t.Fatalf("a principal with no colon: %d", rec.Code)
	}
	rec := do("usr:1")
	if rec.Code != 401 || calls != 1 || strings.Contains(rec.Body.String(), "usr:1") || strings.Contains(strings.ToLower(rec.Body.String()), "colon") {
		t.Fatalf("a colon principal: %d, %d handler calls, body %s", rec.Code, calls, rec.Body.String())
	}
	do("usr:1")
	if len(sink.got) != 1 || sink.got[0].Reason != session.PrincipalRefusalColon || !strings.HasPrefix(sink.got[0].CorrelationID, "corr_") || sink.got[0].TenantID != edgetest.Tenant {
		t.Fatalf("recorded %+v", sink.got)
	}
	if got := rec.Header().Get(session.CorrelationHeader); got != sink.got[0].CorrelationID {
		t.Errorf("the event's correlation %q is not the response's %q", sink.got[0].CorrelationID, got)
	}
}
