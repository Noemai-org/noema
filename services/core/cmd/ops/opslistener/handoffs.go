package opslistener

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// HandoffOpening is who opened a handoff first and when. First is true for the opening that did it; a later one reads the same facts and changes nothing.
type HandoffOpening struct {
	HandoffRef string
	OpenedBy   string
	OpenedAt   time.Time
	First      bool
}

// HandoffOpener verifies one operator's token and opens one handoff (EXE-18; REQ-TRU-010; INV-12; A1891, A2021). The person, the tenant and the permission come from the verified token and from nothing else. It
// returns operator.ErrInvalid, operator.ErrNotForThisRequest, a *modes.Refusal for a token that may not or was used, ErrHandoffNotFound, ErrHandoffShadow, and any other error for a fault.
type HandoffOpener interface {
	Open(ctx context.Context, tenantID, bearerToken, handoffRef string) (HandoffOpening, error)
}

var (
	// ErrHandoffNotFound is a reference that names no handoff of the tenant. Another tenant's is the same (REQ-SEC-004).
	ErrHandoffNotFound = errors.New("opslistener: the tenant has no such handoff")
	// ErrHandoffShadow is a handoff decided in SHADOW: it would have been handed off and was not, so nobody opens it (A1891).
	ErrHandoffShadow = errors.New("opslistener: a handoff made in SHADOW cannot be opened")
	// ErrHandoffMode is a handoff whose decision names no mode in which a matter is handed off (REQ-TRU-017).
	ErrHandoffMode = errors.New("opslistener: the handoff names no mode in which it can be opened")
)

// The codes of ErrHandoffShadow and ErrHandoffMode in the answer.
const (
	codeHandoffShadow = "HANDOFF_IN_SHADOW"
	codeHandoffMode   = "HANDOFF_NOT_OPENABLE"
)

var handoffRefRe = regexp.MustCompile(`^hof_[0-9A-Za-z]{2,32}\z`)

// openRefusals are the refusals of the token this route answers, each with its status; any other is a fault.
var openRefusals = map[modes.Code]int{modes.CodeNotPermitted: http.StatusForbidden, modes.CodeTokenReplayed: http.StatusConflict}

type openingAnswer struct {
	Handoff    string `json:"handoff"`
	HandoffRef string `json:"handoff_ref"`
	OpenedBy   string `json:"opened_by"`
	OpenedAt   string `json:"opened_at"`
	First      bool   `json:"first"`
}

// openHandoff opens one handoff for the operator of the token. The request has no body: the handoff is in the path, and who opens it is the token's.
func (l *Listener) openHandoff(w http.ResponseWriter, r *http.Request) {
	if _, ok := l.callerOf(r); !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	tenantID, ref := r.PathValue("tenant"), r.PathValue("handoff")
	if !tenantRe.MatchString(tenantID) || !handoffRefRe.MatchString(ref) || hasBody(r) {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	tok, ok := bearerOf(r)
	if !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	o, err := l.cfg.Handoffs.Open(r.Context(), tenantID, tok, ref)
	if err != nil {
		replyNotOpened(w, err)
		return
	}
	b, err := json.Marshal(openingAnswer{Handoff: "opened", HandoffRef: o.HandoffRef, OpenedBy: o.OpenedBy, OpenedAt: o.OpenedAt.UTC().Format(time.RFC3339Nano), First: o.First})
	if err != nil {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	reply(w, http.StatusOK, string(b))
}

func replyNotOpened(w http.ResponseWriter, err error) {
	var ref *modes.Refusal
	status, known := openRefusals[modes.CodeOf(err)]
	switch {
	case errors.Is(err, operator.ErrInvalid):
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
	case errors.Is(err, operator.ErrNotForThisRequest):
		replyRefused(w, http.StatusForbidden, codeTokenNotForRequest, "the token is for another tenant or another action")
	case errors.Is(err, ErrHandoffNotFound):
		reply(w, http.StatusNotFound, `{"error":"not_found"}`)
	case errors.Is(err, ErrHandoffShadow):
		replyRefused(w, http.StatusConflict, codeHandoffShadow, "the handoff was made in SHADOW and cannot be opened")
	case errors.Is(err, ErrHandoffMode):
		replyRefused(w, http.StatusConflict, codeHandoffMode, "the handoff cannot be opened")
	case errors.As(err, &ref) && known:
		replyRefused(w, status, string(ref.Code), ref.Reason)
	default:
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	}
}
