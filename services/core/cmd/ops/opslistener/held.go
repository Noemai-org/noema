package opslistener

// UI-08 (O9 of docs#485, Interim; A2381; REQ-TRU-017, REQ-SEC-004, REQ-SEC-006; INV-03, INV-04, INV-07, INV-12, INV-17; AGENT-13, AGENT-16): the route that takes one operator's decision on a held action:
//
//	POST /v1/ops/tenants/{tenant}/actions/{ref}/hold-decision   body: {hold_version, decision, reason, observed}
//
// It needs the operator client certificate and the operator token of the person (as every operator action). The body names neither a tenant nor a person nor an allowed flag: the tenant is the path's and
// checked against the token's, the person is the token's (INV-12). The decider verifies the token for this exact decision (the tenant, the action, the version shown, the decision and a hash of the words),
// spends it once, and records the decision on the Record first. An override is never a dispatch: it releases the hold to Trust, which decides afresh (INV-03, INV-17); a recorded outcome is the operator's
// attestation, never a verdict (INV-04). The bound of the words is the enterprise's value and has no default: the listener does not start with a decider and no bound (AGENT-16).

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/trust/held"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// HeldDecision is the decision in the body of the request: the action, the version of the hold the person was shown, the decision, their words (empty for a re-check) and, for a recorded outcome, what they say
// they saw.
type HeldDecision struct {
	Ref, Version, Decision, Reason, Observed string
}

// HeldDecided is what a taken decision tells the caller. FreshDecision is true for an override: the hold was released to Trust, which decides afresh; nothing was sent.
type HeldDecided struct {
	HoldRef, Decision, EventID string
	DecidedAt                  time.Time
	FreshDecision              bool
}

// HeldDecider verifies one operator's token for one decision on a hold and takes the decision (UI-08). The tenant is the route's, the token the Bearer token of the request. It returns operator.ErrInvalid,
// operator.ErrNotForThisRequest, a *modes.Refusal for a token that may not, is not step-up or was used, ErrHeldNotFound, the errors of trust/held (ErrStale, ErrExpired, ErrDecided, ErrNotAllowed,
// ErrOverrideNotOffered, ErrMakerChecker, ErrReason), and any other error for a fault.
type HeldDecider interface {
	Decide(ctx context.Context, tenantID, bearerToken string, d HeldDecision) (HeldDecided, error)
}

// ErrHeldNotFound is an action that has no hold of the tenant. Another tenant's is the same (REQ-SEC-004).
var ErrHeldNotFound = errors.New("opslistener: the tenant has no such hold")

var (
	heldRefRe     = regexp.MustCompile(`\Ainv_[0-9A-Za-z]{2,32}\z`)
	heldVersionRe = regexp.MustCompile(`\Ah[a-z]{64}\z`)
)

// maxEscapedRune is the most bytes one character of the words takes in a JSON text (an escape such as \u0007), and bodyOverhead the room the other four members take: the bound on what is read is
// derived from the enterprise's bound on the words, never a number of its own.
const (
	maxEscapedRune = 6
	bodyOverhead   = 1024
)

type heldBody struct {
	Version  *string `json:"hold_version"`
	Decision *string `json:"decision"`
	Reason   *string `json:"reason"`
	Observed *string `json:"observed"`
}

type heldAnswer struct {
	Held          string `json:"held"`
	HoldRef       string `json:"hold_ref"`
	Decision      string `json:"decision"`
	EventID       string `json:"event_id"`
	DecidedAt     string `json:"decided_at"`
	FreshDecision bool   `json:"fresh_decision"`
}

