package caseread

import (
	"context"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// ReferenceReader is the compile stub of the red commit: it refuses every read.
type ReferenceReader struct {
	Records Lists
}

// FindRecords refuses.
func (ReferenceReader) FindRecords(context.Context, verifier.TargetQuery) (verifier.TargetPage, error) {
	return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
}
