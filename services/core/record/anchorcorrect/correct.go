// Package anchorcorrect appends a correction anchor (REC-07, A2241): the scaffold.
package anchorcorrect

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchor"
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

// Signer signs under the Record key.
type Signer interface {
	SignJCS(tag signing.Tag, jcs []byte) (signing.Signed, error)
}

// Recorder appends the Record event of a correction.
type Recorder interface {
	RecordCorrection(ctx context.Context, actor Actor, c anchor.Correction) error
}

// Result is what a correction made.
type Result struct {
	Key       string
	VersionID string
	Document  anchor.Correction
}

// Corrector appends corrections.
type Corrector struct {
	Signer   Signer
	Recorder Recorder
	Reader   anchor.Reader
	Store    anchor.Putter
	Clock    clock.Clock
}

// Correct is the scaffold.
func (c Corrector) Correct(context.Context, Actor, Request) (Result, error) {
	return Result{}, errors.New("anchorcorrect: not built")
}
