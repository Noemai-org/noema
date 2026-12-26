package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

// compose_messages.go builds the option half of the messages route (AMB-03; REQ-AMB-005, REQ-API-001; INV-12, INV-16, INV-29): one slotanswer.OptionHandler per tenant that has a Trust login, an
// orchestrator login and a Record login, over the ports the composed Trust and Evidence already have. The SLOT half has no Interpreter yet: such an answer gets "not available", never a guess.

var (
	errAnswerTenant = errors.New("cmd/core: the session's tenant has no answer handler")
	errAnswerPack   = errors.New("cmd/core: no pack of the tenant describes the intent node")
	errAnswerActor  = errors.New("cmd/core: the session is not an end user's")
)

// optionAnswers is the handler of each tenant. A tenant without one is refused, never answered with another's.
type optionAnswers map[string]slotanswer.OptionHandler

func (o optionAnswers) Answer(ctx context.Context, s understanding.Session, clarificationID, optionID string) (slotanswer.Result, error) {
	h, ok := o[s.TenantID]
	if !ok {
		return slotanswer.Result{}, errAnswerTenant
	}
	return h.Answer(ctx, s, clarificationID, optionID)
}

// buildMessagesRoute gives the route its parts when every one of them exists, and nil when one does not. Clar is what the composed Trust records its questions with (composeClarifications); without it no question is on the Record, so
// there is nothing to answer. The bound of a call is the investigation run's (NOEMA_INVESTIGATION_RUN_TIMEOUT_MS): an answer runs Evidence and Trust again, as a run does.
func buildMessagesRoute(env Env, clk clock.Clock, clar clarificationsIn, parts TrustParts, rec *orchestratorRecorder, c Components) (*messagesRouteConfig, error) {
	if clar.Records == nil || parts.Service == nil || rec == nil || c.Understanding.Packs == nil || c.Ports.Trust == nil || c.Ports.Evidence == nil {
		return nil, nil
	}
	cfg, configured, err := parseStartConfig(env)
	if err != nil || !configured {
		return nil, err
	}
	storeTimeout, err := wholeMillis(env, EnvStoreTimeoutMS)
	if err != nil {
		return nil, err
	}
	handlers, packs := optionAnswers{}, answerPacks{packs: c.Understanding.Packs}
	life := lifetimes(clar, optionsLifeOf)
	for tenant, logins := range c.TrustLogins {
		store, ok := rec.stores[tenant]
		if !ok || logins == nil || store.Appender == nil {
			continue
		}
		pool, ok := store.Pool.(*pgxpool.Pool)
		if !ok || pool == nil {
			continue
		}
		rows := tenantChain{records: clar.Records}
		candidates := trustport.OptionTargets{Intents: parts.Service.Ports.Intents, Candidates: parts.Service.Ports.Candidates}
		handlers[tenant] = slotanswer.OptionHandler{
			Questions: trustpg2.Clarifications{Pool: logins}, Sets: slotanswer.RecordedSets{Chain: rows}, Subjects: packs, Gate: packs, Clock: clk, OptionsLife: life, Settled: settledByChoice(c.Understanding.Packs),
			Targets: candidates, Labels: candidates,
			Intents: slotanswer.StoredIntents{Rows: tenantIntents{&intentstore.Reader{Pool: pool, Timeout: storeTimeout}}, Chain: rows, Restorer: &understanding.Gate{},
				Saver: &intentstore.Store{Pool: pool, Appender: store.Appender, Timeout: storeTimeout}, Actor: answerActor},
			Intake: slotanswer.Reevaluator{Evidence: c.Ports.Evidence, Trust: c.Ports.Trust, Role: answerRole},
		}
	}
	timers, err := buildLapses(clk, clar, rec)
	if err != nil {
		return nil, err
	}
	return &messagesRouteConfig{Options: handlers, Clock: clk, Timeout: cfg.Run, lapses: timers}, nil
}

// optionsLifeOf reads `clarification_options_expiry_ms` of the pack's trust limits (REQ-AMB-006); no number is held here (AGENT-16).
func optionsLifeOf(v packload.Pack) (time.Duration, error) {
	limits, _, err := trustLimitsOf(v)
	if err != nil {
		return 0, err
	}
	ms, err := limits.ClarificationOptionsExpiryMS()
	if err != nil || ms <= 0 {
		return 0, errNoLifetime
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// tenantIntents reads the intents of the one tenant whose login the reader has: the tenant is the login's, so the argument selects nothing.
type tenantIntents struct{ reader *intentstore.Reader }

func (t tenantIntents) LatestOf(ctx context.Context, _, intentID string) (intentstore.Admitted, error) {
	return t.reader.LatestOf(ctx, intentID)
}

// tenantChain reads the tenant's own chain with the tenant's own Record login (DEBT-04).
type tenantChain struct{ records reconstruct.TenantDBs }

func (t tenantChain) Chain(ctx context.Context, tenantID string) ([]chain.Row, error) {
	db, err := t.records.For(tenantID)
	if err != nil {
		return nil, err
	}
	q, ok := db.(chain.Queryer)
	if !ok {
		return nil, errAnswerTenant
	}
	return chain.ReadChain(ctx, q)
}

// answerPacks is the gate and the subject of the pack that describes the intent's node, among the packs the tenant is bound to (A1361).
type answerPacks struct{ packs *packRegistry }

func (p answerPacks) Admit(raw []byte, s understanding.Session, correlationID string) (understanding.Admission, error) {
	var head struct {
		Node string `json:"intent_node"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return understanding.Admission{}, errAnswerPack
	}
	parts, ok := p.packs.PartsOf(s.TenantID, head.Node)
	if !ok || parts.Gate == nil {
		return understanding.Admission{}, errAnswerPack
	}
	return parts.Gate.Admit(raw, s, correlationID)
}

// SubjectOf gives the subject and its epoch as the Interpreter gives them to a first version (A345, A520): an intent with no resolved subject has none and the epoch a new intent has.
func (p answerPacks) SubjectOf(ctx context.Context, s understanding.Session, node string, next understanding.AdmittedIntent) (string, int, error) {
	parts, ok := p.packs.PartsOf(s.TenantID, node)
	if !ok {
		return "", 0, errAnswerPack
	}
	if parts.Subject == nil {
		return "", intentstore.CreationEpoch, nil
	}
	ref, ok := parts.Subject(next)
	if !ok {
		return "", intentstore.CreationEpoch, nil
	}
	if parts.Epochs == nil {
		return "", 0, errAnswerPack
	}
	epoch, err := parts.Epochs.EpochOf(ctx, s.TenantID, s.PrincipalID, ref)
	if err != nil {
		return "", 0, err
	}
	if epoch < 1 {
		return "", 0, errAnswerPack
	}
	return ref, epoch, nil
}

// answerRole is the role of the session that answers: the route admits the end user alone, and a session of any other principal type has none.
func answerRole(s understanding.Session) (string, bool) {
	if pt, ok := session.PrincipalTypeOf(string(session.RoleEndUser)); !ok || s.PrincipalType != pt {
		return "", false
	}
	return string(session.RoleEndUser), true
}

func answerActor(s understanding.Session) (string, error) {
	if _, ok := answerRole(s); !ok || s.PrincipalID == "" {
		return "", errAnswerActor
	}
	return chain.StoredKind(s.PrincipalType) + ":" + s.PrincipalID, nil
}

var (
	_ OptionAnswerer      = optionAnswers(nil)
	_ slotanswer.Gate     = answerPacks{}
	_ slotanswer.Subjects = answerPacks{}
)
