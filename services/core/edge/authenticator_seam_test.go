package edge_test

// SEC-22 (P6): the edge takes any session.Authenticator. REQ-API-004, INV-12, INV-16: an absent Authenticator, including a typed nil, is a configuration error and builds no
// handler; an Authenticator that returns an unusable principal is refused on every request. Keys, tokens and principals are SYNTHETIC.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

type stubAuth struct{ p session.Principal }

func (s stubAuth) Authenticate(context.Context, string) (session.Principal, error) { return s.p, nil }

func okHandler(calls *int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { *calls++; w.WriteHeader(http.StatusNoContent) })
}

func TestProtectedRefusesAnAbsentAuthenticator(t *testing.T) {
	clk := clock.NewManual(epoch)
	var calls int
	routes := []edge.Route{{Pattern: "GET /v1/investigations", Roles: []session.Role{session.RoleEndUser}, Handler: okHandler(&calls)}}
	var typedNil *session.Verifier
	for name, a := range map[string]session.Authenticator{"nil": nil, "typed nil": typedNil} {
		if h, err := edge.Protected(edge.Options{Verifier: a, IDs: ids.New(clk, nil), MaxBody: maxBody, Routes: routes}); err == nil || h != nil {
			t.Errorf("%s: want an error and no handler, got %v, %v", name, h, err)
		}
	}
}

// A second implementation behind the seam: the edge gives its handler the principal the Authenticator returned, and only when that principal is usable.
func TestProtectedServesAnyAuthenticatorAndChecksItsPrincipal(t *testing.T) {
	clk := clock.NewManual(epoch)
	good := session.Principal{ID: "usr_2", Tenant: "ten_a", Role: session.RoleEndUser, PrincipalType: "end_user", AssertedBy: "idp.example.invalid",
		AuthnRef: "ses_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", IssuedAt: epoch, ExpiresAt: epoch.Add(time.Minute)}
	half := good
	half.Tenant = ""
	for name, tc := range map[string]struct {
		p    session.Principal
		code int
		runs int
	}{"usable": {good, http.StatusNoContent, 1}, "no tenant": {half, http.StatusUnauthorized, 0}, "empty": {session.Principal{}, http.StatusUnauthorized, 0}} {
		var calls int
		h, err := edge.Protected(edge.Options{Verifier: stubAuth{tc.p}, IDs: ids.New(clk, nil), MaxBody: maxBody, Routes: []edge.Route{
			{Pattern: "GET /v1/investigations", Roles: []session.Role{session.RoleEndUser}, Handler: okHandler(&calls)}}})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, "/v1/investigations", nil)
		req.Header.Set("Authorization", "Bearer opaque")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.code || calls != tc.runs {
			t.Errorf("%s: status %d, handler ran %d times", name, rec.Code, calls)
		}
	}
}
