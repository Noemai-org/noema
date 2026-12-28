package main

// A1396 (GW1; REQ-CTX-004, REQ-AUD-001; INV-12, INV-14, INV-19): the held Evidence read is chosen by the intent's node, is built from the pack's own descriptors, and is never half-built.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/entityread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

type evStub struct {
	tag   string
	calls int
}

func (e *evStub) Read(context.Context, orchestrator.Session, string) (orchestrator.EvidenceRef, error) {
	e.calls++
	return orchestrator.EvidenceRef{SnapshotID: e.tag}, nil
}

type nodesStub struct {
	node  string
	err   error
	calls int
}

func (n *nodesStub) NodeOfIntent(context.Context, string, string, int) (string, error) {
	n.calls++
	return n.node, n.err
}

func TestTheHeldReadIsChosenByTheNodeOfTheIntentAndOtherIntentsAreTheBases(t *testing.T) {
	held, base := &evStub{tag: "held"}, &evStub{tag: "base"}
	nodes := &nodesStub{node: "vert.thing.change"}
	r := routedEvidence{base: base, nodes: nodes, byNode: map[string]map[string]orchestrator.Evidence{"ten_aa": {"vert.thing.change": held}}}
	s := orchestrator.Session{TenantID: "ten_aa", PrincipalID: "usr_bb"}
	if got, err := r.Read(heldCtx(t), s, "int_ab@1"); err != nil || got.SnapshotID != "held" || base.calls != 0 {
		t.Fatalf("held node: %+v %v, base asked %d times", got, err, base.calls)
	}
	nodes.node = "vert.other"
	if got, err := r.Read(heldCtx(t), s, "int_ab@1"); err != nil || got.SnapshotID != "base" {
		t.Fatalf("another node: %+v %v, want the base's", got, err)
	}
	other := orchestrator.Session{TenantID: "ten_zz", PrincipalID: "usr_bb"}
	before := nodes.calls
	if got, err := r.Read(heldCtx(t), other, "int_ab@1"); err != nil || got.SnapshotID != "base" || nodes.calls != before {
		t.Fatalf("a tenant with no held node: %+v %v, node read %d times: want the base's with no node read", got, err, nodes.calls-before)
	}
}

func TestAnIntentWhoseNodeCannotBeReadIsNeverGivenToTheBase(t *testing.T) {
	boom := errors.New("boom")
	base := &evStub{tag: "base"}
	r := routedEvidence{base: base, nodes: &nodesStub{err: boom}, byNode: map[string]map[string]orchestrator.Evidence{"ten_aa": {"vert.thing.change": &evStub{}}}}
	if _, err := r.Read(heldCtx(t), orchestrator.Session{TenantID: "ten_aa", PrincipalID: "usr_bb"}, "int_ab@1"); !errors.Is(err, boom) || base.calls != 0 {
		t.Errorf("err = %v, base asked %d times: want the node error and no base read", err, base.calls)
	}
}

func TestWithNoBaseAnIntentThatIsNotHeldIsRefusedForTheTenant(t *testing.T) {
	r := routedEvidence{nodes: &nodesStub{node: "vert.other"}, byNode: map[string]map[string]orchestrator.Evidence{"ten_aa": {"vert.thing.change": &evStub{}}}}
	if _, err := r.Read(heldCtx(t), orchestrator.Session{TenantID: "ten_aa", PrincipalID: "usr_bb"}, "int_ab@1"); !errors.Is(err, ErrNoEvidenceForTenant) {
		t.Errorf("err = %v, want ErrNoEvidenceForTenant", err)
	}
}

const heldEvidencePack = `{"pack_id":"vert","evidence_descriptors":[{"entity":"record","source":"vert.src.main"},{"entity":"extra","source":"vert.src.main"}],
 "evidence_sources":[{"source_id":"vert.src.main","freshness_sla_seconds":120,"authoritative_for":["state"],"corroborating_for":[],"sensitivity":"S3_x"}]}`

func TestTheEntitiesAreTheDescriptorsOfThePackWithTheirSourcesAndTheScopeTheMappingReads(t *testing.T) {
	got, err := heldEvidenceEntities([]byte(heldEvidencePack), "vert.thing")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v %v", got, err)
	}
	if got[0].Name != "record" || got[0].ScopePrefix != "vert.record:" || got[0].Source.ID != "vert.src.main" || got[0].Source.ResourceKind != "vert.thing" || got[0].Source.Limit <= 0 {
		t.Errorf("first entity %+v", got[0])
	}
	for name, doc := range map[string]string{
		"no descriptor":  `{"pack_id":"vert","evidence_descriptors":[]}`,
		"unknown source": strings.Replace(heldEvidencePack, `"source":"vert.src.main"},{"entity":"extra"`, `"source":"vert.src.absent"},{"entity":"extra"`, 1),
		"no pack id":     strings.Replace(heldEvidencePack, `"pack_id":"vert",`, "", 1),
	} {
		if _, err := heldEvidenceEntities([]byte(doc), "vert.thing"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

type connStub struct{}

func (connStub) Owned(context.Context, contracts.CommonV1TenantId, string, string) ([]string, error) {
	return nil, nil
}
func (connStub) ReadEntity(context.Context, contracts.CommonV1TenantId, string, string) (entityread.Reading, error) {
	return entityread.Reading{}, nil
}

func TestAHeldNodeServedWithAPartAbsentStopsTheBuildAndANodeNeedingNoneBuildsNothing(t *testing.T) {
	router, reg, _ := packInputsFixture(t)
	if _, err := buildHeldEvidence(heldEvidenceIn{Src: connStub{}, Router: router, Reg: reg}); !errors.Is(err, errHeldEvidence) {
		t.Errorf("err = %v, want errHeldEvidence: the pack that declares a held node has no classifier, login or bounds", err)
	}
	if got, err := buildHeldEvidence(heldEvidenceIn{Router: router, Reg: reg}); err != nil || len(got) != 0 {
		t.Errorf("with no connector: %v %v, want nothing", got, err)
	}
}
