package main

// A1034, A1047 (REQ-TRU-009, REQ-TRU-003; INV-03, INV-12, INV-25; AGENT-16): the Confirmations adapter is composed from what the composition holds: each tenant's confirmation store, the pack's
// approver requirement of the capability the intent asks for, and the pack's confirmation TTL ceiling as the longest a request lives. It holds no number. Identifiers are SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func cpPolicy(t *testing.T, pack *trustpack.Pack, ttl time.Duration) packConfirmationPolicy {
	t.Helper()
	p, err := newPackConfirmationPolicy(pack, ttl)
	if err != nil {
		t.Fatalf("policy: %v", err)
	}
	return p
}

// REQ-TRU-009: a capability with a CONFIRM rule asks for the rule's approver and lives at most the ceiling; a capability with none is not asked.
func TestTheConfirmationPolicyAsksForThePacksApproverAndLivesAtMostTheCeiling(t *testing.T) {
	pol := cpPolicy(t, workItemsIn(t).Pack, 7*time.Minute)
	got, err := pol.Terms(context.Background(), intake.AdmittedIntent{RequestedCapability: tstComplaint})
	if err != nil || !got.Required || got.Requirement != "SELF" || got.ExpiresIn != 7*time.Minute {
		t.Fatalf("terms %+v, %v; want required SELF, 7m", got, err)
	}
	for _, c := range []string{firstPackID("cap.lookup_transaction"), ""} {
		if got, err := pol.Terms(context.Background(), intake.AdmittedIntent{RequestedCapability: c}); err != nil || got.Required {
			t.Errorf("capability %q: terms %+v, %v; want not required", c, got, err)
		}
	}
}

// No rule of the shipped pack asks for a confirmation (A2309 took its one confirmed write away), so its own policy asks for none, for any capability. The person a governed write needs is asked by the governed gate.
func TestTheShippedPackAsksForNoConfirmationByRule(t *testing.T) {
	pol := cpPolicy(t, tiPack(t), 7*time.Minute)
	descs, ok := tiPack(t).DescriptorsV3()
	if !ok || len(descs) == 0 {
		t.Fatal("the shipped pack has no descriptors")
	}
	for _, d := range descs {
		if got, err := pol.Terms(context.Background(), intake.AdmittedIntent{RequestedCapability: string(d.CapabilityId)}); err != nil || got.Required {
			t.Errorf("%s: terms %+v, %v; want not required", d.CapabilityId, got, err)
		}
	}
}

// AGENT-16, fail closed: no ceiling and no pack build no policy; the code holds no default expiry.
func TestTheConfirmationPolicyHasNoDefaultExpiryAndNeedsAPack(t *testing.T) {
	if _, err := newPackConfirmationPolicy(tiPack(t), 0); err == nil {
		t.Error("a policy was built with no ceiling")
	}
	if _, err := newPackConfirmationPolicy(nil, time.Minute); err == nil {
		t.Error("a policy was built with no pack")
	}
}

type fakeLatest struct {
	rec   trustpg2.RequestRecord
	found bool
	err   error
	asked [4]string
}

func (f *fakeLatest) Latest(_ context.Context, tenant, principal, intent string, _ int) (trustpg2.RequestRecord, bool, error) {
	f.asked = [4]string{tenant, principal, intent}
	return f.rec, f.found, f.err
}

// INV-12: the store is asked for the admitted intent's own tenant, principal and intent, and the stored request and answer come back as the adapter's types.
func TestTheConfirmationStoreReadsTheTenantsOwnLatestRequestAndItsAnswer(t *testing.T) {
	f := &fakeLatest{found: true, rec: trustpg2.RequestRecord{
		Request: confirm.Request{ID: "cfr_synthetic1", RequesterID: "prn_synthetic1"},
		Answer:  &trustpg2.AnswerRecord{EventID: "cfe_synthetic1", Event: confirm.Event{RequestID: "cfr_synthetic1", Response: confirm.Accept}}}}
	s := confirmationStore{byTenant: map[string]latestReader{"ten_aa": f}}
	got, found, err := s.Latest(context.Background(), "ten_aa", "prn_synthetic1", "int_synthetic1", 1)
	if err != nil || !found || got.Request.ID != "cfr_synthetic1" || got.Answer == nil || got.Answer.EventID != "cfe_synthetic1" {
		t.Fatalf("got %+v found %v err %v", got, found, err)
	}
	if f.asked[0] != "ten_aa" || f.asked[1] != "prn_synthetic1" || f.asked[2] != "int_synthetic1" {
		t.Errorf("the store was asked %v", f.asked)
	}
	if _, _, err := s.Latest(context.Background(), "ten_other", "prn_synthetic1", "int_synthetic1", 1); err == nil {
		t.Error("a tenant with no store was read")
	}
	f.err = errors.New("db")
	if _, _, err := s.Latest(context.Background(), "ten_aa", "prn_synthetic1", "int_synthetic1", 1); err == nil {
		t.Error("a read failure was taken as no request")
	}
}

