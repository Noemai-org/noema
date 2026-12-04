package verdictlifecycle

import "github.com/Noemai-org/noema/services/core/orchestrator"

// Row is one verdict's place in the lifecycle.
type Row struct {
	Verdict string
	From    orchestrator.State
	To      orchestrator.State
	Success bool
}

// Rows returns the table. Not built yet.
func Rows() []Row { return nil }
