package main

import (
	"context"
	"net/http"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// SlotAnswerer handles the answer to a SLOT clarification for the session's own tenant and principal (slotanswer.Handler is the real one).
type SlotAnswerer interface {
	Answer(ctx context.Context, s understanding.Session, clarificationID, text string) (slotanswer.Result, error)
}

// messagesRouteConfig is everything the route needs; nothing has a default. Timeout bounds the handler's calls.
type messagesRouteConfig struct {
	Answers SlotAnswerer
	Clock   clock.Clock
	Timeout time.Duration
}

// messagesRoute is POST /v1/conversations/{conversation_ref}/messages (A786; REQ-API-001, REQ-AMB-001; INV-02, INV-12; AGENT-09).
func messagesRoute(c messagesRouteConfig) edge.Route {
	return edge.Route{Pattern: "POST /v1/conversations/{conversation_ref}/messages", Roles: rolesCustomer, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not implemented", http.StatusNotImplemented)
	})}
}
