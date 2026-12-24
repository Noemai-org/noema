package investigations

import (
	"context"

	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

type TriggerCause string

const (
	CauseNotice   TriggerCause = "NOTICE"
	CauseDeadline TriggerCause = "DEADLINE"
)

func (s *Store) Trigger(ctx context.Context, tenantID string, m *orchestrator.Machine, inv orchestrator.Investigation, cause TriggerCause, inboundID string, at time.Time) (_ orchestrator.Investigation, _ error) {
	return
}

func (s *Store) Owed(ctx context.Context, tenantID string) (_ []About, _ error) { return }

func (s *Store) WaitingForATime(ctx context.Context, tenantID string) (_ []About, _ error) { return }

func (s *Store) AboutOf(ctx context.Context, tenantID, investigationID string) (_ About, _ error) {
	return
}

func (s *Store) listAbout(ctx context.Context, tenantID, where, arg string) (_ []About, _ error) {
	return
}

func (s *Store) readyToWrite() (_ error) { return }
