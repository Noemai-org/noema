package proposalgateway

// BEN-39 P6: the two agent routes (A1490 D3, D8; A1499). They are mounted under session.AgentMiddleware only, never with the human routes, so an agent
// token never reaches a Mode 1 route and a human token never reaches these (P3). Every reply is proposal-reply.v1 or errors.v5's AgentErrorEnvelope.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/redaction"
)

const (
	// RoutePropose and RouteStatus are the agent routes (A1490 D8).
	RoutePropose = "POST /v1/proposals"
	RouteStatus  = "GET /v1/proposals/{proposal_id}"
)

// Routes is the agent API's handler. maxBody is the largest body read and timeout bounds one request; both come from configuration, with no default here.
func Routes(g *Gateway, v *session.AgentVerifier, ids session.IDs, maxBody int64, timeout time.Duration) (http.Handler, error) {
	if g == nil || v == nil || ids == nil || maxBody < 1 || timeout <= 0 {
		return nil, errors.New("proposalgateway: the routes need the gateway, the agent verifier, an ID source, a body limit and a timeout")
	}
	h := handler{g: g, maxBody: maxBody, timeout: timeout}
	mux := http.NewServeMux()
	mux.HandleFunc(RoutePropose, h.propose)
	mux.HandleFunc(RouteStatus, h.status)
	return session.AgentMiddlewareWith(v, ids, refuseAgent)(mux), nil
}

// Disabled answers every agent-route request while Mode 2 is not composed (A1499, A1679: the routes exist and refuse until the settings exist): MODE_NOT_ENABLED in
// the agent envelope, with a correlation the edge mints. Nothing is authenticated or read: there is nothing to reach.
func Disabled(ids session.IDs) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		corr, err := ids.ID("corr")
		if err != nil {
			writeRefusal(w, refuse(http.StatusInternalServerError, "INTERNAL_ERROR"), "")
			return
		}
		w.Header().Set(session.CorrelationHeader, corr)
		writeRefusal(w, refusedModeOff, corr)
	})
}

type handler struct {
	g       *Gateway
	maxBody int64
	timeout time.Duration
}

func (h handler) inbound(w http.ResponseWriter, r *http.Request) (Inbound, context.Context, context.CancelFunc, bool) {
	corr := session.CorrelationFromContext(r.Context())
	a, ok := session.AgentFromContext(r.Context())
	if !ok {
		writeRefusal(w, refusedCredentials, corr)
		return Inbound{}, nil, nil, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	body, err := io.ReadAll(io.LimitReader(r.Body, h.maxBody+1))
	if err != nil || int64(len(body)) > h.maxBody {
		defer cancel()
		writeRefusal(w, h.g.Oversized(ctx, a, r.Header, corr), corr) // after a valid session: recorded first (A1679)
		return Inbound{}, nil, nil, false
	}
	// The signed path is the path as sent (EscapedPath), so a percent-encoded variant of the route is a different path and fails the signature.
	return Inbound{Request: r, Agent: a, Method: r.Method, Path: r.URL.EscapedPath(), Header: r.Header, Body: body, CorrelationID: corr}, ctx, cancel, true
}

func (h handler) propose(w http.ResponseWriter, r *http.Request) {
	in, ctx, cancel, ok := h.inbound(w, r)
	if !ok {
		return
	}
	defer cancel()
	corr := session.CorrelationFromContext(r.Context())
	out, refused := h.g.Propose(ctx, in, corr)
	answer(w, out, refused, corr)
}

func (h handler) status(w http.ResponseWriter, r *http.Request) {
	in, ctx, cancel, ok := h.inbound(w, r)
	if !ok {
		return
	}
	defer cancel()
	corr := session.CorrelationFromContext(r.Context())
	out, refused := h.g.Status(ctx, in, r.PathValue("proposal_id"), corr)
	answer(w, out, refused, corr)
}

func answer(w http.ResponseWriter, out any, refused *Refusal, corr string) {
	if refused != nil {
		writeRefusal(w, refused, corr)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// writeRefusal logs the internal code with the correlation (never a body or a token, AGENT-13) and answers the class only.
func writeRefusal(w http.ResponseWriter, r *Refusal, corr string) {
	slog.Info("agent request refused", "correlation_id", corr, "code", r.Code)
	if r.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.FormatInt(int64(r.RetryAfter/time.Second), 10))
	}
	writeJSON(w, r.Status, Envelope(r, corr))
}

// writeJSON writes one reply through the core's redactor (platform/redaction; A1490 D4 and amendment (c), A1679): a typed ID passes, any other long digit run
// is masked to its last four digits, as on every other outward surface.
func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	b = []byte(redaction.New().MaskIdentifiers(string(b)))
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// refuseAgent writes the agent middleware's refusals as errors.v5's AgentErrorEnvelope (D8): the credentials class for any token fault, UNDETERMINED when no
// correlation ID could be minted. The human routes' errors.v2 codes never reach an agent.
func refuseAgent(w http.ResponseWriter, why session.AgentRefusal, corr string) {
	if why == session.AgentRefusedCredentials {
		writeRefusal(w, refusedCredentials, corr)
		return
	}
	writeRefusal(w, refuse(http.StatusInternalServerError, "INTERNAL_ERROR"), corr)
}
