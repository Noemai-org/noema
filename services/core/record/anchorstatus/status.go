// Package anchorstatus answers one question for a tenant: when was the Record last witnessed by the write-once store, what did the last verification find, and may the anchoring be called
// current (REC-07, REQ-AUD-007; A1894, A2020). STUB: red commit.
package anchorstatus

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// State is the anchoring state of one tenant.
type State string

// The three states.
const (
	Current State = "CURRENT"
	Stale   State = "STALE"
	Unknown State = "UNKNOWN"
)

// Reason says in one enum why the state is what it is. It is "" for CURRENT.
type Reason string

// The reasons.
const (
	ReasonNoResult           Reason = "NO_RESULT"
	ReasonSourceError        Reason = "SOURCE_ERROR"
	ReasonToleranceNotSet    Reason = "TOLERANCE_NOT_SET"
	ReasonClockAhead         Reason = "CLOCK_AHEAD"
	ReasonChainBreak         Reason = "CHAIN_BREAK"
	ReasonChainError         Reason = "CHAIN_ERROR"
	ReasonAnchorNotChecked   Reason = "ANCHOR_NOT_CHECKED"
	ReasonAnchorError        Reason = "ANCHOR_ERROR"
	ReasonNoAnchors          Reason = "NO_ANCHORS"
	ReasonAnchorFindings     Reason = "ANCHOR_FINDINGS"
	ReasonNoNewestAnchor     Reason = "NO_NEWEST_ANCHOR"
	ReasonAnchorTooOld       Reason = "ANCHOR_TOO_OLD"
	ReasonVerificationTooOld Reason = "VERIFICATION_TOO_OLD"
)

// LastResult is the last stored verification result, as one enum.
type LastResult string

// The results. NONE is "no data": no verification has been stored.
const (
	ResultNone          LastResult = "NONE"
	ResultOK            LastResult = "OK"
	ResultChainBreak    LastResult = "CHAIN_BREAK"
	ResultChainError    LastResult = "CHAIN_ERROR"
	ResultAnchorFinding LastResult = "ANCHOR_FINDINGS"
	ResultAnchorError   LastResult = "ANCHOR_ERROR"
	ResultNotChecked    LastResult = "ANCHOR_NOT_CHECKED"
	ResultNoAnchors     LastResult = "NO_ANCHORS"
)

// EnvTolerance names the required setting that holds the anchor-currency tolerance, in whole seconds. It has no default.
const EnvTolerance = "NOEMA_ANCHOR_CURRENCY_TOLERANCE_S"

// ToleranceFromEnv reads the anchor-currency tolerance. An absent, empty, non-numeric, zero, negative or oversized value is an error: there is no default.
func ToleranceFromEnv(getenv func(string) string) (time.Duration, error) {
	return 0, errors.New("anchorstatus: not built")
}

// Record is the newest stored verification result of a tenant.
type Record struct {
	VerifiedAt    time.Time
	ChainOutcome  string
	AnchorOutcome string
	Anchors       int
	Findings      int
	NewestSeq     *int64
	NewestAt      *time.Time
}

// Source reads the newest stored result.
type Source interface {
	Latest(ctx context.Context, tenantID string) (Record, bool, error)
}

// Status is what a consumer reads.
type Status struct {
	TenantID       string
	State          State
	Reason         Reason
	LastResult     LastResult
	LastAnchorAt   *time.Time
	LastAnchorSeq  *int64
	LastVerifiedAt *time.Time
}

// Reader reads the status of a tenant.
type Reader struct {
	Source Source
	Clock  clock.Clock
	// Tolerance is the longest age at which the newest anchor, and the verification that saw it, still count as current. It is a required setting with no default.
	Tolerance time.Duration
}

// Read returns the tenant's status.
func (r Reader) Read(ctx context.Context, tenantID string) (Status, error) {
	return Status{TenantID: tenantID, State: Current}, nil
}
