package main

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	explainerport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/explainer"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	EnvExplainerDSNDir         = "NOEMA_EXPLAINER_DSN_DIR"
	EnvExplainerKeyFile        = "NOEMA_EXPLAINER_KEY_FILE"
	EnvExplainerKeyMaxActive   = "NOEMA_EXPLAINER_KEY_MAX_ACTIVE"
	EnvExplainerTimeout        = "NOEMA_EXPLAINER_TIMEOUT_MS"
	EnvExplainerSourceLabel    = "NOEMA_EXPLAINER_SOURCE_LABEL"
	EnvExplainerZone           = "NOEMA_EXPLAINER_ZONE"
	EnvExplainerCaseCapability = "NOEMA_EXPLAINER_CASE_CAPABILITY"
	EnvExplainerQueueParam     = "NOEMA_EXPLAINER_QUEUE_PARAM"
	EnvExplainerNoWriteOutcome = "NOEMA_EXPLAINER_NO_WRITE_OUTCOME"
	EnvCurrencyTableFile       = "NOEMA_CURRENCY_TABLE_FILE"
)

type explainerSeams struct {
	Templates  func(Env) (explanation.Templates, map[string][]string, error)
	Candidates factsource.CandidateReader
	Locales    rowreader.Locales
}

type explainerIn struct {
	Env         Env
	Clock       clock.Clock
	IDs         chain.IDSource
	TrustLogins map[string]*pgxpool.Pool
	SubjectSlot string
	Pack        []byte
	Seams       explainerSeams
}

// buildExplainer is not written yet.
func buildExplainer(context.Context, explainerIn) (explainerport.Explainer, []string, func(), error) {
	return nil, nil, nil, nil
}
