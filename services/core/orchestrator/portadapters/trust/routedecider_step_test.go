package trustport_test

// A1255 (items 2c and 2d; REQ-EXE-006, REQ-TRU-002; INV-03, INV-12; A503): the create step has no case id and carries the ESCALATE disposition it follows; the evidence step carries the
// sealed snapshot's hash as its evidence packet; a request that asks for a packet when the snapshot has no hash is refused and Trust is not asked. Every value is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
)

const createCap = bridge.CapCreateEscalationCase

func TestDecideStepAsksForTheCreateWithNoCaseFactAndTheDisposition(t *testing.T) {
	s := &stepSpy{res: withAllow(t, allowed("grt_1"))}
	r := trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: "ten_1", CorrelationID: "corr_1", CapabilityID: createCap}, DispositionDecisionID: "dec_disp"}
	if _, err := decider(s, routeScope()).DecideStep(ctx(t), r); err != nil {
		t.Fatal(err)
	}
	g := s.got[0]
	if g.CapabilityID != createCap || len(g.Facts) != 0 || g.EvidencePacket != "" || g.DispositionDecisionID != "dec_disp" {
		t.Errorf("continuation %+v, want the create capability, no fact, no packet, the disposition", g)
	}
}

func TestDecideStepCarriesTheSnapshotHashAsTheEvidencePacketOnlyWhenAsked(t *testing.T) {
	s := &stepSpy{res: withAllow(t, allowed("grt_1"))}
	sc := routeScope()
	sc.s.EvidenceSetHash = "hash_snapshot"
	r := trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: "ten_1", CorrelationID: "corr_1", CaseID: "cas_1", CapabilityID: bridge.CapRecordInvestigationEvidence}, WithEvidencePacket: true}
	if _, err := decider(s, sc).DecideStep(ctx(t), r); err != nil {
		t.Fatal(err)
	}
	if g := s.got[0]; g.EvidencePacket != "hash_snapshot" || g.Facts["case_id"] != "cas_1" {
		t.Errorf("continuation %+v, want the snapshot hash as the packet and the case fact", g)
	}
	r.WithEvidencePacket = false
	if _, err := decider(s, sc).DecideStep(ctx(t), r); err != nil {
		t.Fatal(err)
	}
	if s.got[1].EvidencePacket != "" {
		t.Errorf("a step that did not ask carries the packet %q", s.got[1].EvidencePacket)
	}
}

func TestDecideStepRefusesAPacketWhenTheSnapshotHasNoHash(t *testing.T) {
	s := &stepSpy{res: withAllow(t, allowed("grt_1"))}
	r := trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: "ten_1", CorrelationID: "corr_1", CaseID: "cas_1", CapabilityID: bridge.CapRecordInvestigationEvidence}, WithEvidencePacket: true}
	_, err := decider(s, routeScope()).DecideStep(ctx(t), r)
	if !errors.Is(err, trustport.ErrNoRouteScope) || len(s.got) != 0 {
		t.Fatalf("err %v, Trust asked %d times; want ErrNoRouteScope and Trust not asked", err, len(s.got))
	}
}

func TestDecideRouteStillNeedsTheCaseID(t *testing.T) {
	r := routeReq()
	r.CaseID = ""
	s := &stepSpy{}
	if _, err := decider(s, routeScope()).DecideRoute(ctx(t), r); !errors.Is(err, trustport.ErrRouteRequest) || len(s.got) != 0 {
		t.Fatalf("err %v", err)
	}
}
