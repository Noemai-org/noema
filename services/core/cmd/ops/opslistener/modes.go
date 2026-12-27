package opslistener

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// ModeChange is what an accepted mode change tells the caller (TRU-22): the version now in force, what the change did to authority, the mode in force after the caps, and the caps that held it down.
type ModeChange struct {
	Version       int64
	Change        string // RAISE, LOWER or SIDEWAYS
	EffectiveMode string
	CappedBy      []string
}

// ModeChanger verifies one operator's token and applies one mode change (TRU-22; REQ-TRU-017; INV-12). The tenant is the route's, the token is the Bearer token of the request, and the request is the decoded
// mode-change-request.v1; the changer takes the person, the tenant and the permissions from the verified token and from nothing else. It returns operator.ErrInvalid for a token the core will not accept,
// operator.ErrNotForThisRequest for an authentic token that is for another tenant or another change, a *modes.Refusal for a change the rules refuse, and any other error for a fault.
type ModeChanger interface {
	Change(ctx context.Context, correlationID, tenantID, bearerToken string, req contracts.ModeChangeRequestV1) (ModeChange, error)
}

const (
	// maxModeChangeBody bounds the body of the mode route: one request of at most eight short members. A bound on what is read, as maxFreezeBody is, not a safety threshold.
	maxModeChangeBody = 2048
	// maxTokenBytes bounds the Bearer token: a compact ES256 token with the operator claims is far below it.
	maxTokenBytes = 4096
	bearerPrefix  = "Bearer "
)

// tokenRe is the shape of a compact token: three base64url segments. It excludes every space, control character and separator, so nothing else can ride in the header value.
var tokenRe = regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)

// modeRefusals is the closed set of refusals the route answers, each with its status. A refusal whose code is not in it is a fault: the answer is fixed text and passes no reason through that this set
// did not name (AGENT-13).
var modeRefusals = map[modes.Code]int{
	modes.CodeNotPermitted:       http.StatusForbidden,
	modes.CodeCrossTenant:        http.StatusForbidden,
	modes.CodeStepUpRequired:     http.StatusForbidden,
	modes.CodeStaleVersion:       http.StatusConflict,
	modes.CodeKillSwitchOn:       http.StatusConflict,
	modes.CodeGovernedEvidence:   http.StatusConflict,
	modes.CodeHandoffUndeclared:  http.StatusConflict,
	modes.CodeHandoffDestination: http.StatusConflict,
	modes.CodeAssistedNotOpen:    http.StatusConflict,
	modes.CodeTokenReplayed:      http.StatusConflict,
	modes.CodeUnchanged:          http.StatusConflict,
	modes.CodeInvalid:            http.StatusUnprocessableEntity,
	modes.CodeSegmentUnsupported: http.StatusUnprocessableEntity,
}

// codeTokenNotForRequest is the code of an authentic token that is for another tenant or another change.
const codeTokenNotForRequest = "TOKEN_NOT_FOR_REQUEST"

