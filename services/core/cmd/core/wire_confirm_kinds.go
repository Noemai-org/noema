package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

// wire_confirm_kinds.go gives the confirmation route the requester's actor kind (BEN-39 P6b item 10; A1678, A1496, A1490; REQ-TRU-009, INV-12, INV-25): the route resolves an answer
// with confirm.ResolveFor, so an agent's request under SELF or any ROLE requirement is never answered by the person the agent acts for. The kind is read from the stored intent the
// request was made for, over the tenant's own Trust login: never from the request body, the session or the request's requester (who is the represented person, usr_).

// requesterKinds says the actor kind of the requester of one confirmation request of a tenant: AGENT for an agent's proposal, "" for a person's intent. An error answers nothing.
type requesterKinds interface {
	RequesterKind(ctx context.Context, tenantID, requestID string) (string, error)
}

var errRequesterKind = errors.New("cmd/core: the requester's kind cannot be read from the stored intent")

// kindStores is the confirmation stores with the read of the requester's kind; Timeout bounds the intent read (the confirmation setting).
type kindStores struct {
	confirmationStores
	Timeout time.Duration
}

var _ requesterKinds = kindStores{}

// RequesterKind reads the request's intent reference in the tenant's own store and the admitted intent it names in the same login (row-level security keeps it the tenant's).
func (s kindStores) RequesterKind(ctx context.Context, tenantID, requestID string) (string, error) {
	r, ok := s.confirmationStores[tenantID]
	if !ok || r.Pool == nil || s.Timeout <= 0 {
		return "", errRequesterKind
	}
	_, ref, found, err := r.IntentOf(ctx, tenantID, requestID)
	if err != nil || !found {
		return "", errRequesterKind
	}
	id, version, err := contracts.ParseIntentRef(ref)
	if err != nil {
		return "", errRequesterKind
	}
	adm, err := (&intentstore.Reader{Pool: r.Pool, Timeout: s.Timeout}).Get(ctx, id, version)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errRequesterKind, err)
	}
	return actorKindOf(adm.JSON)
}

// actorKindOf is the requester's actor kind an admitted intent document says: an intent-object.v5 document is an agent's proposal and must say AGENT (A1490 D6); an
// intent-object.v3 document is a person's intent, with no kind. Any other document is refused, never read as a person's.
func actorKindOf(doc []byte) (string, error) {
	var head struct {
		SchemaVersion string `json:"schema_version"`
		Principal     struct {
			ActorKind *string `json:"actor_kind"`
		} `json:"principal"`
	}
	if err := json.Unmarshal(doc, &head); err != nil {
		return "", errRequesterKind
	}
	switch head.SchemaVersion {
	case "5.0":
		if head.Principal.ActorKind == nil || *head.Principal.ActorKind != confirm.ActorKindAgent {
			return "", errRequesterKind
		}
		return confirm.ActorKindAgent, nil
	case "3.0":
		return "", nil
	}
	return "", errRequesterKind
}
