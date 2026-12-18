package main

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/entityread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// SYNTHETIC fixtures only (AGENT-25). gw1-run-29 (A1425, INV-19): a held node's evidence read carries the target's own version token when its connector can give one, and reads without one
// when it cannot (the payload is then the row alone, never a guessed token).
type connOnly struct{}

func (connOnly) ReadEntity(context.Context, contracts.CommonV1TenantId, string, string) (entityread.Reading, error) {
	return entityread.Reading{}, nil
}

type connWithVersions struct{ connOnly }

func (connWithVersions) VersionToken(context.Context, string, string) (string, error) {
	return "t", nil
}

func TestAHeldReadTakesTheConnectorsVersionTokenWhenItCanGiveOne(t *testing.T) {
	if heldVersions(connWithVersions{}) == nil {
		t.Error("a connector that gives a version token was not used for it")
	}
	if heldVersions(connOnly{}) != nil {
		t.Error("a connector with no version token was given a version port")
	}
	if heldVersions(nil) != nil {
		t.Error("no connector was given a version port")
	}
}