// readHeld reads exactly the four members, and the rules between them: words for an override, a refusal and a recorded outcome and none for a re-check; an attestation for a recorded outcome and none else.
func (l *Listener) readHeld(w http.ResponseWriter, r *http.Request, ref string) (HeldDecision, bool) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, int64(l.cfg.HeldReasonMax)*maxEscapedRune+bodyOverhead))
	if err != nil || len(raw) == 0 {
		return HeldDecision{}, false
	}
	var members map[string]json.RawMessage
	if json.Unmarshal(raw, &members) != nil || len(members) != 4 {
		return HeldDecision{}, false
	}
	var b heldBody
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if dec.Decode(&b) != nil {
		return HeldDecision{}, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return HeldDecision{}, false
	}
	for _, k := range []string{"hold_version", "decision", "reason", "observed"} {
		if _, ok := members[k]; !ok {
			return HeldDecision{}, false
		}
	}
	if b.Version == nil || b.Decision == nil || !heldVersionRe.MatchString(*b.Version) || !utf8.ValidString(string(raw)) {
		return HeldDecision{}, false
	}
	if _, known := operator.HeldPermission(*b.Decision); !known {
		return HeldDecision{}, false
	}
	d := HeldDecision{Ref: ref, Version: *b.Version, Decision: *b.Decision}
	if (d.Decision == "RECHECK") != (b.Reason == nil) || (d.Decision == "RECORD_OUTCOME") != (b.Observed != nil) {
		return HeldDecision{}, false
	}
	if b.Reason != nil {
		d.Reason = *b.Reason
	}
	if b.Observed != nil {
		if *b.Observed != "HAPPENED" && *b.Observed != "DID_NOT_HAPPEN" {
			return HeldDecision{}, false
		}
		d.Observed = *b.Observed
	}
	return d, true
}

// decideHeld takes the decision of the operator of the token.
func (l *Listener) decideHeld(w http.ResponseWriter, r *http.Request) {
	if _, ok := l.callerOf(r); !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	tenantID, ref := r.PathValue("tenant"), r.PathValue("ref")
	if !tenantRe.MatchString(tenantID) || !heldRefRe.MatchString(ref) || r.Body == nil {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	tok, ok := bearerOf(r)
	if !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	d, ok := l.readHeld(w, r, ref)
	if !ok {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	res, err := l.cfg.Held.Decide(r.Context(), tenantID, tok, d)
	if err != nil {
		replyNotDecided(w, err)
		return
	}
	b, err := json.Marshal(heldAnswer{Held: "decided", HoldRef: res.HoldRef, Decision: res.Decision, EventID: res.EventID, DecidedAt: res.DecidedAt.UTC().Format(time.RFC3339Nano), FreshDecision: res.FreshDecision})
	if err != nil {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	reply(w, http.StatusOK, string(b))
}

// heldRefusals are the refusals of the token this route answers, each with its status and its code; any other is a fault. The codes are the console's own (console-held-result.v1) where it has one.
var heldRefusals = map[modes.Code]struct {
	status int
	code   string
}{
	modes.CodeNotPermitted:   {http.StatusForbidden, "NOT_PERMITTED"},
	modes.CodeStepUpRequired: {http.StatusForbidden, "STEP_UP_REQUIRED"},
	modes.CodeTokenReplayed:  {http.StatusConflict, "TOKEN_REPLAYED"},
}

func replyNotDecided(w http.ResponseWriter, err error) {
	var ref *modes.Refusal
	switch {
	case errors.Is(err, operator.ErrInvalid):
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
	case errors.Is(err, operator.ErrNotForThisRequest):
		replyRefused(w, http.StatusForbidden, codeTokenNotForRequest, "the token is for another tenant or another decision")
	case errors.Is(err, ErrHeldNotFound):
		reply(w, http.StatusNotFound, `{"error":"not_found"}`)
	case errors.Is(err, held.ErrStale):
		replyRefused(w, http.StatusConflict, "STATE_CHANGED", "the hold is not the one that was shown")
	case errors.Is(err, held.ErrExpired):
		replyRefused(w, http.StatusConflict, "HOLD_EXPIRED", "the hold has expired")
	case errors.Is(err, held.ErrDecided):
		replyRefused(w, http.StatusConflict, "ALREADY_DECIDED", "a decision is already recorded on the hold")
	case errors.Is(err, held.ErrNotAllowed), errors.Is(err, held.ErrOverrideNotOffered):
		replyRefused(w, http.StatusConflict, "NOT_ALLOWED", "this decision is not open on this hold")
	case errors.Is(err, held.ErrMakerChecker):
		replyRefused(w, http.StatusForbidden, "NOT_PERMITTED", "this person may not decide on this hold")
	case errors.Is(err, held.ErrReason):
		replyRefused(w, http.StatusUnprocessableEntity, "REASON_REFUSED", "the words are not accepted")
	default:
		if errors.As(err, &ref) {
			if r, known := heldRefusals[ref.Code]; known {
				replyRefused(w, r.status, r.code, ref.Reason)
				return
			}
		}
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	}
}