// With the stores, the Planner, the pack and the ceiling, Confirmations is built and no gap is named; without one of them it stays a named gap and builds nothing.
func TestWithTheStoresThePlannerAndTheCeilingConfirmationsIsBuiltAndNotNamed(t *testing.T) {
	in := decInputsWithStores(t, nil)
	in.ConfirmationTTLCeiling, in.PlanTextMaxBytes = 7*time.Minute, 256
	p, err := buildDecisions(in)
	if err != nil {
		t.Fatal(err)
	}
	if p.Confirmations == nil {
		t.Fatalf("no Confirmations adapter; gaps %+v", p.Gaps)
	}
	if g, ok := decGap(p, "Confirmations"); ok {
		t.Errorf("Confirmations still named: %+v", g)
	}
	if got := p.fill(TrustAdapters{}).Confirmations; got == nil {
		t.Error("fill left Confirmations unset")
	}
	none, err := buildDecisions(decInputs(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if none.Confirmations != nil {
		t.Error("an adapter was built with no stores")
	}
	if g, ok := decGap(none, "Confirmations"); !ok || len(g.Missing) == 0 {
		t.Errorf("with no stores the gap is not named: %+v", g)
	}
}

// stepUpFS is the work-items fixture pack (the shipped pack has no CONFIRM rule since A2309) with the CONFIRM rule's params given a STEP_UP requirement for agents (A1557's shape; no real pack sets one).
type stepUpFS struct{ t *testing.T }

func (f stepUpFS) Open(name string) (fs.File, error) {
	if name != "fintech_v1.json" {
		return os.DirFS(workItemsRoot()).Open(name)
	}
	raw, err := os.ReadFile(filepath.Join(workItemsRoot(), name))
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	for _, r := range doc["policy"].(map[string]any)["rules"].([]any) {
		rule := r.(map[string]any)
		if rule["effect"] == "CONFIRM" {
			params, _ := rule["params"].(map[string]any)
			params["required_assurance"], params["actor_kind"] = "STEP_UP", "AGENT"
		}
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return fstest.MapFS{name: &fstest.MapFile{Data: out}}.Open(name)
}

// BEN-39 P8 wiring (A1557, OD-P-232 open; REQ-TRU-009, AGENT-16): the pack's STEP_UP actor kinds of a capability reach the confirmation terms; the real pack names none.
func TestTheConfirmationTermsCarryThePacksStepUpKinds(t *testing.T) {
	p, err := trustpack.LoadPack(stepUpFS{t}, "fintech_v1.json")
	if err != nil {
		t.Fatalf("the step-up pack does not load: %v", err)
	}
	pol, err := newPackConfirmationPolicy(p, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pol.Terms(context.Background(), intake.AdmittedIntent{RequestedCapability: firstPackID("cap.log_complaint_reference")})
	if err != nil || !got.Required || !slices.Equal(got.StepUpKinds, []string{confirm.ActorKindAgent}) {
		t.Fatalf("terms %+v, %v; want STEP_UP for AGENT", got, err)
	}
	realTerms, err := cpPolicy(t, tiPack(t), time.Minute).Terms(context.Background(), intake.AdmittedIntent{RequestedCapability: firstPackID("cap.log_complaint_reference")})
	if err != nil || len(realTerms.StepUpKinds) != 0 {
		t.Fatalf("the real pack: terms %+v, %v; want no step-up kind (A1557: no default)", realTerms, err)
	}
}

// A1597, A1598 (REQ-TRU-009, REQ-TRU-015; INV-25): the acct rule for a recently changed contact asks for the requester's own (SELF) confirmation, and the request carries a packet: the pack's texts, marked
// as those of a write that moves no money, so the packet has no amount (version 3). The requirement stays the rule's own, never the packet labels' MAKER_CHECKER (A1597: nothing of A1344 returns).
func TestTheAcctConfirmRuleAsksForASelfConfirmationWithANonMonetaryPacket(t *testing.T) {
	pol := packPolicyOf(t, "acct/manifest.v3.json")
	got, err := pol.Terms(context.Background(), intake.AdmittedIntent{RequestedCapability: "acct.cap.update_contact_channel"})
	if err != nil || !got.Required || got.Requirement != "SELF" || got.ExpiresIn != 7*time.Minute {
		t.Fatalf("terms %+v, %v; want required SELF", got, err)
	}
	if got.Packet == nil || !got.Packet.NonMonetary || got.Packet.ExecutedParam != "" || got.Packet.OnApprove == "" || got.Packet.OnDecline == "" || got.Packet.DerivationLabel == "" || got.Packet.Summary == "" {
		t.Fatalf("packet terms %+v; want the pack's texts, marked non-monetary, with no executed parameter", got.Packet)
	}
}

// A1598: a governed write that declares a magnitude parameter keeps asking for a packet with an amount: it is never marked non-monetary, whatever its risk class.
func TestAGovernedWriteThatDeclaresAMagnitudeIsNeverMarkedNonMonetary(t *testing.T) {
	pol := packPolicyOf(t, "fintech/manifest.v3.json")
	if len(pol.governed) == 0 {
		t.Fatal("the pack gives no governed terms")
	}
	for id, terms := range pol.governed {
		if terms.Packet != nil && terms.Packet.ExecutedParam != "" && terms.Packet.NonMonetary {
			t.Errorf("%s declares a magnitude parameter and is marked non-monetary", id)
		}
	}
}

// packPolicyOf is the confirmation policy over one real pack as the composition loads it: through its manifest, with its limits and its packet labels.
func packPolicyOf(t *testing.T, manifest string) packConfirmationPolicy {
	t.Helper()
	v, err := packload.Load(tiRoot(), manifest, 1<<20)
	if err != nil {
		t.Fatalf("the pack does not load through its manifest: %v", err)
	}
	p, err := trustpack.LoadVerifiedWithLimits(v.Pack, v.ActionGraphs, v.Limits)
	if err != nil {
		t.Fatal(err)
	}
	pol, err := newPackConfirmationPolicy(p.WithPacketLabels(v.PacketLabels), 7*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return pol
}
