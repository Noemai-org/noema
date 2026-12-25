// Package signoutage is the port through which work that a signing failure refused is reported (SEC-24; A2133, A2018; REQ-AUD-001, REQ-SEC-001; INV-07). It holds no secret, no key and no provider text:
// a class of work and a tenant, nothing else. The writers of the core (the Record appender, Trust's writer and grant issuer, Execution's controller and its sweeper) call it where a signing failure
// already refuses their work; record/outage implements it over the database and writes the one summary Record event after recovery. A managed signer reports through the same port.
package signoutage

import (
	"context"
	"errors"
)

// Class is a class of work that signing can refuse. The set is closed and is the one record-event.v4 minor 4.16 gives (SigningRefusedCounts); a class the core gains later is a new minor.
type Class string

const (
	// GrantIssuance: Trust could not sign a grant, so the step failed and nothing was authorised.
	GrantIssuance Class = "GRANT_ISSUANCE"
	// DecisionRecordSigning: Trust could not sign a Decision Record, so the decision was not made.
	DecisionRecordSigning Class = "DECISION_RECORD_SIGNING"
	// ReceiptSigning: Execution could not sign a receipt, before a write was sent (the work was refused) or after it (the attempt stayed open and the sweeper records OUTCOME_UNKNOWN once signing returns, A2018).
	ReceiptSigning Class = "RECEIPT_SIGNING"
	// RecordAppendSigning: a Record event could not be signed, so the transaction that carried it failed and its action did not happen (PERD 32.4).
	RecordAppendSigning Class = "RECORD_APPEND_SIGNING"
)

// Classes returns the closed set, in the order the contract lists them.
func Classes() []Class {
	return []Class{GrantIssuance, DecisionRecordSigning, ReceiptSigning, RecordAppendSigning}
}

// Valid reports whether c is one of the classes of the core.
func (c Class) Valid() bool {
	for _, k := range Classes() {
		if c == k {
			return true
		}
	}
	return false
}

// ErrClass is returned for a class outside the closed set: it is never counted.
var ErrClass = errors.New("signoutage: not a class of refused work")

// Port is what a writer tells the outage tracker. Every method is for one tenant: an outage is a tenant's, because its summary is an event of the tenant's own Record.
//
// A nil Port is a writer with no tracker (a test of another rule): nothing is reported. A deployment that signs through a managed key service composes one (SEC-24).
type Port interface {
	// Refused says that a signing failure refused one piece of work of the class for the tenant. It opens the tenant's outage when none is open and counts the work. Its error is the caller's to return
	// beside the signing failure, never instead of it: the work is refused either way.
	Refused(ctx context.Context, tenantID string, class Class) error
	// Recovered says that signing of the class worked. It ends the tenant's outage when every class the outage refused has signed again. A failure of it costs only the accuracy of the end time (the summary
	// is written when the outage has ended), so a caller never fails because of it; an implementation records the failure itself.
	Recovered(ctx context.Context, tenantID string, class Class) error
	// Settle writes the summary Record event of every outage of the tenant that has ended and has none yet, one event for each, and returns how many it wrote. The sweeper calls it; a failure leaves the
	// outage as it was, to be settled by the next call.
	Settle(ctx context.Context, tenantID string) (int, error)
}

// Join returns the signing failure with the failure to report it, if there was one, so that both are visible to errors.Is and neither hides the other.
func Join(signing, report error) error {
	if report == nil {
		return signing
	}
	return errors.Join(signing, report)
}
