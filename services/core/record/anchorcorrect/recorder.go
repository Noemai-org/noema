package anchorcorrect

// REC-07 / REQ-AUD-007 (A2301 to A2306 ruling; PERD 32.4, EC-E16; INV-11, INV-12): the production Recorder. It appends SECURITY_EVENT kind ANCHOR_CORRECTED to the operator's own tenant chain, as the
// admin emitter: the identity that already writes the operator's security events (KILL_SWITCH_CLEARED, controlplane.Switch) and the same tenant-bound admin login. The event names the operator
// (actor "admin:<principal>"), refers to the correction by "cor_" and the 32 hex characters of its key, and carries no payload (the reason stays in the signed document: no free text in the Record).
// It runs before the correction is stored (Corrector.Correct): if the append fails nothing is stored.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	emitter       = "admin"
	eventSecurity = "SECURITY_EVENT"
	kindCorrected = "ANCHOR_CORRECTED"
)

// RecordWriter is the Recorder. Logins gives the admin emitter login of one tenant and no other tenant's (the control plane's own); CorrelationID makes the event's correlation ID; Timeout bounds the
// transaction. There are no defaults (AGENT-16).
type RecordWriter struct {
	Logins        controlplane.Logins
	Appender      *chain.Appender
	CorrelationID func() (string, error)
	Timeout       time.Duration
}

// RecordCorrection appends the event of c in one transaction of the operator's tenant, and commits it. The tenant is the actor's and must be the document's: a document of another tenant is refused
// (INV-12). Nothing is appended unless every part is configured, the operator is named and the document has a reference.
func (w RecordWriter) RecordCorrection(ctx context.Context, actor Actor, c anchor.Correction) (err error) {
	if w.Logins == nil || w.Appender == nil || w.CorrelationID == nil || w.Timeout <= 0 {
		return errors.New("anchorcorrect: the Record writer is not fully configured")
	}
	if actor.PrincipalID == "" || actor.TenantID == "" || c.TenantID != actor.TenantID {
		return errors.New("anchorcorrect: the correction is not the operator's own tenant's")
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
	if _, err = w.Appender.Append(ctx, tx, chain.Event{TenantID: actor.TenantID, CorrelationID: corr, WrittenBy: emitter, Actor: emitter + ":" + actor.PrincipalID,
		EventType: eventSecurity, Kind: kindCorrected, ObjectRef: ref}); err != nil {
		return fmt.Errorf("anchorcorrect: the Record event could not be appended: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("anchorcorrect: commit: %w", err)
	}
	return nil
}
