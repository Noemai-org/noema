// Package anchorstatus answers one question for a tenant: when was the Record last witnessed by the write-once store, what did the last verification find, and may the anchoring be called
// current (REC-07, REQ-AUD-007; A1894, A2020). It reads the stored verification results (record_verification_result) and nothing else: it never reads the store, so it holds no store credential,
// and it never writes. The console and Trust's key-and-anchoring check read it; it decides nothing about a write.
//
// A malformed anchor (an object under the tenant's prefix that is not an anchor) is an ERROR, not a halt (A2240, design A2090): the status is UNKNOWN with its own reason, never CURRENT, and Posture says what
// that allows. Findings that include a mismatch or a truncation stay STALE: those stop the tenant.
//
// CURRENT means every one of these holds: a result is stored; the chain verified; the anchor check found anchors, none of which disagreed; the newest matching anchor is named; and both that anchor
// and the verification that saw it are no older than the tolerance, which is a required setting with no default, and neither is stamped after the reader's clock. Anything that is not known is
// UNKNOWN (no result, no tolerance, an unreadable chain or store, a stamp from the future, a source that failed); anything known to be short of that is STALE. Nothing here claims more than the
// Record being tamper-evident against the anchors.
package anchorstatus

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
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
	ReasonAnchorMalformed    Reason = "ANCHOR_MALFORMED"
	ReasonNoNewestAnchor     Reason = "NO_NEWEST_ANCHOR"
	ReasonAnchorTooOld       Reason = "ANCHOR_TOO_OLD"
	ReasonVerificationTooOld Reason = "VERIFICATION_TOO_OLD"
)

// LastResult is the last stored verification result, as one enum.
type LastResult string

// The results. NONE is "no data": no verification has been stored.
const (
	ResultNone            LastResult = "NONE"
	ResultOK              LastResult = "OK"
	ResultChainBreak      LastResult = "CHAIN_BREAK"
	ResultChainError      LastResult = "CHAIN_ERROR"
	ResultAnchorFinding   LastResult = "ANCHOR_FINDINGS"
	ResultAnchorMalformed LastResult = "ANCHOR_MALFORMED"
	ResultAnchorError     LastResult = "ANCHOR_ERROR"
	ResultNotChecked      LastResult = "ANCHOR_NOT_CHECKED"
	ResultNoAnchors       LastResult = "NO_ANCHORS"
)

// EnvTolerance names the required setting that holds the anchor-currency tolerance, in whole seconds. It has no default.
const EnvTolerance = "NOEMA_ANCHOR_CURRENCY_TOLERANCE_S"

// maxToleranceS bounds the setting at ten years, so the product with a second can never overflow a duration. It is a bound on the value, not a default.
const maxToleranceS = 10 * 365 * 24 * 3600

// ToleranceFromEnv reads the anchor-currency tolerance. An absent, empty, non-numeric, zero, negative or oversized value is an error: there is no default.
func ToleranceFromEnv(getenv func(string) string) (time.Duration, error) {
	raw := strings.TrimSpace(getenv(EnvTolerance))
	n, err := strconv.ParseInt(raw, 10, 64)
	if raw == "" || err != nil || n < 1 || n > maxToleranceS || strconv.FormatInt(n, 10) != raw {
		return 0, fmt.Errorf("anchorstatus: %s is required and must be a whole number of seconds, at least 1", EnvTolerance)
	}
	return time.Duration(n) * time.Second, nil
}

// Record is the newest stored verification result of a tenant.
type Record struct {
	VerifiedAt    time.Time
	ChainOutcome  string
	AnchorOutcome string
	Anchors       int
	Findings      int
	Malformed     int
	// Voided is how many findings of the run a verified correction voided (migration 0239). nil is no data: a source that does not carry the count. It is never filled with zero.
	Voided    *int
	NewestSeq *int64
	NewestAt  *time.Time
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
	// Voided is the count of findings the last run voided; nil is no data (no result, or a source without the count), never zero.
	Voided *int
}

