package main

import (
	"log/slog"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// clarificationsIn is what composeClarifications is made of.
type clarificationsIn struct {
	Records  reconstruct.TenantDBs
	Verified packload.Pack
	Router   *packRouter
	Clock    clock.Clock
	IDs      *ids.Generator
	Logger   *slog.Logger
}

// composeClarifications is not built yet (AMB-02 red).
func composeClarifications(clarificationsIn, *intake.Service) error { return nil }
