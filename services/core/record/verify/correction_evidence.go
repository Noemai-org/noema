package verify

// REC-07 / REQ-AUD-007 (A2301 to A2306 ruling; PERD 32.4; INV-11, INV-12): the production CorrectionEvidence. It reads the Record, with the verifier's own read-only login (record_verify: SELECT on
// record_event, no new grant), for the event that records a correction: SECURITY_EVENT of the tenant under verification, kind ANCHOR_CORRECTED, object_ref "cor_" and the 32 hex characters of the
// correction's key, written by the emitter that writes it (the admin emitter, "admin") with an operator actor ("admin:<principal>"), exactly as record/anchorcorrect.RecordWriter appends it. Neither
// the schema nor the chain binds the kind to an emitter or an actor, so this is where it is bound (SR and SR2 on #1882): an event of the right kind and reference from any other emitter, or with any other
// actor, is not evidence. The event must already be on the Record when the question is put (PERD 32.4: the Record first); the reader asks at that time and holds nothing. No event is false; a Record
// that cannot be read is an error, never a pass. It writes nothing.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The emitter and the actor of a correction's event, as the corrector writes them (record/anchorcorrect: emitter "admin", actor "admin:<principal>"). The reader mirrors them; a test pins both ends.
const (
	correctionEmitter     = "admin"
	correctionActorPrefix = "admin:"
)

// RecordEvidence answers Holds from the Record. DB is the verification login's read view.
type RecordEvidence struct {
	DB chain.Queryer
}

// Holds reports whether the tenant's chain holds the event of the correction fc. A key that is not a correction's, or that is not under the tenant's own prefix, is false without a question put to the
// database: only the tenant's own correction can have an event.
func (e RecordEvidence) Holds(ctx context.Context, tenantID string, fc anchor.FoundCorrection) (bool, error) {
	if e.DB == nil {
		return false, errors.New(errPrefix + "no database to read the Record's evidence of a correction")
	}
	ref, ok := anchor.CorrectionRef(fc.Key)
	if !ok || !chain.ValidTenantID(tenantID) || !strings.HasPrefix(fc.Key, anchor.TenantPrefix(tenantID)) {
		return false, nil
	}
	rows, err := e.DB.Query(ctx, `SELECT EXISTS (SELECT 1 FROM record_event WHERE tenant_id = $1 AND event_type = 'SECURITY_EVENT' AND body->>'kind' = 'ANCHOR_CORRECTED' AND object_ref = $2
		AND written_by = $3 AND left(actor, $4) = $5 AND length(actor) > $4)`, tenantID, ref, correctionEmitter, len(correctionActorPrefix), correctionActorPrefix)
	if err != nil {
		return false, fmt.Errorf("%sread the Record for a correction's event: %w", errPrefix, err)
	}
	defer rows.Close()
	var held bool
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return false, fmt.Errorf("%sread the Record for a correction's event: %w", errPrefix, err)
		}
		return false, errors.New(errPrefix + "the Record gave no answer about a correction's event")
	}
	if err := rows.Scan(&held); err != nil {
		return false, fmt.Errorf("%sread the Record for a correction's event: %w", errPrefix, err)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("%sread the Record for a correction's event: %w", errPrefix, err)
	}
	return held, nil
}
