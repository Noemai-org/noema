package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/internal/operatorkeys"
	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/cmd/ops/opsmodes"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// modeLogins gives the mode store each tenant's own admin emitter login, and no other tenant's.
type modeLogins struct{ p pools }

func (m modeLogins) For(tenantID string) (modestore.Beginner, error) {
	pool, ok := m.p[tenantID]
	if !ok {
		return nil, errors.New("ops: no admin login for this tenant")
	}
	return beginner{pool}, nil
}

// modeChanger is the opslistener.ModeChanger of the ops process (TRU-22): the operator token is verified here, at the moment of the change, against this tenant and this exact request; what the store is
// given is the operator the token proves and nothing the request or the header said (INV-12).
type modeChanger struct {
	verifier *operator.Verifier
	store    *modestore.Store
	views    opsmodes.Views // the person's token path, the preview and the facts (UI-08 slice 2)
}

var (
	_ opslistener.VerifiedModeChanger = (*modeChanger)(nil)
	_ opslistener.ModeViews           = (*modeChanger)(nil)
)

// ChangeVerified implements opslistener.VerifiedModeChanger.
func (m *modeChanger) ChangeVerified(ctx context.Context, correlationID, tenantID string, op modes.Operator, req contracts.ModeChangeRequestV1) (opslistener.ModeChange, error) {
	return m.views.ChangeVerified(ctx, correlationID, tenantID, op, req)
}

// Preview implements opslistener.ModeViews.
func (m *modeChanger) Preview(ctx context.Context, tenantID string, req contracts.ModeChangeRequestV1) (opsview.ModePreview, error) {
	return m.views.Preview(ctx, tenantID, req)
}

// Facts implements opslistener.ModeViews.
func (m *modeChanger) Facts(ctx context.Context, tenantID string) (opsview.FactsAnswer, error) {
	return m.views.Facts(ctx, tenantID)
}

var _ opslistener.ModeChanger = (*modeChanger)(nil)

func newModeChanger(v *operator.Verifier, s *modestore.Store) *modeChanger {
	return &modeChanger{verifier: v, store: s}
}

// Change implements opslistener.ModeChanger.
func (m *modeChanger) Change(ctx context.Context, correlationID, tenantID, bearerToken string, req contracts.ModeChangeRequestV1) (opslistener.ModeChange, error) {
	if m == nil || m.verifier == nil || m.store == nil {
		return opslistener.ModeChange{}, errors.New("ops: the mode changer is not configured")
	}
	v, err := m.verifier.Verify(bearerToken, tenantID, req)
	if err != nil {
		return opslistener.ModeChange{}, err
	}
	r, err := modes.RequestOf(req)
	if err != nil {
		return opslistener.ModeChange{}, &modes.Refusal{Code: modes.CodeInvalid, Reason: "the request is not a mode change"}
	}
	res, err := m.store.Set(ctx, correlationID, v.Operator, r)
	if err != nil {
		return opslistener.ModeChange{}, err
	}
	capped := make([]string, 0, len(res.CappedBy))
	for _, c := range res.CappedBy {
		capped = append(capped, string(c))
	}
	return opslistener.ModeChange{Version: res.Config.Version, Change: string(res.Direction), EffectiveMode: res.Effective.String(), CappedBy: capped}, nil
}

// buildModes makes the mode changer from the settings: the verifier of the operator tokens, the pack's facts, the committed evidence records and the store over the tenants' admin logins.
func buildModes(env Env, clk clock.Clock, s *modeSettings, ps pools, app *chain.Appender, timeout time.Duration) (*modeChanger, error) {
	ver, err := operatorVerifier(env, clk, s)
	if err != nil {
		return nil, err
	}
	facts, err := loadPackFacts(s)
	if err != nil {
		return nil, err
	}
	ev, err := modesource.LoadEvidence(os.DirFS(s.evidenceDir))
	if err != nil {
		return nil, fmt.Errorf("ops: %s: %w", EnvModeEvidenceDir, err)
	}
	logins := modeLogins{p: ps}
	src, err := modesource.New(modesource.Config{Logins: logins, Packs: facts, Evidence: ev, PolicyCap: modegate.PolicyModeCap, Clock: clk, Timeout: timeout})
	if err != nil {
		return nil, fmt.Errorf("ops: the mode sources are not usable: %w", err)
	}
	mc := newModeChanger(ver, &modestore.Store{Logins: logins, Appender: app, Sources: src, Clock: clk, Timeout: timeout})
	mc.views = opsmodes.Views{Store: mc.store, Clock: clk, Lister: modesource.ListerOf(facts)}
	return mc, nil
}

// operatorVerifier makes the verifier of the operator tokens from the settings.
func operatorVerifier(env Env, clk clock.Clock, s *modeSettings) (*operator.Verifier, error) {
	keys, err := loadOperatorKeys(env, s.keyDir)
	if err != nil {
		return nil, err
	}
	ver, err := operatorkeys.NewVerifier(s.profile, operator.Config{Keys: keys, Issuer: s.issuer, MaxLifetime: s.maxLifetime, Skew: s.skew, Policy: s.policy, Clock: clk})
	if err != nil {
		return nil, fmt.Errorf("ops: the operator token settings are not usable: %w", err)
	}
	return ver, nil
}

// modeRouteOf is the mode route of the process: none without the mode settings. It returns a nil interface then, never an interface that holds a nil pointer, because the listener serves the route exactly when
// the interface is not nil.
func modeRouteOf(env Env, clk clock.Clock, s settings, ps pools, app *chain.Appender) (opslistener.ModeChanger, error) {
	if s.modes == nil {
		return nil, nil
	}
	mc, err := buildModes(env, clk, s.modes, ps, app, s.switchTimeout)
	if err != nil {
		return nil, err
	}
	return mc, nil
}
