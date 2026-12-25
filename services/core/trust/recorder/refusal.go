package recorder

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// recordEventKey is the primary key of the Record's events (migration 0001), which refuses a second event with one ID.
const recordEventKey = "record_event_pkey"

var refusalCorrelationRe = regexp.MustCompile(`\Acorr_[0-9A-Za-z]{2,32}\z`)

// Refusal is a refusal at gate step T1 with no admitted intent (A2156, Interim; TRU-14). There is no decision to name. Every member is the session's, the investigation's or the gate's; ReferenceHash is
// the SHA-256 of the raw reference, which itself never reaches the Record.
type Refusal struct {
	TenantID, PrincipalID, CorrelationID string
	ReasonCodes                          []string
	ReferenceHash                        string
	// Key tells one request from the next: the turn, or the UUID the intake made of a later step. The same request asked again has the same key and is one refusal. Without one the refusal cannot be
	// told from another, so each is written.
	Key string
}

// RefusalSummary is the refusals of one principal in one period that have no event of their own.
type RefusalSummary struct {
	Count    int64
	From, To time.Time
}

// Refusals writes TRUST_REFUSED at minor 4.15, the one that adds its two payloads (the contract's table answers 4.11, the form that names a decision), for a refusal
// with no admitted intent, and the summary of those over the limit the enterprise sets (migration 0128). It never commits or rolls back, and holds no limit: the database reads the tenant's own setting, and with none every refusal has its event.
type Refusals struct {
	Appender *chain.Appender
	IDs      chain.IDSource
}

// EventID is the event ID of a refusal: made from what the request holds, so that the Record's own primary key refuses a second event for one request, whichever process asks. It has the form of a ULID.
// A refusal the Record could not hold is ErrRequest, before a transaction opens. A key that is not a well-formed UUID is none.
func (w Refusals) EventID(r Refusal) (string, error) {
	if !principalRe.MatchString(r.PrincipalID) || !refusalCorrelationRe.MatchString(r.CorrelationID) || !hashRe.MatchString(r.ReferenceHash) || len(r.ReasonCodes) == 0 {
		return "", fmt.Errorf("%w: a refusal names the session's principal, its correlation, its reasons and the hash of the reference in their contract forms", ErrRequest)
	}
	if !turnRe.MatchString(r.Key) {
		return w.IDs.ID("recev")
	}
	h := sha256.New()
	for _, s := range append([]string{r.TenantID, r.PrincipalID, r.CorrelationID, r.Key, r.ReferenceHash}, r.ReasonCodes...) {
		h.Write([]byte(strconv.Itoa(len(s)) + ":" + s)) // the length first: two different lists never give one text
	}
	const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ" // Crockford's, as platform/ids
	sum, id := h.Sum(nil), make([]byte, 26)
	for i := range id {
		id[i] = alphabet[sum[i]&31]
	}
	return "recev_" + string(id), nil
}

// Count counts the refusal in the tenant's database and says what must be appended in the same transaction: known, the Record has the event already and nothing is owed; write, the refusal has an event of its own;
// and the summary of a period that this refusal found ended, or nil.
func (w Refusals) Count(ctx context.Context, tx pgx.Tx, r Refusal, eventID string) (known, write bool, ended *RefusalSummary, err error) {
	var rest *int64
	var from, to *time.Time
	if err := tx.QueryRow(ctx, `SELECT o_known, o_write, o_rest, o_from, o_to FROM refusal_count_t($1, $2)`, r.PrincipalID, eventID).Scan(&known, &write, &rest, &from, &to); err != nil {
		return false, false, nil, fmt.Errorf("%scount a refusal: %w", errPrefix, err)
	}
	if rest != nil && from != nil && to != nil {
		ended = &RefusalSummary{Count: *rest, From: *from, To: *to}
	}
	return known, write, ended, nil
}

// Close closes the oldest period of the login's tenant that has ended and appends its summary when it has one. It says whether there was one to close.
func (w Refusals) Close(ctx context.Context, tx pgx.Tx, tenantID string) (bool, error) {
	var principal string
	var s RefusalSummary
	err := tx.QueryRow(ctx, `SELECT o_principal, o_rest, o_from, o_to FROM refusal_window_close_t()`).Scan(&principal, &s.Count, &s.From, &s.To)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%sclose a period of refusals: %w", errPrefix, err)
	}
	if s.Count > 0 {
		if err := w.Summarise(ctx, tx, tenantID, principal, s); err != nil {
			return false, err
		}
	}
	return true, nil
}

// Write appends the event of one refusal. written is false when the Record holds it already: the transaction is then aborted and the caller rolls it back.
func (w Refusals) Write(ctx context.Context, tx pgx.Tx, r Refusal, eventID string) (written bool, err error) {
	one := &chain.Appender{Clock: w.Appender.Clock, IDs: fixedID(eventID), Signers: w.Appender.Signers, Observe: w.Appender.Observe}
	_, err = one.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: emitter, EventType: "TRUST_REFUSED", SchemaVersion: "4.15",
		ObjectRef: "ref_" + r.ReferenceHash[len("sha256:"):], Payload: map[string]any{"principal_ref": r.PrincipalID, "reason_codes": r.ReasonCodes, "reference_hash": r.ReferenceHash}})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == pgUniqueViolation && pg.ConstraintName == recordEventKey {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%sappend TRUST_REFUSED: %w", errPrefix, err)
	}
	return true, nil
}

// Summarise appends the one event that counts the refusals of a period that have none. They may belong to many investigations, so the event has a correlation of its own.
func (w Refusals) Summarise(ctx context.Context, tx pgx.Tx, tenantID, principalID string, s RefusalSummary) error {
	corr, err := w.IDs.ID("corr")
	if err != nil {
		return fmt.Errorf("%scorrelation of a summary: %w", errPrefix, err)
	}
	if _, err := w.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: corr, WrittenBy: emitter, Actor: emitter, EventType: "TRUST_REFUSED", SchemaVersion: "4.15", ObjectRef: principalID,
		Payload: map[string]any{"principal_ref": principalID, "refused_count": s.Count, "counted_from": stamp(s.From), "counted_to": stamp(s.To)}}); err != nil {
		return fmt.Errorf("%sappend the summary of refusals: %w", errPrefix, err)
	}
	return nil
}

// fixedID gives one event the ID that was made for it.
type fixedID string

func (f fixedID) ID(string) (string, error) { return string(f), nil }
