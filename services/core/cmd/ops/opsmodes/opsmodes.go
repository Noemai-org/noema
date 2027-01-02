// Package opsmodes is what the ops process adds to the mode route for the operator console (UI-08 slice 2; REQ-UI-003, REQ-OPS-002; A2025): the read-only preview of a mode change and the facts of the
// capabilities, in the wire words. A mode change itself, and every release, go through Trust's operator.Verifier as every other change does (EXE-12, A2165; the branch that merged first wins, AGENTS section 11).
//
// May import: the core packages the mode route already uses and the standard library.
//
// Must never: decide a mode itself (modes.Decide does, inside the store); keep a token; return a sentence of the core to a caller (the codes only).
package opsmodes

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

// Views answers the two read-only routes.
type Views struct {
	Store  *modestore.Store
	Clock  clock.Clock
	Lister modesource.Lister // the capabilities the pack declares, for the facts route; nil when the pack facts cannot list them
}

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
