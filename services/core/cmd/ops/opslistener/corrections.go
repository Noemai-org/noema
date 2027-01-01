package opslistener

// The correction route (REC-07; REQ-AUD-007, REQ-SEC-001; INV-11, INV-12, INV-21; A2241, A2301 to A2306): POST /v1/ops/tenants/{tenant}/anchor-corrections. A person, signed in with a fresh step-up, corrects one
// wrong anchor of the write-once anchor store: the route names it (the key and the version ID of the stored object) and gives the reason. It needs the operator certificate, as every route here does, and
// the person's own token, bound to this tenant, that anchor and that reason. A certificate alone never corrects, and the route does not exist in a process with no operator settings.
//
// The request names no tenant and no person (INV-12): the tenant is the path's and the token's, the person is the token's. This route does not clear a halt: it voids the one wrong anchor, through the
// Record first (the correction's event is appended before the signed document is stored), and the kill switch stays as it is.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// maxCorrectionBody bounds the request's body: a bound on three text fields (a key, a version ID and a reason of at most 500 characters), not a threshold of safety.
const maxCorrectionBody = 8192

// AnchorCorrection is what the person supplies. It names no tenant.
type AnchorCorrection struct {
	WrongKey       string
	WrongVersionID string
	Reason         string
}

// AnchorCorrectionResult is where the correction was stored: its key and the store's version of it.
type AnchorCorrectionResult struct {
	Key       string
	VersionID string
}

// AnchorCorrector verifies one person's token and corrects one wrong anchor of the token's tenant. The person, the tenant, the permission and the freshness of the sign-in come from the verified token and
// from nothing else. It returns operator.ErrInvalid, operator.ErrNotForThisRequest, a *modes.Refusal for a person who may not, whose sign-in is not fresh or whose token was used, ErrCorrectionRequest,
// ErrCorrectionNoAnchor, ErrCorrectionNotStored, and any other error for a fault.
type AnchorCorrector interface {
	Correct(ctx context.Context, tenantID, bearerToken string, c AnchorCorrection) (AnchorCorrectionResult, error)
}

var (
	// ErrCorrectionRequest is a request the correction refuses as not valid (an anchor key that is not the tenant's, a reason that is not plain text).
	ErrCorrectionRequest = errors.New("opslistener: the correction request is not valid")
	// ErrCorrectionNoAnchor is a wrong anchor that is not in the store.
	ErrCorrectionNoAnchor = errors.New("opslistener: the anchor to correct is not in the store")
	// ErrCorrectionNotStored is a correction the Record holds and the store did not take: the person's token is spent, so the retry needs a new one.
	ErrCorrectionNotStored = errors.New("opslistener: the correction was recorded and not stored")
)

// codeCorrectionNotStored answers ErrCorrectionNotStored.
const codeCorrectionNotStored = "CORRECTION_NOT_STORED"

// correctionRefusals are the refusals of the token this route answers, each with its status; any other is a fault.
var correctionRefusals = map[modes.Code]int{modes.CodeNotPermitted: http.StatusForbidden, modes.CodeStepUpRequired: http.StatusForbidden, modes.CodeTokenReplayed: http.StatusConflict}

type correctionAnswer struct {
	Correction    string `json:"correction"`
	CorrectionKey string `json:"correction_key"`
	VersionID     string `json:"version_id"`
}

// correctAnchor corrects one wrong anchor for the person of the token.
func (l *Listener) correctAnchor(w http.ResponseWriter, r *http.Request) {
	if _, ok := l.callerOf(r); !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	tenantID := r.PathValue("tenant")
	if !tenantRe.MatchString(tenantID) || r.Body == nil {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	if len(r.Header.Values("Authorization")) == 0 {
		replyRefused(w, http.StatusForbidden, codePersonRequired, "a correction needs a person's own sign-in; a certificate alone never corrects")
		return
	}
	tok, ok := bearerOf(r)
	if !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCorrectionBody))
	dec.DisallowUnknownFields()
	var in struct {
		WrongKey       string `json:"wrong_key"`
		WrongVersionID string `json:"wrong_version_id"`
		Reason         string `json:"reason"`
	}
	if err := dec.Decode(&in); err != nil || dec.More() || in.WrongKey == "" || in.WrongVersionID == "" || in.Reason == "" {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	res, err := l.cfg.AnchorCorrections.Correct(r.Context(), tenantID, tok, AnchorCorrection{WrongKey: in.WrongKey, WrongVersionID: in.WrongVersionID, Reason: in.Reason})
	if err != nil {
		replyNotCorrected(w, err)
		return
	}
	b, err := json.Marshal(correctionAnswer{Correction: "stored", CorrectionKey: res.Key, VersionID: res.VersionID})
	if err != nil {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	reply(w, http.StatusOK, string(b))
}

func replyNotCorrected(w http.ResponseWriter, err error) {
	var ref *modes.Refusal
	status, known := correctionRefusals[modes.CodeOf(err)]
	switch {
	case errors.Is(err, operator.ErrInvalid):
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
	case errors.Is(err, operator.ErrNotForThisRequest):
		replyRefused(w, http.StatusForbidden, codeTokenNotForRequest, "the token is for another tenant or another action")
	case errors.Is(err, ErrCorrectionRequest):
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
	case errors.Is(err, ErrCorrectionNoAnchor):
		reply(w, http.StatusNotFound, `{"error":"not_found"}`)
	case errors.Is(err, ErrCorrectionNotStored):
		replyRefused(w, http.StatusBadGateway, codeCorrectionNotStored, "the correction is on the Record and was not stored; the token is spent, so a retry needs a new one")
	case errors.As(err, &ref) && known:
		replyRefused(w, status, string(ref.Code), ref.Reason)
	default:
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	}
}