// Reader reads the status of a tenant.
type Reader struct {
	Source Source
	Clock  clock.Clock
	// Tolerance is the longest age at which the newest anchor, and the verification that saw it, still count as current. It is a required setting with no default.
	Tolerance time.Duration
}

// Read returns the tenant's status. A failed source, an unusable reader and a bad tenant ID are errors, and the status returned with them is UNKNOWN, so a caller that ignores the error still
// never reads CURRENT.
func (r Reader) Read(ctx context.Context, tenantID string) (Status, error) {
	st := Status{TenantID: tenantID, State: Unknown, Reason: ReasonNoResult, LastResult: ResultNone}
	if _, ok := ctx.Deadline(); !ok {
		return st, errors.New("anchorstatus: the context needs a deadline")
	}
	if r.Source == nil || r.Clock == nil {
		return st, errors.New("anchorstatus: the reader needs a source and a clock")
	}
	if !chain.ValidTenantID(tenantID) {
		return st, errors.New("anchorstatus: the tenant ID is not valid")
	}
	rec, ok, err := r.Source.Latest(ctx, tenantID)
	if err != nil {
		st.Reason = ReasonSourceError
		return st, fmt.Errorf("anchorstatus: read the result of %s: %w", tenantID, err)
	}
	if !ok {
		return st, nil
	}
	verified := rec.VerifiedAt
	st.LastVerifiedAt, st.LastAnchorAt, st.LastAnchorSeq, st.Voided = &verified, rec.NewestAt, rec.NewestSeq, rec.Voided
	st.LastResult, st.State, st.Reason = classify(rec)
	if st.State == Current {
		st.State, st.Reason = r.age(rec)
	}
	return st, nil
}

// classify says what the stored result found, without looking at the clock: the last result, and the state it allows. A result that allows CURRENT has an empty reason.
func classify(rec Record) (LastResult, State, Reason) {
	switch {
	case rec.ChainOutcome == "BREAK":
		return ResultChainBreak, Stale, ReasonChainBreak
	case rec.ChainOutcome != "OK":
		return ResultChainError, Unknown, ReasonChainError
	}
	switch rec.AnchorOutcome {
	case "FINDINGS":
		// A2240: findings that are all malformed objects are an ERROR (UNKNOWN, never CURRENT). A mismatch or a truncation among them keeps the reading of a finding that stopped the tenant. A count
		// that is not a part of the findings is not believed.
		if rec.Findings >= 1 && rec.Malformed == rec.Findings {
			return ResultAnchorMalformed, Unknown, ReasonAnchorMalformed
		}
		return ResultAnchorFinding, Stale, ReasonAnchorFindings
	case "ERROR":
		return ResultAnchorError, Unknown, ReasonAnchorError
	case "NO_ANCHORS":
		return ResultNoAnchors, Stale, ReasonNoAnchors
	case "OK":
		if rec.NewestAt == nil || rec.NewestSeq == nil {
			return ResultOK, Unknown, ReasonNoNewestAnchor
		}
		return ResultOK, Current, ""
	}
	return ResultNotChecked, Unknown, ReasonAnchorNotChecked
}

// age is the only way to CURRENT, and it is reached only by a result that allows it. The tolerance must be set, neither stamp may be after the reader's clock, and the verification and the newest
// anchor must each be no older than the tolerance (exactly the tolerance still counts).
func (r Reader) age(rec Record) (State, Reason) {
	now := r.Clock.Now()
	switch {
	case r.Tolerance <= 0:
		return Unknown, ReasonToleranceNotSet
	case rec.VerifiedAt.After(now) || rec.NewestAt.After(now):
		return Unknown, ReasonClockAhead
	case now.Sub(rec.VerifiedAt) > r.Tolerance:
		return Stale, ReasonVerificationTooOld
	case now.Sub(*rec.NewestAt) > r.Tolerance:
		return Stale, ReasonAnchorTooOld
	}
	return Current, ""
}
