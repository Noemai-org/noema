package main

import (
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

// writePathRevalidatorOf is a compile stub: the revalidator is as it was, and nothing reads the target's compensation.
func writePathRevalidatorOf(next controller.Revalidator, _ orchestrator.Evidence, _ []*trustpack.Pack) (controller.Revalidator, error) {
	return next, nil
}
