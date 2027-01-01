package anchorcorrect

// REC-07 / REQ-AUD-007 (the 27 Dec ruling on the operator action; A2165, A2268; PERD 32.4, EC-E16; INV-11, INV-12, INV-21): the Recorder of a correction that a person's own token authorised. It does what
// RecordWriter does and, first, spends the token's once-only ID in the same transaction, as the control plane does for a release: a replay appends nothing, and a refused append spends nothing.
//
// Why a second writer and not a change to RecordWriter: RecordWriter is the Recorder of a correction whose actor is already known and has no token. This one is built for each request (the token is the
// request's), and its Record event is the same event: SECURITY_EVENT ANCHOR_CORRECTED, emitter admin, actor "admin:<principal>", the reference of the correction's key, no payload. A test holds the two to
// the same event (TestAPersonsEventIsTheEventOfTheCertificatesRecorder).

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// ErrTokenReplayed: the once-only ID of the person's token was spent already. Nothing was appended and nothing else was spent.
var ErrTokenReplayed = errors.New("anchorcorrect: the person's token has been used")

// uniqueViolation is the SQLSTATE of a duplicate primary key.
const uniqueViolation = "23505"

// tokenIDRe is the stored shape of a once-only ID (migration 0202; controlplane's tokenIDRe).
var tokenIDRe = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}\z`)

// PersonRecorder appends the Record event of a person's correction and spends the person's token in the same transaction. Writer is the configured RecordWriter (the admin logins, the appender, the
// correlation IDs and the timeout); Clock is the time the token is spent at (INV-21). Neither has a default.
type PersonRecorder struct {
	Writer RecordWriter
	Clock  clock.Clock
}

// RecordCorrectionSpending spends tokenID for the operator and appends the event of c in one transaction of the operator's tenant, and commits both. The tenant is the actor's and must be the document's.
// A token already spent is ErrTokenReplayed; nothing is appended then. A refused append rolls the spend back, so the token is still good.
func (p PersonRecorder) RecordCorrectionSpending(ctx context.Context, actor Actor, c anchor.Correction, tokenID string) (err error) {
	w := p.Writer
	if p.Clock == nil || w.Logins == nil || w.Appender == nil || w.CorrelationID == nil || w.Timeout <= 0 {
		return errors.New("anchorcorrect: the person's Record writer is not fully configured")
	}
	if actor.PrincipalID == "" || actor.TenantID == "" || c.TenantID != actor.TenantID || !tokenIDRe.MatchString(tokenID) {
		return errors.New("anchorcorrect: the correction is not the operator's own tenant's, or the token is not a token")
	}
	ref, ok := anchor.CorrectionRef(c.Key())
	if !ok {
		return errors.New("anchorcorrect: the correction has no Record reference")
	}
	corr, err := w.CorrelationID()
	if err != nil {
		return fmt.Errorf("anchorcorrect: the correlation ID could not be made: %w", err)
	}
	login, err := w.Logins.For(actor.TenantID)
	if err != nil {
		return fmt.Errorf("anchorcorrect: no admin login for the tenant: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, w.Timeout)
	defer cancel()
	tx, err := login.Begin(ctx)
	if err != nil {
		return fmt.Errorf("anchorcorrect: begin: %w", err)
	}
	defer func() {
		if err != nil {
			rb, stop := context.WithTimeout(context.WithoutCancel(ctx), w.Timeout)
			defer stop()
			_ = tx.Rollback(rb) // the original error is the one that matters
		}
	}()
	if _, err = tx.Exec(ctx, `SELECT operator_token_spend_t($1, $2, $3)`, tokenID, "operator:"+actor.PrincipalID, p.Clock.Now().UTC().Truncate(time.Microsecond)); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == uniqueViolation {
			err = ErrTokenReplayed
			return err
		}
		return fmt.Errorf("anchorcorrect: the person's token could not be spent: %w", err)
	}
	if _, err = w.Appender.Append(ctx, tx, chain.Event{TenantID: actor.TenantID, CorrelationID: corr, WrittenBy: emitter, Actor: emitter + ":" + actor.PrincipalID,
		EventType: eventSecurity, Kind: kindCorrected, ObjectRef: ref}); err != nil {
		return fmt.Errorf("anchorcorrect: the Record event could not be appended: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("anchorcorrect: commit: %w", err)
	}
	return nil
}
