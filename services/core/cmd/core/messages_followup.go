package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/inputgateway"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// messageAccepter is the Input Gateway's Accept.
type messageAccepter interface {
	Accept(ctx context.Context, id inputgateway.Identity, raw []byte) (inputgateway.Result, error)
}

// followUp takes a plain message on an existing conversation (INP-01, A1973; REQ-INP-004, REQ-API-001; INV-12). It is an input like the first message: the gateway records it before anything runs and
// a request sent again gets the answer it had. The body the gateway gets is made here from the checked message and the path; the identity is the session's. The answer is that of POST /v1/conversations
// (conversation-response.v1): it names the same conversation, or the new one that was started because the old could not take the message.
func followUp(w http.ResponseWriter, r *http.Request, c messagesRouteConfig, msg contracts.MessageRequestV1) {
	corr := session.CorrelationFromContext(r.Context())
	unavailable := func() {
		publicError(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "The service is not available now.", corr)
	}
	ref := r.PathValue("conversation_ref")
	if _, ok := chainOfInvestigation(ref); !ok { // a reference the core never made is not found, like one of another person's
		publicError(w, http.StatusNotFound, contracts.ErrorsV3ErrorCodeNOTFOUNDORNOTAUTHORIZED, "Not found.", corr)
		return
	}
	id, ok := gatewayIdentity(r)
	if !ok || c.Timeout <= 0 {
		unavailable()
		return
	}
	body := map[string]string{"request_id": string(msg.RequestId), "channel": "text", "text": *msg.Text, "conversation_ref": ref}
	if msg.LocaleHint != nil {
		body["locale_hint"] = string(*msg.LocaleHint)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		unavailable()
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), c.Timeout)
	defer cancel()
	res, err := c.FollowUps.Accept(ctx, id, raw)
	switch {
	case err == nil:
	case errors.Is(err, inputgateway.ErrNoConversation):
		publicError(w, http.StatusNotFound, contracts.ErrorsV3ErrorCodeNOTFOUNDORNOTAUTHORIZED, "Not found.", corr)
		return
	case errors.Is(err, inputgateway.ErrConversationMoved):
		publicError(w, http.StatusConflict, contracts.ErrorsV3ErrorCodeIDEMPOTENCYCONFLICT, "The conversation went on without this message. Send it again as a new message.", corr)
		return
	case errors.Is(err, inputgateway.ErrRequestIDReused):
		publicError(w, http.StatusConflict, contracts.ErrorsV3ErrorCodeREQUESTIDREUSED, "This request id was used before with another body.", corr)
		return
	case errors.Is(err, inputgateway.ErrInvalidInput):
		publicError(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "The request is not acceptable.", corr)
		return
	default:
		unavailable()
		return
	}
	answer, err := conversationAnswer(res.CorrelationID)
	if err == nil {
		err = checkAnswer(answer)
	}
	if err != nil {
		failStart(w, r)
		return
	}
	out, err := crypto.CanonicalJSON(answer)
	if err != nil {
		failStart(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write(out)
}
