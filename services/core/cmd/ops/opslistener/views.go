package opslistener

// The two read-only routes of the operator console (UI-08 slice 2; REQ-OPS-002, REQ-SEC-006; A2025): what a mode change would do, and the facts of each capability. They write nothing and take no
// token: the client certificate says which backend asks, as it does for every route here, and the person's own sign-in is needed only by a route that changes something (modes, handoffs, a release).

import (
	"context"
	"net/http"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
)

// ModeViews are the two read-only routes: what a mode change would do, and the facts of each capability. They write nothing.
type ModeViews interface {
	Preview(ctx context.Context, tenantID string, req contracts.ModeChangeRequestV1) (opsview.ModePreview, error)
	Facts(ctx context.Context, tenantID string) (opsview.FactsAnswer, error)
}

// previewRoute answers what a mode change would do. The request is a mode-change-request.v1 and names neither a tenant nor a person.
func (l *Listener) previewRoute(w http.ResponseWriter, r *http.Request) {
	if _, ok := l.callerOf(r); !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	tenantID := r.PathValue("tenant")
	if !tenantRe.MatchString(tenantID) || r.Body == nil {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	req, ok := l.readModeRequest(w, r)
	if !ok {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	p, err := l.cfg.Views.Preview(r.Context(), tenantID, req)
	if err != nil {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	if p.CappedBy == nil {
		p.CappedBy = []string{}
	}
	replyJSON(w, p)
}

// factsRoute answers the facts of each capability the pack declares. It takes no body.
func (l *Listener) factsRoute(w http.ResponseWriter, r *http.Request) {
	if _, ok := l.callerOf(r); !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	tenantID := r.PathValue("tenant")
	if !tenantRe.MatchString(tenantID) || hasBody(r) {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	f, err := l.cfg.Views.Facts(r.Context(), tenantID)
	if err != nil {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	if f.Capabilities == nil {
		f.Capabilities = []opsview.Facts{}
	}
	replyJSON(w, f)
}
