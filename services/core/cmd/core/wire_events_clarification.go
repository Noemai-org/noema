package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// wire_events_clarification.go is the compile stub of EDG-02's red commit: the names the tests use, with no behaviour.

const (
	maxTextRunes   = 300
	withheldSeen   = 1024
	withheldNoText = "NO_TEXT"
)

var (
	errAskedRow     = errors.New("cmd/core: a recorded question cannot be read")
	errQuestionRead = errors.New("cmd/core: the stored question could not be read")
)

type askedRow struct {
	id string
	at time.Time
}

type storedQuestions interface {
	ByID(ctx context.Context, tenantID, clarificationID string) (trustpg2.Asked, bool, error)
}

type questionWords struct {
	locale    string
	texts     explanation.Templates
	slotTypes map[string]contracts.IntentSlotV2SlotType
}

type eventQuestions struct {
	clock       clock.Clock
	stored      map[string]storedQuestions
	words       map[string]questionWords
	optionsLife func(ctx context.Context, tenantID string) (time.Duration, error)
	withheld    *withheldQuestions
}

type withheldQuestions struct {
	log  *slog.Logger
	seen map[string]bool
}

func (w *withheldQuestions) note(_, _, _ string) {}
func (w *withheldQuestions) Count() uint64       { return 0 }

type eventQuestionsIn struct {
	Clock  clock.Clock
	Logins map[string]*pgxpool.Pool
	Sets   map[string]packset.Set
	Texts  func(map[string]packset.Set) (explanation.Templates, map[string][]string, error)
	Clar   clarificationsIn
	Logger *slog.Logger
}

func newEventQuestions(in eventQuestionsIn) *eventQuestions {
	return &eventQuestions{withheld: &withheldQuestions{log: in.Logger}}
}

func questionWordsOf(string, packset.Set, func(map[string]packset.Set) (explanation.Templates, map[string][]string, error)) (questionWords, error) {
	return questionWords{}, nil
}

func slotView(*askedRow, string, contracts.IntentSlotV2SlotType) *contracts.SseEventV2ClarificationView {
	return nil
}

func showable(string, int) bool { return false }
