package opsmodes_test

// UI-08 slice 2 (REQ-UI-003, A2025): the wire words of the preview and of the facts, as the store gave them; no sentence of the core crosses. SYNTHETIC.

import (
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opsmodes"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

var actNow = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

func TestThePreviewAndTheFactsAreWhatTheStoreSaidInTheWireWordsAndNoMore(t *testing.T) { // A2025
	got := opsmodes.PreviewOf(modestore.Preview{Seen: 3, Before: modes.Shadow, BeforeEffective: modes.Shadow, Change: modes.DirectionRaise, After: modes.Assisted, AfterEffective: modes.Shadow, CappedBy: []modes.Cap{modes.CapTier}, FreshLoginRequired: true})
	if got.Seen != 3 || got.Before != "SHADOW" || got.After != "ASSISTED" || got.AfterEffective != "SHADOW" || got.Change != "RAISE" || len(got.CappedBy) != 1 || got.CappedBy[0] != "TIER" || !got.FreshLoginRequired || got.Refusal != nil {
		t.Fatalf("%+v", got)
	}
	r := opsmodes.PreviewOf(modestore.Preview{Refusal: &modes.Refusal{Code: modes.CodeKillSwitchOn, Reason: "the tenant ten_aa is stopped by usr_x"}})
	if r.Refusal == nil || r.Refusal.Code != "KILL_SWITCH_ON" || strings.Contains(r.Refusal.Code, "ten_") {
		t.Fatalf("%+v", r)
	}
	f := opsmodes.FactsOf("Example write", modestore.Facts{CapabilityID: "tst.cap.example_write", Synthetic: false, Caps: modes.Caps{Pack: modes.Governed, Tier: modes.Assisted, Policy: modes.Governed},
		GovernedRefusal: &modes.Refusal{Code: modes.CodeGovernedEvidence}, RealStanding: true, KillSwitchOn: true,
		Connector: &modestore.Qualification{ConnectorID: "synthetic-conn", Found: true, Tier: "B", ValidUntil: actNow.Add(-time.Hour)}}, actNow)
	if f.CapabilityID != "tst.cap.example_write" || f.Label != "Example write" || f.CapTier != "ASSISTED" || !f.EvidenceNeeded || f.EvidenceMet || !f.ConnectorKnown || !f.ConnectorFound || !f.ConnectorExpiry || f.ConnectorUntil != "2026-12-25T09:00:00Z" || !f.KillSwitchOn {
		t.Fatalf("%+v", f)
	}
	cur := modes.Config{TenantID: "ten_aa", CapabilityID: "tst.cap.example_write", Version: 5, ReadEnabled: true, WriteMode: modes.WriteAssisted, ChangedBy: "operator:synthetic.alice", ChangedAt: actNow.Add(-time.Hour),
		Window: modes.Window{NotAfter: actNow.Add(24 * time.Hour)}}
	h := opsmodes.FactsOf("x", modestore.Facts{CapabilityID: "tst.cap.example_write", Current: &cur, Effective: modes.Shadow, CappedBy: []modes.Cap{modes.CapTier}}, actNow)
	if h.SettingVersion != 5 || h.SettingMode != "ASSISTED" || h.Effective != "SHADOW" || len(h.CappedBy) != 1 || h.CappedBy[0] != "TIER" || h.ChangedBy != "operator:synthetic.alice" || h.ChangedAt != "2026-12-25T09:00:00Z" ||
		h.NotBefore != "" || h.NotAfter != "2026-12-26T10:00:00Z" {
		t.Fatalf("the setting in force: %+v", h)
	}
	none := opsmodes.FactsOf("x", modestore.Facts{CapabilityID: "tst.cap.x_y"}, actNow)
	if none.SettingVersion != 0 || none.SettingMode != "OFF" || none.Effective != "OFF" || none.ChangedBy != "" || none.CappedBy == nil {
		t.Fatalf("no setting: %+v", none)
	}
	g := opsmodes.FactsOf("x", modestore.Facts{CapabilityID: "tst.cap.x_y", Synthetic: true}, actNow)
	if g.EvidenceNeeded || !g.EvidenceMet || g.ConnectorKnown {
		t.Fatalf("a synthetic tenant, no connector facts: %+v", g)
	}
}
