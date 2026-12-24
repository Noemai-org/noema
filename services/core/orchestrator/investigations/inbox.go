package investigations

import (
	"context"

	"regexp"

	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

const eventInbound = "INBOUND_EVENT_RECEIVED"

type Inbound struct {
	Source, EventID, EventType, SubjectRef, BodyHash string
	OccurredAt                                       time.Time
}

type Accepted string

const (
	AcceptedNew       Accepted = "NEW"
	AcceptedRepeat    Accepted = "REPEAT"
	AcceptedConflict  Accepted = "CONFLICT"
	AcceptedNoSubject Accepted = "NO_SUBJECT"
	AcceptedMisfit    Accepted = "MISFIT"
)

var (
	inboundIDRe = regexp.MustCompile(`\Aibe_[0-9A-Za-z]{2,32}\z`)

	underWay = []string{"RECEIVED", "INTERPRETING", "EVALUATING"}
)

const stateWaiting = "WAITING"

func (s *Store) Accept(ctx context.Context, tenantID, inboundID string, e Inbound, at time.Time) (_ Accepted, _ error) {
	return
}

func refusedValue(err error) (_ bool) { return }

type About struct {
	Investigation orchestrator.Investigation
	CorrelationID string
	IntentRef     string
}

func aboutSubject(ctx context.Context, tx pgx.Tx, tenantID, subject string) (_ []About, _ error) {
	return
}

type Notified struct {
	SubjectRef string
	Latest     string
	seq        int64
	ReceivedAt time.Time
	Waiting    []About
	Busy       bool
}

func (s *Store) OpenEvents(ctx context.Context, tenantID string, limit int) (_ []Notified, _ error) {
	return
}

func (s *Store) Settle(ctx context.Context, tenantID, subject, latest string, at time.Time) (_ error) {
	return
}

func settle(ctx context.Context, tx pgx.Tx, tenantID, subject, latest, disposition string, at time.Time) (_ error) {
	return
}