// changeMode is the one authenticated operator action (SoT §39 "One action changes a mode"; BD-17: no second approver). The listener's certificate says which backend is calling; the operator's own token
// says who changes the mode and in which tenant. The body is a mode-change-request.v1 and names neither a tenant nor a person (INV-12): a body that does is refused by the contract's closed decoder before
// anything is called.
func (l *Listener) changeMode(w http.ResponseWriter, r *http.Request) {
	if _, ok := l.callerOf(r); !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	tenantID := r.PathValue("tenant")
	if !tenantRe.MatchString(tenantID) || r.Body == nil {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	if len(r.Header.Values(opsview.ActionIDHeader)) > 0 { // the new form: a person's own standard sign-in token for this exact change and a one-time ID
		l.changeModeVerified(w, r, tenantID)
		return
	}
	tok, ok := bearerOf(r)
	if !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	req, ok := l.readModeRequest(w, r)
	if !ok {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	corr, err := l.cfg.CorrelationIDs()
	if err != nil || corr == "" {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	res, err := l.cfg.Modes.Change(r.Context(), corr, tenantID, tok, req)
	switch {
	case err == nil:
		l.replyChange(w, res)
	case errors.Is(err, operator.ErrInvalid):
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
	case errors.Is(err, operator.ErrNotForThisRequest):
		replyRefused(w, http.StatusForbidden, codeTokenNotForRequest, "the token is for another tenant or another change")
	default:
		var ref *modes.Refusal
		if status, known := modeRefusals[modes.CodeOf(err)]; errors.As(err, &ref) && known {
			replyRefused(w, status, string(ref.Code), ref.Reason)
			return
		}
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	}
}

// changeModeVerified is changeMode for a person's own standard sign-in token (A2021): the token is bound to this tenant, this exact request and a one-time ID, which the changer spends in the change's
// transaction. The operator the changer is given is what the verified token proved and nothing the request or a header said (INV-12).
func (l *Listener) changeModeVerified(w http.ResponseWriter, r *http.Request, tenantID string) {
	vm, ok := l.cfg.Modes.(VerifiedModeChanger)
	req, rok := l.readModeRequest(w, r)
	switch {
	case !rok:
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	case !ok:
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	nb, na := "", ""
	if req.NotBefore != nil {
		nb = string(*req.NotBefore)
	}
	if req.NotAfter != nil {
		na = string(*req.NotAfter)
	}
	corr, err := l.cfg.CorrelationIDs()
	if err != nil || corr == "" {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	p := l.person(w, r, tenantID, operatoraction.ModeChange, operatoraction.ModeChangeParams(string(req.CapabilityId), string(req.Segment), req.ExpectedVersion, req.ReadEnabled, string(req.WriteMode), nb, na))
	if !p.ok {
		return
	}
	res, err := vm.ChangeVerified(r.Context(), corr, tenantID, p.v.Operator, req)
	var ref *modes.Refusal
	switch {
	case err == nil:
		l.replyChange(w, res)
	case errors.As(err, &ref):
		if status, known := modeRefusals[ref.Code]; known {
			replyRefused(w, status, string(ref.Code), ref.Reason)
			return
		}
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	default:
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	}
}

// bearerOf reads the one Bearer token of the request: exactly one Authorization header, the prefix `Bearer ` spelled so, and a compact token of the allowed shape and size.
func bearerOf(r *http.Request) (string, bool) {
	vs := r.Header.Values("Authorization")
	if len(vs) != 1 {
		return "", false
	}
	tok, ok := strings.CutPrefix(vs[0], bearerPrefix)
	if !ok || len(tok) == 0 || len(tok) > maxTokenBytes || !tokenRe.MatchString(tok) {
		return "", false
	}
	return tok, true
}

// readModeRequest decodes exactly one mode-change-request.v1 within the bound, through the contract's own decoder (closed member set, no null, enums), and checks it reads as a modes.Request. It
// refuses a body of more than one JSON value.
func (l *Listener) readModeRequest(w http.ResponseWriter, r *http.Request) (contracts.ModeChangeRequestV1, bool) {
	var req contracts.ModeChangeRequestV1
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxModeChangeBody))
	if err != nil || len(raw) == 0 {
		return req, false
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if err := dec.Decode(&req); err != nil {
		return contracts.ModeChangeRequestV1{}, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return contracts.ModeChangeRequestV1{}, false
	}
	if _, err := modes.RequestOf(req); err != nil {
		return contracts.ModeChangeRequestV1{}, false
	}
	return req, true
}

type changeAnswer struct {
	ModeChange    string   `json:"mode_change"`
	Version       int64    `json:"version"`
	Change        string   `json:"change"`
	EffectiveMode string   `json:"effective_mode"`
	CappedBy      []string `json:"capped_by"`
}

func (l *Listener) replyChange(w http.ResponseWriter, c ModeChange) {
	capped := c.CappedBy
	if capped == nil {
		capped = []string{}
	}
	b, err := json.Marshal(changeAnswer{ModeChange: "applied", Version: c.Version, Change: c.Change, EffectiveMode: c.EffectiveMode, CappedBy: capped})
	if err != nil {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	reply(w, http.StatusOK, string(b))
}

type refusedAnswer struct {
	Error  string `json:"error"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

func replyRefused(w http.ResponseWriter, status int, code, reason string) {
	b, err := json.Marshal(refusedAnswer{Error: "refused", Code: code, Reason: reason})
	if err != nil {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	reply(w, status, string(b))
}
