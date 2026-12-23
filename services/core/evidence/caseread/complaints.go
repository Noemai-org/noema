package caseread

import (
	"context"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// ComplaintReader is Outcome's read-only view of the complaint references of the case system (EXE-05; REQ-VER-001, REQ-EXE-003; INV-04, INV-12, INV-14, INV-19). It implements
// verifier.TargetReader over the adapter's complaint find, its case find and its one-case read. It has no write method and no retry. The target's complaint row names its case only, so the
// principal, the subject and the epoch are the ones of that case (a case is the subject and epoch, A185). The record carries no status and no creating intent, because the target gives none for
// a complaint: the case's own are never passed off as the complaint's.
type ComplaintReader struct {
	Records Lists
}

var _ verifier.TargetReader = ComplaintReader{}

// FindRecords is not built yet: every read is refused.
func (r ComplaintReader) FindRecords(context.Context, verifier.TargetQuery) (verifier.TargetPage, error) {
	return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
}
