// Package anchorcorrect appends a correction anchor (REC-07, REQ-AUD-007; A2241, approved as A2243; INV-11, INV-12): the operator's backend action that recovers from a well-formed but wrong anchor
// in the write-once store without deleting anything. The operator, signed in with step-up, names the wrong anchor by key and version ID and gives a reason; the correction is signed with the
// Record key (identity core-record), recorded, and only then stored. The verifier (record/verify) voids the named anchor once the correction verifies.
//
// This is the function and its seams. The console screen and the operator token's verifier are not built here: Actor is plain data that the route's adapter fills from the verified token (the
// tenant comes from it and from nothing the operator typed). The Record event is SECURITY_EVENT kind ANCHOR_CORRECTED (A2301 to A2306) and RecordWriter appends it.
//
// May import: execution/signing (the key ring and the tag), platform/clock, record/{anchor,chain,payloadguard}. Must never: delete or overwrite an object, take the tenant from the request, hold a
// credential that can read the Record, store before the Record holds the event.
package anchorcorrect

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

// The permission and the assurance the operator's session must carry.
const (
	PermissionCorrect = "anchor.correct"
	AssuranceStepUp   = "STEP_UP"
)

// The refusals.
var (
	ErrNotAuthorised = errors.New("anchorcorrect: not authorised")
	ErrNotStepUp     = errors.New("anchorcorrect: a fresh step-up sign-in is required")
	ErrRequest       = errors.New("anchorcorrect: the request is not valid")
	ErrNoSuchAnchor  = errors.New("anchorcorrect: the anchor to correct is not in the store")
	ErrNotRecorded   = errors.New("anchorcorrect: the correction could not be recorded; nothing was stored")
	ErrNotStored     = errors.New("anchorcorrect: the correction was recorded but could not be stored")
)

// Actor is what the verified operator session gives.
type Actor struct {
	PrincipalID string
	TenantID    string
	Permissions []string
	Assurance   string
}

// Request is what the operator supplies. It names no tenant.
type Request struct {
	WrongKey       string
	WrongVersionID string
	Reason         string
}

// Signer signs under the Record key: the newest key of the identity core-record. *signing.Ring is the production implementation. Newest names the key before it signs, because the key ID is a part of
// the document the signature covers.
type Signer interface {
	Newest() signing.Key
	SignJCS(ctx context.Context, tag signing.Tag, jcs []byte) (signing.Signed, error)
}

// Recorder appends the Record event of a correction, before anything is stored (PERD 32.4: if the append fails, nothing is dispatched). RecordWriter is the production adapter.
type Recorder interface {
	RecordCorrection(ctx context.Context, actor Actor, c anchor.Correction) error
}

// Result is what a correction made: the document, where it was stored and the store's version of it.
type Result struct {
	Key       string
	VersionID string
	Document  anchor.Correction
}

// Corrector appends corrections. Reader is the verifier's read-only view of the store (only to confirm that the anchor to correct exists); Store is the put-only writer.
type Corrector struct {
	Signer   Signer
	Recorder Recorder
	Reader   anchor.Reader
	Store    anchor.Putter
	Clock    clock.Clock
}

const recordKeyPrefix = "core-record.ed25519."

// Correct appends a correction of the wrong anchor the request names, for the actor's own tenant. Nothing is recorded or stored unless the actor is authorised and the request is valid and names an
// anchor that is in the store. A failure to record stores nothing; a failure to store after the Record took the event says so, and a second call is safe (the same key, a new version).
func (c Corrector) Correct(ctx context.Context, actor Actor, req Request) (Result, error) {
	if c.Signer == nil || c.Recorder == nil || c.Reader == nil || c.Store == nil || c.Clock == nil {
		return Result{}, errors.New("anchorcorrect: the corrector is not fully configured")
	}
	if _, ok := ctx.Deadline(); !ok {
		return Result{}, errors.New("anchorcorrect: the context needs a deadline")
	}
	if actor.PrincipalID == "" || !chain.ValidTenantID(actor.TenantID) || !slices.Contains(actor.Permissions, PermissionCorrect) {
		return Result{}, ErrNotAuthorised
	}
	if actor.Assurance != AssuranceStepUp {
		return Result{}, ErrNotStepUp
	}
	key := c.Signer.Newest()
	doc := anchor.Correction{Version: anchor.CorrectionVersion, TenantID: actor.TenantID, WrongKey: req.WrongKey, WrongVersionID: req.WrongVersionID, Reason: req.Reason,
		CorrectedAt: c.Clock.Now().UTC().Format("2006-01-02T15:04:05Z"), KeyID: key.ID()}
	signable, err := doc.SigningBytes()
	if err != nil {
		return Result{}, fmt.Errorf("%w: %s", ErrRequest, err)
	}
	reason, _ := json.Marshal(map[string]string{"reason": req.Reason})
	if err := payloadguard.Check(reason); err != nil {
		return Result{}, fmt.Errorf("%w: the reason holds a long run of digits", ErrRequest)
	}
	if _, err := c.Reader.Get(ctx, doc.WrongKey, doc.WrongVersionID); err != nil {
		return Result{}, ErrNoSuchAnchor
	}
	signed, err := c.Signer.SignJCS(ctx, signing.AnchorCorrectionTag, signable)
	if err != nil {
		return Result{}, errors.New("anchorcorrect: the correction could not be signed")
	}
	if signed.KeyID != doc.KeyID || !strings.HasPrefix(signed.KeyID, recordKeyPrefix) || !bytes.Equal(signed.SignedJCS, signable) {
		return Result{}, errors.New("anchorcorrect: the signer did not sign the Record key's correction")
	}
	doc.Sig = signed.Value
	canon, err := doc.Canonical()
	if err != nil {
		return Result{}, errors.New("anchorcorrect: the signed correction is not a valid document")
	}
	if err := c.Recorder.RecordCorrection(ctx, actor, doc); err != nil {
		return Result{}, ErrNotRecorded
	}
	rc, err := c.Store.Put(ctx, doc.Key(), canon)
	if err != nil {
		return Result{}, ErrNotStored
	}
	return Result{Key: doc.Key(), VersionID: rc.VersionID, Document: doc}, nil
}
