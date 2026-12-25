// Package opsmodes is what the ops process adds to the mode route for a person's own token (UI-08 slice 2; REQ-TRU-017, REQ-UI-003; INV-12, INV-16; A2021, A2025): the change for an operator a verified
// token proved, the read-only preview and the facts of the capabilities, and the reader that gives the console's one token check to Trust's verifier. It is a package of cmd/ops, not of main, so that the
// listener and the console's end-to-end test compose the very code the process runs.
//
// May import: the core packages the mode route already uses, console/oidc (the one fixed-algorithm token check), and the standard library.
//
// Must never: decide a mode itself (modes.Decide does, inside the store); keep a token; return a sentence of the core to a caller (the codes only).
package opsmodes

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// Views changes a mode for a verified operator and answers the two read-only routes.
type Views struct {
	Store  *modestore.Store
	Clock  clock.Clock
	Lister modesource.Lister // the capabilities the pack declares, for the facts route; nil when the pack facts cannot list them
}

// TokenReader is operator.IDTokenReader over the console's one check of an ID token.
type TokenReader struct{ V *oidc.Verifier }

// Read implements operator.IDTokenReader.
func (t TokenReader) Read(token, nonce, tenantID string) (operator.IDClaims, error) {
	id, err := t.V.Verify(token, nonce, tenantID)
	if err != nil {
		if oidc.Reason(err) == oidc.ReasonNonce {
			return operator.IDClaims{}, operator.ErrNotForThisRequest // authentic, for this tenant, and bound to another action
		}
		return operator.IDClaims{}, err
	}
	return operator.IDClaims{Subject: id.Subject, Groups: id.Groups, AMR: id.AMR, AuthTime: id.AuthTime, ExpiresAt: id.ExpiresAt}, nil
}

// ChangeVerified implements opslistener.VerifiedModeChanger: the operator is what a verified token proved; the once-only ID is spent in the change's own transaction by the store.
func (m *Views) ChangeVerified(ctx context.Context, correlationID, tenantID string, op modes.Operator, req contracts.ModeChangeRequestV1) (opslistener.ModeChange, error) {
	if m == nil || m.Store == nil || op.TenantID != tenantID {
		return opslistener.ModeChange{}, errors.New("ops: the mode changer is not configured")
	}
	r, err := modes.RequestOf(req)
	if err != nil {
		return opslistener.ModeChange{}, &modes.Refusal{Code: modes.CodeInvalid, Reason: "the request is not a mode change"}
	}
	res, err := m.Store.Set(ctx, correlationID, op, r)
	if err != nil {
		return opslistener.ModeChange{}, err
	}
	capped := make([]string, 0, len(res.CappedBy))
	for _, c := range res.CappedBy {
		capped = append(capped, string(c))
	}
	return opslistener.ModeChange{Version: res.Config.Version, Change: string(res.Direction), EffectiveMode: res.Effective.String(), CappedBy: capped}, nil
}

var _ opslistener.VerifiedModeChanger = (*Views)(nil)
var _ opslistener.ModeViews = (*Views)(nil)

// Preview implements opslistener.ModeViews: the decision's own answer, in the wire words.
func (m *Views) Preview(ctx context.Context, tenantID string, req contracts.ModeChangeRequestV1) (opsview.ModePreview, error) {
	if m == nil || m.Store == nil {
		return opsview.ModePreview{}, errors.New("ops: the mode changer is not configured")
	}
	r, err := modes.RequestOf(req)
	if err != nil {
		return opsview.ModePreview{}, err
	}
	p, err := m.Store.Preview(ctx, tenantID, r)
	if err != nil {
		return opsview.ModePreview{}, err
	}
	return PreviewOf(p), nil
}

func PreviewOf(p modestore.Preview) opsview.ModePreview {
	out := opsview.ModePreview{Seen: p.Seen, Before: p.Before.String(), BeforeEffective: p.BeforeEffective.String(), Change: string(p.Change), After: p.After.String(), AfterEffective: p.AfterEffective.String(),
		CappedBy: []string{}, FreshLoginRequired: p.FreshLoginRequired}
	for _, c := range p.CappedBy {
		out.CappedBy = append(out.CappedBy, string(c))
	}
	if p.Refusal != nil {
		out.Refusal = &opsview.Refusal{Code: string(p.Refusal.Code)} // the code only: the sentence is the core's, and what a person reads is the console's
	}
	return out
}

// Facts implements opslistener.ModeViews: the facts of each capability the pack declares, read the way the decision reads them.
func (m *Views) Facts(ctx context.Context, tenantID string) (opsview.FactsAnswer, error) {
	if m == nil || m.Store == nil || m.Clock == nil {
		return opsview.FactsAnswer{}, errors.New("ops: the mode changer is not configured")
	}
	out := opsview.FactsAnswer{AsOf: m.Clock.Now().UTC().Format(time.RFC3339), Capabilities: []opsview.Facts{}}
	if m.Lister == nil {
		return out, nil
	}
	for _, c := range m.Lister.Capabilities() {
		f, err := m.Store.Facts(ctx, tenantID, c.ID)
		if err != nil {
			return opsview.FactsAnswer{}, err
		}
		out.Capabilities = append(out.Capabilities, FactsOf(c.Label, f, m.Clock.Now()))
	}
	return out, nil
}

func FactsOf(label string, f modestore.Facts, now time.Time) opsview.Facts {
	out := opsview.Facts{CapabilityID: f.CapabilityID, Label: label, Synthetic: f.Synthetic, CapPack: f.Caps.Pack.String(), CapTier: f.Caps.Tier.String(), CapPolicy: f.Caps.Policy.String(),
		EvidenceNeeded: !f.Synthetic, EvidenceMet: f.GovernedRefusal == nil, RealStanding: f.RealStanding, KillSwitchOn: f.KillSwitchOn,
		SettingMode: modes.Off.String(), Effective: f.Effective.String(), CappedBy: []string{}}
	for _, c := range f.CappedBy {
		out.CappedBy = append(out.CappedBy, string(c))
	}
	if c := f.Current; c != nil {
		out.SettingVersion, out.SettingMode, out.ChangedBy, out.ChangedAt = c.Version, c.Requested().String(), c.ChangedBy, c.ChangedAt.UTC().Format(time.RFC3339)
		if !c.Window.NotBefore.IsZero() {
			out.NotBefore = c.Window.NotBefore.UTC().Format(time.RFC3339)
		}
		if !c.Window.NotAfter.IsZero() {
			out.NotAfter = c.Window.NotAfter.UTC().Format(time.RFC3339)
		}
	}
	if f.Connector != nil {
		out.ConnectorKnown, out.ConnectorID, out.ConnectorFound, out.ConnectorTier = true, f.Connector.ConnectorID, f.Connector.Found, f.Connector.Tier
		if f.Connector.Found {
			out.ConnectorUntil = f.Connector.ValidUntil.UTC().Format(time.RFC3339)
			out.ConnectorExpiry = !now.Before(f.Connector.ValidUntil)
		}
	}
	return out
}
