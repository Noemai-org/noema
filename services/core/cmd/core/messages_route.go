package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// SlotAnswerer handles the answer to a SLOT clarification for the session's own tenant and principal (slotanswer.Handler is the real one).
type SlotAnswerer interface {
	Answer(ctx context.Context, s understanding.Session, clarificationID, text string) (slotanswer.Result, error)
}

// OptionAnswerer handles the answer to a question about candidates (slotanswer.OptionHandler, one per tenant, is the real one).
type OptionAnswerer interface {
	Answer(ctx context.Context, s understanding.Session, clarificationID, optionID string) (slotanswer.Result, error)
}

// messagesRouteConfig is everything the route needs; nothing has a default. Timeout bounds the handler's calls. A route with no Options takes no option_id.
type messagesRouteConfig struct {
	Answers SlotAnswerer
	Options OptionAnswerer
	Clock   clock.Clock
	Timeout time.Duration
	// FollowUps takes a plain message with no clarification_id (INP-01): the Input Gateway, which records it before anything runs. A route without it refuses such a message.
	FollowUps messageAccepter
	// lapses is the timer of the questions this route answers (AMB-05); the route itself does not call it.
	lapses *clarificationLapses
}

// maxMessageBody bounds the body: the text is at most 2,000 characters (message-request.v1) and the rest is short.
const maxMessageBody = 16 << 10

// messagesRoute is POST /v1/conversations/{conversation_ref}/messages (A786; REQ-API-001, REQ-AMB-001; INV-02, INV-12; AGENT-09). This route handles the answer to a question: a message with
// a clarification_id and either the end user's text (a SLOT question) or the option_id of a stored option or of "none of these" (AMB-03, REQ-AMB-005, A275), never both. The tenant and the
// principal are the session's; the body names none (the edge refuses a body that does). Any other form of the message is refused here, and nothing is called for it. The text is untrusted data
// that only the handler's Interpreter port turns into a value; an option_id only names a stored option.
func messagesRoute(c messagesRouteConfig) edge.Route {
	return edge.Route{Pattern: "POST /v1/conversations/{conversation_ref}/messages", Roles: rolesEndUser, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		corr := session.CorrelationFromContext(r.Context())
		p, ok := session.FromContext(r.Context())
		if !ok {
			publicError(w, http.StatusInternalServerError, contracts.ErrorsV3ErrorCodeINTERNALSAFETYBLOCK, "The request cannot be served.", corr)
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMessageBody))
		var msg contracts.MessageRequestV1
		if err == nil && msg.UnmarshalJSON(raw) == nil && msg.ClarificationId == nil && msg.Text != nil && msg.OptionId == nil && c.FollowUps != nil {
			followUp(w, r, c, msg)
			return
		}
		if err != nil || msg.UnmarshalJSON(raw) != nil || msg.ClarificationId == nil || (msg.Text == nil) == (msg.OptionId == nil) || (msg.OptionId != nil && c.Options == nil) {
			publicError(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "The request is not acceptable.", corr)
			return
		}
		if (msg.Text != nil && c.Answers == nil) || c.Timeout <= 0 {
			publicError(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "The service is not available now.", corr)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), c.Timeout)
		defer cancel()
		ctx = orchestrator.WithTurnID(ctx, string(msg.RequestId)) // the turn the re-evaluation is recorded under (A186): a request sent again gets the decision it already has
		sess := understanding.Session{PrincipalID: p.ID, TenantID: p.Tenant, AuthnRef: p.AuthnRef, PrincipalType: p.PrincipalType, AssertedBy: p.AssertedBy}
		if msg.OptionId != nil {
			_, err = c.Options.Answer(ctx, sess, string(*msg.ClarificationId), *msg.OptionId)
		} else {
			_, err = c.Answers.Answer(ctx, sess, string(*msg.ClarificationId), *msg.Text)
		}
		var change answerIsMessageError
		if errors.As(err, &change) && c.FollowUps != nil && change.conversation == r.PathValue("conversation_ref") {
			followUp(w, r, c, msg) // the words change a part that was already said: they are a message (INP-01)
			return
		}
		switch {
		case err == nil:
			out, cerr := crypto.CanonicalJSON(map[string]any{"schema_version": "1.0", "state": "received"})
			if cerr != nil {
				publicError(w, http.StatusInternalServerError, contracts.ErrorsV3ErrorCodeINTERNALSAFETYBLOCK, "The request cannot be served.", corr)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write(out)
		case errors.Is(err, slotanswer.ErrNotFound), errors.Is(err, slotanswer.ErrNotSlotQuestion), errors.Is(err, slotanswer.ErrNotOptionQuestion):
			publicError(w, http.StatusNotFound, contracts.ErrorsV3ErrorCodeNOTFOUNDORNOTAUTHORIZED, "Not found.", corr)
		case errors.Is(err, slotanswer.ErrStaleCandidateSet):
			publicError(w, http.StatusConflict, contracts.ErrorsV3ErrorCodeSTALECANDIDATESET, "This question can no longer be answered.", corr)
		case errors.Is(err, slotanswer.ErrExpired), errors.Is(err, slotanswer.ErrSuperseded):
			publicError(w, http.StatusConflict, contracts.ErrorsV3ErrorCodeIDEMPOTENCYCONFLICT, "This question can no longer be answered.", corr)
		case errors.Is(err, slotanswer.ErrAnswerRejected), errors.Is(err, slotanswer.ErrIncomplete):
			publicError(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "The request is not acceptable.", corr)
		default:
			publicError(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "The service is not available now.", corr)
		}
	})}
}
